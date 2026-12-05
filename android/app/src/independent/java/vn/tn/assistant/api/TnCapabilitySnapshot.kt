package vn.tn.assistant.api

import org.json.JSONObject

/** Server-owned capability/readiness snapshot; configured is not readiness. */
internal data class TnCapability(
    val id: String,
    val status: String,
    val reason: String,
    val provider: String?,
    val externalDependency: Boolean,
) {
    val usable: Boolean
        get() = status == "AVAILABLE" || status == "READY"
}

internal data class TnCapabilitySnapshot(
    val runtimeMode: String,
    val revision: Int,
    val generation: Int,
    val items: List<TnCapability>,
    val externalDependencies: List<String>,
) {
    fun find(id: String): TnCapability? = items.firstOrNull { it.id == id }

    companion object {
        fun parse(response: JSONObject): TnCapabilitySnapshot {
            val items = response.optJSONArray("items")
            val parsed = buildList {
                if (items != null) for (index in 0 until items.length()) {
                    val item = items.optJSONObject(index) ?: continue
                    val id = item.optString("id").trim()
                    if (id.isBlank()) continue
                    add(TnCapability(
                        id = id,
                        status = item.optString("status", "UNKNOWN").uppercase(),
                        reason = item.optString("reason").take(240),
                        provider = item.optString("provider").takeIf { it.isNotBlank() },
                        externalDependency = item.optBoolean("external_dependency", false),
                    ))
                }
            }
            val dependencies = response.optJSONArray("external_dependencies")?.let { array ->
                buildList { for (index in 0 until array.length()) array.optString(index).takeIf { it.isNotBlank() }?.let(::add) }
            } ?: emptyList()
            return TnCapabilitySnapshot(
                runtimeMode = response.optString("runtime_mode"),
                revision = response.optInt("revision", 0),
                generation = response.optInt("generation", 0),
                items = parsed,
                externalDependencies = dependencies,
            )
        }
    }
}
