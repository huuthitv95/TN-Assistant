package vn.tn.assistant.actions

import android.content.Context
import android.content.Intent
import androidx.test.platform.app.InstrumentationRegistry
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import vn.tn.assistant.BuildConfig
import vn.tn.assistant.MainActivity
import vn.tn.assistant.R
import vn.tn.assistant.api.TnVoiceBackendClient
import vn.tn.assistant.auth.TnSessionStore
import vn.tn.assistant.ui.TnIsolatedActivityPreferences
import java.io.BufferedReader
import java.io.IOException
import java.io.InputStreamReader
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.nio.charset.StandardCharsets
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicBoolean

/** Exercises the production managed-news player with a protected, playable audio response. */
class TnManagedPodcastPlayerRuntimeTest {
    @Test
    fun protectedPodcastPlaysToCompletionAndReportsReceipt() {
        assertEquals("This loopback playback test must use the debug backend", "http://127.0.0.1:8088", BuildConfig.API_BASE_URL)
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        TnIsolatedActivityPreferences(context).use {
            val fixture = ProtectedPodcastFixture(context)
            val store = TnSessionStore.get(context)
            val activity = instrumentation.startActivitySync(
                Intent(context, MainActivity::class.java)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK),
            ) as MainActivity
            try {
                fixture.start()
                store.clear()
                store.accept(
                    JSONObject()
                        .put("access_token", "fixture-podcast-access")
                        .put("refresh_token", "fixture-podcast-refresh"),
                )
                val owner = store.actionGeneration()
                val receipts = mutableListOf<Pair<String, JSONObject>>()
                val player = TnManagedPodcastPlayer(
                    context,
                    TnVoiceBackendClient(context),
                    advancedPlayback = { false },
                )
                val executor = TnDirectiveExecutor(
                    active = { store.ownsActions(owner) },
                    speech = { true },
                    map = { true },
                    app = { true },
                    volume = object : TnDirectiveExecutor.Volume {
                        override fun maximum() = 100
                        override fun current() = 50
                        override fun set(value: Int) = Unit
                    },
                    receipt = { _, result, details -> receipts += result to details },
                    podcast = { payload, details ->
                        player.execute(
                            payload,
                            details,
                            active = { store.ownsActions(owner) },
                            expectedGeneration = owner,
                        )
                    },
                )
                val actionID = "podcast-runtime-1"
                val response = JSONObject().put(
                    "directives",
                    JSONArray().put(
                        JSONObject()
                            .put("type", "PlayerPodcast")
                            .put("action_id", actionID)
                            .put(
                                "payload",
                                JSONObject()
                                    .put("title", "TN fixture news")
                                    .put("link", "/v1/news/managed/${"a".repeat(48)}/audio"),
                            ),
                    ),
                )

                val summary = executor.execute(response)

                assertFalse("Protected playback must not be cancelled", summary.cancelled)
                assertEquals(0, summary.failed)
                assertEquals(0, summary.unsupported)
                assertEquals(1, receipts.size)
                assertEquals("success", receipts.single().first)
                assertTrue(receipts.single().second.optBoolean("completion_verified"))
                assertFalse(receipts.single().second.has("title"))
                assertFalse(receipts.single().second.has("link"))
                assertTrue("Protected audio endpoint must be requested", fixture.audioRequested.await(1, java.util.concurrent.TimeUnit.SECONDS))
                assertEquals("/v1/news/managed/${"a".repeat(48)}/audio", fixture.path)
                assertEquals("Bearer fixture-podcast-access", fixture.authorization)
            } finally {
                fixture.close()
                store.clear()
                instrumentation.runOnMainSync { activity.finish() }
                instrumentation.waitForIdleSync()
            }
        }
    }

    private class ProtectedPodcastFixture(private val context: Context) : AutoCloseable {
        private val running = AtomicBoolean(false)
        private var server: ServerSocket? = null
        private var acceptThread: Thread? = null
        private val audio = context.resources.openRawResource(R.raw.tn_road_overspeed_south).use { it.readBytes() }
        val audioRequested = CountDownLatch(1)
        @Volatile var path: String? = null
        @Volatile var authorization: String? = null

        fun start() {
            check(audio.isNotEmpty()) { "Packaged podcast fixture must not be empty" }
            server = ServerSocket(8088, 8, InetAddress.getByName("127.0.0.1"))
            running.set(true)
            acceptThread = Thread({
                while (running.get()) {
                    val client = try { server?.accept() } catch (_: Exception) { null } ?: break
                    Thread({ respond(client) }, "tn-podcast-runtime-request")
                        .apply { isDaemon = true; start() }
                }
            }, "tn-podcast-runtime-accept").apply { isDaemon = true; start() }
        }

        private fun respond(client: Socket) {
            client.use { connection ->
                connection.soTimeout = 10000
                val reader = BufferedReader(InputStreamReader(connection.getInputStream(), StandardCharsets.US_ASCII))
                val requestLine = reader.readLine() ?: return
                val parts = requestLine.split(' ')
                var requestAuthorization: String? = null
                while (true) {
                    val line = reader.readLine() ?: return
                    if (line.isEmpty()) break
                    if (line.startsWith("Authorization:", ignoreCase = true)) {
                        requestAuthorization = line.substringAfter(':').trim()
                    }
                }
                path = parts.getOrNull(1)?.substringBefore('?')
                authorization = requestAuthorization
                audioRequested.countDown()
                val header = "HTTP/1.1 200 OK\r\n" +
                    "Content-Type: audio/mpeg\r\n" +
                    "Content-Length: ${audio.size}\r\n" +
                    "Cache-Control: private, no-store\r\n" +
                    "Connection: close\r\n\r\n"
                connection.getOutputStream().apply {
                    write(header.toByteArray(StandardCharsets.US_ASCII))
                    write(audio)
                    flush()
                }
            }
        }

        override fun close() {
            running.set(false)
            runCatching { server?.close() }
            runCatching { acceptThread?.join(1000) }
        }
    }
}
