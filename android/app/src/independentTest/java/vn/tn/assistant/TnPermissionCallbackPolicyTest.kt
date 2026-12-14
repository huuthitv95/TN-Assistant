package vn.tn.assistant

import android.Manifest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TnPermissionCallbackPolicyTest {
    @Test
    fun originalSetupPermissionOrderIncludesAllApi28RuntimePermissions() {
        assertEquals(
            listOf(
                Manifest.permission.RECORD_AUDIO,
                Manifest.permission.ACCESS_FINE_LOCATION,
                Manifest.permission.READ_CONTACTS,
                Manifest.permission.CALL_PHONE,
                Manifest.permission.READ_PHONE_STATE,
            ),
            TnSetupPermissionPolicy.requiredPermissions(apiLevel = 28),
        )
    }

    @Test
    fun originalSetupPermissionOrderAddsBackgroundLocationOnApi30AndAbove() {
        assertEquals(
            listOf(
                Manifest.permission.RECORD_AUDIO,
                Manifest.permission.ACCESS_FINE_LOCATION,
                Manifest.permission.READ_CONTACTS,
                Manifest.permission.CALL_PHONE,
                Manifest.permission.READ_PHONE_STATE,
            ),
            TnSetupPermissionPolicy.foregroundPermissions(apiLevel = 30),
        )
        assertEquals(
            listOf(Manifest.permission.ACCESS_BACKGROUND_LOCATION),
            TnSetupPermissionPolicy.backgroundPermissions(apiLevel = 30),
        )
    }

    @Test
    fun api31ForegroundLocationRequestsFineAndCoarseTogether() {
        assertEquals(
            listOf(
                Manifest.permission.ACCESS_FINE_LOCATION,
                Manifest.permission.ACCESS_COARSE_LOCATION,
            ),
            TnSetupPermissionPolicy.locationPermissions(apiLevel = 31),
        )
    }

    @Test
    fun api30ForegroundLocationIsSeparateFromBackgroundLocation() {
        assertEquals(
            listOf(Manifest.permission.ACCESS_FINE_LOCATION),
            TnSetupPermissionPolicy.locationPermissions(apiLevel = 30),
        )
        assertEquals(
            listOf(Manifest.permission.ACCESS_BACKGROUND_LOCATION),
            TnSetupPermissionPolicy.backgroundPermissions(apiLevel = 30),
        )
    }

    @Test
    fun locationGrantSatisfiesForegroundRequirementWithPreciseOrApproximateAccess() {
        assertTrue(TnSetupPermissionPolicy.foregroundLocationGranted(
            apiLevel = 31,
            granted = setOf(Manifest.permission.ACCESS_FINE_LOCATION),
        ))
        assertTrue(TnSetupPermissionPolicy.foregroundLocationGranted(
            apiLevel = 31,
            granted = setOf(Manifest.permission.ACCESS_COARSE_LOCATION),
        ))
        assertFalse(TnSetupPermissionPolicy.foregroundLocationGranted(
            apiLevel = 31,
            granted = emptySet(),
        ))
    }

    @Test
    fun backgroundLocationIsOptInAndNeverBatchedWithForegroundByDefault() {
        assertEquals(
            TnSetupPermissionPolicy.foregroundPermissions(apiLevel = 30),
            TnSetupPermissionPolicy.requiredSetupPermissions(
                apiLevel = 30,
                backgroundLocationRequired = false,
            ),
        )
        assertEquals(
            TnSetupPermissionPolicy.requiredPermissions(apiLevel = 30),
            TnSetupPermissionPolicy.requiredSetupPermissions(
                apiLevel = 30,
                backgroundLocationRequired = true,
            ),
        )
    }

    @Test
    fun backgroundLocationRequiresForegroundGrantBeforeSeparateRequest() {
        assertTrue(TnSetupPermissionPolicy.shouldRequestBackgroundLocation(
            apiLevel = 30,
            granted = setOf(Manifest.permission.ACCESS_FINE_LOCATION),
            backgroundLocationRequired = true,
        ))
        assertFalse(TnSetupPermissionPolicy.shouldRequestBackgroundLocation(
            apiLevel = 30,
            granted = emptySet(),
            backgroundLocationRequired = true,
        ))
        assertFalse(TnSetupPermissionPolicy.shouldRequestBackgroundLocation(
            apiLevel = 29,
            granted = setOf(Manifest.permission.ACCESS_FINE_LOCATION),
            backgroundLocationRequired = true,
        ))
    }

    @Test
    fun applicationDetailsReturnRequiresForegroundAndBackgroundPermissions() {
        val foreground = setOf(
            Manifest.permission.RECORD_AUDIO,
            Manifest.permission.ACCESS_FINE_LOCATION,
            Manifest.permission.READ_CONTACTS,
            Manifest.permission.CALL_PHONE,
            Manifest.permission.READ_PHONE_STATE,
        )

        assertFalse(
            TnSetupPermissionPolicy.allSetupPermissionsGranted(
                apiLevel = 30,
                granted = foreground,
            ),
        )
        assertTrue(
            TnSetupPermissionPolicy.allSetupPermissionsGranted(
                apiLevel = 30,
                granted = foreground + Manifest.permission.ACCESS_BACKGROUND_LOCATION,
            ),
        )
    }

    @Test
    fun approximateLocationAndBackgroundGrantSatisfyApi31Setup() {
        assertTrue(
            TnSetupPermissionPolicy.allSetupPermissionsGranted(
                apiLevel = 31,
                granted = setOf(
                    Manifest.permission.RECORD_AUDIO,
                    Manifest.permission.ACCESS_COARSE_LOCATION,
                    Manifest.permission.READ_CONTACTS,
                    Manifest.permission.CALL_PHONE,
                    Manifest.permission.READ_PHONE_STATE,
                    Manifest.permission.ACCESS_BACKGROUND_LOCATION,
                ),
            ),
        )
    }

    @Test
    fun permanentDenialRequiresPreviousRequestForThatPermission() {
        val missing = listOf(
            Manifest.permission.ACCESS_BACKGROUND_LOCATION,
            Manifest.permission.READ_CONTACTS,
        )
        assertEquals(
            listOf(Manifest.permission.ACCESS_BACKGROUND_LOCATION),
            TnSetupPermissionPolicy.permanentlyDeniedPermissions(
                missing = missing,
                requestedPermissions = setOf(Manifest.permission.ACCESS_BACKGROUND_LOCATION),
                rationale = { false },
            ),
        )
        assertEquals(
            emptyList<String>(),
            TnSetupPermissionPolicy.permanentlyDeniedPermissions(
                missing = missing,
                requestedPermissions = emptySet(),
                rationale = { false },
            ),
        )
    }

    @Test
    fun setupPermissionFilterPreservesOriginalOrderForPartialGrant() {
        assertEquals(
            listOf(
                Manifest.permission.CALL_PHONE,
                Manifest.permission.READ_PHONE_STATE,
            ),
            TnSetupPermissionPolicy.missingPermissions(
                TnSetupPermissionPolicy.requiredPermissions(apiLevel = 28),
                setOf(
                    Manifest.permission.RECORD_AUDIO,
                    Manifest.permission.ACCESS_FINE_LOCATION,
                    Manifest.permission.READ_CONTACTS,
                ),
            ),
        )
    }

    @Test
    fun approximateLocationCountsAsForegroundGrantOnApi31() {
        assertEquals(
            listOf(
                Manifest.permission.RECORD_AUDIO,
                Manifest.permission.READ_CONTACTS,
                Manifest.permission.CALL_PHONE,
                Manifest.permission.READ_PHONE_STATE,
            ),
            TnSetupPermissionPolicy.missingForegroundPermissions(
                apiLevel = 31,
                granted = setOf(Manifest.permission.ACCESS_COARSE_LOCATION),
            ),
        )
    }

    @Test
    fun api31RequestsLocationPairWhenNoForegroundLocationIsGranted() {
        assertEquals(
            listOf(
                Manifest.permission.RECORD_AUDIO,
                Manifest.permission.ACCESS_FINE_LOCATION,
                Manifest.permission.ACCESS_COARSE_LOCATION,
                Manifest.permission.READ_CONTACTS,
                Manifest.permission.CALL_PHONE,
                Manifest.permission.READ_PHONE_STATE,
            ),
            TnSetupPermissionPolicy.missingForegroundPermissions(
                apiLevel = 31,
                granted = emptySet(),
            ),
        )
    }

    @Test
    fun setupBatchCallbackAdvancesAfterPartialGrantWhenOperationIsCurrent() {
        val pending = TnPermissionOperation(owner = 11L, revision = 4L)

        assertTrue(
            TnSetupPermissionPolicy.shouldAdvanceAfterBatchCallback(
                pending,
                currentOwner = 11L,
                currentRevision = 4L,
                activityValid = true,
                callbackCompleted = true,
            ),
        )
    }

    @Test
    fun foregroundBatchDoesNotRequireUnrelatedPermissionsToAdvance() {
        val granted = setOf(
            Manifest.permission.RECORD_AUDIO,
            Manifest.permission.ACCESS_FINE_LOCATION,
            Manifest.permission.READ_CONTACTS,
        )

        assertEquals(
            listOf(
                Manifest.permission.CALL_PHONE,
                Manifest.permission.READ_PHONE_STATE,
            ),
            TnSetupPermissionPolicy.missingForegroundPermissions(
                apiLevel = 28,
                granted = granted,
            ),
        )
        assertTrue(
            TnSetupPermissionPolicy.shouldAdvanceAfterBatchCallback(
                TnPermissionOperation(owner = 11L, revision = 4L),
                currentOwner = 11L,
                currentRevision = 4L,
                activityValid = true,
                callbackCompleted = true,
            ),
        )
    }

    @Test
    fun staleSetupBatchCallbackDoesNotAdvance() {
        val pending = TnPermissionOperation(owner = 11L, revision = 4L)

        assertFalse(
            TnSetupPermissionPolicy.shouldAdvanceAfterBatchCallback(
                pending,
                currentOwner = 22L,
                currentRevision = 4L,
                activityValid = true,
                callbackCompleted = true,
            ),
        )
    }

    @Test
    fun setupPermissionCardsUseTheOriginalPermissionActionLabel() {
        assertEquals("CẤP QUYỀN", TnSetupPermissionPolicy.permissionActionLabel)
        assertEquals("CẤP QUYỀN", TnSetupPermissionPolicy.primaryActionLabel(step = 1))
        assertEquals("CẤP QUYỀN", TnSetupPermissionPolicy.primaryActionLabel(step = 2))
        assertEquals("CẤP QUYỀN", TnSetupPermissionPolicy.primaryActionLabel(step = 3))
    }

    @Test
    fun notificationAccessDeferralUsesTheOriginalFeatureImpactWarning() {
        assertEquals(
            "Những tính năng có thể bị ảnh hưởng khi chưa được cấp quyền điều khiển gồm: " +
                "điều khiển nhạc, lời chào khởi động và cảnh báo giao thông.\n\n" +
                "Vui lòng cấp quyền cho ứng dụng để có trải nghiệm tốt nhất.",
            TnSetupPermissionPolicy.notificationAccessDeferralMessage,
        )
    }

    @Test
    fun emptySetupBatchCallbackDoesNotAdvance() {
        val pending = TnPermissionOperation(owner = 11L, revision = 4L)

        assertFalse(
            TnSetupPermissionPolicy.shouldAdvanceAfterBatchCallback(
                pending,
                currentOwner = 11L,
                currentRevision = 4L,
                activityValid = true,
                callbackCompleted = false,
            ),
        )
    }

    @Test
    fun delayedLocationResultAfterAccountReplacementIsIgnored() {
        val pending = TnPermissionOperation(owner = 11L, revision = 4L)

        assertFalse(
            TnPermissionCallbackPolicy.accepts(
                pending,
                currentOwner = 22L,
                currentRevision = 4L,
                activityValid = true,
                granted = true,
            ),
        )
    }

    @Test
    fun aNewCommandRevisionInvalidatesAnOlderLocationRequest() {
        val pending = TnPermissionOperation(owner = 11L, revision = 4L)

        assertFalse(
            TnPermissionCallbackPolicy.accepts(
                pending,
                currentOwner = 11L,
                currentRevision = 5L,
                activityValid = true,
                granted = true,
            ),
        )
    }

    @Test
    fun delayedBootWelcomeResultAfterAccountReplacementIsIgnored() {
        val pending = TnPermissionOperation(owner = 11L, revision = 8L)

        assertFalse(
            TnPermissionCallbackPolicy.accepts(
                pending,
                currentOwner = 22L,
                currentRevision = 9L,
                activityValid = true,
                granted = true,
            ),
        )
    }

    @Test
    fun currentGrantedResultIsAcceptedButDeniedOrInvalidActivityIsNot() {
        val pending = TnPermissionOperation(owner = 11L, revision = 3L)

        assertTrue(TnPermissionCallbackPolicy.accepts(pending, 11L, 3L, true, true))
        assertFalse(TnPermissionCallbackPolicy.accepts(pending, 11L, 3L, true, false))
        assertFalse(TnPermissionCallbackPolicy.accepts(pending, 11L, 3L, false, true))
    }
}
