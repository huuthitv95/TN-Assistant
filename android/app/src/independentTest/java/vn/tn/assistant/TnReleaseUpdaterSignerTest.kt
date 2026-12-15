package vn.tn.assistant

import java.io.IOException
import org.junit.Assert.assertEquals
import org.junit.Test

class TnReleaseUpdaterSignerTest {
    @Test
    fun prefersSigningInfoCertificatesWhenPresent() {
        assertEquals(
            setOf("aa11", "bb22"),
            TnReleaseUpdater.requireSignerCertificates(listOf("aa11", "bb22"), listOf("cc33")),
        )
    }

    @Test
    fun fallsBackToLegacySignaturesWhenSigningInfoMissing() {
        // On API 28, getPackageArchiveInfo for the downloaded APK can return
        // no SigningInfo even though the legacy signatures are present; the
        // signer gate must still be able to verify the certificate set.
        assertEquals(
            setOf("aa11"),
            TnReleaseUpdater.requireSignerCertificates(null, listOf("aa11")),
        )
    }

    @Test
    fun fallsBackToLegacySignaturesWhenSigningInfoEmpty() {
        assertEquals(
            setOf("aa11"),
            TnReleaseUpdater.requireSignerCertificates(emptyList(), listOf("aa11")),
        )
    }

    @Test
    fun rejectsWhenNoSignatureSourceHasCertificates() {
        expectIOException { TnReleaseUpdater.requireSignerCertificates(null, null) }
        expectIOException { TnReleaseUpdater.requireSignerCertificates(emptyList(), emptyList()) }
        expectIOException { TnReleaseUpdater.requireSignerCertificates(null, emptyList()) }
    }

    @Test
    fun rejectsDuplicateCertificates() {
        expectIOException { TnReleaseUpdater.requireSignerCertificates(listOf("aa11", "aa11"), null) }
    }

    @Test
    fun signatureFlagsRequestBothChannelsOnApi28Plus() {
        val flags = TnReleaseUpdater.signatureFlags(28)
        assertEquals(true, flags and 0x08000000 != 0) // GET_SIGNING_CERTIFICATES
        assertEquals(true, flags and 0x00000040 != 0) // GET_SIGNATURES
    }

    @Test
    fun signatureFlagsRequestLegacyOnlyBeforeApi28() {
        val flags = TnReleaseUpdater.signatureFlags(27)
        assertEquals(true, flags and 0x00000040 != 0)
        assertEquals(false, flags and 0x08000000 != 0)
    }

    private fun expectIOException(block: () -> Unit) {
        try {
            block()
            throw AssertionError("Expected IOException")
        } catch (_: IOException) {
            // Expected.
        }
    }
}
