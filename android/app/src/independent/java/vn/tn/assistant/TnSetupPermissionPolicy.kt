package vn.tn.assistant

import android.Manifest

/**
 * Runtime permission contract used by the original onboarding gate.
 *
 * The original PermissionController keeps this order stable and adds background
 * location only on Android 11/API 30 and later. The Activity filters this list
 * against the device's current grant state before requesting it.
 */
internal object TnSetupPermissionPolicy {
    const val permissionActionLabel = "CẤP QUYỀN"
    const val notificationAccessDeferralMessage =
        "Những tính năng có thể bị ảnh hưởng khi chưa được cấp quyền điều khiển gồm: " +
            "điều khiển nhạc, lời chào khởi động và cảnh báo giao thông.\n\n" +
            "Vui lòng cấp quyền cho ứng dụng để có trải nghiệm tốt nhất."

    fun primaryActionLabel(step: Int): String = when (step) {
        1, 2, 3 -> permissionActionLabel
        else -> "TIẾP TỤC"
    }

    /**
     * Permissions requested by the original onboarding foreground batch.
     * Android 11+ background location is requested separately, and Android 12
     * requires the fine and coarse location pair to be requested together.
     */
    fun foregroundPermissions(apiLevel: Int): List<String> = buildList {
        add(Manifest.permission.RECORD_AUDIO)
        if (apiLevel >= 31) {
            add(Manifest.permission.ACCESS_FINE_LOCATION)
            add(Manifest.permission.ACCESS_COARSE_LOCATION)
        } else {
            add(Manifest.permission.ACCESS_FINE_LOCATION)
        }
        add(Manifest.permission.READ_CONTACTS)
        add(Manifest.permission.CALL_PHONE)
        add(Manifest.permission.READ_PHONE_STATE)
    }

    fun locationPermissions(apiLevel: Int): List<String> = when {
        apiLevel >= 31 -> listOf(
            Manifest.permission.ACCESS_FINE_LOCATION,
            Manifest.permission.ACCESS_COARSE_LOCATION,
        )
        apiLevel >= 23 -> listOf(Manifest.permission.ACCESS_FINE_LOCATION)
        else -> emptyList()
    }

    fun backgroundPermissions(apiLevel: Int): List<String> = if (apiLevel >= 30) {
        listOf(Manifest.permission.ACCESS_BACKGROUND_LOCATION)
    } else {
        emptyList()
    }

    /** Retains the complete API-dependent contract for policy and migration tests. */
    fun requiredPermissions(apiLevel: Int): List<String> = buildList {
        addAll(foregroundPermissions(apiLevel))
        addAll(backgroundPermissions(apiLevel))
    }

    fun missingPermissions(
        required: List<String>,
        granted: Set<String>,
    ): List<String> = required.filterNot(granted::contains)

    /**
     * Filters the foreground batch without treating Android 12 approximate
     * location as a missing fine permission. When neither location mode is
     * granted, both permissions are returned together as required by Android.
     */
    fun missingForegroundPermissions(apiLevel: Int, granted: Set<String>): List<String> = buildList {
        if (Manifest.permission.RECORD_AUDIO !in granted) add(Manifest.permission.RECORD_AUDIO)
        if (!foregroundLocationGranted(apiLevel, granted)) addAll(locationPermissions(apiLevel))
        if (Manifest.permission.READ_CONTACTS !in granted) add(Manifest.permission.READ_CONTACTS)
        if (Manifest.permission.CALL_PHONE !in granted) add(Manifest.permission.CALL_PHONE)
        if (Manifest.permission.READ_PHONE_STATE !in granted) add(Manifest.permission.READ_PHONE_STATE)
    }

    fun foregroundLocationGranted(apiLevel: Int, granted: Set<String>): Boolean =
        if (apiLevel >= 31) {
            Manifest.permission.ACCESS_FINE_LOCATION in granted ||
                Manifest.permission.ACCESS_COARSE_LOCATION in granted
        } else {
            Manifest.permission.ACCESS_FINE_LOCATION in granted
        }

    fun requiredSetupPermissions(apiLevel: Int, backgroundLocationRequired: Boolean): List<String> =
        buildList {
            addAll(foregroundPermissions(apiLevel))
            if (backgroundLocationRequired) addAll(backgroundPermissions(apiLevel))
        }

    /**
     * Evaluates the complete setup gate without treating API 31 approximate
     * location as a missing fine grant.
     */
    fun allSetupPermissionsGranted(apiLevel: Int, granted: Set<String>): Boolean =
        missingForegroundPermissions(apiLevel, granted).isEmpty() &&
            backgroundPermissions(apiLevel).all(granted::contains)

    fun shouldRequestBackgroundLocation(
        apiLevel: Int,
        granted: Set<String>,
        backgroundLocationRequired: Boolean,
    ): Boolean = apiLevel >= 30 && backgroundLocationRequired &&
        foregroundLocationGranted(apiLevel, granted) &&
        Manifest.permission.ACCESS_BACKGROUND_LOCATION !in granted

    /** The original advances after Android finishes the batch, even if a group was denied. */
    fun shouldAdvanceAfterBatchCallback(
        operation: TnPermissionOperation?,
        currentOwner: Long,
        currentRevision: Long,
        activityValid: Boolean,
        callbackCompleted: Boolean,
    ): Boolean = callbackCompleted && TnPermissionCallbackPolicy.isCurrent(
        operation,
        currentOwner,
        currentRevision,
        activityValid,
    )

    /**
     * A permission is considered permanently denied only after this app has
     * actually requested that permission. Android reports false for both a
     * never-requested permission and a don't-ask-again denial.
     */
    fun permanentlyDeniedPermissions(
        missing: List<String>,
        requestedPermissions: Set<String>,
        rationale: (String) -> Boolean,
    ): List<String> = missing.filter { permission ->
        permission in requestedPermissions && !rationale(permission)
    }
}
