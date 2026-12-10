package vn.tn.assistant.api

import android.content.Context
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.json.JSONObject
import vn.tn.assistant.BuildConfig
import vn.tn.assistant.auth.TnSessionStore
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.util.concurrent.TimeUnit
import java.util.UUID

internal interface TnSessionAccess {
    fun restore(refresh: (String) -> JSONObject): String
    fun refreshAfterUnauthorized(failedAccess: String, refresh: (String) -> JSONObject): String
    fun ownsActions(generation: Long): Boolean
}

private class TnSessionStoreAccess(private val store: TnSessionStore) : TnSessionAccess {
    override fun restore(refresh: (String) -> JSONObject): String = store.restore(refresh)

    override fun refreshAfterUnauthorized(
        failedAccess: String,
        refresh: (String) -> JSONObject,
    ): String = store.refreshAfterUnauthorized(failedAccess, refresh)

    override fun ownsActions(generation: Long): Boolean = store.ownsActions(generation)
}

internal class TnVoiceBackendClient internal constructor(
    private val session: TnSessionAccess,
    private val client: OkHttpClient,
    private val base: HttpUrl,
) {
    constructor(context: Context) : this(
        TnSessionStoreAccess(TnSessionStore.get(context)),
        defaultClient(),
        BuildConfig.API_BASE_URL.toHttpUrl(),
    )

    private val streamClient = client.newBuilder().readTimeout(0, TimeUnit.MILLISECONDS)
        .callTimeout(0, TimeUnit.MILLISECONDS).pingInterval(20, TimeUnit.SECONDS).build()

    private companion object {
        fun defaultClient(): OkHttpClient = OkHttpClient.Builder().connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(40, TimeUnit.SECONDS).callTimeout(45, TimeUnit.SECONDS)
            .followRedirects(false).followSslRedirects(false).retryOnConnectionFailure(false).build()
    }

    fun json(path: String, data: JSONObject? = null, method: String = if (data == null) "GET" else "POST",
        entitlementRequest: Boolean = false, expectedGeneration: Long? = null): JSONObject {
        val body = data?.toString()?.toRequestBody("application/json; charset=utf-8".toMediaType())
        return decode(send(path, method, body, entitlementRequest, expectedGeneration))
    }

    fun savedAddressesResponse(expectedGeneration: Long? = null): JSONObject =
        json("/v1/addresses", expectedGeneration = expectedGeneration)

    fun savedAddresses(expectedGeneration: Long? = null): List<TnSavedAddress> =
        TnSavedAddress.parseList(savedAddressesResponse(expectedGeneration))

    fun createSavedAddress(input: TnSavedAddressInput, expectedGeneration: Long? = null): TnSavedAddress =
        TnSavedAddress.fromResponse(json("/v1/addresses", input.toJson(), "POST", expectedGeneration = expectedGeneration))

    fun deleteSavedAddress(id: String, expectedGeneration: Long? = null) {
        require(TnSavedAddressPolicy.isValidId(id))
        json("/v1/addresses/$id", method = "DELETE", expectedGeneration = expectedGeneration)
    }

    fun createSandboxOrder(productId: String, expectedGeneration: Long? = null): JSONObject {
        require(TnPremiumPaymentPolicy.isValidProductId(productId))
        return json(
            "/v1/payments",
            JSONObject().put("product_id", productId),
            "POST",
            expectedGeneration = expectedGeneration,
        )
    }

    fun setSandboxOrderStatus(orderId: String, status: String, expectedGeneration: Long? = null): JSONObject {
        require(TnPremiumPaymentPolicy.isValidOrderId(orderId))
        require(TnPremiumPaymentPolicy.isSandboxMutationStatus(status))
        return json(
            "/v1/payments/$orderId/sandbox",
            JSONObject().put("status", status),
            "POST",
            expectedGeneration = expectedGeneration,
        )
    }

    /** Creates the first anonymous TN session without requiring a bearer token. */
    fun guestSession(deviceId: String, deviceName: String): JSONObject {
        require(deviceId.length in 8..128)
        require(deviceName.isNotBlank() && deviceName.length <= 240)
        val payload = JSONObject().put("device_id", deviceId).put("device_name", deviceName)
        return decode(raw(
            "/v1/auth/guest",
            "POST",
            payload.toString().toRequestBody("application/json; charset=utf-8".toMediaType()),
            null,
        ))
    }

    fun pcm(bytes: ByteArray, expectedGeneration: Long? = null): JSONObject {
        require(bytes.isNotEmpty() && bytes.size <= 16000 * 2 * 15)
        return decode(send("/v1/speech/decode?sample_rate=16000&channels=1", "POST", bytes.toRequestBody("audio/pcm".toMediaType()), expectedGeneration = expectedGeneration))
    }
    fun speechStream(token: String, ownerGeneration: Long? = null, onPartial: (String) -> Unit = {}): TnSpeechStreamSession {
        require(token.isNotBlank())
        val httpUrl = base.newBuilder().encodedPath("/v1/speech/stream").build().toString()
        val wsUrl = when {
            httpUrl.startsWith("https:") -> "wss:" + httpUrl.removePrefix("https:")
            httpUrl.startsWith("http:") -> "ws:" + httpUrl.removePrefix("http:")
            else -> throw IOException("Địa chỉ dịch vụ TN không hợp lệ")
        }
        return TnSpeechStreamSession(streamClient, wsUrl, token, BuildConfig.VERSION_NAME,
            refresh = { failed ->
                if (ownerGeneration != null && !session.ownsActions(ownerGeneration)) {
                    throw IOException("Phiên TN đã thay đổi; luồng nhận dạng đã bị hủy.")
                }
                session.refreshAfterUnauthorized(failed, ::refresh)
            }, onPartial = onPartial, ownerActive = {
                ownerGeneration == null || session.ownsActions(ownerGeneration)
            })
    }
    fun audio(path: String, expectedGeneration: Long? = null): Pair<ByteArray, String> {
        assertGeneration(expectedGeneration)
        val target = validatedAudioUrl(path, "/v1/tts/audio/")
        assertGeneration(expectedGeneration)
        return fetchAudio(target, expectedGeneration)
    }

    /** Fetches a published TN-managed news item without accepting arbitrary URLs. */
    fun managedNewsAudio(path: String, expectedGeneration: Long? = null): Pair<ByteArray, String> {
        assertGeneration(expectedGeneration)
        val target = validatedAudioUrl(path, "/v1/news/managed/")
        if (!vn.tn.assistant.actions.TnManagedPodcastLink.isValidPath(target.encodedPath)) {
            throw IOException("TN từ chối địa chỉ bản tin không hợp lệ")
        }
        assertGeneration(expectedGeneration)
        return fetchAudio(target, expectedGeneration)
    }

    private fun validatedAudioUrl(path: String, prefix: String): okhttp3.HttpUrl {
        val target = base.resolve(path) ?: throw IOException("Địa chỉ âm thanh không hợp lệ")
        val localDebug = base.host == "127.0.0.1" || base.host == "localhost" || base.host == "10.0.2.2"
        if (target.scheme != base.scheme || (target.scheme != "https" && !localDebug) ||
            target.host != base.host || target.port != base.port || target.username.isNotEmpty() ||
            target.password.isNotEmpty() || target.query != null || target.fragment != null ||
            !target.encodedPath.startsWith(prefix)) {
            throw IOException("TN từ chối âm thanh ngoài dịch vụ")
        }
        return target
    }

    private fun fetchAudio(target: okhttp3.HttpUrl, expectedGeneration: Long? = null): Pair<ByteArray, String> {
        send(target.encodedPath, "GET", null, expectedGeneration = expectedGeneration).use { response ->
            val body = response.body ?: throw IOException("Âm thanh trống")
            val extension = when (body.contentType()?.let { "${it.type}/${it.subtype}" }) {
                "audio/mpeg" -> "mp3"
                "audio/wav", "audio/x-wav", "audio/wave" -> "wav"
                else -> throw IOException("Định dạng âm thanh chưa được hỗ trợ")
            }
            val limit = 64 shl 20
            if (body.contentLength() > limit) throw IOException("Âm thanh vượt giới hạn")
            val output = ByteArrayOutputStream()
            body.byteStream().use { input ->
                val buffer = ByteArray(16384)
                while (true) {
                    val count = input.read(buffer)
                    if (count < 0) break
                    if (output.size() > limit - count) throw IOException("Âm thanh vượt giới hạn")
                    output.write(buffer, 0, count)
                }
            }
            return output.toByteArray() to extension
        }
    }
    fun cancel() = client.dispatcher.cancelAll()

    private fun refresh(token: String): JSONObject = decode(raw("/v1/auth/refresh", "POST",
        JSONObject().put("refresh_token", token).toString().toRequestBody("application/json".toMediaType()), null))
    private fun send(path: String, method: String, body: RequestBody?, entitlementRequest: Boolean = false,
        expectedGeneration: Long? = null): okhttp3.Response {
        assertGeneration(expectedGeneration)
        val token = session.restore(::refresh)
        assertGeneration(expectedGeneration)
        val first = raw(path, method, body, token, entitlementRequest)
        if (first.code != 401) {
            validate(first)
            return generationChecked(expectedGeneration, first)
        }
        first.close()
        assertGeneration(expectedGeneration)
        val next = session.refreshAfterUnauthorized(token, ::refresh)
        assertGeneration(expectedGeneration)
        val response = raw(path, method, body, next, entitlementRequest)
        validate(response)
        return generationChecked(expectedGeneration, response)
    }

    private fun generationChecked(expectedGeneration: Long?, response: okhttp3.Response): okhttp3.Response {
        return try {
            assertGeneration(expectedGeneration)
            response
        } catch (error: Throwable) {
            response.close()
            throw error
        }
    }

    private fun assertGeneration(expectedGeneration: Long?) {
        if (expectedGeneration != null && !session.ownsActions(expectedGeneration)) {
            throw IOException("Phiên TN đã thay đổi; yêu cầu đã bị hủy.")
        }
    }

    private fun raw(path: String, method: String, body: RequestBody?, token: String?, entitlementRequest: Boolean = false): okhttp3.Response {
        require(path.startsWith("/v1/"))
        val request = Request.Builder().url(base.toString().trimEnd('/') + path).method(method, body)
            .header("X-TN-Client-Version", BuildConfig.VERSION_NAME)
        if (entitlementRequest && base.scheme == "http" && base.host == "127.0.0.1" && base.port == 8088 &&
            base.username.isEmpty() && base.password.isEmpty()) {
            request.header("X-TN-Wake-Entitlement", "1")
        }
        if (token != null) request.header("Authorization", "Bearer $token")
        return client.newCall(request.build()).execute()
    }
    private fun validate(response: okhttp3.Response) {
        if (response.isSuccessful) return
        val code = response.code
        val errorCode = runCatching {
            JSONObject(response.peekBody(8192).string()).optJSONObject("error")?.optString("code")
        }.getOrNull()
        response.close()
        throw TnServiceFailure(code, errorCode)
    }
    private fun decode(response: okhttp3.Response): JSONObject = response.use {
        validate(it)
        JSONObject(it.body?.string().orEmpty().ifBlank { "{}" })
    }
}

/** Error bodies are bounded and only recognized codes become user-facing details. */
internal class TnServiceFailure(val statusCode: Int, val errorCode: String?) : IOException(
    knownMessage(errorCode) ?: when (statusCode) {
        401 -> "Phiên TN đã hết hạn. Hãy mở ứng dụng để đăng nhập lại."
        403 -> "Tài khoản hoặc thiết bị chưa có quyền sử dụng tính năng này."
        429 -> "Dịch vụ đang giới hạn lượt dùng. Hãy thử lại sau."
        504 -> "Dịch vụ TN phản hồi quá lâu. Hãy thử lại sau."
        else -> "Dịch vụ TN chưa trả lời được ($statusCode)."
    }
) {
    companion object {
        fun knownMessage(code: String?): String? = when (code) {
            "TOKEN_EXPIRED", "INVALID_REFRESH", "REFRESH_REPLAY", "REFRESH_EXPIRED" ->
                "Phiên đăng nhập đã hết hạn. Đăng nhập lại để tiếp tục."
            "AI_NOT_CONFIGURED", "AI_KEY_REQUIRED" -> "AI chưa được cấu hình. Quản trị viên cần kiểm tra nhà cung cấp."
            "AI_KEY_STORE_UNAVAILABLE" -> "Chưa mở được khóa cấu hình AI trên máy chủ. Cần quản trị viên khôi phục."
            "AI_FREE_TIER_UNVERIFIED" -> "AI chưa được bật vì dự án chưa được xác minh gói miễn phí."
            "AI_FREE_POLICY" -> "Cấu hình AI hiện tại không đáp ứng chế độ chỉ dùng miễn phí."
            "AI_CREDENTIAL_REJECTED" -> "Nhà cung cấp từ chối khóa hoặc quyền truy cập AI. Cần quản trị viên kiểm tra."
            "AI_PROJECT_QUOTA", "AI_DAILY_LIMIT" -> "AI đã hết hạn mức hoặc đang chờ cấp lại hạn mức. Hãy thử lại sau."
            "AI_TIMEOUT" -> "AI phản hồi quá lâu; chưa xác nhận được kết quả."
            "AI_UNAVAILABLE", "AI_HTTP_ERROR", "AI_INVALID_RESPONSE", "AI_SEARCH_UNAVAILABLE" -> "Nhà cung cấp AI chưa trả lời hợp lệ. Hãy thử lại sau."
            "LIVE_DATA_PROVIDER_REQUIRED", "AI_SEARCH_CONFIG_REQUIRED" -> "TN chưa có nguồn dữ liệu trực tiếp cho thông tin này."
            "AI_INVALID_TOOL" -> "AI chưa tạo được thao tác hợp lệ. TN chưa thực hiện thao tác."
            "FEATURE_NOT_AVAILABLE" -> "Tính năng này chưa thuộc quyền sử dụng của tài khoản hiện tại."
            "ADDRESS_BOOK_FULL" -> "Sổ địa chỉ đã đủ 20 mục. Hãy xóa một địa chỉ rồi thử lại."
            "ADDRESS_NAME_EXISTS" -> "Tên địa chỉ đã được sử dụng. Hãy chọn tên khác."
            "INVALID_ADDRESS_NAME", "INVALID_ADDRESS", "INVALID_COORDINATES" -> "Thông tin địa chỉ chưa hợp lệ. Kiểm tra tên, địa chỉ và tọa độ rồi thử lại."
            "ADDRESS_NOT_FOUND" -> "Không tìm thấy địa chỉ đã lưu. Hãy tải lại danh sách."
            "DEVICE_ALREADY_REGISTERED" -> "Thiết bị này đã có phiên TN. Hãy khôi phục phiên đã lưu hoặc đăng nhập tài khoản hiện có."
            "GUEST_SESSION_CHANGED", "DEVICE_OWNERSHIP_REQUIRED" -> "Phiên tạm thời hoặc quyền sở hữu thiết bị đã thay đổi. Hãy thử lại trên thiết bị này."
            "PROVIDER_CONFIG_INVALID", "PROVIDER_NOT_CONFIGURED", "ZALO_EGRESS_UNAVAILABLE", "ZALO_REGION_RESTRICTED" -> "Đăng nhập Zalo chưa sẵn sàng trên máy chủ TN. Hãy thử lại sau hoặc dùng tài khoản TN."
            "ASR_NOT_CONFIGURED", "ASR_PROVIDER_DISABLED" -> "Nhận dạng giọng nói chưa được thiết lập trên máy chủ TN. Quản trị viên cần cấu hình ASR; hãy dùng lệnh gõ phím trong lúc chờ."
            "TTS_NOT_CONFIGURED" -> "Giọng đọc TN chưa được thiết lập trên máy chủ TN. Quản trị viên cần cấu hình TTS."
            "STREAMING_UNSUPPORTED" -> "Nhận dạng giọng nói trực tiếp chưa được thiết lập trên máy chủ TN; TN sẽ dùng nhận dạng theo lô."
            "TN_CAPABILITY_UNAVAILABLE", "DRIVING_DISABLED", "MANAGED_NEWS_DISABLED" -> "Tính năng này hiện đang tắt hoặc chưa sẵn sàng trên máy chủ TN."
            "INVALID_TIMEZONE" -> "Múi giờ thiết bị chưa hợp lệ. Kiểm tra cài đặt ngày giờ rồi thử lại."
            "CONFIRMATION_EXPIRED", "CONFIRMATION_USED", "CONFIRMATION_RETIRED" -> "Xác nhận đã hết hiệu lực. Vui lòng gửi lại yêu cầu."
            else -> null
        }
    }
}

/** Only an opaque context label is kept in RAM. The server owns mode and authorization. */
internal class TnAssistantConversation(
    private val clock: () -> Long = android.os.SystemClock::elapsedRealtime,
    private val identifier: () -> String = { UUID.randomUUID().toString() },
) {
    private var owner: Long? = null
    private var device = ""
    private var conversation = ""
    private var lastUse = 0L
    private var latestRequest = ""

    @Synchronized fun request(text: String, requestId: String, deviceId: String, generation: Long,
        active: () -> Boolean): JSONObject {
        if (!active()) throw IOException("Lượt trợ lý đã bị hủy hoặc tài khoản đã thay đổi.")
        val current = clock()
        if (owner != generation || device != deviceId || conversation.isBlank() || current - lastUse >= CONTEXT_IDLE_MS) {
            conversation = identifier()
            owner = generation
            device = deviceId
        }
        lastUse = current
        latestRequest = requestId
        // Omitting mode lets Basic stay commands-only while Premium/Admin use
        // their server-side preference. No client entitlement can enable AI.
        return JSONObject().put("text", text).put("request_id", requestId).put("device_id", deviceId)
            .put("conversation_id", conversation)
            .put("timezone", java.util.TimeZone.getDefault().id)
            .put("client_capabilities", JSONObject()
                .put("basic_alerts", true)
                .put("player_podcast", true))
    }

    @Synchronized fun retire(generation: Long) {
        if (owner != generation) return
        owner = null
        device = ""
        conversation = ""
        lastUse = 0
        latestRequest = ""
    }

    @Synchronized fun ownsTurn(generation: Long, requestId: String, conversationId: String): Boolean =
        owner == generation && latestRequest == requestId && conversation == conversationId

    companion object {
        private const val CONTEXT_IDLE_MS = 30 * 60 * 1000L
        val shared = TnAssistantConversation()
    }
}
