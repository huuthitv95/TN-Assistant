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

/** Phát audio managed-news sau khi backend đã kiểm tra Premium và quyền nội dung. */
internal class TnManagedPodcastPlayer(
    private val context: Context,
    private val backend: TnVoiceBackendClient,
    private val advancedPlayback: () -> Boolean,
    private val pauseOutput: () -> AutoCloseable = { AutoCloseable { } },
) {
    fun execute(payload: JSONObject, details: JSONObject, active: () -> Boolean, expectedGeneration: Long? = null): String {
        if (!active()) return "cancelled"
        val link = payload.optString("link").trim()
        if (link.isBlank()) return failure(details, "podcast_link_missing")

        val pause = pauseOutput()
        var file: File? = null
        var player: MediaPlayer? = null
        var focus: TnSpeechAudioFocus? = null
        val completed = CountDownLatch(1)
        val cancelled = AtomicBoolean(false)
        val playbackCompleted = AtomicBoolean(false)
        try {
            val audio = backend.managedNewsAudio(link, expectedGeneration)
            if (!active()) return "cancelled"
            file = File.createTempFile("tn-news-", ".${audio.second}", context.cacheDir)
            file.writeBytes(audio.first)
            details.put("audio_downloaded", true)

            val mediaPlayer = MediaPlayer()
            player = mediaPlayer
            val audioFocus = TnSpeechAudioFocus(context, advancedPlayback()) {
                cancelled.set(true)
                completed.countDown()
            }
            focus = audioFocus
            if (!active() || !audioFocus.request()) return failure(details, "audio_focus_unavailable")
            mediaPlayer.setAudioAttributes(TnSpeechAudioFocus.audioAttributes())
            mediaPlayer.setDataSource(file.absolutePath)
            mediaPlayer.setOnCompletionListener {
                playbackCompleted.set(true)
                completed.countDown()
            }
            mediaPlayer.setOnErrorListener { _, _, _ ->
                completed.countDown()
                true
            }
            mediaPlayer.prepare()
            if (!active() || cancelled.get()) return "cancelled"
            mediaPlayer.start()
            details.put("intent_started", true)

            val duration = mediaPlayer.duration.toLong().coerceAtLeast(0L)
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
