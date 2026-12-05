package vn.tn.assistant.api

import java.text.Normalizer
import java.util.Locale

/** Shared phrase policy for foreground and wake weather requests. */
internal object TnWeatherRequestPolicy {
    private val phrases = listOf("thoi tiet", "nhiet do", "troi hom nay", "du bao hom nay")

    fun isWeatherRequest(text: String): Boolean {
        val normalized = Normalizer.normalize(text.lowercase(Locale.ROOT), Normalizer.Form.NFD)
            .replace(Regex("\\p{M}+"), "")
            .replace('đ', 'd')
            .replace(Regex("[^a-z0-9]+"), " ")
            .trim()
        return phrases.any { normalized.contains(it) }
    }
}
