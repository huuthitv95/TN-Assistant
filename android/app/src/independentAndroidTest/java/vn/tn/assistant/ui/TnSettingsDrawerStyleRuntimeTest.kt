package vn.tn.assistant.ui

import android.content.Context
import android.graphics.drawable.RippleDrawable
import android.view.ContextThemeWrapper
import android.view.View
import android.view.ViewGroup
import android.widget.TextView
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import vn.tn.assistant.R

/** TN-owned drawer geometry and interaction contract. */
class TnSettingsDrawerStyleRuntimeTest {
    private val instrumentation = InstrumentationRegistry.getInstrumentation()

    @Test
    fun optionsKeepStableTypographyAndAvoidInventedRipple() = withDrawer { drawer ->
        val title = views(drawer).single { it.tag == "tnSettingsDrawerTitle" } as TextView
        assertEquals("Kích cỡ", title.text.toString())
        assertTrue(title.textSize > 0f)
        for (value in listOf("large", "standard", "small")) {
            val row = views(drawer).single { it.tag == "tnSettingsDrawerOption:$value" } as ViewGroup
            val text = row.getChildAt(0) as TextView
            assertTrue(text.text.isNotBlank())
            assertTrue(text.textSize > 0f)
            assertNull("TN option row must not add a second background", row.background)
            assertTrue("TN option row must remain an active selection target", row.isClickable)
        }
    }

    @Test
    fun closeKeepsRippleAndAccessibleLabel() = withDrawer { drawer ->
        val close = views(drawer).single { it.tag == "tnSettingsDrawerClose" } as TextView
        assertEquals("ĐÓNG", close.text.toString())
        assertTrue(close.background is RippleDrawable)
        assertTrue(close.isClickable)
        assertTrue(close.isFocusable)
    }

    private fun withDrawer(check: (TnSettingsDrawerSurface) -> Unit) {
        val context = ContextThemeWrapper(instrumentation.targetContext, R.style.TnAssistantOverlayTheme)
        assertTrue(context.resources.displayMetrics.density > 0f)
        assertTrue(context.resources.configuration.fontScale > 0f)
        val scope = TnOverlayAppOpTestScope(context, "allow")
        try {
            instrumentation.runOnMainSync {
                val prefs = context.getSharedPreferences("tn-drawer-style-oracle", Context.MODE_PRIVATE)
                prefs.edit().clear().putBoolean("floating_enabled", true).commit()
                try {
                    val surface = TnUserSettingsSurface(context, prefs, "style-oracle", {}, {}, { _, _ -> })
                    fun measure() {
                        surface.measure(exact(1080), exact(1731))
                        surface.layout(0, 0, 1080, 1731)
                    }
                    surface.floating(); measure()
                    views(surface).single { it.contentDescription == "Kích cỡ" }.performClick(); measure()
                    val drawer = views(surface).filterIsInstance<TnSettingsDrawerSurface>().single()
                    drawer.showImmediatelyForMeasurement(); measure()
                    check(drawer)
                } finally { prefs.edit().clear().commit() }
            }
        } finally { scope.close() }
    }
    private fun views(view: View): List<View> = listOf(view) + if (view is ViewGroup)
        (0 until view.childCount).flatMap { views(view.getChildAt(it)) } else emptyList()
    private fun exact(size: Int) = View.MeasureSpec.makeMeasureSpec(size, View.MeasureSpec.EXACTLY)
}
