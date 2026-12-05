package vn.tn.assistant.audio

import android.content.Context
import org.json.JSONObject
import org.json.JSONArray
import org.vosk.Model
import org.vosk.Recognizer
import java.io.File
import java.io.IOException
import vn.tn.assistant.audio.tn.SileroVad
import vn.tn.assistant.audio.tn.WakePhrase

/** Independent Vosk and Silero models; no vendor JNI or original-app runtime. */
class NativeAudio(private val context: Context, private val endSilenceMillis: Int = 600) : AutoCloseable {
    private var model: Model? = null
    private var recognizer: Recognizer? = null
    private var vad: SileroVad? = null
    private var lastWake = -1200L
    // Vosk can expose the completed result up to two recorder blocks after
    // Silero reports its endpoint. This is a hard, completed-only grace bound;
    // it must never be re-armed by another endpoint event in the same decoder
    // sequence. An explicit reset starts the next sequence.
    private var endpointGraceBlocksRemaining = 0
    private var endpointGraceExhausted = false
    private var recognizerGeneration = 0L
    private var wakeAcceptSequence = 0L
    private var completeReturnedInSequence = false

    internal data class WakeDiagnostic(
        val acceptSequence: Long,
        val sampleCount: Int,
        val ended: Boolean,
        val graceBlocksBefore: Int,
        val graceBlocksAfter: Int,
        val completeReturned: Boolean,
        val completeText: String,
        val partialText: String,
        val admissionText: String,
        val matched: Boolean,
        val detected: Boolean,
        val resetApplied: Boolean,
        val resetReason: String?,
        val recognizerGenerationBefore: Long,
        val recognizerGenerationAfter: Long,
    )

    internal var lastWakeDiagnostic: WakeDiagnostic? = null
        private set
    internal var lastWakeDecodedTexts: List<String> = emptyList()
        private set
    internal var lastWakeComplete = false
        private set

    fun init() {
        check(recognizer == null) { "Audio engine already initialized" }
        try {
            val loaded = loadModel()
            model = loaded
            recognizer = Recognizer(loaded, 16000f, JSONArray(WakePhrase.recognitionGrammar).toString())
            vad = SileroVad(context, endSilenceMillis)
            completeReturnedInSequence = false
        } catch (error: Throwable) {
            close()
            throw error
        }
    }

    private fun loadModel(): Model = synchronized(modelLock) {
        val target = File(context.noBackupFilesDir, "tn-models/vosk-small-vn-0.4-v1")
        val marker = File(target, ".complete")
        if (marker.isFile && marker.length() == MODEL_REVISION.length.toLong()) {
            try {
                if (marker.readText(Charsets.US_ASCII) == MODEL_REVISION) {
                    try {
                        return@synchronized Model(target.absolutePath)
                    } catch (_: Throwable) {
                        // The marker is not proof that every model file is intact. A
                        // process or emulator crash can leave a complete marker beside
                        // a truncated file, so fall through and rebuild the cache.
                    }
                }
            } catch (_: IOException) {
                // A damaged marker is handled by the same complete rebuild below.
            }
        }
        if (target.exists() && !target.deleteRecursively()) throw IOException("Không thể làm mới model giọng nói.")
        copyAssets("models/vosk-model-small-vn-0.4", target)
        val loaded = Model(target.absolutePath)
        try {
            writeCompletionMarker(marker)
        } catch (error: IOException) {
            loaded.close()
            throw error
        }
        loaded
    }

    private fun writeCompletionMarker(marker: File) {
        marker.outputStream().use { stream ->
            stream.write(MODEL_REVISION.toByteArray(Charsets.US_ASCII))
            stream.fd.sync()
        }
    }

    private fun copyAssets(path: String, destination: File) {
        val children = context.assets.list(path).orEmpty()
        if (children.isEmpty()) {
            destination.parentFile?.mkdirs()
            context.assets.open(path).use { input ->
                destination.outputStream().use { output ->
                    input.copyTo(output)
                    output.fd.sync()
                }
            }
            return
        }
        destination.mkdirs()
        for (child in children) copyAssets("$path/$child", File(destination, child))
    }

    /**
     * Feeds one recorder block to the local wake decoder.
     *
     * Vosk owns a separate streaming state from Silero VAD. The caller therefore
     * supplies the endpoint decision for this exact block. A completed Vosk
     * result is the only live admission signal; partial results are diagnostic
     * snapshots and are never joined with another observation to manufacture a
     * wake phrase. When the VAD endpoint closes an utterance before Vosk has
     * published a completed result, {@code finalResult} is flushed once as the
     * end-of-stream hypothesis so completed-only admission can still decide.
     */
    fun wake(samples: ShortArray, count: Int, ended: Boolean): Boolean {
        require(count in 0..samples.size)
        val engine = recognizer ?: return false
        val graceBlocksBefore = endpointGraceBlocksRemaining
        val graceBlock = graceBlocksBefore > 0
        val generationBefore = recognizerGeneration
        val complete = engine.acceptWaveForm(samples, count)
        if (complete) completeReturnedInSequence = true
        val completeText = if (complete) JSONObject(engine.result).optString("text") else ""
        val partialText = JSONObject(engine.partialResult).optString("partial")
        lastWakeDecodedTexts = listOf(completeText.ifBlank { partialText }).filter(String::isNotBlank)
        lastWakeComplete = complete

        // The VAD endpoint closes the utterance. If Vosk has not yet published
        // a completed result for this recognition sequence, flush its
        // end-of-stream result once so completed-only admission can still
        // decide from a real final hypothesis. A flushed result closes the
        // sequence: it is never followed by a grace window, and the recognizer
        // is reset so the next utterance starts from a clean decoder.
        var flushed = false
        var flushedText = ""
        if (ended && completeText.isBlank() && !completeReturnedInSequence) {
            flushedText = JSONObject(engine.finalResult).optString("text")
            flushed = flushedText.isNotBlank()
            if (flushed) {
                completeReturnedInSequence = true
            }
        }

        // A grace block is the bounded exception to the endpoint reset: retain
        // the decoder for at most two recorder blocks so Vosk can publish a
        // completion delayed by its own endpointing. Only completed results may
        // admit during grace; partials remain diagnostic snapshots.
        val matched = WakePhrase.decideAcoustic(
            completeReturned = complete || flushed,
            completeText = if (flushed) flushedText else completeText,
            finalText = "",
            partialText = if (graceBlock) "" else partialText,
            ended = ended,
        )
        val now = android.os.SystemClock.elapsedRealtime()
        val detected = matched && now - lastWake >= 1200
        if (detected) lastWake = now

        var resetReason: String? = null
        fun resetForWake(reason: String) {
            completeReturnedInSequence = false
            endpointGraceBlocksRemaining = 0
            engine.reset()
            recognizerGeneration++
            resetReason = reason
        }

        when {
            graceBlock -> {
                endpointGraceBlocksRemaining--
                val exhausted = !matched && endpointGraceBlocksRemaining == 0
                // A grace endpoint cannot create a new grace window. Reset once
                // the pre-authorized bound is exhausted or a wake is admitted.
                if (matched || exhausted) {
                    resetForWake(if (matched) "grace_matched" else "grace_exhausted")
                    if (exhausted) {
                        // A later endpoint in this sequence must not re-arm grace;
                        // only an explicit reset opens a new recognition sequence.
                        endpointGraceExhausted = true
                    }
                }
            }
            !endpointGraceExhausted && ended && matched -> resetForWake("ended_matched")
            !endpointGraceExhausted && ended && flushed -> {
                // A flushed completed result did not admit a wake. The endpoint
                // closed the utterance; start a fresh recognition sequence so
                // its one-time flush and bounded grace state cannot leak.
                resetForWake("endpoint_flushed")
            }
            !endpointGraceExhausted && ended -> {
                // Keep exactly two delayed completed-result blocks. This state
                // is armed exactly once per recognition sequence and is never
                // re-armed by a later endpoint event.
                endpointGraceBlocksRemaining = 2
            }
        }

        lastWakeDiagnostic = WakeDiagnostic(
            acceptSequence = ++wakeAcceptSequence,
            sampleCount = count,
            ended = ended,
            graceBlocksBefore = graceBlocksBefore,
            graceBlocksAfter = endpointGraceBlocksRemaining,
            completeReturned = complete || flushed,
            completeText = if (flushed) flushedText else completeText,
            partialText = partialText,
            // Diagnostics must never present a partial hypothesis as the
            // completed-only admission authority.
            admissionText = completeText,
            matched = matched,
            detected = detected,
            resetApplied = recognizerGeneration != generationBefore,
            resetReason = resetReason,
            recognizerGenerationBefore = generationBefore,
            recognizerGenerationAfter = recognizerGeneration,
        )
        return detected
    }

    /** Recheck the complete local turn before deciding whether any command audio needs ASR. */
    internal data class WakeBoundary(val commandOffset: Int, val isolated: Boolean)

    internal fun wakeBoundary(pcm: ByteArray): WakeBoundary? {
        val loaded = model ?: return null
        val detector = vad ?: return null
        detector.reset()
        var lastSpeechEnd = 0
        var hasObservedSpeech = false

        data class DecodedSegment(
            val text: String,
            val timedWords: List<JSONObject>,
            val generation: Int,
        )

        val finalizedSegments = mutableListOf<DecodedSegment>()

        fun timedWords(json: JSONObject): List<JSONObject> {
            val items = json.optJSONArray("result") ?: json.optJSONArray("partial_result")
            return items?.let { array ->
                (0 until array.length()).map { array.getJSONObject(it) }
            }.orEmpty()
        }

        fun appendFinalized(json: String) {
            val result = JSONObject(json)
            val text = result.optString("text").ifBlank { result.optString("partial") }
            if (text.isBlank()) return
            // Each Vosk result is a separate decoder segment. Keep its words
            // together; timestamps commonly restart at zero for the next segment.
            finalizedSegments += DecodedSegment(text, timedWords(result), finalizedSegments.size)
        }

        Recognizer(loaded, 16000f, JSONArray(WakePhrase.recognitionGrammar).toString()).use { decoder ->
            decoder.setWords(true)
            decoder.setPartialWords(true)
            val samples = ShortArray(512)
            var pos = 0
            while (pos + 1 < pcm.size) {
                val count = minOf(samples.size, (pcm.size - pos) / 2)
                for (i in 0 until count) {
                    val offset = pos + 2 * i
                    samples[i] = ((pcm[offset].toInt() and 255) or (pcm[offset + 1].toInt() shl 8)).toShort()
                }
                pos += count * 2
                detector.accept(samples, count)
                if (detector.isSpeech) {
                    hasObservedSpeech = true
                    lastSpeechEnd = pos
                }
                val complete = decoder.acceptWaveForm(samples, count)
                if (complete) appendFinalized(decoder.result)
            }
            // finalResult closes only the still-open segment; its text is the
            // authoritative snapshot for the segment.
            appendFinalized(decoder.finalResult)
        }

        if (!hasObservedSpeech) return null

        // Prefer the authoritative finalized stream. A partial can participate
        // only as a distinct segment observed after the last finalized result;
        // it is never concatenated with finalized text or timed words as though
        // it were the same decoder hypothesis.
        // Partials are revisable snapshots, never transcript or boundary
        // evidence. A boundary can only be derived from finalized segments.
        val segments = finalizedSegments
        val firstSegment = segments.firstOrNull() ?: return null

        fun validatedTimedWords(segment: DecodedSegment): List<Pair<String, JSONObject>>? {
            if (segment.timedWords.isEmpty()) return null
            val normalized = buildList {
                for (item in segment.timedWords) {
                    val word = WakePhrase.normalize(item.optString("word"))
                    if (word.isBlank()) return null
                    add(word to item)
                }
            }
            if (normalized.any { (_, item) ->
                    val start = item.optDouble("start", Double.NaN)
                    val end = item.optDouble("end", Double.NaN)
                    start.isNaN() || start.isInfinite() || end.isNaN() || end.isInfinite() ||
                        start < 0.0 || end <= start
                }) return null
            if (normalized.zipWithNext().any { (left, right) ->
                    left.second.optDouble("end", Double.NaN) > right.second.optDouble("start", Double.NaN)
                }) return null
            return normalized
        }

        val timedSegments = segments.map { segment ->
            validatedTimedWords(segment) ?: return null
        }
        val prefixes = listOf(
            "xin chao ti en", "xin chao ti eng", "xin chao te no", "xin chao tn", "xin chao t n"
        )
        val firstText = WakePhrase.normalize(firstSegment.text)
        val wakePrefix = prefixes.firstOrNull { prefix ->
            firstText == prefix || firstText.startsWith("$prefix ")
        } ?: return null
        val prefixWords = wakePrefix.split(' ')
        val firstTimedWords = timedSegments.first()
        val matchedPrefixes = firstTimedWords.windowed(prefixWords.size)
            .withIndex()
            .filter { (_, window) -> window.map { it.first } == prefixWords }
        if (matchedPrefixes.size != 1 || matchedPrefixes.single().index != 0) return null
        val prefixEndExclusive = prefixWords.size
        val endSeconds = firstTimedWords[prefixEndExclusive - 1].second
            .optDouble("end", -1.0)
            .takeIf { it > 0.0 && !it.isNaN() && !it.isInfinite() }
            ?: return null
        val endSamplesDouble = endSeconds * 16000.0
        if (!endSamplesDouble.isFinite() || endSamplesDouble < 1.0 || endSamplesDouble > pcm.size / 2.0) return null
        val end = endSamplesDouble.toInt() * 2
        if (end !in 2..pcm.size) return null

        val firstHasCommand = firstText.split(' ').size > prefixWords.size ||
            firstTimedWords.drop(prefixEndExclusive).isNotEmpty()
        val laterHasCommand = segments.drop(1).zip(timedSegments.drop(1)).any { (segment, timedWords) ->
            segment.text.isNotBlank() && timedWords.isNotEmpty()
        }
        val hasCommandWords = firstHasCommand || laterHasCommand
        val isolated = lastSpeechEnd > 0 &&
            !hasCommandWords && lastSpeechEnd >= end && lastSpeechEnd - end <= 5760
        return WakeBoundary(end, isolated)
    }

    fun endpoint(samples: ShortArray, count: Int): Boolean = vad?.accept(samples, count) ?: false
    fun resetVad() = vad?.reset()
    fun setEndSilenceMillis(value: Int) = vad?.setEndSilenceMillis(value)
    val isSpeech get() = vad?.isSpeech == true
    fun reset() {
        if (recognizer != null) {
            recognizer?.reset()
            recognizerGeneration++
        }
        vad?.reset()
        endpointGraceBlocksRemaining = 0
        endpointGraceExhausted = false
        completeReturnedInSequence = false
        lastWake = -1200L
        wakeAcceptSequence = 0L
        lastWakeDiagnostic = null
        lastWakeDecodedTexts = emptyList()
        lastWakeComplete = false
    }

    override fun close() {
        // Detach every resource before closing any one of them so close remains
        // repeatable and one native close failure cannot skip the others.
        val recognizerToClose = recognizer
        val modelToClose = model
        val vadToClose = vad
        recognizer = null
        model = null
        vad = null

        var failure: Throwable? = null
        fun closeResource(resource: AutoCloseable?) {
            try {
                resource?.close()
            } catch (error: Throwable) {
                if (failure == null) failure = error else failure!!.addSuppressed(error)
            }
        }
        closeResource(recognizerToClose)
        closeResource(modelToClose)
        closeResource(vadToClose)

        // A later init() on this instance must never inherit admission state or
        // diagnostics from the decoder session that was just destroyed.
        endpointGraceBlocksRemaining = 0
        endpointGraceExhausted = false
        completeReturnedInSequence = false
        lastWake = -1200L
        wakeAcceptSequence = 0L
        lastWakeDiagnostic = null
        lastWakeDecodedTexts = emptyList()
        lastWakeComplete = false

        failure?.let { throw it }
    }

    companion object {
        private val modelLock = Any()
        private const val MODEL_REVISION = "efe5c8494212110471a79befc48c79da679e5b1fc52a4ffb500222ff86d622e5"
    }
}
