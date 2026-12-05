package vn.tn.assistant.api

import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException

/** Bounded client-side input for the authenticated saved-destination API. */
internal data class TnSavedAddressInput(
    val name: String,
    val address: String,
    val lat: Double? = null,
    val lon: Double? = null,
) {
    fun toJson(): JSONObject = JSONObject().put("name", name).put("address", address).apply {
        if (lat != null) put("lat", lat)
        if (lon != null) put("lon", lon)
    }
}

internal data class TnSavedAddress(
    val id: String,
    val name: String,
    val address: String,
    val lat: Double? = null,
    val lon: Double? = null,
    val createdAt: String? = null,
    val updatedAt: String? = null,
) {
    companion object {
        const val MAX_ITEMS = 20

        fun fromResponse(response: JSONObject): TnSavedAddress {
            val item = response.optJSONObject("item")
                ?: throw IOException("Máy chủ TN không trả địa chỉ đã lưu")
            return parse(item) ?: throw IOException("Địa chỉ đã lưu từ TN không hợp lệ")
        }

        fun parseList(response: JSONObject): List<TnSavedAddress> {
            val items = response.optJSONArray("items") ?: JSONArray()
            return buildList {
                for (index in 0 until items.length().coerceAtMost(MAX_ITEMS)) {
                    parse(items.optJSONObject(index))?.let(::add)
                }
            }
        }

        fun parse(item: JSONObject?): TnSavedAddress? {
            if (item == null) return null
            val id = item.optString("id").takeIf(TnSavedAddressPolicy::isValidId) ?: return null
            val name = item.optString("name").trim()
            val address = item.optString("address").trim()
            if (!TnSavedAddressPolicy.validText(name, 1, TnSavedAddressPolicy.MAX_NAME_CHARS) ||
                !TnSavedAddressPolicy.validText(address, 3, TnSavedAddressPolicy.MAX_ADDRESS_CHARS)) return null

            val lat = optionalCoordinate(item, "lat", -90.0, 90.0)
            val lon = optionalCoordinate(item, "lon", -180.0, 180.0)
            if ((item.has("lat") && !item.isNull("lat") && lat == null) ||
                (item.has("lon") && !item.isNull("lon") && lon == null) ||
                (lat == null) != (lon == null)) return null
            return TnSavedAddress(
                id = id,
                name = name,
                address = address,
                lat = lat,
                lon = lon,
                createdAt = item.optString("created_at").takeIf(String::isNotBlank),
                updatedAt = item.optString("updated_at").takeIf(String::isNotBlank),
            )
        }

        private fun optionalCoordinate(item: JSONObject, key: String, minimum: Double, maximum: Double): Double? {
            if (!item.has(key) || item.isNull(key)) return null
            val value = item.optDouble(key, Double.NaN)
            return value.takeIf { it.isFinite() && it in minimum..maximum }
        }
    }
}

/** The UI validates before POST; the server remains authoritative for entitlement and limits. */
internal object TnSavedAddressPolicy {
    const val MAX_NAME_CHARS = 40
    const val MAX_ADDRESS_CHARS = 500
    const val MAX_COORDINATE_CHARS = 32
    private const val ADDRESS_ID_LENGTH = 48

    fun input(name: String, address: String, latText: String, lonText: String): TnSavedAddressInput {
        val normalizedName = name.trim()
        val normalizedAddress = address.trim()
        val normalizedLat = latText.trim()
        val normalizedLon = lonText.trim()
        validate(normalizedName, normalizedAddress, normalizedLat, normalizedLon)?.let { throw IllegalArgumentException(it) }
        val lat = normalizedLat.takeIf(String::isNotBlank)?.toDouble()
        val lon = normalizedLon.takeIf(String::isNotBlank)?.toDouble()
        return TnSavedAddressInput(normalizedName, normalizedAddress, lat, lon)
    }

    fun validate(name: String, address: String, latText: String, lonText: String): String? {
        val normalizedName = name.trim()
        val normalizedAddress = address.trim()
        val normalizedLat = latText.trim()
        val normalizedLon = lonText.trim()
        if (!validText(normalizedName, 1, MAX_NAME_CHARS)) {
            return "Tên gợi nhớ phải có từ 1 đến 40 ký tự."
        }
        if (!validText(normalizedAddress, 3, MAX_ADDRESS_CHARS)) {
            return "Địa chỉ phải có từ 3 đến 500 ký tự."
        }
        if (normalizedLat.isBlank() != normalizedLon.isBlank()) {
            return "Tọa độ phải nhập đồng thời vĩ độ và kinh độ."
        }
        if (normalizedLat.isBlank()) return null
        val lat = parseCoordinate(normalizedLat, -90.0, 90.0)
        if (lat == null) return "Vĩ độ phải là số từ -90 đến 90."
        val lon = parseCoordinate(normalizedLon, -180.0, 180.0)
        if (lon == null) return "Kinh độ phải là số từ -180 đến 180."
        return if (lat.isFinite() && lon.isFinite()) null else "Tọa độ không hợp lệ."
    }

    internal fun validText(value: String, minimum: Int, maximum: Int): Boolean =
        value.isNotBlank() && value.codePointCount(0, value.length) in minimum..maximum && !value.contains('\u0000')

    internal fun isValidId(value: String): Boolean =
        value.length == ADDRESS_ID_LENGTH && value.all { it in '0'..'9' || it in 'a'..'f' }

    private fun parseCoordinate(value: String, minimum: Double, maximum: Double): Double? {
        if (value.length > MAX_COORDINATE_CHARS) return null
        val parsed = value.toDoubleOrNull() ?: return null
        return parsed.takeIf { it.isFinite() && it in minimum..maximum }
    }
}
