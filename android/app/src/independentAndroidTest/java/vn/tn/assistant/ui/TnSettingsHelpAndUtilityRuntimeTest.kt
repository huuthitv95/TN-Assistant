package vn.tn.assistant.ui

import android.content.Context
import android.view.ContextThemeWrapper
import android.view.View
import android.view.ViewGroup
import android.widget.LinearLayout
import android.widget.TextView
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.*
import org.junit.Test
import vn.tn.assistant.R

/** Original b3/a.java defines eight categories; item_settings_switch.xml owns the utility geometry. */
class TnSettingsHelpAndUtilityRuntimeTest {
    @Test fun helpIsItsOwnEighthCategoryAndDispatchesTheRealSupportActions() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        instrumentation.runOnMainSync {
            val context = ContextThemeWrapper(instrumentation.targetContext, R.style.TnAssistantOverlayTheme)
            val prefs = context.getSharedPreferences("tn-help-category-test-only", Context.MODE_PRIVATE)
            val actions = mutableListOf<String>()
            try {
                val surface = TnUserSettingsSurface(context, prefs, "fixture-device", {}, { actions += it }, { _, _ -> })
                measure(surface)
                val navigation = views(surface).single { it.tag == "tnSettingsNavigation" } as LinearLayout
                assertEquals("The source category list includes Help after Other", 8, navigation.childCount)
                val help = navigation.getChildAt(7)
                assertEquals("Nhóm Trợ giúp", help.contentDescription)
                help.performClick()
                assertTrue(views(help).filterIsInstance<TextView>().single().isSelected)
                val diagnostics = views(surface).single { it.contentDescription == "Kiểm tra hệ thống" }
                val support = views(surface).single { it.contentDescription == "Hướng dẫn và liên hệ hỗ trợ" }
                val advanced = views(surface).single { it.contentDescription == "Cài đặt nâng cao" }
                assertSame("Help entries share their own card", diagnostics.parent.parent, support.parent.parent)
                assertNotSame("Help is not nested in Other", diagnostics.parent.parent, advanced.parent.parent)
                diagnostics.performClick()
                support.performClick()
                assertEquals(listOf("diagnostics", "support"), actions)
                assertFalse("No invented default-media selector appears in the source entertainment card",
                    views(surface).filterIsInstance<TextView>().any { it.text == "Ứng dụng media mặc định" })
            } finally { prefs.edit().clear().commit() }
        }
    }

    @Test fun rootUtilitiesUseSourceSwitchGeometryAndKeepDetailRowsUnchanged() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        instrumentation.runOnMainSync {
            val context = ContextThemeWrapper(instrumentation.targetContext, R.style.TnAssistantOverlayTheme)
            val prefs = context.getSharedPreferences("tn-root-utility-geometry-test-only", Context.MODE_PRIVATE)
            try {
                val surface = TnUserSettingsSurface(context, prefs, "fixture-device", {}, {}, { _, _ -> })
                measure(surface)
                val root = views(surface).single { it.contentDescription == "Tiện ích nổi" } as LinearLayout
                val rootLabel = root.getChildAt(0) as TextView
                // This is a relational source-unit ratio/consistency gate under one
                // common scale, not an absolute-scale or production-breakpoint test.
                val rootValue = root.getChildAt(1)
                assertTrue("Root utility value child must be a TextView", rootValue is TextView)
                val rootValueMarginEnd = (rootValue.layoutParams as LinearLayout.LayoutParams).marginEnd
                assertEquals(root.paddingTop, root.paddingBottom)
                assertFalse("Source switch label excludes font padding", rootLabel.includeFontPadding)
                assertEquals(1, views(surface).count { it.tag == "tnSettingsBetaBadge" })
                assertEquals(1, views(surface).count { it.tag == "tnSettingsFeaturePremiumBadge" })
                surface.traffic()
                measure(surface)
                val detail = views(surface).single { it.contentDescription == "Ngưỡng báo vượt tốc độ" } as LinearLayout
                val detailValue = detail.getChildAt(1)
                assertTrue("Detail navigation value child must be a TextView", detailValue is TextView)
                val detailValueMarginEnd = (detailValue.layoutParams as LinearLayout.LayoutParams).marginEnd
                assertSourceGeometry(
                    "root/detail relational source-unit ratio consistency",
                    root.paddingTop to 26,
                    root.paddingBottom to 26,
                    rootValueMarginEnd to 40,
                    detail.paddingTop to 28,
                    detailValueMarginEnd to 16,
                )
            } finally { prefs.edit().clear().commit() }
        }
    }

    private fun assertSourceGeometry(label: String, vararg measuredAndSource: Pair<Int, Int>) {
        require(measuredAndSource.isNotEmpty())
        var lower = 0.0
        var upper = Double.POSITIVE_INFINITY
        measuredAndSource.forEach { (measuredPx, sourceUnits) ->
            assertTrue("$label must have positive source units", sourceUnits > 0)
            assertTrue("$label must have positive measured pixels", measuredPx > 0)
            // The common rounded-pixel interval is checked with a tiny 1e-9 epsilon.
            lower = maxOf(lower, (measuredPx - 0.5) / sourceUnits)
            upper = minOf(upper, (measuredPx + 0.5) / sourceUnits)
        }
        assertTrue(
            "$label has no common source-unit scale/consistency interval under one common scale; " +
                "this does not establish absolute scale or production breakpoint behavior: [$lower, $upper]",
            lower <= upper + 1e-9,
        )
    }

    private fun measure(view: View) {
        view.measure(View.MeasureSpec.makeMeasureSpec(1600, View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(900, View.MeasureSpec.EXACTLY))
        view.layout(0, 0, 1600, 900)
    }
    private fun views(view: View): List<View> = listOf(view) +
        if (view is ViewGroup) (0 until view.childCount).flatMap { views(view.getChildAt(it)) } else emptyList()
}
