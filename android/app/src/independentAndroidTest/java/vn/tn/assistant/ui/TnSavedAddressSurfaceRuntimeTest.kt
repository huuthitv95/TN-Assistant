package vn.tn.assistant.ui

import android.content.Context
import android.view.ContextThemeWrapper
import android.view.View
import android.view.ViewGroup
import android.widget.TextView
import androidx.test.platform.app.InstrumentationRegistry
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import vn.tn.assistant.R

/** Exercises the real Settings surface's saved-address loading and action states. */
class TnSavedAddressSurfaceRuntimeTest {
    @Test
    fun addressesPageShowsLoadingEmptyErrorAndRetry() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val actions = mutableListOf<String>()
        instrumentation.runOnMainSync {
            val context = ContextThemeWrapper(instrumentation.targetContext, R.style.TnAssistantOverlayTheme)
            val prefs = context.getSharedPreferences("tn-address-state-test-only", Context.MODE_PRIVATE)
            val surface = TnUserSettingsSurface(context, prefs, "fixture-device", {}, { actions += it }, { _, _ -> })
            surface.account(accountWithAddressBook(false))

            val loading = surface.beginDataPage("addresses")
            measure(surface, 1600, 900)
            assertTrue(texts(surface).contains("Đang tải…"))

            surface.finishDataPage(loading, Result.success(JSONObject().put("items", JSONArray())))
            measure(surface, 1600, 900)
            assertTrue(texts(surface).contains("Chưa có địa chỉ đã lưu."))

            val retry = surface.beginDataPage("addresses")
            surface.finishDataPage(retry, Result.failure(IllegalStateException("offline")))
            measure(surface, 1600, 900)
            assertTrue(texts(surface).contains("Chưa tải được dữ liệu TN. Kiểm tra kết nối rồi thử lại."))
            descendants(surface).first { it.contentDescription == "Tải lại" }.performClick()
            assertEquals(listOf("addresses"), actions)
            prefs.edit().clear().commit()
        }
    }

    @Test
    fun addressBookFeatureGatesCreateButDeleteRemainsAvailable() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val actions = mutableListOf<String>()
        instrumentation.runOnMainSync {
            val context = ContextThemeWrapper(instrumentation.targetContext, R.style.TnAssistantOverlayTheme)
            val prefs = context.getSharedPreferences("tn-address-action-test-only", Context.MODE_PRIVATE)
            val surface = TnUserSettingsSurface(context, prefs, "fixture-device", {}, { actions += it }, { _, _ -> })
            val itemId = "b".repeat(48)
            surface.account(accountWithAddressBook(true))
            val request = surface.beginDataPage("addresses")
            surface.finishDataPage(
                request,
                Result.success(
                    JSONObject().put(
                        "items",
                        JSONArray().put(
                            JSONObject()
                                .put("id", itemId)
                                .put("name", "Nhà")
                                .put("address", "25 Đường Hoa, Quận 1")
                                .put("lat", 10.762)
                                .put("lon", 106.66)
                        )
                    )
                )
            )
            measure(surface, 1600, 900)
            descendants(surface).first { it.contentDescription == "Thêm địa chỉ" }.performClick()
            assertEquals(listOf("address-add"), actions)

            descendants(surface).first { it.contentDescription == "Nhà" }.performClick()
            measure(surface, 1600, 900)
            assertTrue(texts(surface).contains("XÓA"))
            descendants(surface).first { it is TextView && it.text == "XÓA" }.performClick()
            assertEquals(listOf("address-add", "address-delete:$itemId"), actions)

            // A Basic/expired account can still list and explicitly delete its own data.
            surface.account(accountWithAddressBook(false))
            val basicRequest = surface.beginDataPage("addresses")
            surface.finishDataPage(
                basicRequest,
                Result.success(
                    JSONObject().put(
                        "items",
                        JSONArray().put(
                            JSONObject().put("id", itemId).put("name", "Nhà")
                                .put("address", "25 Đường Hoa, Quận 1")
                        )
                    )
                )
            )
            measure(surface, 1600, 900)
            assertFalse(descendants(surface).first { it.contentDescription == "Thêm địa chỉ" }.isEnabled)
            descendants(surface).first { it.contentDescription == "Nhà" }.performClick()
            descendants(surface).first { it is TextView && it.text == "XÓA" }.performClick()
            assertEquals(listOf("address-add", "address-delete:$itemId", "address-delete:$itemId"), actions)
            prefs.edit().clear().commit()
        }
    }

    @Test
    fun basicAccountCannotCreateFromAddressPage() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val actions = mutableListOf<String>()
        instrumentation.runOnMainSync {
            val context = ContextThemeWrapper(instrumentation.targetContext, R.style.TnAssistantOverlayTheme)
            val prefs = context.getSharedPreferences("tn-address-basic-test-only", Context.MODE_PRIVATE)
            val surface = TnUserSettingsSurface(context, prefs, "fixture-device", {}, { actions += it }, { _, _ -> })
            surface.account(accountWithAddressBook(false))
            val request = surface.beginDataPage("addresses")
            surface.finishDataPage(request, Result.success(JSONObject().put("items", JSONArray())))
            measure(surface, 1600, 900)
            val add = descendants(surface).first { it.contentDescription == "Thêm địa chỉ" }
            assertFalse(add.isEnabled)
            add.performClick()
            assertTrue(actions.isEmpty())
            prefs.edit().clear().commit()
        }
    }

    private fun accountWithAddressBook(enabled: Boolean): JSONObject = JSONObject()
        .put("user", JSONObject().put("name", "TN UI Test").put("role", "user"))
        .put("premium_features", JSONObject().put("address_book", enabled))
        .put("account_plan", JSONObject().put("kind", if (enabled) "basic" else "basic"))

    private fun measure(view: View, width: Int, height: Int) {
        view.measure(View.MeasureSpec.makeMeasureSpec(width, View.MeasureSpec.EXACTLY), View.MeasureSpec.makeMeasureSpec(height, View.MeasureSpec.EXACTLY))
        view.layout(0, 0, width, height)
    }

    private fun texts(view: View): List<String> = descendants(view).filterIsInstance<TextView>().map { it.text.toString() }

    private fun descendants(view: View): List<View> = listOf(view) +
        if (view is ViewGroup) (0 until view.childCount).flatMap { descendants(view.getChildAt(it)) } else emptyList()
}
