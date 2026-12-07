package vn.tn.assistant.actions

import android.content.Context
import android.content.Intent
import androidx.test.platform.app.InstrumentationRegistry
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okio.Buffer
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import vn.tn.assistant.BuildConfig
import vn.tn.assistant.MainActivity
import vn.tn.assistant.auth.TnSessionStore
import vn.tn.assistant.ui.TnIsolatedActivityPreferences
import java.util.UUID
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit

/**
 * Opt-in local E2E: admin-generated managed news reaches a real Android
 * PlayerPodcast completion and the backend accepts the owner-bound receipt.
 *
 * Required runner arguments:
 * - tnLocalManagedNewsE2E=true
 * - tnLocalAdminPassword=<disposable local admin password>
 *
 * The backend must be reachable through adb reverse on 127.0.0.1:8088 and
 * use a disposable independent database. This test never targets production.
 */
class TnManagedNewsGeneratedE2ERuntimeTest {
    private val instrumentation get() = InstrumentationRegistry.getInstrumentation()
    private val context get() = instrumentation.targetContext
    private val transport = OkHttpClient.Builder()
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .callTimeout(75, TimeUnit.SECONDS)
        .build()

    @Test
    fun adminGeneratedNewsReachesAndroidCompletionAndReceipt() {
        assumeTrue(
            "Opt-in local generated managed-news E2E was not requested",
            InstrumentationRegistry.getArguments().getString("tnLocalManagedNewsE2E") == "true",
        )
        assertEquals("This E2E test must use the debug backend", "http://127.0.0.1:8088", BuildConfig.API_BASE_URL)
        assertTrue("This E2E test requires the debug package", context.packageName.endsWith(".debug"))
        val adminPassword = InstrumentationRegistry.getArguments()
            .getString("tnLocalAdminPassword")
            .orEmpty()
        assumeTrue("A disposable local admin password argument is required", adminPassword.isNotBlank())

        TnIsolatedActivityPreferences(context).use {
            val store = TnSessionStore.get(context)
            val deviceId = "tn-managed-news-e2e-${UUID.randomUUID()}"
            val admin = login("admin", adminPassword)
            val adminToken = admin.getString("access_token")
            val runtimeBefore = request("GET", "/v1/admin/runtime/config", adminToken).second
            var guestToken = ""
            var newsId = ""
            var guestCreated = false
            var activity: MainActivity? = null
            var runtimeRevision = runtimeBefore.getInt("revision")
            try {
                val runtime = JSONObject(runtimeBefore.toString()).put("news_enabled", true)
                val runtimeUpdate = request(
                    "PUT",
                    "/v1/admin/runtime/config",
                    adminToken,
                    JSONObject().put("base_revision", runtimeRevision).put("config", runtime),
                )
                assertEquals("Local runtime configuration must enable managed news", 200, runtimeUpdate.first)
                runtimeRevision = runtimeUpdate.second.getInt("revision")

                val guest = request(
                    "POST",
                    "/v1/auth/guest",
                    payload = JSONObject()
                        .put("device_id", deviceId)
                        .put("device_name", "TN generated managed-news E2E"),
                )
                assertEquals("Disposable guest creation failed", 200, guest.first)
                guestCreated = true
                guestToken = guest.second.getString("access_token")
                val guestUserID = guest.second.getJSONObject("user").getString("id")

                assertEquals(
                    "Premium local grant failed",
                    200,
                    request(
                        "PUT",
                        "/v1/admin/premium-local/$guestUserID",
                        adminToken,
                        JSONObject().put("duration_days", 1),
                    ).first,
                )

                val news = request(
                    "POST",
                    "/v1/admin/managed/news",
                    adminToken,
                    JSONObject()
                        .put("title", "TN generated E2E news")
                        .put("text", "TN generated audio acceptance content.")
                        .put("source", "TN local E2E owner content")
                        .put("license", "TN local E2E permission")
                        .put("source_updated_at", "2026-12-07T00:00:00Z")
                        .put("rights_confirmed", true)
                        .put("published", true),
                )
                assertEquals("Admin news creation failed", 200, news.first)
                newsId = news.second.getString("id")

                val queued = request("POST", "/v1/admin/managed/news/$newsId/audio", adminToken, JSONObject())
                assertEquals("Managed-news audio was not queued", 202, queued.first)
                val jobID = queued.second.getString("id")
                val ready = awaitManagedNewsJob(newsId, jobID, adminToken)
                assertEquals("Generated managed-news job did not become ready", "ready", ready.getString("status"))

                store.clear()
                store.accept(guest.second)
                val preferences = context.getSharedPreferences("tn-session-v1", Context.MODE_PRIVATE)
                assertTrue(
                    preferences.edit()
                        .putString("device_id", deviceId)
                        .putBoolean("tn_welcome_completed_v2", true)
                        .putBoolean("welcome_enabled", false)
                        .putBoolean("wake_word_enabled", false)
                        .commit(),
                )

                activity = instrumentation.startActivitySync(
                    Intent(context, MainActivity::class.java)
                        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK),
                ) as MainActivity
                awaitHome(activity!!)

                val assistantRequests = LinkedBlockingQueue<JSONObject>()
                val assistantResponses = LinkedBlockingQueue<JSONObject>()
                val receiptRequests = LinkedBlockingQueue<JSONObject>()
                val receiptResponses = LinkedBlockingQueue<JSONObject>()
                val observedClient = OkHttpClient.Builder()
                    .connectTimeout(10, TimeUnit.SECONDS)
                    .readTimeout(60, TimeUnit.SECONDS)
                    .callTimeout(75, TimeUnit.SECONDS)
                    .addInterceptor { chain ->
                        val request = chain.request()
                        val path = request.url.encodedPath
                        val body = if (path == "/v1/assistant/text" || path == "/v1/device/actions/results") {
                            val buffer = Buffer()
                            request.body?.writeTo(buffer)
                            JSONObject(buffer.readUtf8())
                        } else null
                        val response = chain.proceed(request)
                        if (path == "/v1/assistant/text") {
                            assistantRequests.offer(requireNotNull(body))
                            assistantResponses.offer(JSONObject(response.peekBody(2L * 1024 * 1024).string()))
                        } else if (path == "/v1/device/actions/results") {
                            receiptRequests.offer(requireNotNull(body))
                            receiptResponses.offer(JSONObject(response.peekBody(64L * 1024).string()))
                        }
                        response
                    }
                    .build()
                MainActivity::class.java.getDeclaredField("client").apply { isAccessible = true }
                    .set(activity, observedClient)

                val sendCommand = MainActivity::class.java.getDeclaredMethod("sendCommand", String::class.java)
                    .apply { isAccessible = true }
                instrumentation.runOnMainSync {
                    sendCommand.invoke(activity, "Đọc bản tin đã lưu")
                }

                val assistantRequest = requireNotNull(
                    assistantRequests.poll(60, TimeUnit.SECONDS),
                ) { "MainActivity did not send the managed-news assistant request" }
                assertEquals("Đọc bản tin đã lưu", assistantRequest.getString("text"))
                assertEquals(deviceId, assistantRequest.getString("device_id"))
                assertTrue(assistantRequest.getJSONObject("client_capabilities").getBoolean("player_podcast"))

                val assistantResponse = requireNotNull(
                    assistantResponses.poll(60, TimeUnit.SECONDS),
                ) { "Backend did not return the generated managed-news directive" }
                val directive = assistantResponse.getJSONArray("directives").getJSONObject(0)
                assertEquals("PlayerPodcast", directive.getString("type"))
                val payload = directive.getJSONObject("payload")
                val actionID = payload.getString("action_id")
                assertTrue(payload.getString("link").endsWith("/v1/news/managed/$newsId/audio"))

                val receipt = requireNotNull(
                    receiptRequests.poll(75, TimeUnit.SECONDS),
                ) { "Android did not submit the generated managed-news receipt" }
                assertEquals(assistantResponse.getString("request_id"), receipt.getString("request_id"))
                assertEquals(actionID, receipt.getString("action_id"))
                assertEquals("success", receipt.getString("result"))
                val details = receipt.getJSONObject("details")
                assertTrue(details.optBoolean("completion_verified"))
                assertFalse(details.has("title"))
                assertFalse(details.has("link"))

                val receiptAck = requireNotNull(receiptResponses.poll(10, TimeUnit.SECONDS))
                assertTrue("Backend rejected the owner-bound receipt", receiptAck.optBoolean("accepted"))
                assertFalse(receiptAck.optBoolean("replayed"))
            } finally {
                instrumentation.runOnMainSync { activity?.finish() }
                if (newsId.isNotBlank()) {
                    request("DELETE", "/v1/admin/managed/news/$newsId", adminToken)
                }
                if (guestCreated && guestToken.isNotBlank()) {
                    val deleted = request("DELETE", "/v1/me", guestToken)
                    assertEquals("Disposable guest cleanup failed", 200, deleted.first)
                    assertTrue(deleted.second.optBoolean("ok"))
                }
                runCatching {
                    request(
                        "PUT",
                        "/v1/admin/runtime/config",
                        adminToken,
                        JSONObject().put("base_revision", runtimeRevision)
                            .put("config", JSONObject(runtimeBefore.toString())
                                .put("revision", 0)
                                .put("generation", 0)),
                    )
                }
                store.clear()
            }
        }
    }

    private fun login(username: String, password: String): JSONObject = request(
        "POST",
        "/v1/auth/login",
        payload = JSONObject().put("username", username).put("password", password),
    ).also { assertEquals("Local admin login failed", 200, it.first) }.second

    private fun awaitManagedNewsJob(newsID: String, jobID: String, token: String): JSONObject {
        val deadline = System.currentTimeMillis() + 60_000
        var latest = JSONObject()
        while (System.currentTimeMillis() < deadline) {
            val response = request("GET", "/v1/admin/managed/news/$newsID/job", token)
            assertEquals(200, response.first)
            latest = response.second
            if (latest.optString("id") != jobID) error("Managed-news job changed unexpectedly")
            when (latest.optString("status")) {
                "ready" -> return latest
                "failed", "superseded" -> error("Generated managed-news job failed: $latest")
            }
            Thread.sleep(100)
        }
        error("Generated managed-news job timed out: $latest")
    }

    private fun awaitHome(activity: MainActivity) {
        val home = MainActivity::class.java.getDeclaredField("homeSurface").apply { isAccessible = true }
        val deadline = android.os.SystemClock.elapsedRealtime() + 30_000
        while (android.os.SystemClock.elapsedRealtime() < deadline && home.get(activity) == null) {
            Thread.sleep(100)
        }
        assertNotNull("MainActivity did not restore the disposable guest session", home.get(activity))
    }

    private fun request(
        method: String,
        path: String,
        token: String = "",
        payload: JSONObject? = null,
    ): Pair<Int, JSONObject> {
        val builder = Request.Builder().url(BuildConfig.API_BASE_URL.trimEnd('/') + path)
        if (token.isNotBlank()) builder.header("Authorization", "Bearer $token")
        when (method) {
            "GET" -> builder.get()
            "DELETE" -> builder.delete()
            "POST", "PUT" -> builder.method(
                method,
                requireNotNull(payload).toString().toRequestBody("application/json; charset=utf-8".toMediaType()),
            )
            else -> error("Unsupported E2E HTTP method $method")
        }
        return transport.newCall(builder.build()).execute().use { response ->
            val raw = response.body?.string().orEmpty()
            response.code to runCatching { JSONObject(raw) }.getOrDefault(JSONObject())
        }
    }
}
