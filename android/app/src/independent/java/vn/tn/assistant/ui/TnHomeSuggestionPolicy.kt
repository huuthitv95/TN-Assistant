package vn.tn.assistant.ui

import vn.tn.assistant.R
import kotlin.random.Random

/**
 * Pure picker for the three Home suggestion chips.
 *
 * Mirrors the original app's guideline selection (s0/c.getGuidelines):
 * shuffle the pool, drop duplicate display texts, drop duplicate icons,
 * then take the first [count]. Unlike the previous TN implementation this
 * never persists an offset and never rotates a fixed window, so every new
 * Home surface shows a freshly shuffled trio while the trio stays stable
 * for that surface's lifetime.
 */
object TnHomeSuggestionPolicy {

    // A shuffled-then-deduplicated draw let whichever icon group held the most
    // entries win almost every time (music 90% vs weather 45% on the built-in
    // pool) and repeated two of three groups between consecutive draws 61% of
    // the time. Drawing one entry per shuffled group keeps every group equally
    // likely, and retrying against [previous] keeps successive Home surfaces
    // visibly different.
    private const val MAX_ATTEMPTS = 8

    fun pick(
        pool: List<TnHomeSuggestion>,
        count: Int = 3,
        random: Random = Random.Default,
        previous: List<TnHomeSuggestion> = emptyList(),
    ): List<TnHomeSuggestion> {
        if (pool.isEmpty() || count <= 0) return emptyList()
        val candidates = pool.distinctBy { it.text }
        repeat(MAX_ATTEMPTS) {
            val picked = onePerGroup(candidates, count, random)
            val overlap = picked.count { item -> previous.any { it.text == item.text } }
            if (previous.isEmpty() || overlap <= if (count > 1) 1 else 0) return picked
        }
        return onePerGroup(candidates, count, random)
    }

    private fun onePerGroup(pool: List<TnHomeSuggestion>, count: Int, random: Random): List<TnHomeSuggestion> {
        val byIcon = pool.groupBy { it.icon }
        val picked = byIcon.keys.shuffled(random).take(count)
            .map { icon -> byIcon.getValue(icon).random(random) }
        // Fewer icon groups than requested: fill with unseen texts rather than
        // returning a short list when the pool still has content.
        if (picked.size < count) {
            val seen = picked.map { it.text }.toSet()
            return picked + pool.filter { it.text !in seen }.shuffled(random).take(count - picked.size)
        }
        return picked
    }

    /**
     * Built-in fallback pool used when no server guideline cache exists:
     * the original app's 15 built-in guidelines (value == label == spoken
     * command), with TN suggestion drawables mapped by category. Weather
     * uses a TN weather glyph adapted from the original ic_weather.
     */
    fun fallbackPool(): List<TnHomeSuggestion> = listOf(
        TnHomeSuggestion("Mở bài Cỏ dại và hoa dành dành", R.drawable.tn_home_suggestion_music, "Mở bài Cỏ dại và hoa dành dành"),
        TnHomeSuggestion("Mở nhạc của Lệ Quyên", R.drawable.tn_home_suggestion_music, "Mở nhạc của Lệ Quyên"),
        TnHomeSuggestion("Mở nhạc Bolero", R.drawable.tn_home_suggestion_music, "Mở nhạc Bolero"),
        TnHomeSuggestion("Mở nhạc trẻ remix", R.drawable.tn_home_suggestion_music, "Mở nhạc trẻ remix"),
        TnHomeSuggestion("Mở video nhạc trẻ", R.drawable.tn_home_suggestion_video, "Mở video nhạc trẻ"),
        TnHomeSuggestion("Mở video phim hoạt hình", R.drawable.tn_home_suggestion_video, "Mở video phim hoạt hình"),
        TnHomeSuggestion("Mở video nhạc thiếu nhi", R.drawable.tn_home_suggestion_video, "Mở video nhạc thiếu nhi"),
        TnHomeSuggestion("Chỉ đường đến trạm xăng gần nhất", R.drawable.tn_home_suggestion_navigate, "Chỉ đường đến trạm xăng gần nhất"),
        TnHomeSuggestion("Chỉ đường đến chợ Bến Thành", R.drawable.tn_home_suggestion_navigate, "Chỉ đường đến chợ Bến Thành"),
        TnHomeSuggestion("Chỉ đường đến Hà Nội", R.drawable.tn_home_suggestion_navigate, "Chỉ đường đến Hà Nội"),
        TnHomeSuggestion("Thời tiết hôm nay thế nào?", R.drawable.tn_home_suggestion_weather, "Thời tiết hôm nay thế nào?"),
        TnHomeSuggestion("Hôm nay trời có mưa không?", R.drawable.tn_home_suggestion_weather, "Hôm nay trời có mưa không?"),
        TnHomeSuggestion("Nghe điểm tin hôm nay", R.drawable.tn_home_suggestion_news, "Nghe điểm tin hôm nay"),
        TnHomeSuggestion("Nghe tin tức mới nhất", R.drawable.tn_home_suggestion_news, "Nghe tin tức mới nhất"),
        TnHomeSuggestion("Mở điểm báo hôm nay", R.drawable.tn_home_suggestion_news, "Mở điểm báo hôm nay"),
    )
}
