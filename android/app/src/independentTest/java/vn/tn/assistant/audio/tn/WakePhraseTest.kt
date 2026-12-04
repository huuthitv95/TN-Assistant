package vn.tn.assistant.audio.tn

import org.junit.Assert.*
import org.junit.Test

class WakePhraseTest {
    @Test fun completedNonWakeCannotBeOverriddenByMatchingPartial() {
        assertFalse(WakePhrase.decideAcoustic(true, "xin chao", "", "xin chao tn", false))
    }

    @Test fun completedWakeWinsOverNonWakePartial() {
        assertTrue(WakePhrase.decideAcoustic(true, "xin chao tn", "", "xin chao", false))
    }

    @Test fun partialWakeCannotAdmitBeforeEndpoint() {
        assertFalse(WakePhrase.decideAcoustic(false, "", "", "xin chao tn", false))
    }

    @Test fun completedResultAndPartialAreNotJoined() {
        assertFalse(WakePhrase.decideAcoustic(true, "xin chao", "", "tn", false))
    }

    @Test fun blankCompletedResultRejectsMatchingPartial() {
        assertFalse(WakePhrase.decideAcoustic(true, "", "", "xin chao tn", false))
    }

    @Test fun endpointFinalWakeIsAcceptedWithoutCompletedResult() {
        assertTrue(WakePhrase.decideAcoustic(false, "", "xin chao tn", "", true))
    }

    @Test fun blankEndpointFinalRejectsMatchingPartial() {
        assertFalse(WakePhrase.decideAcoustic(false, "", "", "xin chao tn", true))
    }

    @Test fun endpointCompletedWakeIsAcceptedWhenFinalResultIsEmpty() {
        assertTrue(WakePhrase.decideAcoustic(true, "xin chao tn", "", "", true))
    }

    @Test fun endpointCompletedNonWakeCannotBeOverriddenByFinalWake() {
        assertFalse(WakePhrase.decideAcoustic(true, "xin chao", "xin chao tn", "", true))
    }

    @Test fun partialOnlyWakeIsNeverAdmitted() {
        assertFalse(WakePhrase.decideAcoustic(false, "", "", "xin chao tn", false))
    }

    @Test fun completedWakeIsAcceptedOnASecondGraceBlock() {
        // NativeAudio owns the temporal two-block grace; this stateless policy
        // remains the same for either retained block.
        assertTrue(WakePhrase.decideAcoustic(true, "xin chao ti eng", "", "", false))
    }

    @Test fun conflictingCompletedAndEndpointResultsFailClosed() {
        assertFalse(WakePhrase.decideAcoustic(true, "xin chao tn", "xin chao", "", true))
    }

    @Test fun matchingCompletedAndEndpointResultsAreBothRequired() {
        assertTrue(WakePhrase.decideAcoustic(true, "xin chao tn", "xin chao tn", "", true))
    }

    @Test fun completePrefixIsRequiredForBackgroundActivation() {
        for (phrase in listOf("Xin chào TN", "Xin chào Ti En", "xin chào tê nờ", "Xin chào T.N.")) {
            assertTrue(phrase, WakePhrase.matches(phrase))
            assertEquals("", WakePhrase.commandAfterConfirmedWake(phrase))
            assertEquals("mở bản đồ", WakePhrase.commandAfterConfirmedWake("$phrase, mở bản đồ"))
        }
        for (other in listOf("TN", "TN ơi", "Ti En ơi", "Tê Nờ ơi", "Xin chào", "Xin chào mọi người",
            "Tôi vừa nói Xin chào TN", "Xin chào Tên", "Xin chào, tôi có thể giúp gì cho bạn?")) {
            assertFalse(other, WakePhrase.matches(other))
            assertNull(WakePhrase.commandAfterConfirmedWake(other))
            assertEquals(other, WakePhrase.commandFromMicrophoneTap(other))
        }
    }

    @Test fun acousticAliasIsOnlyAcceptedAfterWakeAndIsStrippedSafely() {
        assertEquals("mở bản đồ", WakePhrase.commandAfterConfirmedWake("xin chào ti eng, mở bản đồ"))
        assertNull(WakePhrase.commandAfterConfirmedWake("ti eng, mở bản đồ"))
        assertEquals("xin chào ti eng, mở bản đồ", WakePhrase.commandFromMicrophoneTap("xin chào ti eng, mở bản đồ"))
    }

    @Test fun manualMicrophoneTakesAnOrdinaryCommandOrStripsTheNewPrefix() {
        assertEquals("mở bản đồ", WakePhrase.commandFromMicrophoneTap("  mở bản đồ  "))
        assertEquals("đến Đà Nẵng", WakePhrase.commandFromMicrophoneTap("Xin chào Tê Nờ! đến Đà Nẵng"))
    }
}
