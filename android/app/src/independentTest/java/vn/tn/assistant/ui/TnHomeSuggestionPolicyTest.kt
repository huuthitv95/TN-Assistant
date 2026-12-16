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

    @Test
    fun everyIconGroupIsEquallyLikelyOnTheBuiltInPool() {
        // The previous shuffle-then-dedupe draw let music appear ~90% and
        // weather ~45%; a per-group draw must keep all five groups near 60%.
        val pool = TnHomeSuggestionPolicy.fallbackPool()
        val groups = pool.map { it.icon }.toSet()
        val counts = mutableMapOf<Int, Int>()
        val draws = 2000
        repeat(draws) { seed ->
            TnHomeSuggestionPolicy.pick(pool, 3, Random(seed)).forEach { counts.merge(it.icon, 1, Int::plus) }
        }
        groups.forEach { icon ->
            val share = (counts[icon] ?: 0).toDouble() / draws
            assertTrue("group $icon share $share outside 0.55..0.65", share in 0.55..0.65)
        }
    }

    @Test
    fun consecutivePicksShareAtMostOneSuggestion() {
        val pool = TnHomeSuggestionPolicy.fallbackPool()
        var previous = TnHomeSuggestionPolicy.pick(pool, 3, Random(1))
        repeat(100) { seed ->
            val next = TnHomeSuggestionPolicy.pick(pool, 3, Random(seed + 2), previous = previous)
            val overlap = next.count { item -> previous.any { it.text == item.text } }
            assertTrue("seed $seed repeated $overlap suggestions", overlap <= 1)
            previous = next
        }
    }

    @Test
    fun twoItemRequestNeverRepeatsBothPreviousItems() {
        val pool = TnHomeSuggestionPolicy.fallbackPool()
        val previous = TnHomeSuggestionPolicy.pick(pool, 2, Random(5))
        repeat(50) { seed ->
            val next = TnHomeSuggestionPolicy.pick(pool, 2, Random(seed), previous = previous)
            assertEquals(2, next.size)
            assertTrue(next.count { item -> previous.any { it.text == item.text } } <= 1)
        }
    }

    @Test
    fun offsetLikeGeneratedIconIdsStillDeduplicate() {
        // Icons are resource ids in production but plain ints in tests; both
        // paths must group by the icon value without assuming drawable names.
        val pool = listOf(
            TnHomeSuggestion("A", 0, "A"), TnHomeSuggestion("B", 0, "B"),
            TnHomeSuggestion("C", 1, "C"), TnHomeSuggestion("D", 1, "D"),
            TnHomeSuggestion("E", 2, "E"),
        )
        repeat(20) { seed ->
            val picked = TnHomeSuggestionPolicy.pick(pool, 3, Random(seed))
            assertEquals(3, picked.size)
            assertEquals(3, picked.map { it.icon }.toSet().size)
        }
    }
}
