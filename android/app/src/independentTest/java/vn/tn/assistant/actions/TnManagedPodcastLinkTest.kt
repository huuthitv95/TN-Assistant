package vn.tn.assistant.actions

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TnManagedPodcastLinkTest {
    private val id = "a".repeat(48)

    @Test
    fun acceptsOnlyTheManagedAudioPath() {
        assertTrue(TnManagedPodcastLink.isValidPath("/v1/news/managed/$id/audio"))
    }

    @Test
    fun rejectsOtherResourcesAndUrlDecorations() {
        assertFalse(TnManagedPodcastLink.isValidPath("/v1/news/managed/$id/play"))
        assertFalse(TnManagedPodcastLink.isValidPath("/v1/news/managed/${id.uppercase()}/audio"))
        assertFalse(TnManagedPodcastLink.isValidPath("/v1/news/managed/$id/audio?redirect=https://evil.example"))
        assertFalse(TnManagedPodcastLink.isValidPath("https://evil.example/v1/news/managed/$id/audio"))
    }

    @Test
    fun rejectsMalformedIdsAndPathTraversal() {
        assertFalse(TnManagedPodcastLink.isValidPath("/v1/news/managed/${id.dropLast(1)}/audio"))
        assertFalse(TnManagedPodcastLink.isValidPath("/v1/news/managed/${"../" + id}/audio"))
        assertFalse(TnManagedPodcastLink.isValidPath("/v1/news/managed/$id/audio/extra"))
    }
}
