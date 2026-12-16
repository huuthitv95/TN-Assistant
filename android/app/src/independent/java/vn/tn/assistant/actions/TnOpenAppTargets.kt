package vn.tn.assistant.actions

/**
 * Packages the OpenApp directive may launch, shared by the foreground activity
 * and the wake service. It must stay equal to the packages the backend router
 * and AI tools can emit (` tn_commands.go` aliases and `validatedAITool`), so a
 * spoken app request is never dispatched to a package the client silently
 * refuses.
 */
internal object TnOpenAppTargets {
    val allowed: Set<String> = setOf(
        "com.google.android.apps.maps",
        "com.google.android.youtube",
        "com.spotify.music",
        "com.android.chrome",
        "vn.vtv.vtvgo",
        "mytvnet.mobileb2c",
    )
}
