package vn.tn.assistant.actions

/** Chính sách URL audio duy nhất mà PlayerPodcast được phép tiêu thụ. */
internal object TnManagedPodcastLink {
    private val id = Regex("[0-9a-f]{48}")

    fun isValidPath(path: String): Boolean {
        if (path.contains('?') || path.contains('#')) return false
        val parts = path.removePrefix("/v1/news/managed/").split('/')
        return path.startsWith("/v1/news/managed/") &&
            parts.size == 2 && id.matches(parts[0]) && parts[1] == "audio"
    }
}
