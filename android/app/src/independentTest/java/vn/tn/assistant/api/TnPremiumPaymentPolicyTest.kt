package vn.tn.assistant.api

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TnPremiumPaymentPolicyTest {
    @Test
    fun acceptsOnlySandboxOrderStatusesAndExplicitMutations() {
        assertEquals("pending", TnPremiumPaymentPolicy.normalizeStatus(" PENDING "))
        assertEquals("paid", TnPremiumPaymentPolicy.normalizeStatus("paid"))
        assertNull(TnPremiumPaymentPolicy.normalizeStatus("refunded"))
        assertFalse(TnPremiumPaymentPolicy.isSandboxMutationStatus("pending"))
        assertTrue(TnPremiumPaymentPolicy.isSandboxMutationStatus("cancelled"))
    }

    @Test
    fun validatesSandboxOrderAndBindsExpectedId() {
        val order = JSONObject("""
            {"id":"order-123","status":"pending","sandbox":true,"amount":99000,"currency":"VND"}
        """)
        assertTrue(TnPremiumPaymentPolicy.isSandboxOrder(order))
        assertTrue(TnPremiumPaymentPolicy.isSandboxOrder(order, "order-123"))
        assertFalse(TnPremiumPaymentPolicy.isSandboxOrder(order, "another-order"))
        assertFalse(TnPremiumPaymentPolicy.isSandboxOrder(JSONObject(order.toString()).put("sandbox", false)))
        assertFalse(TnPremiumPaymentPolicy.isSandboxOrder(JSONObject(order.toString()).put("status", "unknown")))
    }

    @Test
    fun checkoutUrlMustBeSameOriginAndHttpsOutsideLocalDebug() {
        val production = "https://assistant.tnfastvn.com"
        assertNotNull(
            TnPremiumPaymentPolicy.validatedCheckoutUrl(
                production,
                "/sandbox/checkout/order-123",
                "order-123"
            )
        )
        assertNull(
            TnPremiumPaymentPolicy.validatedCheckoutUrl(
                production,
                "/sandbox/checkout/order-456",
                "order-123"
            )
        )
        assertNull(
            TnPremiumPaymentPolicy.validatedCheckoutUrl(
                production,
                "https://evil.example/sandbox/checkout/order-123"
            )
        )
        assertNull(
            TnPremiumPaymentPolicy.validatedCheckoutUrl(
                production,
                "/sandbox/checkout/order-123?source=android",
                "order-123"
            )
        )
        assertNull(
            TnPremiumPaymentPolicy.validatedCheckoutUrl(
                production,
                "http://assistant.tnfastvn.com/sandbox/checkout/order-123"
            )
        )
        assertNull(
            TnPremiumPaymentPolicy.validatedCheckoutUrl(
                production,
                "/other/order-123"
            )
        )
        assertNull(
            TnPremiumPaymentPolicy.validatedCheckoutUrl(
                production,
                "/sandbox/checkout/order-123#external"
            )
        )
    }

    @Test
    fun localDebugAllowsHttpOnlyOnSupportedLocalHost() {
        assertNotNull(
            TnPremiumPaymentPolicy.validatedCheckoutUrl(
                "http://127.0.0.1:8088",
                "/sandbox/checkout/order-123"
            )
        )
        assertNotNull(
            TnPremiumPaymentPolicy.validatedCheckoutUrl(
                "http://10.0.2.2:8088",
                "http://10.0.2.2:8088/sandbox/checkout/order-123"
            )
        )
        assertNull(
            TnPremiumPaymentPolicy.validatedCheckoutUrl(
                "http://127.0.0.1:8088",
                "http://evil.example:8088/sandbox/checkout/order-123"
            )
        )
    }

    @Test
    fun sessionOwnershipRequiresSameGenerationAndActiveOrder() {
        val session = TnPremiumPaymentPolicy.OrderSession(7L, "order-123")
        assertTrue(TnPremiumPaymentPolicy.owns(session, 7L, session))
        assertFalse(TnPremiumPaymentPolicy.owns(session, 8L, session))
        assertFalse(TnPremiumPaymentPolicy.owns(session, 7L, null))
        assertFalse(
            TnPremiumPaymentPolicy.owns(
                session,
                7L,
                TnPremiumPaymentPolicy.OrderSession(7L, "order-456")
            )
        )
    }
}
