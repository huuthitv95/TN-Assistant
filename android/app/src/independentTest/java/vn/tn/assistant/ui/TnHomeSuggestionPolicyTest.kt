package vn.tn.assistant.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.random.Random

class TnHomeSuggestionPolicyTest {

    private val syntheticPool = listOf(
        TnHomeSuggestion("Mở nhạc", 1, "Mở nhạc"),
        TnHomeSuggestion("Tìm đường", 2, "Tìm đường đến địa điểm gần đây"),
        TnHomeSuggestion("Tin tức", 3, "Tin tức hôm nay"),
        TnHomeSuggestion("Thời tiết", 4, "Thời tiết hôm nay"),
        TnHomeSuggestion("Video", 5, "Mở video"),
    )

    @Test
    fun pickReturnsThreeDistinctTextsAndIconsFromPool() {
        val picked = TnHomeSuggestionPolicy.pick(syntheticPool, 3, Random(42))
        assertEquals(3, picked.size)
        assertEquals(3, picked.map { it.text }.toSet().size)
        assertEquals(3, picked.map { it.icon }.toSet().size)
        assertTrue(syntheticPool.containsAll(picked))
    }

    @Test
    fun pickIsDeterministicForSameSeed() {
        val first = TnHomeSuggestionPolicy.pick(syntheticPool, 3, Random(7))
        val second = TnHomeSuggestionPolicy.pick(syntheticPool, 3, Random(7))
        assertEquals(first, second)
    }

    @Test
    fun pickVariesBeyondOldFixedRotation() {
        val cyclicWindows = (0 until syntheticPool.size).map { offset ->
            (0 until 3).map { syntheticPool[(offset + it) % syntheticPool.size].text }.toSet()
        }.toSet()
        val results = (0 until 50).map { seed ->
            TnHomeSuggestionPolicy.pick(syntheticPool, 3, Random(seed))
        }
        val orderedResults = results.map { picked -> picked.map { it.text } }.toSet()
        assertTrue("expected more than 5 distinct ordered trios, got ${orderedResults.size}", orderedResults.size > 5)
        assertTrue(
            "expected at least one pick outside the old cyclic windows",
            results.any { picked -> picked.map { it.text }.toSet() !in cyclicWindows },
        )
    }

    @Test
    fun pickDeduplicatesByTextThenIcon() {
        val pool = listOf(
            TnHomeSuggestion("Mở nhạc", 1, "Mở nhạc"),
            TnHomeSuggestion("Mở nhạc", 2, "Mở nhạc"),
            TnHomeSuggestion("Mở nhạc Bolero", 1, "Mở nhạc Bolero"),
            TnHomeSuggestion("Tin tức", 3, "Tin tức hôm nay"),
            TnHomeSuggestion("Video", 4, "Mở video"),
        )
        val picked = TnHomeSuggestionPolicy.pick(pool, 3, Random(11))
        assertEquals(3, picked.size)
        assertEquals(3, picked.map { it.text }.toSet().size)
        assertEquals(3, picked.map { it.icon }.toSet().size)
    }

    @Test
    fun pickDegradesGracefullyForSmallAndEmptyPools() {
        val small = listOf(
            TnHomeSuggestion("Tin tức", 3, "Tin tức hôm nay"),
            TnHomeSuggestion("Tin tức", 3, "Tin tức hôm nay"),
        )
        assertEquals(1, TnHomeSuggestionPolicy.pick(small, 3, Random(3)).size)
        assertEquals(0, TnHomeSuggestionPolicy.pick(emptyList(), 3, Random(3)).size)
    }

    @Test
    fun fallbackPoolMatchesOriginalBuiltInGuidelines() {
        val pool = TnHomeSuggestionPolicy.fallbackPool()
        assertEquals(15, pool.size)
        assertEquals(
            listOf(
                "Mở bài Cỏ dại và hoa dành dành",
                "Mở nhạc của Lệ Quyên",
                "Mở nhạc Bolero",
                "Mở nhạc trẻ remix",
                "Mở video nhạc trẻ",
                "Mở video phim hoạt hình",
                "Mở video nhạc thiếu nhi",
                "Chỉ đường đến trạm xăng gần nhất",
                "Chỉ đường đến chợ Bến Thành",
                "Chỉ đường đến Hà Nội",
                "Thời tiết hôm nay thế nào?",
                "Hôm nay trời có mưa không?",
                "Nghe điểm tin hôm nay",
                "Nghe tin tức mới nhất",
                "Mở điểm báo hôm nay",
            ),
            pool.map { it.text },
        )
        assertTrue(pool.all { it.command == it.text })
        assertEquals(5, pool.map { it.icon }.toSet().size)
    }

    @Test
    fun pickFromFallbackPoolAlwaysShowsThreeDifferentIcons() {
        repeat(30) { seed ->
            val picked = TnHomeSuggestionPolicy.pick(TnHomeSuggestionPolicy.fallbackPool(), 3, Random(seed))
            assertEquals(3, picked.size)
            assertEquals(3, picked.map { it.icon }.toSet().size)
            assertEquals(3, picked.map { it.text }.toSet().size)
        }
    }
}
