package vn.tn.assistant.audio.tn

import java.text.Normalizer
import java.util.Locale

/** Prefix recognition only; a phrase mentioned later in a sentence is not a wake. */
internal object WakePhrase {
    private val prefixes = setOf("xin chao ti en", "xin chao te no", "xin chao tn", "xin chao t n")
    // The small acoustic model can emit "ti eng" for the public "ti en" form,
    // and may drop the leading "xin" syllable at slower speech rates. Both
    // variants are accepted only after the local decoder has already confirmed
    // a wake; typed/manual activation continues to require a public prefix.
    private val acousticPrefixes = prefixes + "xin chao ti eng" + "chao ti eng" + "chao te no"
    // Use words present in the small Vietnamese acoustic model; nơ/nở normalize to nờ.
    val recognitionGrammar = listOf(
        "xin chào ti en", "xin chào ti eng", "xin chào tê nơ", "xin chào tê nở", "[unk]",
        "ti en", "tê nơ", "ti en ơi", "tê nơ ơi", "tôi vừa nói", "có tôi",
        "xin chào", "xin chào mọi người", "chào bạn", "cảm ơn", "tạm biệt",
        "tên của bạn là gì", "bạn tên gì", "tôi tên",
        "kiki ơi", "ki ki ơi", "trời ơi", "em ơi", "anh ơi", "bạn ơi", "chị ơi", "ơi",
        "hôm nay trời đẹp quá", "hôm nay trời mưa", "thời tiết hôm nay", "ngày mai", "bây giờ",
        "mở bản đồ", "mở nhạc", "mở video", "dừng nhạc", "tăng âm lượng", "giảm âm lượng",
        "dẫn đường", "gọi điện", "hà nội", "đà nẵng", "sài gòn", "thành phố hồ chí minh",
        "không", "một", "hai", "ba", "bốn", "năm", "sáu", "bảy", "tám", "mười",
    )

    fun normalize(value: String): String = Normalizer.normalize(value.lowercase(Locale.ROOT), Normalizer.Form.NFD)
        .replace(Regex("\\p{M}+"), "")
        .replace('đ', 'd')
        .replace(Regex("[^a-z0-9]+"), " ")
        .trim()

    fun matches(value: String): Boolean {
        val text = normalize(value)
        return prefixes.any { text == it || text.startsWith("$it ") }
    }

    // "eng" is a phonetic spelling in the bundled Vosk dictionary. Only the
    // local decoder uses it; typed and cloud transcripts still use the public phrase.
    fun matchesAcoustic(value: String): Boolean {
        val text = normalize(value)
        return acousticPrefixes.any { text == it || text.startsWith("$it ") }
    }

    /**
     * Applies authority ordering to one streaming decoder observation.
     *
     * A completed Vosk result is authoritative for the current block. On an
     * endpoint, a nonblank final result is also authoritative and must agree
     * with a completed result when both are present; an empty final result is
     * not a contradiction because Vosk may already have returned the segment
     * through result. Partial text is diagnostic-only and never admits a wake.
     */
    fun decideAcoustic(
        completeReturned: Boolean,
        completeText: String,
        finalText: String,
        partialText: String,
        ended: Boolean,
    ): Boolean {
        if (completeReturned) {
            if (completeText.isBlank() || !matchesAcoustic(completeText)) return false
            return !ended || finalText.isBlank() || matchesAcoustic(finalText)
        }
        // Without a completed result, only an endpoint final result can be
        // authoritative. A partial is deliberately ignored in every state.
        return ended && finalText.isNotBlank() && matchesAcoustic(finalText)
    }

    fun strip(value: String, acousticOnly: Boolean = false): String {
        val accepted = if (acousticOnly) acousticPrefixes else prefixes
        val words = Regex("[\\p{L}\\p{N}]+").findAll(value).toList()
        for (count in 1..minOf(words.size, 6)) {
            val ending = words[count - 1].range.last + 1
            if (normalize(value.substring(0, ending)) in accepted) {
                return value.substring(ending).trim(' ', ',', '.', '!', '?', ':')
            }
        }
        return value
    }

    /** A visible microphone tap is already activation; a wake prefix is optional. */
    fun commandFromMicrophoneTap(value: String): String = strip(value).trim()

    /**
     * Applies a transcript returned after the local decoder has already admitted
     * a wake. The acoustic-only spelling is safe here because the admission
     * decision is local; it is still rejected by typed/manual activation.
     */
    fun commandAfterConfirmedWake(value: String): String? =
        if (matchesAcoustic(value)) strip(value, acousticOnly = true) else null
}
