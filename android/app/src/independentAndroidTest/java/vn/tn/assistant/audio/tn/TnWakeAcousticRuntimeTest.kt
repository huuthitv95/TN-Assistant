package vn.tn.assistant.audio.tn

import androidx.test.platform.app.InstrumentationRegistry
import androidx.core.content.pm.PackageInfoCompat
import android.content.ContextWrapper
import android.os.Build
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import vn.tn.assistant.audio.NativeAudio
import android.system.ErrnoException
import android.system.Os
import android.system.OsConstants
import java.io.File
import java.security.MessageDigest

/** Opt-in PCM fixtures are provisioned privately; actual Vosk/Silero inference, not a fake detector. */
class TnWakeAcousticRuntimeTest {
    private enum class WakeDiagnosticClassification {
        NO_ADMISSION,
        ADMITTED_NO_CAPTURE,
        CAPTURED_NO_BOUNDARY,
        BOUNDARY_NOT_ISOLATED,
        INLINE_COMMAND_PASS,
        BOUNDARY_PASS,
        INVALID_TRACE,
    }

    private fun classifyWakeDiagnostic(
        wokeAt: Int,
        captured: WakeCommandWindow.Utterance?,
        boundary: NativeAudio.WakeBoundary?,
        expectedIsolated: Boolean,
    ): WakeDiagnosticClassification = when {
        wokeAt < 0 && captured == null -> WakeDiagnosticClassification.NO_ADMISSION
        wokeAt >= 0 && captured == null -> WakeDiagnosticClassification.ADMITTED_NO_CAPTURE
        wokeAt < 0 -> WakeDiagnosticClassification.INVALID_TRACE
        boundary == null -> WakeDiagnosticClassification.CAPTURED_NO_BOUNDARY
        boundary.isolated != expectedIsolated -> WakeDiagnosticClassification.BOUNDARY_NOT_ISOLATED
        !boundary.isolated -> WakeDiagnosticClassification.INLINE_COMMAND_PASS
        else -> WakeDiagnosticClassification.BOUNDARY_PASS
    }

    private data class CapturedSignal(
        val captured: WakeCommandWindow.Utterance?,
        val wokeAt: Int,
        val endpointAt: Int,
        val endpointOffsets: List<Int>,
        val diagnostics: List<Pair<Int, NativeAudio.WakeDiagnostic>>,
    )

    /**
     * Runs the production frame policy over the complete padded signal. The first
     * utterance is retained, but processing continues so boundary reconstruction
     * observes the same declared tail as the diagnostic test. Once the window is
     * no longer armed, NativeAudio is not called, matching TnWakeService.
     */
    private fun captureSignal(
        engine: NativeAudio,
        signal: ByteArray,
        window: WakeCommandWindow,
    ): CapturedSignal {
        var captured: WakeCommandWindow.Utterance? = null
        var wokeAt = -1
        var endpointAt = -1
        val endpointOffsets = mutableListOf<Int>()
        val diagnostics = mutableListOf<Pair<Int, NativeAudio.WakeDiagnostic>>()
        for (offset in signal.indices step 1024) {
            val count = minOf(512, (signal.size - offset) / 2)
            val frame = ShortArray(count) { j ->
                val pos = offset + j * 2
                ((signal[pos].toInt() and 255) or (signal[pos + 1].toInt() shl 8)).toShort()
            }
            val ended = engine.endpoint(frame, count)
            if (ended) {
                endpointOffsets += offset
                if (endpointAt < 0) endpointAt = offset
            }
            val wasWaitingForWake = window.waitingForWake
            val woke = if (wasWaitingForWake) engine.wake(frame, count, ended) else false
            val diagnostic = if (wasWaitingForWake) engine.lastWakeDiagnostic else null
            diagnostic?.let { diagnostics += offset to it }
            if (woke && wokeAt < 0) wokeAt = offset
            // Keep endpoint pre-roll while the bounded grace decoder is still
            // resolving. This mirrors TnWakeService.deferEndpoint exactly.
            val deferEndpoint = wasWaitingForWake && ended && !woke
            val utterance = window.accept(
                frame, count, woke, engine.isSpeech, ended && !deferEndpoint, offset / 32L,
            )
            if (!woke && diagnostic?.resetReason == "grace_exhausted") window.reset()
            if (captured == null && utterance != null) captured = utterance
        }
        return CapturedSignal(captured, wokeAt, endpointAt, endpointOffsets, diagnostics)
    }

    companion object {
        private const val SYNTHETIC_MANIFEST_SHA256 =
            "ff3c7f6bb2328865eacd44fa561fa296c0552c0a359840ba351f1f408362fa64"
        private const val SYNTHETIC_SAMPLE_COUNT = 108

        private fun syntheticNames(): List<String> = buildList {
            for (prefix in listOf("p", "n")) {
                val count = if (prefix == "p") 6 else 30
                for (index in 0 until count) {
                    for (repeat in 0..2) add("$prefix${index.toString().padStart(2, '0')}-r$repeat.pcm")
                }
            }
        }
    }

    @Test fun truncatedSyntheticManifestIsRejected() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val folder = File(context.filesDir, "tn-wake-integrity-${java.util.UUID.randomUUID()}")
        try {
            folder.mkdirs()
            File(folder, "manifest.json").writeText("[]")
            try {
                verifiedCorpus(context, "synthetic", folder)
                fail("A truncated synthetic manifest must be rejected")
            } catch (expected: IllegalArgumentException) {
                assertTrue(expected.message!!.contains("canonical"))
            }
        } finally {
            assertTrue("Remove integrity-test corpus", folder.deleteRecursively())
        }
    }

    @Test fun symlinkedCorpusDirectoryIsRejected() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val root = File(context.filesDir, "tn-wake-integrity-${java.util.UUID.randomUUID()}")
        val target = File(context.filesDir, "tn-wake-integrity-target-${java.util.UUID.randomUUID()}")
        try {
            assertTrue(target.mkdirs())
            Os.symlink(target.absolutePath, root.absolutePath)
            try {
                verifiedCorpus(context, "synthetic", root)
                fail("A symlinked corpus directory must be rejected")
            } catch (expected: IllegalArgumentException) {
                assertTrue(expected.message!!.contains("Provision corpus"))
            }
        } finally {
            root.delete()
            assertTrue("Remove integrity-test target", target.deleteRecursively())
        }
    }

    @Test fun readingACorpusSampleReleasesItsFileDescriptor() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val file = File.createTempFile("tn-wake-fd-", ".pcm", context.cacheDir)
        try {
            val pcm = byteArrayOf(1, 0)
            file.writeBytes(pcm)
            assertArrayEquals(pcm, readCorpusFile(file.parentFile!!, file.name))
            val sample = Os.stat(file.path)
            val descriptors = requireNotNull(File("/proc/self/fd").listFiles())
            assertFalse("Sample file descriptor remains open", descriptors.any {
                val opened = runCatching { Os.stat(it.path) }.getOrNull()
                opened?.st_dev == sample.st_dev && opened.st_ino == sample.st_ino
            })
        } finally {
            assertTrue("Remove test sample", file.delete())
        }
    }

    @Test fun damagedCacheWithMatchingMarkerRecoversFromApk() {
        val targetContext = InstrumentationRegistry.getInstrumentation().targetContext
        val directory = File(targetContext.cacheDir, "wake-cache-" + java.util.UUID.randomUUID())
        val isolated = object : ContextWrapper(targetContext) {
            override fun getNoBackupFilesDir() = directory
        }
        try {
            NativeAudio(isolated).use { it.init() }
            val model = File(directory, "tn-models/vosk-small-vn-0.4-v1/am/final.mdl")
            val fullSize = model.length()
            assertTrue(fullSize > 0)
            model.writeBytes(byteArrayOf())
            NativeAudio(isolated).use { engine ->
                engine.init()
                assertFalse(engine.wake(ShortArray(512), 512, false))
            }
            assertEquals(fullSize, model.length())
        } finally {
            assertTrue("Remove test model cache", directory.deleteRecursively())
        }
    }

    @Test fun actualPackagedModelsRecognizeWakeAndRejectTheNegativeCorpus() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val corpus = verifiedCorpus(context)
        val manifest = corpus.manifest
        val results = JSONArray()
        NativeAudio(context, 1000).use { engine ->
            engine.init()
            for (index in 0 until manifest.length()) {
                engine.reset()
                val item = manifest.getJSONObject(index)
                val bytes = corpus.snapshots[item.getString("file")]!!
                var detected = false
                var endpoint = false
                var completeReturned = false
                var partialOnlyDetected = false
                var partialOnlyAdmission = false
                val partialMatchFrames = mutableListOf<Int>()
                val completeMatchFrames = mutableListOf<Int>()
                val admissionFrames = mutableListOf<Int>()
                val completeTexts = LinkedHashSet<String>()
                val partialTexts = LinkedHashSet<String>()
                var offset = 0
                while (offset < bytes.size + 64000) {
                    val count = minOf(512, (bytes.size + 64000 - offset) / 2)
                    val frame = ShortArray(count) { sample ->
                        val pos = offset + sample * 2
                        if (pos + 1 < bytes.size) ((bytes[pos].toInt() and 255) or (bytes[pos + 1].toInt() shl 8)).toShort() else 0
                    }
                    val ended = engine.endpoint(frame, count)
                    val woke = engine.wake(frame, count, ended)
                    val diagnostic = engine.lastWakeDiagnostic
                    detected = woke || detected
                    completeReturned = completeReturned || (diagnostic?.completeReturned == true)
                    val partialMatchFrame = diagnostic?.partialText?.let(WakePhrase::matchesAcoustic) == true
                    val completeMatchFrame = diagnostic?.completeText?.let(WakePhrase::matchesAcoustic) == true
                    if (diagnostic != null) {
                        if (diagnostic.completeText.isNotBlank()) completeTexts += diagnostic.completeText
                        if (diagnostic.partialText.isNotBlank()) partialTexts += diagnostic.partialText
                    }
                    val partialOnlyFrame = partialMatchFrame && diagnostic?.completeReturned != true
                    if (partialMatchFrame) partialMatchFrames += offset
                    if (completeMatchFrame) completeMatchFrames += offset
                    if (woke) admissionFrames += offset
                    partialOnlyDetected = partialOnlyDetected || partialOnlyFrame
                    partialOnlyAdmission = partialOnlyAdmission || (partialOnlyFrame && woke)
                    endpoint = ended || endpoint
                    offset += count * 2
                }
                results.put(JSONObject().put("file", item.getString("file"))
                    .put("expected_wake", item.getBoolean("expected_wake")).put("detected", detected)
                    .put("complete_returned", completeReturned)
                    .put("partial_only_detected", partialOnlyDetected)
                    .put("partial_match_frames", JSONArray(partialMatchFrames))
                    .put("complete_match_frames", JSONArray(completeMatchFrames))
                    .put("admission_frames", JSONArray(admissionFrames))
                    .put("partial_only_admission", partialOnlyAdmission)
                    .put("complete_texts", JSONArray(completeTexts))
                    .put("partial_texts", JSONArray(partialTexts))
                    .put("vad_endpoint", endpoint))
                assertFalse("Partial-only wake evidence must not be admitted for ${item.getString("file")}", partialOnlyAdmission)
            }
        }
        val report = if (corpus.folder.name == "tn-wake-cc0-negative") "tn-wake-cc0-negative.json" else "tn167-wake-acoustic.json"
        val expectedCount = if (corpus.provenance.optString("selector") == "synthetic") SYNTHETIC_SAMPLE_COUNT else results.length()
        val expectedPositives = if (corpus.provenance.optString("selector") == "synthetic") 18 else 0
        val expectedNegatives = if (corpus.provenance.optString("selector") == "synthetic") 90 else results.length()
        val actualPositives = (0 until results.length()).count { results.getJSONObject(it).getBoolean("detected") }
        val actualNegatives = results.length() - actualPositives
        val gatePass = results.length() == expectedCount &&
            (corpus.provenance.optString("selector") != "synthetic" ||
                (actualPositives == expectedPositives && actualNegatives == expectedNegatives))
        val reportData = corpus.provenance.put("results", results).put("gate_pass", gatePass)
        File(context.cacheDir, report).writeText(reportData.toString(2))
        assertEquals("Corpus row count", expectedCount, results.length())
        assertTrue("Acoustic corpus gate failed: positives=$actualPositives negatives=$actualNegatives", gatePass)
        for (index in 0 until results.length()) {
            val item = results.getJSONObject(index)
            assertEquals("Real acoustic decision for ${item.getString("file")}", item.getBoolean("expected_wake"), item.getBoolean("detected"))
        }
    }

    @Test fun p00R1PreservesCompletedOnlyAdmissionAcrossEndpointTiming() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val corpus = verifiedCorpus(context)
        assumeTrue(corpus.provenance.getString("selector") == "synthetic")
        val bytes = corpus.snapshots.getValue("p00-r1.pcm")
        NativeAudio(context, 1000).use { engine ->
            engine.init()
            val capture = captureSignal(engine, bytes.copyOf(bytes.size + 64000), WakeCommandWindow())
            val byOffset = capture.diagnostics.toMap()
            val preEndpoint = listOf(53248, 55296)
            assertTrue("Missing p00-r1 authority diagnostics: $byOffset", preEndpoint.all { byOffset.containsKey(it) })
            assertTrue("A partial result admitted the wake", capture.diagnostics.none { it.second.detected && !it.second.completeReturned })
            assertEquals("The completed wake must be admitted exactly once", 1, capture.diagnostics.count { it.second.detected })

            val endpoint = byOffset.getValue(55296)
            assertEquals(0, endpoint.graceBlocksBefore)
            if (endpoint.detected) {
                // An immediate completed result transitions the production window
                // out of ARMED, so later NativeAudio diagnostics are intentionally
                // absent. Do not mistake that lifecycle boundary for lost grace.
                assertTrue("Only a completed result may admit", endpoint.completeReturned)
                assertTrue(endpoint.matched)
                assertTrue(endpoint.resetApplied)
                assertEquals("ended_matched", endpoint.resetReason)
                assertEquals(55296, capture.wokeAt)
                assertTrue(
                    "No NativeAudio calls are expected after immediate admission: $byOffset",
                    capture.diagnostics.none { it.first > 55296 },
                )
            } else {
                // This branch proves the actual delayed-completion policy. A
                // nonmatching endpoint must arm exactly two blocks, not reset
                // before Vosk can publish its completed result.
                assertEquals(2, endpoint.graceBlocksAfter)
                assertFalse("A nonmatching endpoint must not admit", endpoint.detected)
                assertFalse("The grace path must not reset at its endpoint", endpoint.resetApplied)

                val firstGrace = byOffset.getValue(56320)
                assertEquals(2, firstGrace.graceBlocksBefore)
                assertEquals(1, firstGrace.graceBlocksAfter)
                assertFalse("A partial result must not admit during grace", firstGrace.detected)

                val delayedComplete = byOffset.getValue(57344)
                assertEquals(1, delayedComplete.graceBlocksBefore)
                assertEquals(0, delayedComplete.graceBlocksAfter)
                assertTrue("Only a completed result may admit", delayedComplete.completeReturned)
                assertTrue("The delayed completed wake must be admitted", delayedComplete.detected)
                assertTrue(delayedComplete.resetApplied)
                assertEquals("grace_matched", delayedComplete.resetReason)
                assertEquals(57344, capture.wokeAt)

                val laterDiagnostics = capture.diagnostics.filter { it.first > 57344 }
                assertTrue(
                    "A later endpoint must not re-arm grace in the same trace: endpoints=${capture.endpointOffsets} diagnostics=$laterDiagnostics",
                    laterDiagnostics.none { it.second.graceBlocksAfter > 0 },
                )
            }
        }
    }

    @Test fun endpointFlushResetsRecognizerForNextWakeTurn() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val corpus = verifiedCorpus(context)
        assumeTrue(corpus.provenance.getString("selector") == "synthetic")
        val firstName = "p01-r1.pcm"
        val secondName = "p00-r2.pcm"
        NativeAudio(context, 1000).use { engine ->
            engine.init()
            // p01-r1 is deliberately used because the current Vosk/Silero trace
            // reaches the nonmatching endpoint-flush branch. Do not reset the
            // engine between this turn and the follow-up turn below.
            val firstBytes = corpus.snapshots.getValue(firstName)
            val first = captureSignal(
                engine,
                firstBytes.copyOf(firstBytes.size + 64000),
                WakeCommandWindow(),
            )
            val flushed = first.diagnostics.filter { it.second.resetReason == "endpoint_flushed" }
            assumeTrue(
                "The selected fixture did not take endpoint_flushed on this emulator timing: " +
                    first.diagnostics.map { it.first to it.second.resetReason },
                flushed.size == 1,
            )
            val flush = flushed.single().second
            assertTrue("The flush must occur on an endpoint frame", flush.ended)
            assertFalse("A nonmatching flushed hypothesis must not admit", flush.detected)
            assertFalse("The first turn must not admit a partial-only wake", first.diagnostics.any { it.second.detected && !it.second.completeReturned })
            assertTrue("Endpoint flush must reset the recognizer", flush.resetApplied)
            assertEquals("Endpoint flush must advance the recognizer generation", flush.recognizerGenerationBefore + 1, flush.recognizerGenerationAfter)
            assertTrue("The flushed hypothesis is a completed result", flush.completeReturned)

            // Only the window is new. The NativeAudio instance, including its
            // recognizer and VAD, is intentionally carried across the turn.
            val secondBytes = corpus.snapshots.getValue(secondName)
            val second = captureSignal(
                engine,
                secondBytes.copyOf(secondBytes.size + 64000),
                WakeCommandWindow(),
            )
            val admissions = second.diagnostics.filter { it.second.detected }
            assertEquals("A reset recognizer must admit the next completed wake exactly once", 1, admissions.size)
            val admission = admissions.single()
            assertTrue("The follow-up admission must be completed-only", admission.second.completeReturned)
            assertTrue("The follow-up completed result must match", admission.second.matched)
            assertEquals("The recorded admission must be the wake frame", second.wokeAt, admission.first)
            assertTrue("The follow-up trace must not admit a partial-only wake", second.diagnostics.none { it.second.detected && !it.second.completeReturned })
        }
    }

    @Test fun capturedWakeSeparatesOfflineGreetingsFromInlineCommands() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val corpus = verifiedCorpus(context)
        assumeTrue(corpus.provenance.getString("selector") == "synthetic")
        val failures = mutableListOf<String>()
        NativeAudio(context, 1000).use { engine ->
            engine.init()
            for (i in 0 until corpus.manifest.length()) {
                val item = corpus.manifest.getJSONObject(i)
                if (!item.getBoolean("expected_wake")) continue
                engine.reset()
                val name = item.getString("file")
                val pcm = corpus.snapshots.getValue(name)
                val signal = pcm.copyOf(pcm.size + 64000)
                val window = WakeCommandWindow()
                val capture = captureSignal(engine, signal, window)
                val boundary = capture.captured?.let { engine.wakeBoundary(it.pcm) }
                val isolated = name.startsWith("p00") || name.startsWith("p01")
                if (boundary?.isolated != isolated) failures += "$name=$boundary"
            }
        }
        assertTrue("Incorrect greeting/command boundaries: $failures", failures.isEmpty())
    }

    @Test fun debugCapturedWakeBoundary() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val corpus = verifiedCorpus(context)
        val report = JSONArray()
        val boundaryFailures = mutableListOf<String>()
        var expectedPositiveCount = 0
        var admittedPositiveCount = 0
        val modelPath = File(context.noBackupFilesDir, "tn-models/vosk-small-vn-0.4-v1")
        NativeAudio(context, 1000).use { engine ->
            engine.init()
            org.vosk.Model(modelPath.absolutePath).use { model ->
                for (i in 0 until corpus.manifest.length()) {
                    val item = corpus.manifest.getJSONObject(i)
                    if (!item.getBoolean("expected_wake")) continue
                    engine.reset()
                    expectedPositiveCount++
                    val name = item.getString("file")
                    val pcm = corpus.snapshots.getValue(name)
                    val signal = pcm.copyOf(pcm.size + 64000)
                    val window = WakeCommandWindow()
                    var captured: WakeCommandWindow.Utterance? = null
                    var wokeAt = -1
                    var endpointAt = -1
                    var speechFrames = 0
                    val wakeObservations = JSONArray()
                    val nativeWakeObservations = JSONArray()
                    val frameObservations = JSONArray()
                    val liveDecoderObservations = JSONArray()
                    org.vosk.Recognizer(model, 16000f, JSONArray(WakePhrase.recognitionGrammar).toString()).use { liveDecoder ->
                        liveDecoder.setWords(true)
                        liveDecoder.setPartialWords(true)
                    for (offset in signal.indices step 1024) {
                        val count = minOf(512, (signal.size - offset) / 2)
                        val frame = ShortArray(count) { j ->
                            val pos = offset + j * 2
                            ((signal[pos].toInt() and 255) or (signal[pos + 1].toInt() shl 8)).toShort()
                        }
                        val ended = engine.endpoint(frame, count)
                        val liveComplete = liveDecoder.acceptWaveForm(frame, count)
                        val liveJson = JSONObject(if (liveComplete) liveDecoder.result else liveDecoder.partialResult)
                        val liveText = liveJson.optString(if (liveComplete) "text" else "partial")
                        if (liveText.isNotBlank()) {
                            liveDecoderObservations.put(JSONObject().put("offset", offset).put("complete", liveComplete).put("text", liveText))
                        }
                        val speech = engine.isSpeech
                        if (speech) speechFrames++
                        if (ended && endpointAt < 0) endpointAt = offset
                        val wasWaitingForWake = window.waitingForWake
                        val woke = if (wasWaitingForWake) engine.wake(frame, count, ended) else false
                        val diagnostic = if (wasWaitingForWake) engine.lastWakeDiagnostic else null
                        val deferEndpoint = wasWaitingForWake && ended && !woke
                        frameObservations.put(JSONObject()
                            .put("offset", offset)
                            .put("ended", ended)
                            .put("speech", speech)
                            .put("wake_called", wasWaitingForWake)
                            .put("woke", woke)
                            .put("diagnostic_accept_sequence", diagnostic?.acceptSequence ?: JSONObject.NULL))
                        if (diagnostic != null) {
                            nativeWakeObservations.put(JSONObject()
                                .put("offset", offset)
                                .put("ended", ended)
                                .put("woke", woke)
                                .put("accept_sequence", diagnostic.acceptSequence)
                                .put("sample_count", diagnostic.sampleCount)
                                .put("grace_before", diagnostic.graceBlocksBefore)
                                .put("grace_after", diagnostic.graceBlocksAfter)
                                .put("complete_returned", diagnostic.completeReturned)
                                .put("complete_text", diagnostic.completeText)
                                .put("partial_text", diagnostic.partialText)
                                .put("admission_text", diagnostic.admissionText)
                                .put("matched", diagnostic.matched)
                                .put("detected", diagnostic.detected)
                                .put("reset_applied", diagnostic.resetApplied)
                                .put("reset_reason", diagnostic.resetReason ?: JSONObject.NULL)
                                .put("recognizer_generation_before", diagnostic.recognizerGenerationBefore)
                                .put("recognizer_generation_after", diagnostic.recognizerGenerationAfter))
                        }
                        if (woke || ended) {
                            wakeObservations.put(JSONObject().put("offset", offset).put("ended", ended)
                                .put("speech", speech).put("woke", woke))
                        }
                        if (woke && wokeAt < 0) wokeAt = offset
                        captured = window.accept(frame, count, woke, speech, ended && !deferEndpoint, offset / 32L) ?: captured
                        if (!woke && diagnostic?.resetReason == "grace_exhausted") window.reset()
                    }
                    val decisiveOffsets = listOf(55296, 56320, 57344)
                    val decisiveFrames = decisiveOffsets.map { expectedOffset ->
                        (0 until frameObservations.length())
                            .map { frameObservations.getJSONObject(it) }
                            .firstOrNull { it.getInt("offset") == expectedOffset }
                    }
                    assertTrue(
                        "Missing frame evidence for decisive offsets in $name: $decisiveOffsets",
                        decisiveFrames.all { it != null },
                    )
                    // Only make the no-admission claim when this trace actually
                    // stayed armed. Once a wake is admitted, skipped calls are
                    // expected and are still preserved in the report.
                    if (wokeAt < 0) {
                        assertTrue(
                            "A decisive frame was not passed to NativeAudio.wake in $name",
                            decisiveFrames.all { it!!.getBoolean("wake_called") && !it.getBoolean("woke") },
                        )
                    }
                    val liveFinal = JSONObject(liveDecoder.finalResult)
                    liveDecoderObservations.put(JSONObject().put("final", liveFinal))
                    }
                    var boundary: NativeAudio.WakeBoundary? = null
                    val row = JSONObject().put("file", name).put("captured_bytes", captured?.pcm?.size ?: -1)
                        .put("frame_observations", frameObservations)
                        .put("native_wake_observations", nativeWakeObservations)
                        .put("live_decoder_observations", liveDecoderObservations)
                        .put("woke_at_bytes", wokeAt).put("endpoint_at_bytes", endpointAt)
                        .put("speech_frames", speechFrames).put("wake_observations", wakeObservations)
                    captured?.let { utterance ->
                        org.vosk.Recognizer(model, 16000f, JSONArray(WakePhrase.recognitionGrammar).toString()).use { decoder ->
                            decoder.setWords(true)
                            decoder.setPartialWords(true)
                            val observations = JSONArray()
                            for (offset in utterance.pcm.indices step 1024) {
                                val frame = utterance.pcm.copyOfRange(offset, minOf(offset + 1024, utterance.pcm.size))
                                val complete = decoder.acceptWaveForm(frame, frame.size)
                                if (complete) observations.put(JSONObject(decoder.result))
                                else {
                                    val partial = JSONObject(decoder.partialResult)
                                    if (partial.optString("partial").isNotBlank()) observations.put(partial)
                                }
                            }
                            row.put("observations", observations).put("final", JSONObject(decoder.finalResult))
                        }
                        boundary = engine.wakeBoundary(utterance.pcm)
                        row.put("boundary", boundary?.let { JSONObject().put("offset", it.commandOffset).put("isolated", it.isolated) } ?: JSONObject.NULL)
                    }
                    val expectedIsolated = name.startsWith("p00") || name.startsWith("p01")
                    if (wokeAt >= 0) admittedPositiveCount++
                    val classification = classifyWakeDiagnostic(wokeAt, captured, boundary, expectedIsolated)
                    val validBoundary = classification != WakeDiagnosticClassification.INVALID_TRACE &&
                        captured != null && boundary != null && boundary.isolated == expectedIsolated
                    if (!validBoundary) {
                        boundaryFailures += "$name classification=${classification.name} boundary=$boundary expectedIsolated=$expectedIsolated"
                    }
                    row.put("classification", classification.name)
                    row.put("expected_isolated", expectedIsolated)
                    report.put(row)
                }
            }
        }
        val reportName = if (corpus.folder.name == "tn-wake-cc0-negative") {
            "tn-wake-cc0-boundary-debug.json"
        } else {
            "tn167-boundary-debug.json"
        }
        File(context.cacheDir, reportName).writeText(report.toString(2))
        assertEquals("Every expected positive must be evaluated", expectedPositiveCount, report.length())
        assertEquals("Every expected positive must be admitted", expectedPositiveCount, admittedPositiveCount)
        assertTrue("Captured-boundary diagnostic completed", report.length() > 0)
        assertTrue("Boundary diagnostics must admit and isolate every expected wake: $boundaryFailures", boundaryFailures.isEmpty())
    }

    @Test fun diagnosticGrammarProbeForThePermittedCorpus() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val arguments = InstrumentationRegistry.getArguments()
        val corpus = verifiedCorpus(context)
        val folder = corpus.folder
        val manifest = corpus.manifest
        val results = JSONArray()
        val modelPath = File(context.noBackupFilesDir, "tn-models/vosk-small-vn-0.4-v1")
        NativeAudio(context, 1000).use { it.init() }
        val grammar = arguments.getString("tnWakeDiagnosticGrammarBase64")
            ?.let { String(android.util.Base64.decode(it, android.util.Base64.NO_WRAP), Charsets.UTF_8) }
            ?: JSONArray(WakePhrase.recognitionGrammar).toString()
        val leadingSilenceMillis = (arguments.getString("tnWakeLeadingSilenceMs") ?: "0").toInt()
        require(leadingSilenceMillis in 0..2000)
        val split = arguments.getString("tnWakeDiagnosticSplit")
        require(split == null || split in setOf("development", "holdout"))
        org.vosk.Model(modelPath.absolutePath).use { model ->
            for (index in 0 until manifest.length()) {
                val item = manifest.getJSONObject(index)
                if (split != null && item.optString("split") != split) continue
                val bytes = corpus.snapshots[item.getString("file")]!!
                val signal = ByteArray(leadingSilenceMillis * 32 + bytes.size + 64000)
                System.arraycopy(bytes, 0, signal, leadingSilenceMillis * 32, bytes.size)
                org.vosk.Recognizer(model, 16000f, grammar).use { decoder ->
                    decoder.setWords(true)
                    decoder.setPartialWords(true)
                    val observations = JSONArray()
                    var previous = ""
                    var observedText = ""
                    var completeDetectedWake = false
                    var partialOnlyMatch = false
                    for (offset in signal.indices step 1024) {
                        val frame = signal.copyOfRange(offset, minOf(offset + 1024, signal.size))
                        val complete = decoder.acceptWaveForm(frame, frame.size)
                        val result = JSONObject(if (complete) decoder.result else decoder.partialResult)
                        val text = result.optString(if (complete) "text" else "partial")
                        if (text.isNotBlank()) observedText = text
                        if (WakePhrase.matchesAcoustic(text)) {
                            if (complete) completeDetectedWake = true else partialOnlyMatch = true
                        }
                        if (text != previous) { observations.put(result); previous = text }
                    }
                    results.put(JSONObject().put("file", item.getString("file"))
                        .put("leading_silence_ms", leadingSilenceMillis)
                        .put("observations", observations).put("decoded", JSONObject(decoder.finalResult))
                        .put("observed_text", observedText).put("detected_wake", completeDetectedWake)
                        .put("partial_only_match", partialOnlyMatch))
                }
            }
        }
        val report = if (folder.name == "tn-wake-cc0-negative") "tn-wake-cc0-diagnostic.json" else "tn167-wake-diagnostic.json"
        File(context.cacheDir, report).writeText(corpus.provenance.put("results", results).toString(2))
        val selectedCount = (0 until manifest.length()).count { split == null || manifest.getJSONObject(it).optString("split") == split }
        assertEquals(selectedCount, results.length())
        for (index in 0 until results.length()) {
            val row = results.getJSONObject(index)
            val expected = manifest.firstMatchingItem(row.getString("file")).getBoolean("expected_wake")
            assertEquals("Completed wake label for ${row.getString("file")}", expected, row.getBoolean("detected_wake"))
            if (!expected) assertFalse("Partial-only match is not admission authority", row.getBoolean("partial_only_match") && row.getBoolean("detected_wake"))
        }
    }

    private fun JSONArray.firstMatchingItem(file: String): JSONObject {
        for (index in 0 until length()) if (getJSONObject(index).getString("file") == file) return getJSONObject(index)
        error("Missing manifest item: $file")
    }

    private data class VerifiedCorpus(
        val folder: File,
        val manifest: JSONArray,
        val snapshots: Map<String, ByteArray>,
        val provenance: JSONObject,
    )

    private fun verifiedCorpus(context: android.content.Context): VerifiedCorpus {
        val arguments = InstrumentationRegistry.getArguments()
        val selector = arguments.getString("tnWakeCorpus")
        if (selector == null) {
            assumeTrue("tnWakeCorpus omitted; corpus evaluation is opt-in", false)
        }
        require(selector == "synthetic" || selector == "cc0-negative") {
            "tnWakeCorpus must be synthetic or cc0-negative"
        }
        return verifiedCorpus(context, selector, File(context.filesDir,
            if (selector == "cc0-negative") "tn-wake-cc0-negative" else "tn-wake-xin-chao-v2"))
    }

    private fun verifiedCorpus(
        context: android.content.Context,
        selector: String,
        folder: File,
    ): VerifiedCorpus {
        val arguments = InstrumentationRegistry.getArguments()
        val directoryFd = try {
            Os.open(folder.absolutePath, OsConstants.O_RDONLY or OsConstants.O_NOFOLLOW, 0)
        } catch (_: ErrnoException) {
            throw IllegalArgumentException("Provision corpus before selecting tnWakeCorpus=$selector")
        }
        try {
            require((Os.fstat(directoryFd).st_mode and OsConstants.S_IFMT) == OsConstants.S_IFDIR) {
                "Corpus root must be a directory"
            }
            // API 21 has no public openat/openat2. Child opens are pathname-based;
            // identity checks detect root replacement at checkpoints but cannot close
            // the final check/open race. Strict descriptor-relative containment needs
            // a native helper, so this test deliberately states the narrower invariant.
            fun requireStableRoot() {
                val opened = Os.fstat(directoryFd)
                val current = Os.stat(folder.absolutePath)
                require(opened.st_dev == current.st_dev && opened.st_ino == current.st_ino) {
                    "Corpus root was replaced during verification"
                }
            }
            requireStableRoot()
            val manifestBytes = try {
                readCorpusFile(folder, "manifest.json")
            } catch (_: ErrnoException) {
                throw IllegalArgumentException("Provision corpus before selecting tnWakeCorpus=$selector")
            }
            val manifestSha256 = sha256(manifestBytes)
            if (selector == "synthetic") {
                require(manifestSha256 == SYNTHETIC_MANIFEST_SHA256) {
                    "Synthetic manifest is not the pinned canonical manifest"
                }
            }
            requireStableRoot()
            val manifest = JSONArray(String(manifestBytes, Charsets.UTF_8))
            if (selector == "synthetic") {
                require(manifest.length() == SYNTHETIC_SAMPLE_COUNT) {
                    "Synthetic manifest must contain exactly $SYNTHETIC_SAMPLE_COUNT samples"
                }
            } else {
                require(manifest.length() > 0) { "Corpus manifest is empty" }
            }
            val snapshots = linkedMapOf<String, ByteArray>()
            val names = mutableSetOf<String>()
            val digest = MessageDigest.getInstance("SHA-256")
            val expectedNames = if (selector == "synthetic") syntheticNames() else null
            for (index in 0 until manifest.length()) {
                val item = manifest.getJSONObject(index)
                if (expectedNames != null) {
                    require(item.optString("file") == expectedNames[index]) {
                        "Synthetic manifest filename/order differs from canonical sample set"
                    }
                    require(item.getBoolean("expected_wake") == (index < 18)) {
                        "Synthetic manifest expected_wake differs from canonical labels"
                    }
                }
                val name = item.optString("file")
                require(name.matches(Regex("[A-Za-z0-9.-]+")) && names.add(name)) { "Invalid or duplicate corpus filename" }
                require(item.opt("expected_wake") is Boolean) { "expected_wake must be Boolean" }
                require(selector != "cc0-negative" || !item.getBoolean("expected_wake")) { "Expected a non-wake sample" }
                require(item.getInt("sample_rate") == 16000 && item.getInt("channels") == 1 && item.getInt("sample_width") == 2) { "Unexpected PCM metadata" }
                val bytes = try {
                    readCorpusFile(folder, name)
                } catch (_: ErrnoException) {
                    throw IllegalArgumentException("Unsafe or missing corpus sample: $name")
                }
                require(bytes.size == item.getInt("bytes") && bytes.size % 2 == 0) { "PCM byte count differs: $name" }
                val sha = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }
                require(sha == item.getString("sha256")) { "PCM checksum differs: $name" }
                requireStableRoot()
                snapshots[name] = bytes
                digest.update(name.toByteArray(Charsets.UTF_8)); digest.update(0)
                digest.update(item.getBoolean("expected_wake").toString().toByteArray()); digest.update(0)
                digest.update(item.getInt("bytes").toString().toByteArray()); digest.update(0)
                digest.update(sha.toByteArray()); digest.update(0)
            }
            require(expectedNames == null || names.toList() == expectedNames) {
                "Synthetic manifest sample set differs from canonical sample set"
            }
            val manifestDigest = digest.digest().joinToString("") { "%02x".format(it) }
            val apkInfo = context.packageManager.getPackageInfo(context.packageName, 0)
            val files = JSONArray().apply {
                snapshots.forEach { (name, bytes) ->
                    put(JSONObject().put("file", name).put("bytes", bytes.size).put("sha256", sha256(bytes)))
                }
            }
            val provenance = JSONObject().put("selector", selector).put("manifest_sha256", manifestSha256)
                .put("canonical_manifest_sha256", if (selector == "synthetic") SYNTHETIC_MANIFEST_SHA256 else JSONObject.NULL)
                .put("selected_sample_count", manifest.length()).put("files", files)
                .put("manifest_digest", manifestDigest).put("package", context.packageName)
                .put("apk_version", PackageInfoCompat.getLongVersionCode(apkInfo)).put("device", Build.FINGERPRINT)
                .put("audio", JSONObject().put("sample_rate", 16000).put("channels", 1).put("sample_width", 2))
                .put("instrumentation_args", JSONObject().apply { arguments.keySet().forEach { put(it, arguments.getString(it)) } })
            return VerifiedCorpus(folder, manifest, snapshots, provenance)
        } finally {
            Os.close(directoryFd)
        }
    }

    private fun readCorpusFile(folder: File, name: String): ByteArray {
        require(name.matches(Regex("[A-Za-z0-9.-]+"))) { "Invalid corpus filename" }
        val file = File(folder, name)
        val fileFd = Os.open(file.absolutePath, OsConstants.O_RDONLY or OsConstants.O_NOFOLLOW, 0)
        try {
            require((Os.fstat(fileFd).st_mode and OsConstants.S_IFMT) == OsConstants.S_IFREG) {
                "Corpus entry must be a regular file"
            }
            // On Android FileInputStream(FileDescriptor) borrows the descriptor.
            return java.io.FileInputStream(fileFd).use { it.readBytes() }
        } finally {
            Os.close(fileFd)
        }
    }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }
}
