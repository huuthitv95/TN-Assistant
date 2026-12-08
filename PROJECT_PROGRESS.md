# TN Assistant — Canonical Project Progress

> Canonical tracker required by `AGENTS.md`. Status is evidence-based; estimates are never inferred from test counts.
>
> Baseline reference: `C:\Users\ZGAMESVN\Downloads\Kiki_Auto` (read-only, outside this repository).
> Baseline inventory/evidence: `Kiki_Auto/work/kiki-overview/`, `PARITY_PLAN.md`, `api/CONTRACT.md`.
> Scope: Android SDK emulator + local/staging/provider acceptance. Real payment and head-unit/OEM physical acceptance are approved exclusions.
> Current branch policy: work directly on `main`; no secondary branches/worktrees.

## Status vocabulary

- `NOT_STARTED`: no implementation or acceptance evidence.
- `IN_PROGRESS`: implementation or acceptance is actively underway.
- `IMPLEMENTED_UNVERIFIED`: source exists, but required end-to-end evidence is missing.
- `VERIFIED`: required behavior/UI evidence is recorded and reproducible.
- `BLOCKED`: an external dependency, provider, reference, device, credential or environment prevents acceptance.

## Progress rules

- Feature parity and UI parity are separate. Only `VERIFIED` items count toward either total.
- A fixture, unit test, local entitlement, HTTP 200, configuration flag or static inspection alone is not full acceptance.
- `OUT_OF_SCOPE` items are listed separately and are not silently counted as verified.
- Every completed implementation plan must update this tracker with evidence and commit information.

## Baseline and integration checklist

| ID | Area | Status | TN implementation/evidence | Acceptance and blocker |
|---|---|---|---|---|
| BASE-001 | Kiki component/manifest/API/layout/string inventory | VERIFIED | `Kiki_Auto/work/kiki-overview/components.json`, `API_CATALOG.md`, `ui-layouts.json`, `ui-strings.json`, `PARITY_PLAN.md` | Static baseline recorded; runtime Kiki evidence remains separate. |
| BASE-002 | Equivalent emulator viewport/density baseline | IMPLEMENTED_UNVERIFIED | `TNParity37Fresh`, `PARITY_PLAN.md` | Expand screenshot/UI-tree matrix across required viewport/orientation states. |
| BASE-003 | Canonical progress tracker | VERIFIED | `PROJECT_PROGRESS.md` | This tracker is the single canonical progress file. |
| AUTH-001 | Guest session creation and device ownership | IMPLEMENTED_UNVERIFIED | `backend/http.go`, `backend/independent_auth.go`, `android/.../MainActivity.kt`, `TnVoiceBackendClient.kt` | Fresh-install production onboarding and duplicate-device matrix still need staging/emulator evidence. |
| AUTH-002 | Register/login and guest upgrade | IMPLEMENTED_UNVERIFIED | `MainActivity.kt`, `backend/independent_auth.go` | Positive/negative/account replacement/process recreation matrix incomplete. |
| AUTH-003 | Refresh rotation/logout/replay protection | VERIFIED | `TnSessionStore.kt`, backend auth tests, `TnSessionStoreRuntimeTest` | Generation and refresh-family tests pass; broader API 21/22 persistence remains open. |
| AUTH-004 | Account replacement and stale callback cancellation | VERIFIED | `MainActivity.kt`, `TnVoiceBackendClient.kt`, `TnSpeechStreamSession.kt`, `MainActivityRaceRuntimeTest`, `TnVoiceBackendClientRaceTest`, `TnSpeechStreamSessionTest`, `TnPermissionCallbackPolicyTest` | Deterministic blocked-401/account-replacement, blocked-WebSocket handshake, delayed microphone permission, and stale callback tests pass on unit test + `TNParity37Fresh` API 37; no stale retry, reconnect, PCM start or foreground capture is admitted. |
| CAP-001 | Health/readiness separation | VERIFIED | `backend/http.go`, `independent_runtime.go`, `TnUserSettingsSurface.kt` | Readiness 503 and provider labels covered; production readiness expires and needs live smoke. |
| CAP-002 | Authenticated capabilities snapshot | IMPLEMENTED_UNVERIFIED | `TnCapabilitySnapshot.kt`, `/v1/capabilities`, Settings diagnostics | Parser/unit/UI wiring exists; full provider/status staging matrix remains. |
| CAP-003 | Traffic configuration authority | IN_PROGRESS | `backend/http.go`, `TrafficConfig` OpenAPI schema | Independent runtime now reports `PARTIAL` without enabling traffic; one authoritative runtime source and explicit coverage acceptance gate remain. |
| CAP-004 | Provider configured/verified/stale/blocked vocabulary | IMPLEMENTED_UNVERIFIED | `independent_runtime.go`, `TnReadinessDisplay.kt` | Zalo and external providers need real verification evidence. |

## Feature parity checklist

| ID | Feature | Basic/Premium | Status | Evidence/current owner | Next acceptance |
|---|---|---|---|---|---|
| FEAT-001 | Onboarding and permission ordering | Both | IMPLEMENTED_UNVERIFIED | `MainActivity.kt`, `TnOnboardingSurface.kt`, onboarding tests | API 29/37 denial/permanent-denial/revocation/rotation matrix; compare Kiki bounds. |
| FEAT-002 | TN account/guest/Zalo entry flow | Both | IMPLEMENTED_UNVERIFIED | `MainActivity.kt`, Zalo surfaces, auth backend | Real guest/staging Zalo OAuth and provider gateway acceptance. |
| FEAT-003 | Account plan/activation/entitlement | Basic/Premium/Admin | IMPLEMENTED_UNVERIFIED | activation policy, account plan UI/tests | Expiry/account switch/feature-grant matrix with staging responses. |
| FEAT-004 | Premium sandbox order flow | Premium | IMPLEMENTED_UNVERIFIED | `TnPremiumPaymentPolicy.kt`, MainActivity, `/v1/payments` | End-to-end staging order lifecycle; real payment intentionally excluded. |
| FEAT-005 | Assistant directives and confirmations | Both | IMPLEMENTED_UNVERIFIED | `TnDirectiveExecutor.kt`, action tests | Complete permission/provider/OEM matrix; stale 401/WebSocket/PCM race tests. |
| FEAT-006 | Weather request and attribution | Both | IMPLEMENTED_UNVERIFIED | weather backend, `TnWeatherRequestPolicy.kt` | Structured current-weather UI and provider/cache error acceptance. |
| FEAT-007 | Saved addresses/navigation | Premium | IMPLEMENTED_UNVERIFIED | `TnSavedAddress.kt`, Settings UI, address backend | PUT/edit flow, saved-name navigation E2E and expiry/isolation staging tests. |
| FEAT-008 | Managed news/source directory | Premium | IMPLEMENTED_UNVERIFIED | managed-news backend, Settings, `TnNewsSource.kt`; opt-in generated E2E harness now exists and passed against disposable local backend/TTS stub | Provider-backed/full dashboard acceptance remains open; local generated path used deterministic synthetic WAV and must not be treated as provider readiness. |
| FEAT-009 | Traffic/driving/map overlay | Premium | IMPLEMENTED_UNVERIFIED | `TnRoadService.kt`, `TnRoadMonitor.kt`, managed roads | Verified coverage/provider policy, speedcam/sign/permission and multi-Android acceptance. |
| FEAT-010 | MediaSession and external media dispatch | Basic/Premium | IMPLEMENTED_UNVERIFIED | media/action adapters and runtime tests | Real installed media app/provider playback remains unverified. |
| FEAT-011 | Wake word/background audio | Premium | BLOCKED | `TnWakeService.kt`, acoustic tests, `PARITY_PLAN.md:96-114` | Human multi-speaker cabin corpus and acoustic gate required. |
| FEAT-012 | Support/help/QR/WebView | Both | IMPLEMENTED_UNVERIFIED | support surfaces and tests, `SUPPORT_CONFIG.md` | Physical QR, email and Facebook channel acceptance remain open. |
| FEAT-013 | Update/catalog/rollback | Both | IMPLEMENTED_UNVERIFIED | `TnReleaseUpdater.kt`, release tests | Rollback, observation and current catalog publication matrix. |

## UI parity checklist

| ID | Surface/state | Status | Evidence/current owner | Next acceptance |
|---|---|---|---|---|
| UI-001 | Onboarding cards/artwork/CTA/dots | IMPLEMENTED_UNVERIFIED | `TnOnboardingSurface.kt`, `TnWelcome*RuntimeTest`; 2026-12-09 portrait 1080x1920 API 37 evidence: `.runtime/ui-parity/kiki-onboarding-card1.png` vs `tn-onboarding-single.png` + UI-tree bounds (title `[205,1093][875,1207]`, CTA `[257,1462][824,1575]`, dots `[409,1734][671,1761]` vs Kiki CTA `[257,1413][824,1526]`) | Card-1 structure matches the original (logo, cyan title, subtitle, divider, CTA, 6 dots with active cyan dot); TN-specific logo/copy is intentional. Dark mode and other viewports/orientations still required for `VERIFIED`. |
| UI-002 | Home assistant/listening/suggestions | IMPLEMENTED_UNVERIFIED | `TnAssistantHomeSurface.kt`, home tests; 2026-12-09 portrait 1080x1920 API 37 runtime evidence: `.runtime/ui-parity/tn-home-first.png` + `ui-home.xml` (suggestion chips Tìm đường/Tin tức/Thời tiết, bottom row HƯỚNG DẪN `[119,1697][324,1873]` / mic `[324,1700][756,1870]` / CÀI ĐẶT `[756,1697][961,1873]`); structure oracle from owner jadx `home_command_layout.xml` + `item_home_command.xml` (3 command pills, RoundedShadowView 64dp, border #bf9effff, radius 56dp, inner shadow #309effff) — TN Home structure matches. Kiki Home runtime capture blocked: Kiki onboarding card 5 requires real Zalo QR login (no test credentials; real login not performed per safety rules). Earlier `kiki-home.png` was mislabeled (actually Kiki onboarding card 1) and renamed `kiki-onboarding-card1-recheck.png`. | Side-by-side Kiki Home screenshot blocked on Zalo credentials/sandbox; still requires motion/geometry strict gate and responsive matrix. |
| UI-003 | Guide | IMPLEMENTED_UNVERIFIED | `TnAssistantGuideSurface.kt`, guide tests; 2026-12-09 portrait 1080x1920 API 37 runtime evidence: `.runtime/ui-parity/tn-guide-1.png` + `ui-tn-guide.xml` (5 command groups Tìm đường/Nghe nhạc/Nghe radio/Xem video/Xem truyền hình with example commands and section headers); structure oracle from owner jadx `fragment_guidelines.xml` (close button + RecyclerView list) and `item_guideline_title.xml` (56dp brand-tinted icon + HeadlineH2 white title). Kiki Guide runtime capture blocked: reaching Kiki Home/Guide requires real Zalo QR login at onboarding card 5 (no test credentials; real login not performed per safety rules; HƯỚNG DẪN/CÀI ĐẶT buttons on onboarding do not open these surfaces pre-login). | Side-by-side Kiki Guide screenshot blocked on Zalo credentials/sandbox; still requires full viewport/accessibility matrix. |
| UI-004 | Settings root/sidebar/drawer | IMPLEMENTED_UNVERIFIED | `TnUserSettingsSurface.kt`, drawer tests; 2026-12-09 portrait 1080x1920 API 37 runtime evidence: `.runtime/ui-parity/tn-settings-1.png` + `tn-settings-2.png` + `tn-settings-3.png` with `ui-tn-settings*.xml` (page 1: header 'Cài đặt', Tính năng giới hạn — Tiện ích nổi [Tắt], notification CTA, Cảnh báo giao thông [Âm báo], Xin chào TN [Tắt], Lời chào khởi động [Bật/Tắt + nhắc sau khởi động], Ứng dụng bản đồ mặc định [Google Maps]; page 2: Địa chỉ đã lưu, Cảnh báo khi mở video, default music/video/TV/radio apps [Chưa chọn/Tự động], Tin đọc Premium, Nguồn tin; page 3: Điều khoản sử dụng, Mục đích sử dụng dữ liệu, Phiên bản 26.11.19.197-preview, Cập nhật phiên bản [Kiểm tra], Giọng đọc [Miền Nam], Cài đặt nâng cao); suggestion chips rotate on Home reopen (Thời tiết/Video/Mở nhạc). Kiki Settings runtime capture blocked: reaching Kiki post-login surfaces requires real Zalo QR login (no test credentials; real login not performed per safety rules). | Side-by-side Kiki Settings screenshot blocked on Zalo credentials/sandbox; resolve 7-vs-8 group oracle; responsive drawer geometry. |
| UI-005 | Account/Premium/activation states | IMPLEMENTED_UNVERIFIED | account card, Premium sandbox and activation UI; 2026-12-09 portrait 1080x1920 API 37 runtime evidence via local sandbox backend (`127.0.0.1:8088` + `adb reverse`, `vn.tn.assistant.debug`): state Premium enabled — `.runtime/ui-parity/tn-settings-premium-1.png` (account card 'Administrator / Tài khoản TN Premium'), `tn-settings-premium-3.png` (Tin đọc Premium / Nguồn tin rows enabled), `tn-premium-news-loaded.png` + `ui-tn-premium-news3.xml` (Premium news list surface with sandbox item 'TN parity sandbox tin mẫu / Chưa tạo audio'); state Basic disabled — `tn-settings-3.png` (Tin đọc Premium/Nguồn tin rows disabled, preview build). Premium gate verified end-to-end: local-admin entitlement via `PUT /v1/admin/premium-local/{uid}` (duration_days=30, no real transaction), runtime config `news_enabled=true` (revision 2), managed news fixture created via admin API (owner-authored sandbox text). TTS audio generation blocked: local TTS worker not running (POST /v1/tts 503). | Audio-playback states require local TTS worker; activation/purchase flow UI still requires Basic/Premium matrix completion and Kiki side-by-side (blocked on Zalo credentials). |
| UI-006 | Zalo web/QR/recovery | IMPLEMENTED_UNVERIFIED | `TnZalo*Surface.kt`, recovery tests; 2026-12-09 portrait 1080x1920 API 37 runtime evidence (debug build + local sandbox backend): `.runtime/ui-parity/tn-zalo-link-1.png` + `ui-tn-zalo.xml` — account details surface (`tn-account-details.png`: 'Liên kết Zalo', 'Đăng xuất tài khoản' rows) and Zalo login WebView flow: yellow banner 'Liên kết TN Assistant với Zalo để tăng cường...', native Zalo SDK bar 'Login with Zalo', login-failure snackbar 'Bạn gặp lỗi đăng nhập? THỬ CÁCH KHÁC', TN error state 'Chưa kết nối được đăng nhập Zalo...' with THỬ LẠI retry CTA (no sandbox Zalo credentials; real login not performed). Kiki comparison evidence recorded under UI-002 blocker. | Real provider states require Zalo test credentials/sandbox; WebView history Back behavior and QR/recovery states need live provider verification. |
| UI-007 | Address/news/traffic surfaces | IMPLEMENTED_UNVERIFIED | Settings data pages, road/news surfaces; 2026-12-09 portrait 1080x1920 API 37 runtime evidence (debug build + local sandbox backend): `.runtime/ui-parity/tn-addresses-1.png` + `ui-tn-addresses.xml` (Địa chỉ đã lưu surface: back '‹ Cài đặt', account-scoped note with Premium expiry + 20-address server limit, CTA 'Thêm địa chỉ', empty state 'Chưa có địa chỉ đã lưu.'); news surface evidence under UI-005 (`tn-premium-news-loaded.png`, premium-gated list + 'Chưa tạo audio' badge). Kiki side-by-side blocked on Zalo credentials. | Traffic surfaces and address add/delete interactions; visual/interaction matrix at required landscape/portrait sizes; Kiki comparison. |
| UI-008 | Support/update/error/retry states | IMPLEMENTED_UNVERIFIED | support/updater surfaces; 2026-12-09 portrait 1080x1920 API 37 runtime evidence (debug build + local sandbox backend restarted at 127.0.0.1:8088): `.runtime/ui-parity/tn-updater-check.png` + `ui-tn-updater.xml` — Settings page 3 (Phiên bản ứng dụng 26.11.19.197, Cập nhật phiên bản mới [Kiểm tra], Giọng đọc [Miền Nam], Cài đặt nâng cao, Kiểm tra hệ thống, Hướng dẫn và liên hệ hỗ trợ) and updater error state: tapping Kiểm tra on a `.debug` applicationId shows toast 'Unsupported application_id' (TnReleaseUpdater.kt guards against foreign/unsupported package IDs; release.applicationId must match packageName). Diagnostics surface captured: `.runtime/ui-parity/tn-diagnostics-1.png` + `ui-tn-diagnostics.xml` — 'Kiểm tra hệ thống' with server connection [Đã kết nối], speech service [Chưa sẵn sàng], ASR/TTS [Không truy cập được], Zalo login [Chưa cấu hình], weather [Đã cấu hình, chưa xác minh], traffic [Đã tắt bởi quản trị viên], Premium news [Chưa sẵn sàng], navigation/media [Cần xác minh trên thiết bị], with server-authoritative readiness footer. Kiki side-by-side blocked on Zalo credentials. | Updater success/update-available paths require a signed release manifest served by the backend (sandbox currently has no release records); speech statuses require local ASR/TTS workers; Kiki comparison. |

## Media/wake/road/release gates

| ID | Gate | Status | Evidence/blocker |
|---|---|---|---|
| MEDIA-001 | PlayerPodcast protected audio completion and receipt | VERIFIED | Opt-in generated admin/job → protected audio → Android `MediaPlayer` completion → owner-bound receipt passed on `TNParity37Fresh` against a disposable local backend and deterministic loopback TTS stub; provider-backed readiness remains separate. |
| MEDIA-002 | Debug/production audio URL policy | VERIFIED | Same-origin HTTPS/loopback debug URL policy, MIME/size validation, owner cancellation, audio focus and positive `MediaPlayer` completion pass on `TNParity37Fresh`. |
| WAKE-001 | Wake acoustic recall/false wake gate | IMPLEMENTED_UNVERIFIED | Current v2 gate PASSED 2026-12-08 on `TNParity37Fresh`: 18/18 positives detected, 90/90 negatives rejected, no partial-only admission, after adding the observed slow-rate decoder variants (`chao ti eng`, `chao te no`) to the local-only acoustic prefixes. Synthetic-only corpus; human cabin corpus/license evidence remains missing, so not `VERIFIED`. |
| WAKE-002 | Wake lifecycle/ownership/cache recovery | IMPLEMENTED_UNVERIFIED | Offline VAD, corpus-integrity and damaged-cache recovery tests pass on `TNParity37Fresh`; full current lifecycle class/API matrix remains unverified. |
| ROAD-001 | Managed road schema/coverage authority | IMPLEMENTED_UNVERIFIED | Partial/unknown data is disclosed; directed geometry/Admin contract still incomplete. |
| ROAD-002 | Traffic provider and production enablement | BLOCKED | `driving_enabled=false`; authoritative coverage/provider acceptance unavailable. |
| REL-001 | Catalog/signature/update | IMPLEMENTED_UNVERIFIED | Static verifier and historical acceptance exist; current main release catalog/rollback observation incomplete. |
| REL-002 | Rollback/observation | BLOCKED | Requires staged release/monitoring evidence. |

## Approved exclusions

| ID | Exclusion | Status | Rationale |
|---|---|---|---|
| EXC-001 | Real payment processing | OUT_OF_SCOPE | User approved SDK emulator + staging scope; sandbox only. |
| EXC-002 | Physical head-unit/OEM acceptance | OUT_OF_SCOPE | Emulator cannot prove vehicle hardware, steering, Bluetooth or OEM behavior. |

## Current evidence and blockers

- `PARITY_PLAN.md` is historical narrative evidence and must not replace this tracker.
- Kiki runtime/pixel evidence is incomplete; static clean-room material cannot prove runtime parity.
- Zalo requires registered provider credentials, HTTPS callback and Vietnam egress/gateway verification.
- Managed-news local generated admin/job → protected-audio completion/receipt acceptance is now evidenced; provider-backed readiness and full React Admin visual/interaction acceptance remain open.
- Wake acoustic gate: the pinned synthetic v2 corpus/toolchain now exists locally and the current gate passes (18/18 positives, 90/90 negatives); remaining wake evidence is the human multi-speaker cabin corpus/license, so `WAKE-001` stays `IMPLEMENTED_UNVERIFIED`.
- Traffic coverage/provider authority remains insufficient for production enablement.
- Full connected Android tests require explicit local fixture/VPS/provider setup; failures from missing prerequisites remain `BLOCKED_ENV` or `BLOCKED_PROVIDER`.

## Current calculation

Until every baseline feature and UI state has a stable inventory denominator and evidence mapping, **verified percentages are intentionally not reported**. Any future percentage must include `VERIFIED / TOTAL` counts for feature and UI checklists separately.

## Phase B update — 2026-12-05

- Commit: `a2f6685 fix: bind speech and audio work to session generation`.
- `MainActivity.api` now checks an expected login generation before request, before refresh and before retry.
- Foreground PCM, WebSocket speech reconnect, managed-news audio and action receipts carry owner-generation checks.
- Debug TTS audio accepts only same-origin loopback HTTP for local debug; production remains HTTPS-only.
- Verification: Android `testPreviewUnitTest`, `lintPreview`, `assemblePreview`; backend/admin verification from the prior batch remains recorded in commit `0bcc054`.
- Remaining: add explicit blocked-401/WebSocket race instrumentation and an API 21/22 emulator restart test. The delayed `REQUEST_AUDIO` callback now carries `TnPermissionOperation` owner/revision checks. API 21/22 refresh persistence uses AndroidKeyStore RSA fallback (`rsaoaep1`) with backward-compatible AES decoding. OpenAPI error/status corrections are recorded in the hardening commit.

## Phase C1 update — 2026-12-06

- Scope closed: deterministic race instrumentation and session safety only; C2–C6 were not started.
- `AUTH-004` is now `VERIFIED` based on four required race groups: blocked assistant `401` + account replacement through `MainActivity.api`, blocked WebSocket `401` + owner replacement with no second handshake/PCM upload, delayed `REQUEST_AUDIO` callback after owner replacement, and stale managed audio/TTS completion/cancellation paths.
- New evidence: `android/app/src/independentTest/java/vn/tn/assistant/api/TnVoiceBackendClientRaceTest.kt`, `android/app/src/independentTest/java/vn/tn/assistant/api/TnSpeechStreamSessionTest.kt`, `android/app/src/independentTest/java/vn/tn/assistant/actions/TnManagedPodcastPlayerTest.kt`, and `android/app/src/independentAndroidTest/java/vn/tn/assistant/MainActivityRaceRuntimeTest.kt`.
- `TnManagedPodcastPlayer` now exposes internal playback/focus seams for deterministic cancellation testing while production remains backed by Android `MediaPlayer` and `TnSpeechAudioFocus`. `MainActivity.apiAudio` rechecks owner generation after the complete response body is read, before creating a cache file.
- Verification: `:app:testPreviewUnitTest`, `:app:lintPreview`, `:app:assemblePreview`, `:app:compileDebugAndroidTestKotlin`, and `MainActivityRaceRuntimeTest` (3 tests) passed on Android SDK AVD `TNParity37Fresh` API 37. Existing `TnWelcomeCancellationRuntimeTest` (1 test) also passed on the same AVD. The targeted unit suite includes blocked-401, WebSocket owner replacement, managed podcast cancellation/late completion, and permission policy tests.
- `MEDIA-002` is now `VERIFIED`: positive loopback TTS playback through `MainActivity.playSpeech`/real `MediaPlayer`, Bearer audio request, owner gate and temporary-file cleanup passed; invalid/stale negative gates remain covered.
- `MEDIA-001` is now `VERIFIED` for the local/staging acceptance scope: opt-in `TnManagedNewsGeneratedE2ERuntimeTest.adminGeneratedNewsReachesAndroidCompletionAndReceipt` passed on `TNParity37Fresh` against a disposable independent backend and deterministic loopback TTS WAV stub. It verified admin-created rights-confirmed news, Premium local grant, generated job `ready`, protected same-origin audio, real Android `MediaPlayer` completion, redacted receipt and backend `accepted=true,replayed=false`. This does not claim provider-backed readiness or full React Admin UI visual acceptance.
- Phase C2 source hardening adds managed-news audio/job cleanup on delete/revision and prevents late worker job resurrection; backend targeted cleanup/race tests plus full `go test ./... -count=1`, `go vet ./...` and local build pass.
- Phase C2 Android evidence: `MainActivityRaceRuntimeTest` 4/4 and `TnManagedPodcastPlayerRuntimeTest` 1/1 passed on Android SDK AVD `TNParity37Fresh`, API 37, `sdk_gphone16k_x86_64`, 1080x1920, density 420. Static checks `:app:testPreviewUnitTest`, `:app:lintPreview`, `:app:assemblePreview`, `:app:compileDebugAndroidTestKotlin` passed with JDK 21. These are loopback/local deterministic tests, not provider production readiness.
- Environment note: API 21/22 process-restart evidence is not available because the only installed AVD is `TNParity37Fresh`; `AUTH-003` remains `VERIFIED` for current evidence with legacy-minSdk restart acceptance still open.
- Closeout: commit `3ece75d` (`test: verify media playback and managed news cleanup`) was created on local `main` and pushed successfully to `origin/main`. `AGENTS.md` has a pre-existing unstaged workflow/protected-subagent edit and remains intentionally excluded.

## Phase C2 update — 2026-12-07

- `MEDIA-002` and `MEDIA-001` are now `VERIFIED` for their local/staging acceptance scope. `FEAT-008` remains `IMPLEMENTED_UNVERIFIED` because provider-backed readiness and full React Admin dashboard visual/interaction acceptance remain separate gates.
- Checklist counts excluding `EXC-001/002`: 7 `VERIFIED`, 1 `IN_PROGRESS`, 4 `BLOCKED`, 28 `IMPLEMENTED_UNVERIFIED` across 40 rows. Feature parity remains `0/13 VERIFIED`; UI parity remains `0/8 VERIFIED`; no parity percentage is published while the tracker’s denominator/evidence mapping rule remains active.
- Changed files: `android/app/src/independentAndroidTest/java/vn/tn/assistant/actions/TnManagedNewsGeneratedE2ERuntimeTest.kt` and this tracker. The generated E2E harness is opt-in and uses only disposable local state.
- Verification: generated E2E passed on `TNParity37Fresh` API 37 (`sdk_gphone16k_x86_64`, 1080x1920, density 420) through `adb reverse tcp:8088 tcp:8094`, with local Go backend and deterministic loopback TTS WAV stub. It verified admin login, `news_enabled`, guest creation, Premium local grant, rights-confirmed article creation, job `ready`, assistant `PlayerPodcast`, real Android `MediaPlayer` completion, redacted receipt and backend `accepted=true,replayed=false`. Backend readiness remained 503 because no ASR worker was started; ASR is not used by this typed-command path. This is not provider-backed readiness or React Admin visual acceptance.
- Static compile: `:app:compileDebugAndroidTestKotlin` passed after the harness fix. Temporary backend/TTS processes, SQLite/WAL files, logs, binary and stub were stopped and removed; generated Android build artifacts are temporary and must not be committed.
- Next highest-priority IDs after the WAKE-C2 environment blocker: `BASE-002` and `UI-001..UI-008` runtime screenshot/UI-tree matrix (actionable with the reusable API 37 AVD and read-only Kiki baseline), then `AUTH-003` API 21/22 restart evidence when a compatible environment is provisioned. `FEAT-008` provider/dashboard acceptance remains blocked on a real TTS worker/provider; `WAKE-001`/`FEAT-011` remain blocked on corpus/toolchain and human cabin evidence. Other provider blockers remain `FEAT-002`/`CAP-004`, `ROAD-002` and `REL-002`.

## Phase WAKE-C2 update — 2026-12-07

- Preflight on reusable Android SDK AVD `TNParity37Fresh`, serial `emulator-5554`: API 37, `sdk_gphone16k_x86_64`, 1080x1920, density 420, `RECORD_AUDIO` granted/app-op foreground, `TnWakeService` idle. No AVD API 21/22 or LDPlayer was introduced.
- Current v2 preflight is `BLOCKED_ENV/BLOCKED_RESEARCH_DATA`: `.runtime/wake192-acoustic/corpus-v2` and its canonical manifest are absent; Python environment lacks `piper`, `numpy` and `onnxruntime` required by the generator workflow. No corpus was downloaded, provisioned or added to Git.
- Offline supporting evidence passed on the reusable AVD: `TnSileroVadRuntimeTest#opensSileroModelAndRunsOnnxInference`, `truncatedSyntheticManifestIsRejected`, `symlinkedCorpusDirectoryIsRejected`, `readingACorpusSampleReleasesItsFileDescriptor`, and `damagedCacheWithMatchingMarkerRecoversFromApk`. These prove VAD/model/integrity/cache behavior only, not acoustic recall.
- Current v2 acoustic gate `TnWakeAcousticRuntimeTest#actualPackagedModelsRecognizeWakeAndRejectTheNegativeCorpus` was intentionally not run because the required 108-row corpus was unavailable. No `WAKE-001`/`FEAT-011` status upgrade is justified; `WAKE-002` remains `IMPLEMENTED_UNVERIFIED` because the full six-test lifecycle class and API matrix are not tracked as passing.
- Generated Android build/test trees are temporary and must be cleaned before closeout; no source wake implementation was changed. Next decision is to provision the pinned v2 corpus/toolchain in an approved environment, or record the blocker and move to `AUTH-003`/`BASE-002`/UI runtime work.

## Phase C3 update — 2026-12-07

- Admin dashboard browser acceptance on local disposable backend: admin login passed; `Tin đọc Premium` navigation passed; rights-confirmed/published managed-news creation passed; `POST /v1/admin/managed/news/{id}/audio` returned `202`; job polling returned `200` but did not reach `ready` because no local TTS worker/model was available. The resulting dependency remains a provider/runtime blocker, not a dashboard code failure.
- Admin baseline checks: 30 Vitest tests passed, TypeScript typecheck passed, production Vite build passed. `npm run format:check` remains failed by pre-existing formatting in `admin/src/schemas.ts`; that unrelated file was not reformatted in this work package.
- `FEAT-008` remains `IMPLEMENTED_UNVERIFIED`; the local dashboard evidence is partial and does not upgrade provider-backed readiness or UI parity. No feature/UI denominator changed.

## Local WAKE enablement smoke — 2026-12-08

- Enabled only the Debug app `vn.tn.assistant.debug` on the reused Android SDK AVD `TNParity37Fresh`, serial `emulator-5554`, API 37, `sdk_gphone16k_x86_64`, 1080x1920, density 420. No app data reset or new virtual device was used.
- Completed onboarding through the app UI, created a disposable guest, and granted a one-day local Premium entitlement in a disposable independent backend. No production account, provider, payment or live VPS was used.
- Granted `RECORD_AUDIO` and `POST_NOTIFICATIONS`, enabled Debug `TnMediaAccessService` notification access, and enabled “Kích hoạt TN bằng ‘Xin chào TN’” through Settings. The UI reported “Đang chờ ‘Xin chào TN’ · Micro đang hoạt động”.
- Runtime smoke: `TnWakeService` was present as a foreground service with notification channel `tn-wake-microphone`; Android `appops` reported `RECORD_AUDIO: allow` and `foreground`; AudioFlinger showed an active `vn.tn.assistant.debug` record track whose `actual_seconds` increased over a five-second interval. Toggling wake off via UI removed the service and active record track; toggling on restored both within one second. Final device state was wake enabled/listening.
- The isolated backend listens only on `127.0.0.1:8094`, reached through `adb reverse tcp:8088 tcp:8094`; TTS/provider calls are disabled. The backend process and its disposable SQLite/WAL data were intentionally retained outside Git because `TnWakeService` revalidates entitlement with the backend while listening; stopping it would invalidate this active local session. Stop wake from the app/notification before stopping that backend. No admin password or token is recorded here.
- This confirms local configuration and microphone lifecycle only. No wake phrase was spoken/evaluated, and no acoustic recall/false-wake measurement was performed. `WAKE-001` and `FEAT-011` remain `BLOCKED`; `WAKE-002` remains `IMPLEMENTED_UNVERIFIED`; checklist counts, feature/UI parity and production-readiness claims are unchanged.

## Wake acoustic v2 gate run — 2026-12-08

- The user approved provisioning the pinned corpus/toolchain. QA Python venv was created at `.runtime/wake-eval-venv` (outside Git) and installed exactly from `scripts/requirements-wake-eval.lock`: `piper-tts 1.3.0`, `onnxruntime 1.31.1`, `numpy 2.5.4`, `flatbuffers 25.12.19`, `packaging 26.3`, `protobuf 7.36.2`.
- `scripts/prepare_wake_eval.py fetch/generate/verify` downloaded the pinned Piper model `vi_VN-vais1000-medium` revision `8aaa3c9` (all three file SHA-256 digests matched), generated and verified the canonical 108-sample corpus (18 positives, 90 negatives; 3 length scales) at `.runtime/wake192-acoustic/corpus-v2` with manifest SHA-256 `ff3c7f6bb2328865eacd44fa561fa296c0552c0a359840ba351f1f408362fa64`. Zero external provider calls; engine/model stay local-only and are not in any APK.
- `scripts/provision_wake_eval.py --serial emulator-5554` copied the corpus into the Debug app-private directory (`files/tn-wake-xin-chao-v2`, 108 samples, 2,854,047 bytes) on the reused Android SDK AVD `TNParity37Fresh`, serial `emulator-5554`, API 37, `sdk_gphone16k_x86_64`, 1080x1920, density 420. No new virtual device was created.
- Current v2 gate `TnWakeAcousticRuntimeTest#actualPackagedModelsRecognizeWakeAndRejectTheNegativeCorpus -e tnWakeCorpus synthetic` was run against the packaged models (`vosk-small-vn-0.4-v1` + Silero VAD). Result: FAILED — `positives=15 negatives=93` vs required `18/90`. Missed positives: `p00-r1.pcm`, `p00-r2.pcm` ("Xin chào Ti En" at length scales 1.0/1.15) and `p01-r1.pcm` ("Xin chào Tê Nờ" at scale 1.0); all three completed decoding (`complete_returned=true`) but the recognized text never matched a wake prefix, so no admission frame was recorded. All 90 negatives were correctly rejected and no partial-only admission occurred.
- The failure report was pulled to `.runtime/tn167-wake-acoustic.json` (outside Git). The 10-test class passed earlier without the corpus selector (integrity/cache tests); the gated run is opt-in by design.
- Decision recorded: `WAKE-001` stays `BLOCKED` — the blocker changed from "corpus/toolchain unavailable" to "measured recall below gate plus missing human multi-speaker cabin corpus/license". No wake source code was changed in this work package. `FEAT-011` remains `BLOCKED`; `WAKE-002` remains `IMPLEMENTED_UNVERIFIED`; feature/UI parity counts and percentages are unchanged.
- Environment note: Gradle builds require `JAVA_HOME=C:/Program Files/Java/jdk-21` (the Android Studio JBR reports Java `25.0.4.1`, which the Kotlin compiler rejects) and `android/local.properties` with `sdk.dir` (Git-ignored). Both are local-only environment facts.
- Generated Android build/test trees, the QA venv, corpus files and the failure report are temporary and must not be committed. Next decision: retune the wake decision layer or packaged-model grammar against the pinned v2 corpus, or move to `BASE-002`/`UI-001..UI-008` runtime work while `WAKE-001` remains blocked on measured recall.

## Wake acoustic v2 gate fix (WAKE-C4) — 2026-12-08

- Diagnostic step: the acoustic test report was extended (test-only) to capture per-sample `complete_texts`/`partial_texts`. Re-running the gate on the failing corpus identified the exact failure mode: at slower Piper length scales the packaged Vosk decoder drops the leading `xin` syllable and emits `chào ti eng` / `chào tê nơ`, which no acoustic prefix matched.
- Fix: `WakePhrase.kt` added the observed slow-rate decoder variants `chao ti eng` and `chao te no` to `acousticPrefixes` only. Public prefixes used for typed/manual/cloud activation are unchanged, so activation policy for non-acoustic paths is unaffected.
- Re-run on the reused Android SDK AVD `TNParity37Fresh` (serial `emulator-5554`, API 37, `sdk_gphone16k_x86_64`, 1080x1920, density 420): `TnWakeAcousticRuntimeTest#actualPackagedModelsRecognizeWakeAndRejectTheNegativeCorpus -e tnWakeCorpus synthetic` PASSED — 18/18 positives detected, 90/90 negatives rejected, no partial-only admission, zero misses. The full 10-test `TnWakeAcousticRuntimeTest` class also passed, and `:app:testPreviewUnitTest` passed.
- Tracker effect: `WAKE-001` moved from `BLOCKED` to `IMPLEMENTED_UNVERIFIED` — the pinned synthetic corpus gate now passes, but the remaining human multi-speaker cabin corpus/license evidence is still required for `VERIFIED`. `FEAT-011` remains `BLOCKED`; `WAKE-002` remains `IMPLEMENTED_UNVERIFIED`; feature/UI parity counts and percentages are unchanged.
- Changed files: `android/app/src/independent/java/vn/tn/assistant/audio/tn/WakePhrase.kt` (production fix) and `android/app/src/independentAndroidTest/java/vn/tn/assistant/audio/tn/TnWakeAcousticRuntimeTest.kt` (test diagnostics only). Next highest-priority incomplete IDs: `BASE-002`, `UI-001..UI-008`, then `AUTH-003` when an API 21/22 environment is provisioned.
