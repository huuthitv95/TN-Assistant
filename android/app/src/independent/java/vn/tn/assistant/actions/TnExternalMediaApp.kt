package vn.tn.assistant.actions

import android.app.SearchManager
import android.content.Context
import android.content.Intent
import android.provider.MediaStore
import org.json.JSONObject

/**
 * PlayMusicApp/PlayRadioApp/PlayTVApp arrive from the server without a TN
 * catalogue, provider account or channel/deeplink contract. When the request
 * names content, TN hands it to the selected app through the platform's own
 * play-from-search contract; otherwise, or when the app does not accept it, TN
 * only opens the app. The receipt stays honest: success means one intent was
 * started, never that the requested song, station or channel is playing.
 */
internal object TnExternalMediaApp {
    private const val ORIGINAL_APP_PACKAGE = "ai.zalo.kiki.car"
    private const val PREFS = "tn-session-v1"
    private val validPackage = Regex("^[A-Za-z][A-Za-z0-9_]*(?:\\.[A-Za-z][A-Za-z0-9_]*)+$")
    private val kinds = mapOf("PlayMusicApp" to "music", "PlayRadioApp" to "radio", "PlayTVApp" to "tv")

    // Only the account setting TN itself writes for this directive is read;
    // nothing is inferred from installed apps, the source app or the query.
    fun preferenceKey(type: String): String? = kinds[type]?.let { "${it}_package" }

    /** Settings store a package name only; anything else is ignored, never guessed. */
    fun normalizePackage(value: String?): String? {
        val packageName = value?.trim().orEmpty()
        if (!validPackage.matches(packageName) || packageName == ORIGINAL_APP_PACKAGE) return null
        return packageName
    }

    fun execute(
        context: Context,
        type: String,
        payload: JSONObject,
        details: JSONObject,
        launch: (Intent) -> Boolean,
    ): String {
        val kind = kinds[type] ?: return outcome(details, "unsupported", "media_app_type_unknown")
        val key = "${kind}_package"
        details.put("media_app_kind", kind).put("media_app_setting", key)
            // The query is user content; receipts record only that one was sent.
            .put("query_present", payload.optString("query").isNotBlank())
        val selected = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString(key, null)
        if (selected.isNullOrBlank()) return outcome(details, "failed", "media_app_not_configured")
        val packageName = normalizePackage(selected)
            ?: return outcome(details, "failed", "media_app_invalid_package")
        if (packageName == context.packageName) return outcome(details, "failed", "media_app_invalid_package")
        details.put("media_app_package", packageName)
        val query = payload.optString("query").trim()
        // Exactly one intent is chosen and dispatched. A play-from-search intent
        // carries the request to apps that understand it; the launcher intent is
        // the only fallback and cannot pretend the content was selected.
        val search = if (query.isNotEmpty()) searchIntent(context, packageName, query, payload) else null
        val intent = search ?: (context.packageManager.getLaunchIntentForPackage(packageName)
            ?: return outcome(details, "failed", "media_app_unavailable"))
        details.put("media_dispatch", if (search != null) "play_from_search" else "launcher")
        if (!launch(intent)) return outcome(details, "failed", "media_app_launch_refused")
        if (query.isNotEmpty() && search != null) details.put("query_sent", true)
        // Dispatch only: the target app owns playback, so the user is asked to
        // check it rather than being told the requested content is playing.
        details.put("completion_verified", false).put("interaction_required", true)
        return outcome(details, "success", "media_app_opened", started = true)
    }

    /**
     * The platform contract for "play this": `MEDIA_PLAY_FROM_SEARCH` with the
     * spoken query plus the structured media extras players read in
     * `onPlayFromSearch`. Returns null when the selected app does not accept it,
     * so the caller falls back to the plain launcher intent.
     */
    private fun searchIntent(context: Context, packageName: String, query: String, payload: JSONObject): Intent? {
        val title = payload.optString("song").trim().ifEmpty { query }
        val artist = payload.optString("artist").trim()
        val album = payload.optString("album").trim()
        val intent = Intent(MediaStore.INTENT_ACTION_MEDIA_PLAY_FROM_SEARCH)
            .setPackage(packageName)
            .putExtra(SearchManager.QUERY, query)
            .putExtra(MediaStore.EXTRA_MEDIA_FOCUS, MediaStore.Audio.Media.ENTRY_CONTENT_TYPE)
            .putExtra(MediaStore.EXTRA_MEDIA_TITLE, title)
        if (artist.isNotEmpty()) intent.putExtra(MediaStore.EXTRA_MEDIA_ARTIST, artist)
        if (album.isNotEmpty()) intent.putExtra(MediaStore.EXTRA_MEDIA_ALBUM, album)
        return intent.takeIf { it.resolveActivity(context.packageManager) != null }
    }

    private fun outcome(details: JSONObject, result: String, reason: String, started: Boolean = false): String {
        details.put("reason", reason).put("intent_started", started)
        return result
    }
}
