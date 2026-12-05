package vn.tn.assistant.ui

import android.view.View
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** TN-owned geometry and hit-target contract for the floating microphone cluster. */
class TnFloatingGeometryRuntimeTest {
    @Test
    fun microphoneBackingHitRegionOpensTheMicrophoneButOuterPaddingDoesNot() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        instrumentation.runOnMainSync {
            val view = TnFloatingClusterView(instrumentation.targetContext).apply {
                unit = 135
                suggestionVisible = false
            }
            view.measure(exact(152), exact(158))
            view.layout(0, 0, 152, 158)
            var clicks = 0
            view.microButton.setOnClickListener { clicks++ }
            view.clickAt(9f, 16f)
            assertEquals(1, clicks)
            view.clickAt(129f, 136f)
            assertEquals(2, clicks)
            view.clickAt(7f, 76f)
            view.clickAt(130f, 76f)
            view.clickAt(68f, 137f)
            assertEquals(2, clicks)
            view.microEnabled = false
            view.clickAt(9f, 16f)
            assertEquals(2, clicks)
        }
    }

    @Test
    fun idleMicrophoneKeepsTheCanonicalTNGeometryAndDrawsVisiblePixels() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        instrumentation.runOnMainSync {
            val view = TnFloatingClusterView(instrumentation.targetContext).apply {
                unit = 135
                suggestionVisible = false
            }
            view.measure(exact(152), exact(158))
            view.layout(0, 0, 152, 158)
            assertEquals(listOf(20, 27, 117, 124), listOf(
                view.microButton.left,
                view.microButton.top,
                view.microButton.right,
                view.microButton.bottom,
            ))
            assertEquals(68, view.anchorCenterX)
            assertEquals(75, view.anchorCenterY)
            val bitmap = android.graphics.Bitmap.createBitmap(152, 158, android.graphics.Bitmap.Config.ARGB_8888)
            try {
                view.draw(android.graphics.Canvas(bitmap))
                val visible = (0 until bitmap.width).sumOf { x ->
                    (0 until bitmap.height).count { y -> android.graphics.Color.alpha(bitmap.getPixel(x, y)) > 0 }
                }
                assertTrue("TN floating cluster must draw visible pixels", visible > 0)
            } finally {
                bitmap.recycle()
            }
        }
    }

    private fun exact(size: Int) = View.MeasureSpec.makeMeasureSpec(size, View.MeasureSpec.EXACTLY)
}
