package vn.tn.assistant.api

import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger

class TnVoiceBackendClientRaceTest {
    @Test
    fun blockedUnauthorizedRequestCannotRefreshOrRetryAfterAccountReplacement() {
        val server = MockWebServer()
        val requestArrived = CountDownLatch(1)
        val releaseResponse = CountDownLatch(1)
        server.dispatcher = object : okhttp3.mockwebserver.Dispatcher() {
            override fun dispatch(request: okhttp3.mockwebserver.RecordedRequest): MockResponse {
                requestArrived.countDown()
                assertTrue("The controlled 401 must be released explicitly", releaseResponse.await(2, TimeUnit.SECONDS))
                return MockResponse().setResponseCode(401)
                    .setBody("{\"error\":{\"code\":\"SESSION_EXPIRED\"}}")
            }
        }
        server.start()
        val ownerActive = AtomicBoolean(true)
        val refreshCalls = AtomicInteger(0)
        val session = object : TnSessionAccess {
            override fun restore(refresh: (String) -> JSONObject): String = "access-account-a"

            override fun refreshAfterUnauthorized(
                failedAccess: String,
                refresh: (String) -> JSONObject,
            ): String {
                refreshCalls.incrementAndGet()
                return "access-account-b"
            }

            override fun ownsActions(generation: Long): Boolean = ownerActive.get()
        }
        val client = TnVoiceBackendClient(
            session,
            OkHttpClient.Builder().retryOnConnectionFailure(false).build(),
            server.url("/").toString().toHttpUrl(),
        )
        val failure = arrayOfNulls<Throwable>(1)
        val worker = Thread {
            try {
                client.json(
                    "/v1/assistant/text",
                    JSONObject().put("text", "fixture"),
                    expectedGeneration = 7L,
                )
            } catch (error: Throwable) {
                failure[0] = error
            }
        }
        try {
            worker.start()
            assertTrue("The controlled request must reach the fixture", requestArrived.await(2, TimeUnit.SECONDS))
            ownerActive.set(false)
            releaseResponse.countDown()
            worker.join(3_000)
            assertTrue("The stale request must fail after replacement", failure[0] is IOException)
            assertEquals(0, refreshCalls.get())
            val first = server.takeRequest(200, TimeUnit.MILLISECONDS)
            assertEquals("Bearer access-account-a", first?.getHeader("Authorization"))
            assertTrue("The stale owner must never retry with the replacement token", server.takeRequest(200, TimeUnit.MILLISECONDS) == null)
        } finally {
            releaseResponse.countDown()
            worker.join(3_000)
            server.shutdown()
        }
    }
}
