package vn.tn.assistant.api

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class TnSavedAddressTest {
    @Test
    fun validatesBoundedAddressInputAndOptionalCoordinatePair() {
        val input = TnSavedAddressPolicy.input("  Nhà  ", "  25 Đường Hoa  ", "10.77", "106.69")
        assertEquals("Nhà", input.name)
        assertEquals(10.77, input.lat!!, 0.0001)
        assertEquals(106.69, input.lon!!, 0.0001)
        assertNull(TnSavedAddressPolicy.validate("Nhà", "25 Đường Hoa", "", ""))
        assertTrue(TnSavedAddressPolicy.validate("Nhà", "25 Đường Hoa", "10", "")!!.contains("đồng thời"))
        assertThrows(IllegalArgumentException::class.java) {
            TnSavedAddressPolicy.input("Nhà", "25 Đường Hoa", "91", "106")
        }
        assertFalse(TnSavedAddressPolicy.isValidId("../" + "a".repeat(45)))
        assertTrue(TnSavedAddressPolicy.isValidId("f".repeat(48)))
        assertTrue(TnSavedAddressPolicy.validate("a".repeat(41), "25 Đường Hoa", "", "")!!.contains("40"))
        assertTrue(TnSavedAddressPolicy.validate("Nhà", "25 Đường Hoa", "1".repeat(33), "106")!!.contains("Vĩ độ"))
    }

    @Test
    fun parsesOnlyBoundedServerItems() {
        val validID = "a".repeat(48)
        val response = JSONObject().put("items", org.json.JSONArray()
            .put(JSONObject().put("id", validID).put("name", "Nhà").put("address", "25 Đường Hoa")
                .put("lat", 10.77).put("lon", 106.69))
            .put(JSONObject().put("id", "bad").put("name", "x").put("address", "y")))
        val items = TnSavedAddress.parseList(response)
        assertEquals(1, items.size)
        assertEquals(validID, items.single().id)
    }

    @Test
    fun mapsAddressServiceFailuresToSafeUserMessages() {
        assertTrue(TnServiceFailure.knownMessage("ADDRESS_BOOK_FULL")!!.contains("20"))
        assertTrue(TnServiceFailure.knownMessage("ADDRESS_NAME_EXISTS")!!.contains("Tên địa chỉ"))
        assertTrue(TnServiceFailure.knownMessage("INVALID_COORDINATES")!!.contains("tọa độ"))
        assertTrue(TnServiceFailure.knownMessage("ADDRESS_NOT_FOUND")!!.contains("Không tìm thấy"))
    }
}
