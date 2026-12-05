package vn.tn.assistant.api

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TnWeatherRequestPolicyTest {
    @Test
    fun recognizesForegroundAndWakeWeatherPhrases() {
        listOf("thời tiết", "nhiệt độ hiện tại", "trời hôm nay", "dự báo hôm nay ở Hà Nội").forEach {
            assertTrue(it, TnWeatherRequestPolicy.isWeatherRequest(it))
        }
    }

    @Test
    fun doesNotTreatUnrelatedCommandsAsWeather() {
        assertFalse(TnWeatherRequestPolicy.isWeatherRequest("mở bản đồ đến Hà Nội"))
        assertFalse(TnWeatherRequestPolicy.isWeatherRequest("đọc bản tin hôm nay"))
    }
}
