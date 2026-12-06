package vn.tn.assistant.actions

import android.content.Context
import android.media.MediaPlayer
import android.os.SystemClock
import org.json.JSONObject
import vn.tn.assistant.api.TnServiceFailure
import vn.tn.assistant.api.TnVoiceBackendClient
import vn.tn.assistant.audio.TnSpeechAudioFocus
import java.io.File
import java.io.IOException
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicBoolean

internal interface TnManagedPodcastPlayback {
    val duration: Long
    fun setDataSource(path: String)
    fun setOnCompletionListener(listener: () -> Unit)
    fun setOnErrorListener(listener: () -> Unit)
    fun prepare()
    fun start()
    fun release()
}

internal interface TnManagedPodcastFocus : AutoCloseable {
    fun request(): Boolean
}

private class AndroidManagedPodcastPlayback : TnManagedPodcastPlayback {
    private val player = MediaPlayer()

    override val duration: Long get() = player.duration.toLong()

    override fun setDataSource(path: String) {
        player.setAudioAttributes(TnSpeechAudioFocus.audioAttributes())
        player.setDataSource(path)
    }

    override fun setOnCompletionListener(listener: () -> Unit) {
        player.setOnCompletionListener { listener() }
    }

    override fun setOnErrorListener(listener: () -> Unit) {
        player.setOnErrorListener { _, _, _ -> listener(); true }
    }

    override fun prepare() {
        player.prepare()
    }

    override fun start() {
        player.start()
    }

    override fun release() {
        player.release()
    }
}

private class AndroidManagedPodcastFocus(
    context: Context,
    advancedPlayback: Boolean,
    onPermanentLoss: () -> Unit,
) : TnManagedPodcastFocus {
    private val focus = TnSpeechAudioFocus(context, advancedPlayback, onPermanentLoss)

    override fun request(): Boolean = focus.request()

    override fun close() {
        focus.close()
    }
}

/** Phát audio managed-news sau khi backend đã kiểm tra Premium và quyền nội dung. */
internal class TnManagedPodcastPlayer internal constructor(
    private val cacheDirectory: File,
    private val audioFetcher: (String, Long?) -> Pair<ByteArray, String>,
    private val advancedPlayback: () -> Boolean,
    private val pauseOutput: () -> AutoCloseable,
    private val playbackFactory: () -> TnManagedPodcastPlayback,
    private val focusFactory: (() -> Unit) -> TnManagedPodcastFocus,
) {
    constructor(
        context: Context,
        backend: TnVoiceBackendClient,
        advancedPlayback: () -> Boolean,
        pauseOutput: () -> AutoCloseable = { AutoCloseable { } },
    ) : this(
        cacheDirectory = context.cacheDir,
        audioFetcher = { path, expectedGeneration -> backend.managedNewsAudio(path, expectedGeneration) },
        advancedPlayback = advancedPlayback,
        pauseOutput = pauseOutput,
        playbackFactory = { AndroidManagedPodcastPlayback() },
        focusFactory = { onPermanentLoss ->
            AndroidManagedPodcastFocus(context, advancedPlayback(), onPermanentLoss)
        },
    )

    fun execute(payload: JSONObject, details: JSONObject, active: () -> Boolean, expectedGeneration: Long? = null): String {
        if (!active()) return "cancelled"
        val link = payload.optString("link").trim()
        if (link.isBlank()) return failure(details, "podcast_link_missing")

        val pause = pauseOutput()
        var file: File? = null
        var player: TnManagedPodcastPlayback? = null
        var focus: TnManagedPodcastFocus? = null
        val completed = CountDownLatch(1)
        val cancelled = AtomicBoolean(false)
        val playbackCompleted = AtomicBoolean(false)
        try {
            val audio = audioFetcher(link, expectedGeneration)
            if (!active()) return "cancelled"
            file = File.createTempFile("tn-news-", ".${audio.second}", cacheDirectory)
            file.writeBytes(audio.first)
            details.put("audio_downloaded", true)

            val mediaPlayer = playbackFactory()
            player = mediaPlayer
            val audioFocus = focusFactory {
                cancelled.set(true)
                completed.countDown()
            }
            focus = audioFocus
            if (!active()) return "cancelled"
            if (!audioFocus.request()) return failure(details, "audio_focus_unavailable")
            mediaPlayer.setDataSource(file.absolutePath)
            mediaPlayer.setOnCompletionListener {
                playbackCompleted.set(true)
                completed.countDown()
            }
            mediaPlayer.setOnErrorListener {
                completed.countDown()
            }
            mediaPlayer.prepare()
            if (!active() || cancelled.get()) return "cancelled"
            mediaPlayer.start()
            details.put("intent_started", true)

            val duration = mediaPlayer.duration.coerceAtLeast(0L)
            val deadline = SystemClock.elapsedRealtime() +
                (duration + PLAYBACK_GRACE_MS).coerceIn(MIN_PLAYBACK_TIMEOUT_MS, MAX_PLAYBACK_TIMEOUT_MS)
            while (active() && !cancelled.get() && SystemClock.elapsedRealtime() < deadline &&
                !completed.await(POLL_MS, java.util.concurrent.TimeUnit.MILLISECONDS)) {
                // Chờ MediaPlayer xác nhận kết thúc, đồng thời giữ owner/session gate sống.
            }
            if (!active() || cancelled.get()) return "cancelled"
            if (!playbackCompleted.get()) return failure(details, "podcast_playback_unconfirmed")
            details.put("completion_verified", true).put("interaction_required", false)
                .put("reason", "podcast_playback_completed")
            return "success"
        } catch (error: TnServiceFailure) {
            return failure(details, when (error.errorCode) {
                "NEWS_AUDIO_NOT_READY" -> "news_audio_not_ready"
                "NEWS_AUDIO_MISSING" -> "news_audio_missing"
                "FEATURE_NOT_AVAILABLE" -> "premium_required"
                else -> "podcast_service_unavailable"
            })
        } catch (_: IOException) {
            return failure(details, "podcast_audio_unavailable")
        } catch (_: Exception) {
            return failure(details, "podcast_playback_failed")
        } finally {
            runCatching { player?.release() }
            focus?.close()
            pause.close()
            file?.delete()
        }
    }

    private fun failure(details: JSONObject, reason: String): String {
        details.put("reason", reason).put("completion_verified", false)
        return "failed"
    }

    private companion object {
        const val POLL_MS = 100L
        const val PLAYBACK_GRACE_MS = 60_000L
        const val MIN_PLAYBACK_TIMEOUT_MS = 60_000L
        const val MAX_PLAYBACK_TIMEOUT_MS = 30 * 60_000L
    }
}
