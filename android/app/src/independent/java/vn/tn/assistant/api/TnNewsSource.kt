package vn.tn.assistant.api

import org.json.JSONObject
import java.net.URI

internal data class TnNewsSource(
    val id: String,
    val name: String,
    val url: String,
    val region: String,
    val category: String,
    val language: String,
) {
    companion object {
        fun parse(item: JSONObject?): TnNewsSource? {
            if (item == null) return null
            val id = item.optString("id").trim()
            val name = item.optString("name").trim()
            val url = item.optString("url").trim()
            if (id.isBlank() || name.isBlank() || !TnNewsSourcePolicy.isSafePublisherUrl(url)) return null
            return TnNewsSource(id, name, url, item.optString("region"), item.optString("category"), item.optString("language"))
        }
        fun parseList(response: JSONObject): List<TnNewsSource> {
            val items = response.optJSONArray("items") ?: return emptyList()
            return buildList { for (index in 0 until items.length().coerceAtMost(100)) parse(items.optJSONObject(index))?.let(::add) }
        }
    }
}

internal object TnNewsSourcePolicy {
    fun isSafePublisherUrl(value: String): Boolean {
        val uri = runCatching { URI(value) }.getOrNull() ?: return false
        return uri.scheme == "https" && !uri.host.isNullOrBlank() && uri.userInfo == null &&
            uri.query == null && uri.fragment == null && uri.path.orEmpty().let { it.isEmpty() || it == "/" }
    }
}
