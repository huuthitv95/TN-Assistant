package vn.tn.assistant

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import androidx.test.platform.app.InstrumentationRegistry
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import vn.tn.assistant.auth.TnSessionStore
import vn.tn.assistant.ui.TnIsolatedActivityPreferences
import java.io.BufferedReader
import java.io.InputStreamReader
import java.io.IOException
import java.lang.reflect.InvocationTargetException
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.nio.charset.StandardCharsets
import java.util.concurrent.CountDownLatch
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong

class MainActivityRaceRuntimeTest {
    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val context get() = instrumentation.targetContext

    @Test
    fun delayedMicrophonePermissionResultAfterAccountReplacementCannotStartVoice() {
        TnIsolatedActivityPreferences(context).use {
            val activity = instrumentation.startActivitySync(
                Intent(context, MainActivity::class.java)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK),
            ) as MainActivity
            val store = TnSessionStore.get(context)
            try {
                val sessionA = JSONObject()
                    .put("access_token", "fixture-account-a-access")
                    .put("refresh_token", "fixture-account-a-refresh")
                val sessionB = JSONObject()
                    .put("access_token", "fixture-account-b-access")
                    .put("refresh_token", "fixture-account-b-refresh")
                store.accept(sessionA)
                val ownerA = store.actionGeneration()
                val revision = (activity.privateField("commandRevision").get(activity) as AtomicLong).incrementAndGet()
                activity.privateField("audioPermissionPending").set(
                    activity,
                    TnPermissionOperation(ownerA, revision),
                )

                store.accept(sessionB)
                activity.onRequestPermissionsResult(
                    20,
                    arrayOf(Manifest.permission.RECORD_AUDIO),
                    intArrayOf(PackageManager.PERMISSION_GRANTED),
                )
                instrumentation.waitForIdleSync()

                assertNull(
                    "A stale microphone callback must not create a foreground capture",
                    activity.privateField("foregroundCapture").get(activity),
                )
                assertNull(
                    "The consumed stale operation must not remain armed",
                    activity.privateField("audioPermissionPending").get(activity),
                )
                assertTrue("The replacement account remains the current owner", store.ownsActions(store.actionGeneration()))
            } finally {
                store.clear()
                instrumentation.runOnMainSync { activity.finish() }
                instrumentation.waitForIdleSync()
            }
        }
    }

    @Test
    fun blockedAssistant401CannotRefreshOrRetryAfterAccountReplacement() {
        assertEquals("This loopback race test must use the debug backend", "http://127.0.0.1:8088", BuildConfig.API_BASE_URL)
        TnIsolatedActivityPreferences(context).use {
            val fixture = BlockedAssistantFixture()
            val activity = instrumentation.startActivitySync(
                Intent(context, MainActivity::class.java)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK),
            ) as MainActivity
            val store = TnSessionStore.get(context)
            val failure = arrayOfNulls<Throwable>(1)
            val sessionA = JSONObject()
                .put("access_token", "fixture-account-a-access")
                .put("refresh_token", "fixture-account-a-refresh")
            val sessionB = JSONObject()
                .put("access_token", "fixture-account-b-access")
                .put("refresh_token", "fixture-account-b-refresh")
            try {
                fixture.start()
                store.accept(sessionA)
                val ownerA = store.actionGeneration()
                val api = MainActivity::class.java.getDeclaredMethod(
                    "api",
                    String::class.java,
                    JSONObject::class.java,
                    String::class.java,
                    String::class.java,
                    java.lang.Long::class.java,
                ).apply { isAccessible = true }
                val worker = Thread {
                    try {
                        api.invoke(
                            activity,
                            "/v1/assistant/text",
                            JSONObject().put("text", "fixture-account-a-command"),
                            "fixture-account-a-access",
                            "POST",
                            ownerA,
                        )
                    } catch (error: Throwable) {
                        failure[0] = (error as? InvocationTargetException)?.targetException ?: error
                    }
                }
                worker.start()
                assertTrue("The assistant request must reach the blocked fixture", fixture.requestArrived.await(5, TimeUnit.SECONDS))
                store.accept(sessionB)
                fixture.releaseResponse.countDown()
                worker.join(5_000)

                assertTrue("The old assistant request must fail after replacement", failure[0] is IOException)
                assertEquals(1, fixture.requests.size)
                assertEquals("/v1/assistant/text", fixture.requests.single().path)
                assertEquals("Bearer fixture-account-a-access", fixture.requests.single().authorization)
            } finally {
                fixture.releaseResponse.countDown()
                fixture.close()
                store.clear()
                instrumentation.runOnMainSync { activity.finish() }
                instrumentation.waitForIdleSync()
            }
        }
    }

    @Test
    fun positiveDebugTtsPlaybackUsesRealAudioAndCleansTemporaryFile() {
        assertEquals("This loopback playback test must use the debug backend", "http://127.0.0.1:8088", BuildConfig.API_BASE_URL)
        TnIsolatedActivityPreferences(context).use {
            val fixture = ValidTtsPlaybackFixture(context)
            val activity = instrumentation.startActivitySync(
                Intent(context, MainActivity::class.java)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK),
            ) as MainActivity
            val store = TnSessionStore.get(context)
            try {
                fixture.start()
                store.clear()
                store.accept(
                    JSONObject()
                        .put("access_token", "fixture-tts-access")
                        .put("refresh_token", "fixture-tts-refresh"),
                )
                val owner = store.actionGeneration()
                val cacheBefore = activity.cacheDir.listFiles().orEmpty()
                    .filter { it.name.startsWith("tn-") }.map { it.name }.toSet()
                val playSpeech = MainActivity::class.java.getDeclaredMethod(
                    "playSpeech",
                    String::class.java,
                    String::class.java,
                    kotlin.jvm.functions.Function0::class.java,
                    java.lang.Long::class.java,
                ).apply { isAccessible = true }

                val result = playSpeech.invoke(
                    activity,
                    "TN playback fixture",
                    "fixture-tts-access",
                    { store.ownsActions(owner) },
                    owner,
                ) as Boolean

                assertTrue("Valid loopback TTS audio must complete through MediaPlayer", result)
                assertTrue("The TTS endpoint must be requested", fixture.ttsRequested.await(1, TimeUnit.SECONDS))
                assertTrue("The audio endpoint must be requested", fixture.audioRequested.await(1, TimeUnit.SECONDS))
                assertEquals("Bearer fixture-tts-access", fixture.audioAuthorization)
                val cacheAfter = activity.cacheDir.listFiles().orEmpty()
                    .filter { it.name.startsWith("tn-") }.map { it.name }.toSet()
                assertEquals("Completed playback must remove its temporary cache file", cacheBefore, cacheAfter)
            } finally {
                fixture.close()
                store.clear()
                instrumentation.runOnMainSync { activity.finish() }
                instrumentation.waitForIdleSync()
            }
        }
    }

    @Test
    fun blockedTtsAudioBodyCannotCreateFileAfterAccountReplacement() {
        assertEquals("This loopback race test must use the debug backend", "http://127.0.0.1:8088", BuildConfig.API_BASE_URL)
        TnIsolatedActivityPreferences(context).use {
            val fixture = BlockedAudioFixture()
            val activity = instrumentation.startActivitySync(
                Intent(context, MainActivity::class.java)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK),
            ) as MainActivity
            val store = TnSessionStore.get(context)
            val failure = arrayOfNulls<Throwable>(1)
            val sessionA = JSONObject()
                .put("access_token", "fixture-account-a-access")
                .put("refresh_token", "fixture-account-a-refresh")
            val sessionB = JSONObject()
                .put("access_token", "fixture-account-b-access")
                .put("refresh_token", "fixture-account-b-refresh")
            try {
                fixture.start()
                store.accept(sessionA)
                val ownerA = store.actionGeneration()
                val cacheBefore = activity.cacheDir.listFiles().orEmpty()
                    .filter { it.name.startsWith("tn-") }.map { it.name }.toSet()
                val audio = MainActivity::class.java.getDeclaredMethod(
                    "apiAudio",
                    String::class.java,
                    String::class.java,
                    java.lang.Long::class.java,
                ).apply { isAccessible = true }
                val worker = Thread {
                    try {
                        audio.invoke(
                            activity,
                            "/v1/tts/audio/fixture",
                            "fixture-account-a-access",
                            ownerA,
                        )
                        failure[0] = AssertionError("Stale TTS audio must not return a cache file")
                    } catch (error: Throwable) {
                        failure[0] = (error as? InvocationTargetException)?.targetException ?: error
                    }
                }
                worker.start()
                assertTrue("The TTS audio request must reach the blocked fixture", fixture.headersSent.await(5, TimeUnit.SECONDS))
                store.accept(sessionB)
                fixture.releaseBody.countDown()
                worker.join(5_000)

                assertTrue("The stale TTS audio read must fail after replacement", failure[0] is IOException)
                val cacheAfter = activity.cacheDir.listFiles().orEmpty()
                    .filter { it.name.startsWith("tn-") }.map { it.name }.toSet()
                assertEquals("No stale TTS file may be created", cacheBefore, cacheAfter)
                assertEquals(1, fixture.requests.size)
                assertEquals("/v1/tts/audio/fixture", fixture.requests.single().path)
            } finally {
                fixture.releaseBody.countDown()
                fixture.close()
                store.clear()
                instrumentation.runOnMainSync { activity.finish() }
                instrumentation.waitForIdleSync()
            }
        }
    }

    private fun MainActivity.privateField(name: String): java.lang.reflect.Field =
        MainActivity::class.java.getDeclaredField(name).apply { isAccessible = true }

    private class ValidTtsPlaybackFixture(private val context: Context) : AutoCloseable {
        private val running = java.util.concurrent.atomic.AtomicBoolean(false)
        private var server: ServerSocket? = null
        private var acceptThread: Thread? = null
        private val audio = context.resources.openRawResource(R.raw.tn_road_overspeed_south).use { it.readBytes() }
        val ttsRequested = CountDownLatch(1)
        val audioRequested = CountDownLatch(1)
        @Volatile var audioAuthorization: String? = null

        fun start() {
            check(audio.isNotEmpty()) { "Packaged playback fixture must not be empty" }
            server = ServerSocket(8088, 8, InetAddress.getByName("127.0.0.1"))
            running.set(true)
            acceptThread = Thread({
                while (running.get()) {
                    val client = try { server?.accept() } catch (_: Exception) { null } ?: break
                    Thread({ respond(client) }, "tn-valid-tts-request").apply { isDaemon = true; start() }
                }
            }, "tn-valid-tts-accept").apply { isDaemon = true; start() }
        }

        private fun respond(client: Socket) {
            client.use { connection ->
                connection.soTimeout = 10000
                val reader = BufferedReader(InputStreamReader(connection.getInputStream(), StandardCharsets.US_ASCII))
                val requestLine = reader.readLine() ?: return
                val parts = requestLine.split(' ')
                var contentLength = 0
                var authorization: String? = null
                while (true) {
                    val line = reader.readLine() ?: return
                    if (line.isEmpty()) break
                    if (line.startsWith("Content-Length:", ignoreCase = true)) {
                        contentLength = line.substringAfter(':').trim().toIntOrNull() ?: 0
                    }
                    if (line.startsWith("Authorization:", ignoreCase = true)) {
                        authorization = line.substringAfter(':').trim()
                    }
                }
                repeat(contentLength) { if (reader.read() < 0) return }
                val path = parts.getOrNull(1)?.substringBefore('?').orEmpty()
                when (path) {
                    "/v1/tts" -> {
                        ttsRequested.countDown()
                        respondBody(
                            connection,
                            "application/json",
                            JSONObject().put("url", "/v1/tts/audio/fixture").toString()
                                .toByteArray(StandardCharsets.UTF_8),
                        )
                    }
                    "/v1/tts/audio/fixture" -> {
                        audioAuthorization = authorization
                        audioRequested.countDown()
                        respondBody(connection, "audio/mpeg", audio)
                    }
                    else -> respondBody(connection, "application/json", "{}".toByteArray(StandardCharsets.UTF_8))
                }
            }
        }

        private fun respondBody(connection: Socket, contentType: String, body: ByteArray) {
            val header = "HTTP/1.1 200 OK\r\n" +
                "Content-Type: $contentType\r\n" +
                "Content-Length: ${body.size}\r\n" +
                "Connection: close\r\n\r\n"
            connection.getOutputStream().apply {
                write(header.toByteArray(StandardCharsets.US_ASCII))
                write(body)
                flush()
            }
        }

        override fun close() {
            running.set(false)
            runCatching { server?.close() }
            runCatching { acceptThread?.join(1000) }
        }
    }

    private class BlockedAssistantFixture : AutoCloseable {
        data class Request(val path: String, val authorization: String?)

        private val running = java.util.concurrent.atomic.AtomicBoolean(false)
        private var server: ServerSocket? = null
        private var acceptThread: Thread? = null
        val requestArrived = CountDownLatch(1)
        val releaseResponse = CountDownLatch(1)
        val requests = CopyOnWriteArrayList<Request>()

        fun start() {
            server = ServerSocket(8088, 4, InetAddress.getByName("127.0.0.1"))
            running.set(true)
            acceptThread = Thread({
                while (running.get()) {
                    val client = try {
                        server?.accept()
                    } catch (_: IOException) {
                        null
                    } ?: break
                    Thread({ respond(client) }, "tn-blocked-assistant-request").apply {
                        isDaemon = true
                        start()
                    }
                }
            }, "tn-blocked-assistant-accept").apply {
                isDaemon = true
                start()
            }
        }

        private fun respond(client: Socket) {
            client.use { connection ->
                connection.soTimeout = 5000
                val reader = BufferedReader(InputStreamReader(connection.getInputStream(), StandardCharsets.US_ASCII))
                val requestLine = reader.readLine() ?: return
                val parts = requestLine.split(' ')
                var contentLength = 0
                var authorization: String? = null
                while (true) {
                    val line = reader.readLine() ?: return
                    if (line.isEmpty()) break
                    if (line.startsWith("Content-Length:", ignoreCase = true)) {
                        contentLength = line.substringAfter(':').trim().toIntOrNull() ?: 0
                    }
                    if (line.startsWith("Authorization:", ignoreCase = true)) {
                        authorization = line.substringAfter(':').trim()
                    }
                }
                repeat(contentLength) { if (reader.read() < 0) return }
                requests += Request(parts.getOrNull(1)?.substringBefore('?').orEmpty(), authorization)
                requestArrived.countDown()
                releaseResponse.await(5, TimeUnit.SECONDS)
                val body = "{\"error\":{\"code\":\"SESSION_EXPIRED\"}}"
                    .toByteArray(StandardCharsets.UTF_8)
                val header = "HTTP/1.1 401 Unauthorized\r\n" +
                    "Content-Type: application/json\r\n" +
                    "Content-Length: ${body.size}\r\n" +
                    "Connection: close\r\n\r\n"
                connection.getOutputStream().apply {
                    write(header.toByteArray(StandardCharsets.US_ASCII))
                    write(body)
                    flush()
                }
            }
        }

        override fun close() {
            running.set(false)
            releaseResponse.countDown()
            runCatching { server?.close() }
            runCatching { acceptThread?.join(1000) }
        }
    }

    private class BlockedAudioFixture : AutoCloseable {
        data class Request(val path: String, val authorization: String?)

        private val running = java.util.concurrent.atomic.AtomicBoolean(false)
        private var server: ServerSocket? = null
        private var acceptThread: Thread? = null
        val headersSent = CountDownLatch(1)
        val releaseBody = CountDownLatch(1)
        val requests = CopyOnWriteArrayList<Request>()

        fun start() {
            server = ServerSocket(8088, 4, InetAddress.getByName("127.0.0.1"))
            running.set(true)
            acceptThread = Thread({
                while (running.get()) {
                    val client = try {
                        server?.accept()
                    } catch (_: IOException) {
                        null
                    } ?: break
                    Thread({ respond(client) }, "tn-blocked-audio-request").apply {
                        isDaemon = true
                        start()
                    }
                }
            }, "tn-blocked-audio-accept").apply {
                isDaemon = true
                start()
            }
        }

        private fun respond(client: Socket) {
            client.use { connection ->
                connection.soTimeout = 5000
                val reader = BufferedReader(InputStreamReader(connection.getInputStream(), StandardCharsets.US_ASCII))
                val requestLine = reader.readLine() ?: return
                val parts = requestLine.split(' ')
                var authorization: String? = null
                while (true) {
                    val line = reader.readLine() ?: return
                    if (line.isEmpty()) break
                    if (line.startsWith("Authorization:", ignoreCase = true)) {
                        authorization = line.substringAfter(':').trim()
                    }
                }
                requests += Request(parts.getOrNull(1)?.substringBefore('?').orEmpty(), authorization)
                val body = ByteArray(48) { index -> if (index == 0) 0x52 else 0x00 }
                val header = "HTTP/1.1 200 OK\r\n" +
                    "Content-Type: audio/wav\r\n" +
                    "Content-Length: ${body.size}\r\n" +
                    "Connection: close\r\n\r\n"
                connection.getOutputStream().apply {
                    write(header.toByteArray(StandardCharsets.US_ASCII))
                    flush()
                }
                headersSent.countDown()
                releaseBody.await(5, TimeUnit.SECONDS)
                connection.getOutputStream().apply {
                    write(body)
                    flush()
                }
            }
        }

        override fun close() {
            running.set(false)
            releaseBody.countDown()
            runCatching { server?.close() }
            runCatching { acceptThread?.join(1000) }
        }
    }
}
