package vn.tn.assistant.api

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TnNewsSourceTest {
    @Test
    fun acceptsHttpsPublisherHomepagesOnly() {
        assertTrue(TnNewsSourcePolicy.isSafePublisherUrl("https://vnexpress.net"))
        assertTrue(!TnNewsSourcePolicy.isSafePublisherUrl("http://vnexpress.net"))
        assertTrue(!TnNewsSourcePolicy.isSafePublisherUrl("https://vnexpress.net/?redirect=evil"))
        assertTrue(!TnNewsSourcePolicy.isSafePublisherUrl("https://user:pass@vnexpress.net"))
    }

    @Test
    fun parsesBoundedSource() {
        val source = TnNewsSource.parse(JSONObject()
            .put("id", "vnexpress").put("name", "VnExpress")
            .put("url", "https://vnexpress.net").put("region", "Việt Nam")
            .put("category", "Tin tức").put("language", "vi"))
        assertEquals("VnExpress", source?.name)
        assertNull(TnNewsSource.parse(JSONObject().put("id", "bad").put("name", "Bad").put("url", "http://bad.test")))
    }
}
