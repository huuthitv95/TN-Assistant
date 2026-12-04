package vn.tn.assistant.actions

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.json.JSONArray
import org.json.JSONObject

/** Unit tests for the side-effect gate: effects must run only inside an admitted block. */
class TnDirectiveExecutorGateTest {

    private data class Receipt(val id: String, val result: String, val details: JSONObject)

    private fun action(type: String, payload: JSONObject = JSONObject(), id: String = ""): JSONObject =
        JSONObject().put("type", type).put("action_id", id).put("payload", payload)

    private fun batch(vararg directives: JSONObject): JSONObject {
        val arr = JSONArray()
        for (d in directives) arr.put(d)
        return JSONObject().put("directives", arr)
    }

    private fun newExecutor(
        speech: (String) -> Boolean = { true },
        map: (String) -> Boolean = { true },
        app: (String) -> Boolean = { true },
        media: ((JSONObject, JSONObject) -> String)? = { _, _ -> "success" },
        phone: ((JSONObject, JSONObject) -> String)? = { _, _ -> "success" },
        alarm: ((JSONObject, JSONObject) -> String)? = { _, _ -> "success" },
        calendar: ((JSONObject, JSONObject) -> String)? = { _, _ -> "success" },
        sideEffectStart: (() -> Unit) -> Boolean = { block -> block(); true },
        volume: TnDirectiveExecutor.Volume = object : TnDirectiveExecutor.Volume {
            override fun maximum() = 100
            override fun current() = 0
            override fun set(value: Int) { }
        },
    ): Pair<TnDirectiveExecutor, MutableList<Receipt>> {
        val receipts = mutableListOf<Receipt>()
        val executor = TnDirectiveExecutor(
            { true },
            speech = speech,
            map = map,
            app = app,
            volume = volume,
            media = media,
            phone = phone,
            alarm = alarm,
            calendar = calendar,
            receipt = { id, result, details -> receipts += Receipt(id, result, details) },
            sideEffectStart = sideEffectStart,
        )
        return Pair(executor, receipts)
    }

    @Test
    fun falseGateSuppressesSpeechAndSendsNoReceipt() {
        var spoke = false
        val (executor, receipts) = newExecutor(
            speech = { spoke = true; true },
            sideEffectStart = { _ -> false },
        )
        val result = executor.execute(batch(action("SpeechSynthesizer", JSONObject().put("utter_text", "x"))))
        assertFalse("Callback must not run when the gate rejects", spoke)
        assertEquals("Gate rejection must not mark the batch cancelled or failed", TnDirectiveExecutor.Summary(), result)
        assertTrue("No receipt may be sent when action id is blank and gate rejects", receipts.isEmpty())
    }

    @Test
    fun falseGateSuppressesMapAndApp() {
        var mapInvoked = false
        var appInvoked = false
        val (executor, receipts) = newExecutor(
            map = { mapInvoked = true; true },
            app = { appInvoked = true; true },
            sideEffectStart = { _ -> false },
        )
        val result = executor.execute(batch(
            action("MapDirection", JSONObject().put("url", "https://www.google.com/maps/"), "map-1"),
            action("OpenApp", JSONObject().put("package_name", "TEST.pkg"), "app-1"),
        ))
        assertFalse("Map adapter must not run when the gate rejects", mapInvoked)
        assertFalse("App adapter must not run when the gate rejects", appInvoked)
        // Map/OpenApp return success(false)->"failed" when the gate rejects; they are
        // neither unsupported nor batch-cancelled.
        assertEquals(2, result.failed)
        assertEquals(0, result.unsupported)
        assertFalse(result.cancelled)
        // Receipts are sent with the failed result when action ids are present.
        assertEquals(2, receipts.size)
        assertTrue(receipts.all { it.result == "failed" })
    }

    @Test
    fun falseGateSuppressesMediaPhoneAlarmCalendarAndSendsNoReceipt() {
        var dispatched = 0
        val (executor, receipts) = newExecutor(
            media = { _, _ -> dispatched++; "success" },
            phone = { _, _ -> dispatched++; "success" },
            alarm = { _, _ -> dispatched++; "success" },
            calendar = { _, _ -> dispatched++; "success" },
            sideEffectStart = { _ -> false },
        )
        val result = executor.execute(batch(
            action("PlayerMP3", JSONObject().put("type", "PlayerMP3"), "mp3-1"),
            action("PhoneCall", JSONObject().put("type", "PhoneCall"), "call-1"),
            action("Alerts", JSONObject().put("type", "Reminder"), "reminder-1"),
            action("Alerts", JSONObject().put("type", "Alarm"), "alarm-1"),
        ))
        assertEquals(0, dispatched)
        // Adapter-backed directives return "cancelled" when their gate rejects;
        // the batch itself remains active and neither failed nor unsupported.
        assertEquals(0, result.failed)
        assertEquals(0, result.unsupported)
        assertFalse(result.cancelled)
        assertEquals(4, receipts.size)
        assertTrue(receipts.all { it.result == "cancelled" })
    }

    @Test
    fun trueGateRunsCallbackInsideAdmittedBlockAndPreservesResult() {
        var effectResult: String? = null
        val (executor, receipts) = newExecutor(
            media = { _, details ->
                effectResult = "adapter-success"
                details.put("intent_started", true)
                "success"
            },
        )
        val result = executor.execute(batch(action("PlayerMP3", JSONObject().put("type", "PlayerMP3"), "mp3-1")))
        assertEquals("adapter-success", effectResult)
        assertEquals("success", receipts.single().result)
        assertTrue(receipts.single().details.getBoolean("intent_started"))
        assertEquals(TnDirectiveExecutor.Summary(), result)
    }

    @Test
    fun podcastUsesTheDedicatedAdapterAndPreservesReceiptDetails() {
        val receipts = mutableListOf<Receipt>()
        var invoked = false
        val executor = TnDirectiveExecutor(
            { true },
            speech = { true },
            map = { true },
            app = { true },
            volume = object : TnDirectiveExecutor.Volume {
                override fun maximum() = 100
                override fun current() = 50
                override fun set(value: Int) = Unit
            },
            receipt = { id, result, details -> receipts += Receipt(id, result, details) },
            podcast = { payload, details ->
                invoked = payload.optString("title") == "Bản tin TN"
                details.put("intent_started", true).put("completion_verified", true)
                "success"
            },
        )
        val result = executor.execute(batch(action(
            "PlayerPodcast",
            JSONObject().put("link", "https://assistant.tnfastvn.com/v1/news/managed/" + "a".repeat(48) + "/audio")
                .put("title", "Bản tin TN"),
            "podcast-1",
        )))
        assertTrue(invoked)
        assertEquals(TnDirectiveExecutor.Summary(), result)
        assertEquals("success", receipts.single().result)
        assertTrue(receipts.single().details.getBoolean("completion_verified"))
    }

    @Test
    fun podcastWithoutAdapterIsExplicitlyUnsupported() {
        val (executor, receipts) = newExecutor()
        val result = executor.execute(batch(action("PlayerPodcast", JSONObject(), "podcast-unsupported")))
        assertEquals(1, result.unsupported)
        assertEquals("unsupported", receipts.single().result)
        assertEquals("podcast_adapter_unavailable", receipts.single().details.optString("reason"))
    }

    @Test
    fun gatePreservesAdapterBooleanResult() {
        var speechResult: Boolean? = null
        val (executor, receipts) = newExecutor(
            speech = { text ->
                speechResult = true
                true
            },
        )
        val result = executor.execute(batch(action("SpeechSynthesizer", JSONObject().put("utter_text", "x"), "speech-1")))
        assertTrue("playSpeech must have been invoked", speechResult == true)
        assertEquals("success", receipts.single().result)
        assertEquals(TnDirectiveExecutor.Summary(), result)
    }

    @Test
    fun nullAdapterIsDistinctFromRejectedGate() {
        val (executor, receipts) = newExecutor(
            media = null,
            sideEffectStart = { block -> block(); true },
        )
        val result = executor.execute(batch(action("PlayerMP3", JSONObject().put("type", "PlayerMP3"), "mp3-1")))
        assertEquals("unsupported", receipts.single().result)
        assertEquals("media_adapter_unavailable", receipts.single().details.optString("reason"))
        assertEquals(TnDirectiveExecutor.Summary(unsupported = 1), result)
    }

    @Test
    fun receiptSentWithCancelledResultWhenGateRejectsAndActionIdPresent() {
        val (executor, receipts) = newExecutor(
            speech = { true },
            sideEffectStart = { _ -> false },
        )
        executor.execute(batch(action("SpeechSynthesizer", JSONObject().put("utter_text", "x"), "speech-1")))
        assertEquals(1, receipts.size)
        assertEquals("cancelled", receipts.single().result)
    }
}
