// Generated from api/openapi.json. Edit backend/generate_openapi.py, then regenerate.

export interface ErrorDetail {
  "code": string;
  "message": string;
}

export interface ErrorBody {
  "error": ErrorDetail;
}

export interface User {
  "id": string;
  "name": string;
  "role": string;
  "username"?: string;
  "device_limit"?: number;
}

export interface Device {
  "id": string;
  "name"?: string;
  "user_id"?: string;
  "created_at"?: string;
  "capabilities"?: Record<string, unknown>;
}

export interface AuthSession {
  "access_token": string;
  "refresh_token": string;
  "expires_in": number;
  "user": User;
  "device": Device;
}

export interface Product {
  "id": string;
  "name": string;
  "description"?: string;
  "price": number;
  "currency": string;
  "duration_days": number;
  "features"?: Array<string>;
}

export interface Order {
  "id": string;
  "user_id"?: string;
  "status": string;
  "product_id": string;
  "amount": number;
  "currency": string;
  "checkout_url": string;
  "sandbox": boolean;
  "created_at"?: string;
  "duplicate"?: boolean;
}

export interface Directive {
  "type": string;
  "payload": Record<string, unknown>;
}

export interface SourceCitation {
  "title": string;
  "url": string;
}

export interface Confirmation {
  "type": string;
  "summary": string;
  "expires_in_ms": number;
  "mode": string;
}

export interface AssistantResponse {
  "session_id": string;
  "request_id"?: string;
  "conversation_id"?: string;
  "replayed"?: boolean;
  "confirmation_required"?: boolean;
  "confirmation_token"?: string;
  "confirmation"?: Confirmation;
  "source"?: string;
  "text": string;
  "utterance": string;
  "directives": Array<Directive>;
  "sources"?: Array<SourceCitation>;
  "provider_latency_ms": number;
}

export interface SpeechEvent {
  "type": string;
  "text"?: string;
  "request_id"?: string;
  "error"?: ErrorDetail;
}

export interface SpeechResult {
  "text": string;
  "request_id"?: string;
  "provider_latency_ms"?: number;
  "source"?: string;
  "language"?: string;
}

export interface TTSResult {
  "url": string;
  "mime_type"?: string;
  "provider_latency_ms": number;
}

export interface Entitlement {
  "id": string;
  "product_id"?: string;
  "source"?: string;
  "starts_at"?: string;
  "expires_at"?: string;
  "duplicate"?: boolean;
}

export interface LocalPremium {
  "enabled": boolean;
  "local": boolean;
  "user_id": string;
  "upstream_granted": boolean;
  "starts_at"?: string;
  "expires_at"?: string;
}

export interface AccountPlan {
  "kind": string;
  "expires_at": string | null;
  "server_time": string;
}

export interface Me {
  "user": User;
  "device": Device;
  "entitlements": Array<Entitlement>;
  "premium_features"?: Record<string, unknown>;
  "local_premium"?: LocalPremium;
  "account_plan"?: AccountPlan;
  "device_limit": number;
}

export interface Settings {
  "map_package"?: string;
  "music_package"?: string;
  "video_package"?: string;
  "tv_package"?: string;
  "radio_package"?: string;
  "media_package"?: string;
  "conversation_idle_timeout_ms"?: number;
  "command_end_silence_ms"?: number;
  "ai_mode"?: string;
  "wake_word_enabled"?: boolean;
  "wake_word_data_sharing"?: boolean;
  "welcome_enabled"?: boolean;
  "volume"?: number;
  "traffic_enabled"?: boolean;
  "traffic_warning_mode"?: string;
  "traffic_overspeed_offset"?: number;
  "traffic_always_on_map"?: boolean;
  "private_mode"?: boolean;
  "agent_voice"?: string;
}

export interface HistoryEntry {
  "id": string;
  "kind": string;
  "text": string;
  "result"?: Record<string, unknown>;
  "created_at"?: string;
}

export interface Content {
  "id": string;
  "kind": string;
  "title": string;
  "body"?: string;
  "url"?: string;
  "published"?: boolean;
}

export interface Diagnostic {
  "id": string;
  "kind": string;
  "message": string;
  "details"?: Record<string, unknown>;
  "user_id"?: string;
  "created_at"?: string;
}

export interface Release {
  "id"?: string;
  "available"?: boolean;
  "application_id"?: string;
  "version_code"?: number;
  "version_name"?: string;
  "url"?: string;
  "sha256"?: string;
  "min_sdk"?: number;
  "notes"?: string;
  "published"?: boolean;
}

export interface Link {
  "code": string;
  "status"?: string;
  "expires_at": string;
  "qr_payload"?: string;
  "source"?: string;
  "reauth_required"?: boolean;
}

export interface ActivationCode {
  "id": string;
  "code": string;
  "product_id": string;
  "uses": number;
  "expires_at"?: string;
  "created_at"?: string;
}

export interface ActivationCodeUpdate {
  "id": string;
  "uses": number;
}

export interface Provider {
  "mode": string;
  "url": string;
  "stream_url"?: string;
  "token_env"?: string;
  "device_token_env"?: string;
  "api_key_env"?: string;
  "secret_env"?: string;
  "uid"?: string;
  "client_app_type"?: string;
  "version"?: string;
  "header_env"?: Record<string, string>;
  "options"?: Record<string, unknown>;
  "configured"?: boolean;
}

export interface Providers {
  "asr"?: Provider;
  "nlu"?: Provider;
  "tts"?: Provider;
  "zalo"?: Provider;
  "traffic"?: Provider;
  "wake_word"?: Provider;
  "driving"?: Provider;
  "action_log"?: Provider;
  "welcome"?: Provider;
}

export interface Health {
  "status": string;
  "sandbox": boolean;
  "providers": Record<string, unknown>;
}

export interface Readiness {
  "ready"?: boolean;
  "status"?: string;
  "revision"?: number;
  "generation"?: number;
  "checks"?: Record<string, unknown>;
  "external_dependencies"?: Array<string>;
}

export interface GuestRequest {
  "device_id": string;
  "device_name": string;
}

export interface LoginRequest {
  "username": string;
  "password": string;
  "device_id"?: string;
  "device_name"?: string;
}

export interface RefreshRequest {
  "refresh_token": string;
}

export interface ZaloStartRequest {
  "device_id": string;
  "device_name": string;
}

export interface ZaloStartResponse {
  "url": string;
  "qr_payload": string;
  "user_code": string;
  "state": string;
  "client_proof": string;
  "callback_url": string;
  "expires_in": number;
}

export interface ZaloStatusRequest {
  "state": string;
  "client_proof": string;
  "device_id": string;
}

export interface ZaloStatusResponse {
  "status": string;
}

export interface ZaloCompleteRequest {
  "state": string;
  "client_proof": string;
  "device_id": string;
  "code"?: string;
}

export interface AssistantRequest {
  "text": string;
  "session_id"?: string;
  "request_id"?: string;
  "conversation_id"?: string;
  "mode"?: string;
  "confirmation_token"?: string;
  "device_id"?: string;
  "lat"?: number;
  "lon"?: number;
  "managed_news_id"?: string;
  "timezone"?: string;
  "client_capabilities"?: Record<string, boolean>;
  "asr_request_id"?: string;
  "session_state"?: string;
}

export interface SpeechStart {
  "type": string;
  "session_id": string;
  "sample_rate": number;
  "channels": number;
  "encoding": string;
}

export interface OK {
  "ok": boolean;
}

export interface DeviceEventRequest {
  "event_id": string;
  "kind": string;
  "occurred_at": string;
  "data": Record<string, unknown>;
}

export interface DeviceActionResultRequest {
  "request_id": string;
  "action_id": string;
  "result": string;
  "details"?: Record<string, unknown>;
}

export interface AIProvider {
  "id": string;
  "kind": string;
  "model": string;
  "endpoint"?: string;
  "enabled": boolean;
  "priority"?: number;
  "max_requests_per_day"?: number;
  "max_output_tokens"?: number;
  "api_key"?: string;
  "key_configured"?: boolean;
  "project_alias"?: string;
  "quota_group"?: string;
  "free_tier_verified"?: boolean;
}

export interface Probe {
  "status": string;
  "checked_at"?: string;
  "latency_ms"?: number;
  "code"?: string;
}

export interface ProviderState {
  "quota_group": string;
  "requests_reserved"?: number;
  "local_daily_limit"?: number;
  "usage_day"?: string;
  "reset_timezone"?: string;
  "cooldown_until"?: string;
  "probe"?: Probe;
}

export interface AIProviders {
  "providers": Array<AIProvider>;
  "revision"?: number;
  "independent"?: boolean;
  "states"?: Record<string, ProviderState>;
}

export interface LocationAddress {
  "lat": number;
  "lon": number;
  "name"?: string;
  "fullAddress"?: string;
}

export interface LocationParserResult {
  "lat": number;
  "lon": number;
  "name"?: string;
  "address"?: string;
  "type"?: string;
  "is_closed"?: boolean;
  "rating"?: number;
}

export interface AssistantLocationRequest {
  "request_id": string;
  "action_id": string;
  "operation": string;
  "parser_result"?: LocationParserResult;
}

export interface AssistantLocationResponse {
  "request_id": string;
  "action_id": string;
  "operation": string;
  "status": string;
  "replayed": boolean;
  "address"?: LocationAddress;
  "direction"?: Record<string, unknown>;
  "speech"?: Record<string, unknown>;
}

export interface TrafficViolationRow {
  "dateTime"?: string;
  "location"?: string;
  "offence"?: string;
  "amount"?: string;
  "status"?: string;
}

export interface TrafficCheckResponse {
  "violations": Array<TrafficViolationRow>;
}

export interface TrafficStatusResponse {
  "status": string;
}

export interface TrafficConfig {
  "enabled": boolean;
  "configured": boolean;
  "status": string;
  "reason": string;
}

export interface AssistantTrafficUploadRequest {
  "request_id": string;
  "action_id": string;
  "violations": Array<TrafficViolationRow>;
}

export interface AssistantTrafficUploadResponse {
  "request_id": string;
  "action_id": string;
  "status": string;
  "transport_ack": boolean;
  "replayed": boolean;
}

export interface UserList {
  "items": Array<User>;
}

export interface DeviceList {
  "items": Array<Device>;
}

export interface ProductList {
  "items": Array<Product>;
}

export interface OrderList {
  "items": Array<Order>;
}

export interface HistoryEntryList {
  "items": Array<HistoryEntry>;
}

export interface ContentList {
  "items": Array<Content>;
}

export interface DiagnosticList {
  "items": Array<Diagnostic>;
}

export interface ReleaseList {
  "items": Array<Release>;
}

export interface ActivationCodeList {
  "items": Array<ActivationCode>;
}

export interface RegisterRequest {
  "username": string;
  "password": string;
  "name"?: string;
  "device_id"?: string;
  "device_name"?: string;
}

export interface DrivingAreaRequest {
  "lat": number;
  "lon": number;
  "bearing"?: number | null;
  "radius_m"?: number;
}

export interface WakeWordResponse {
  "detected": boolean;
  "score"?: number;
  "wake_word"?: string;
  "request_id"?: string;
  "provider_latency_ms"?: number;
}

export interface ManagedRoad {
  "id"?: string;
  "kind": string;
  "latitude": number;
  "longitude": number;
  "bearing": number;
  "max_speed"?: number | null;
  "name"?: string;
  "type"?: string;
  "road_group"?: string;
  "start_latitude"?: number;
  "start_longitude"?: number;
  "end_latitude"?: number;
  "end_longitude"?: number;
  "source": string;
  "license": string;
  "source_updated_at": string;
}

export interface ManagedNews {
  "id"?: string;
  "title": string;
  "text": string;
  "source": string;
  "license": string;
  "source_updated_at": string;
  "rights_confirmed": boolean;
  "published"?: boolean;
}

export interface NewsSource {
  "id": string;
  "name": string;
  "url": string;
  "region": string;
  "category": string;
  "language": string;
}

export interface SavedAddress {
  "id": string;
  "name": string;
  "address": string;
  "lat"?: number;
  "lon"?: number;
  "created_at": string;
  "updated_at": string;
}

export interface ManagedNewsPlayRequest {
  "client_capabilities": Record<string, boolean>;
}

export interface SavedAddressInput {
  "name": string;
  "address": string;
  "lat"?: number;
  "lon"?: number;
}
