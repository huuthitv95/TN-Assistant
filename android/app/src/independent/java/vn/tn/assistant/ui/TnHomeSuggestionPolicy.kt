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

    fun pick(
        pool: List<TnHomeSuggestion>,
        count: Int = 3,
        random: Random = Random.Default,
    ): List<TnHomeSuggestion> {
        if (pool.isEmpty() || count <= 0) return emptyList()
        return pool.shuffled(random)
            .distinctBy { it.text }
            .distinctBy { it.icon }
            .take(count)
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
