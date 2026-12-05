package vn.tn.assistant.api

import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import org.json.JSONObject
import java.text.NumberFormat
import java.util.Locale

/**
 * Client-side guardrails for the customer-facing Premium sandbox journey.
 *
 * This class deliberately does not infer or grant Premium. The backend remains
 * authoritative for products, order state, entitlements, and /v1/me.
 */
internal object TnPremiumPaymentPolicy {
    private val sandboxStatuses = setOf("pending", "paid", "failed", "cancelled")
    private val sandboxMutationStatuses = setOf("paid", "failed", "cancelled")

    data class OrderSession(val ownerGeneration: Long, val orderId: String)

    fun normalizeStatus(value: String?): String? = value?.trim()?.lowercase(Locale.US)
        ?.takeIf { it in sandboxStatuses }

    fun isSandboxMutationStatus(value: String?): Boolean =
        value?.trim()?.lowercase(Locale.US) in sandboxMutationStatuses

    fun isValidProductId(value: String): Boolean = value.matches(IDENTIFIER)

    fun isValidOrderId(value: String): Boolean =
        value.length in 1..128 && value.matches(IDENTIFIER)

    fun isSandboxOrder(order: JSONObject, expectedId: String? = null): Boolean {
        val id = order.optString("id").trim()
        return order.optBoolean("sandbox", false) &&
            isValidOrderId(id) &&
            (expectedId == null || id == expectedId) &&
            normalizeStatus(order.optString("status")) != null
    }

    /**
     * Accept only the backend's same-origin sandbox checkout path. HTTPS is
     * required outside the explicitly supported local Android debug hosts.
     */
    fun validatedCheckoutUrl(
        baseValue: String,
        candidate: String?,
        expectedOrderId: String? = null,
    ): HttpUrl? {
        val base = baseValue.toHttpUrlOrNull() ?: return null
        if (!validTransport(base, base)) return null
        val target = candidate?.trim()?.takeIf { it.isNotEmpty() }?.let(base::resolve) ?: return null
        if (!validTransport(base, target)) return null
        if (target.host != base.host || target.port != base.port || target.scheme != base.scheme) return null
        if (target.username.isNotEmpty() || target.password.isNotEmpty() || target.query != null || target.fragment != null) return null
        val segments = target.pathSegments
        if (segments.size != 3 || segments[0] != "sandbox" || segments[1] != "checkout" ||
            !isValidOrderId(segments[2])) return null
        if (expectedOrderId != null && (!isValidOrderId(expectedOrderId) || segments[2] != expectedOrderId)) return null
        return target
    }

    fun owns(session: OrderSession, currentGeneration: Long, active: OrderSession?): Boolean =
        active == session && session.ownerGeneration == currentGeneration && isValidOrderId(session.orderId)

    fun formatAmount(amount: Long, currency: String): String {
        val formatted = NumberFormat.getIntegerInstance(Locale("vi", "VN")).format(amount)
        return if (currency.isBlank()) formatted else "$formatted ${currency.trim()}"
    }

    fun statusLabel(status: String?): String = when (normalizeStatus(status)) {
        "pending" -> "Đang chờ (SANDBOX)"
        "paid" -> "Đã đánh dấu paid (SANDBOX)"
        "failed" -> "Thất bại (SANDBOX)"
        "cancelled" -> "Đã hủy (SANDBOX)"
        else -> "Không xác định"
    }

    private fun validTransport(base: HttpUrl, target: HttpUrl): Boolean {
        val localDebug = isLocalDebugHost(base.host) && isLocalDebugHost(target.host)
        return target.scheme == "https" || (target.scheme == "http" && localDebug)
    }

    private fun isLocalDebugHost(host: String): Boolean = host == "127.0.0.1" ||
        host == "localhost" || host == "10.0.2.2" || host == "::1"

    private val IDENTIFIER = Regex("[A-Za-z0-9][A-Za-z0-9._-]{0,127}")
}
