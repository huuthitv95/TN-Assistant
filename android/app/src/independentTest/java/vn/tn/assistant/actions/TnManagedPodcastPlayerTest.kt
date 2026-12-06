package vn.tn.assistant.actions

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

class TnManagedPodcastPlayerTest {
    @Test
    fun ownerReplacementCancelsBeforeLateCompletionAndDoesNotSendReceipt() {
        val cache = createTempDirectory("tn-podcast-test-")
        val playbackStarted = CountDownLatch(1)
        val allowCompletion = CountDownLatch(1)
        val completion = arrayOfNulls<() -> Unit>(1)
        val released = AtomicBoolean(false)
        val ownerActive = AtomicBoolean(true)
        val playback = object : TnManagedPodcastPlayback {
            override val duration = 0L
            override fun setDataSource(path: String) = Unit
            override fun setOnCompletionListener(listener: () -> Unit) { completion[0] = listener }
            override fun setOnErrorListener(listener: () -> Unit) = Unit
            override fun prepare() = Unit
            override fun start() {
                playbackStarted.countDown()
                allowCompletion.await(2, TimeUnit.SECONDS)
            }
            override fun release() { released.set(true) }
        }
        val player = TnManagedPodcastPlayer(
            cacheDirectory = cache,
            audioFetcher = { _, _ -> byteArrayOf(1, 2, 3) to "wav" },
            advancedPlayback = { false },
            pauseOutput = { AutoCloseable { } },
            playbackFactory = { playback },
            focusFactory = { object : TnManagedPodcastFocus {
                override fun request() = true
                override fun close() = Unit
            } },
        )
        val receipts = mutableListOf<String>()
        val executor = TnDirectiveExecutor(
            active = ownerActive::get,
            speech = { true },
            map = { true },
            app = { true },
            volume = object : TnDirectiveExecutor.Volume {
                override fun maximum() = 100
                override fun current() = 50
                override fun set(value: Int) = Unit
            },
            receipt = { _, result, _ -> receipts += result },
            podcast = { payload, details -> player.execute(payload, details, ownerActive::get, 7L) },
        )
        val workerResult = arrayOfNulls<TnDirectiveExecutor.Summary>(1)
        val worker = Thread {
            workerResult[0] = executor.execute(JSONObject().put(
                "directives", JSONArray().put(JSONObject()
                    .put("type", "PlayerPodcast")
                    .put("action_id", "podcast-1")
                    .put("payload", JSONObject().put("link", "/v1/news/managed/${"a".repeat(48)}/audio"))),
            ))
        }
        try {
            worker.start()
            assertTrue("Playback must start before owner replacement", playbackStarted.await(2, TimeUnit.SECONDS))
            ownerActive.set(false)
            allowCompletion.countDown()
            worker.join(3_000)
            assertEquals(TnDirectiveExecutor.Summary(cancelled = true), workerResult[0])
            assertTrue("No receipt may be sent after the owner is replaced", receipts.isEmpty())
            assertTrue("Playback resources must be released", released.get())
            completion[0]?.invoke()
            assertTrue("Late completion must not create a receipt", receipts.isEmpty())
            assertFalse("Temp audio must be deleted after cancellation", cache.listFiles().orEmpty().any { it.name.startsWith("tn-news-") })
        } finally {
            ownerActive.set(false)
            allowCompletion.countDown()
            worker.join(3_000)
            cache.deleteRecursively()
        }
    }

    private fun createTempDirectory(prefix: String): File = File(
        System.getProperty("java.io.tmpdir"),
        "$prefix${System.nanoTime()}",
    ).also { check(it.mkdirs()) }
}
