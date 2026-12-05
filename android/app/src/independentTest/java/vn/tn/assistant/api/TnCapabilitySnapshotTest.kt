package vn.tn.assistant.api

import org.json.JSONObject
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TnCapabilitySnapshotTest {
    @Test
    fun parsesReadinessWithoutTreatingConfiguredAsReady() {
        val snapshot = TnCapabilitySnapshot.parse(JSONObject("""
            {"runtime_mode":"independent","revision":2,"generation":4,"items":[
              {"id":"asr","status":"READY","reason":"worker_ok","provider":"local"},
              {"id":"zalo","status":"CONFIGURED","reason":"gateway_unverified"},
              {"id":"traffic_violations","status":"BLOCKED","reason":"legal_free_api_required","external_dependency":true}
            ],"external_dependencies":["original_tts"]}
        """))
        assertTrue(snapshot.find("asr")!!.usable)
        assertFalse(snapshot.find("zalo")!!.usable)
        assertFalse(snapshot.find("traffic_violations")!!.usable)
        assertTrue(snapshot.find("traffic_violations")!!.externalDependency)
        assertTrue(snapshot.externalDependencies.contains("original_tts"))
    }
}
