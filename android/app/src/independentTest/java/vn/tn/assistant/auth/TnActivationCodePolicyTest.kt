package vn.tn.assistant.auth

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class TnActivationCodePolicyTest {
    @Test
    fun normalizesUppercaseAndWhitespace() {
        assertEquals("ABC-123", TnActivationCodePolicy.normalize("  abc-123  "))
    }

    @Test
    fun rejectsBlankOversizedAndUnsafeCodes() {
        assertNull(TnActivationCodePolicy.normalize(""))
        assertNull(TnActivationCodePolicy.normalize("a".repeat(129)))
        assertNull(TnActivationCodePolicy.normalize("code with spaces"))
        assertNull(TnActivationCodePolicy.normalize("code/with/path"))
    }
}
