package vn.tn.assistant.auth

/** Chuẩn hóa mã kích hoạt trước khi gửi tới backend TN. */
internal object TnActivationCodePolicy {
    private val format = Regex("^[A-Z0-9][A-Z0-9_.:-]{0,127}$")

    fun normalize(value: String): String? {
        val code = value.trim().uppercase(java.util.Locale.ROOT)
        return code.takeIf { format.matches(it) }
    }
}
