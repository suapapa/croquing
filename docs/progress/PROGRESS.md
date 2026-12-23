# Croquing — 구현 진도

> **자동 생성 문서** — 직접 수정하지 마세요.  
> 소스: [`workitems.json`](workitems.json) · 갱신: `make progress`

마지막 갱신: **2026-12-23 11:47 KST**

## Phase A — 백엔드 (001-017)

진행: **17 / 17** (100%)

| Index | 상태 | 제목 | deps | 산출물 검증 |
|-------|------|------|------|-------------|
| **001** | ✅ done | [BE] 프로젝트 스캐폴딩 | — | ✓ |
| **002** | ✅ done | [BE] 설정·환경변수 | 001 | ✓ |
| **003** | ✅ done | [BE] HTTP 서버 골격 | 002 | ✓ |
| **004** | ✅ done | [BE] 로비 도메인 모델 | 001 | ✓ |
| **005** | ✅ done | [BE] 로비 저장소 | 004 | ✓ |
| **006** | ✅ done | [BE] 로비 생성·조회 API | 003, 005 | ✓ |
| **007** | ✅ done | [BE] WebSocket 허브 | 003, 005 | ✓ |
| **008** | ✅ done | [BE] 실시간 스냅샷 동기화 | 006, 007 | ✓ |
| **009** | ✅ done | [BE] Pixabay API 클라이언트 | 002 | ✓ |
| **010** | ✅ done | [BE] Pixabay 검색 API | 006, 009 | ✓ |
| **011** | ✅ done | [BE] 사진 선택 API | 006, 008 | ✓ |
| **012** | ✅ done | [BE] 사진 순서 랜덤 셔플 | 011 | ✓ |
| **013** | ✅ done | [BE] 서버 권위 타이머 | 004, 005 | ✓ |
| **014** | ✅ done | [BE] 세션 진행 API | 012, 013 | ✓ |
| **015** | ✅ done | [BE] 타이머 틱·자동 전환 | 013, 014, 008 | ✓ |
| **016** | ✅ done | [BE] CORS·Admin 미들웨어 | 003, 006 | ✓ |
| **017** | ✅ done | [BE] 백엔드 통합 테스트 | 014, 015 | ✓ |

### 완료 항목 상세

#### 001 — [BE] 프로젝트 스캐폴딩

- 완료일: 2026-06-20
- 커밋: `bce5ae5`
- 산출물: cmd/server/main.go, internal/, Makefile, go.mod
- 메모: 루트 main.go 제거. make run / make build 동작.

#### 002 — [BE] 설정·환경변수

- 완료일: 2026-06-20
- 커밋: `bce5ae5`
- 산출물: internal/config/config.go
- 메모: caarlosh/envconfig 사용. cmd/server에서 config.Load() 호출.

#### 003 — [BE] HTTP 서버 골격

- 완료일: 2026-06-20
- 산출물: internal/http/router.go, internal/http/server.go, internal/http/router_test.go
- 메모: Gin 라우터, GET /health, SIGINT/SIGTERM graceful shutdown.

#### 004 — [BE] 로비 도메인 모델

- 완료일: 2026-06-20
- 산출물: internal/lobby/model.go, internal/lobby/phase.go, internal/lobby/errors.go, internal/lobby/auth.go, internal/lobby/lobby_test.go
- 메모: Phase 전환 규칙, Snapshot 마스킹(DRAWING에서만 사진·타이머 노출).

#### 005 — [BE] 로비 저장소

- 완료일: 2026-06-20
- 산출물: internal/lobby/store.go
- 메모: Store interface + MemoryStore. UUID id/admin token, clone on read.

#### 006 — [BE] 로비 생성·조회 API

- 완료일: 2026-06-20
- 산출물: internal/http/lobby_handlers.go, internal/http/lobby_handlers_test.go
- 메모: POST create → id/admin_token/join_url. GET snapshot. X-Admin-Token 검증 헬퍼.

#### 007 — [BE] WebSocket 허브

- 완료일: 2026-06-20
- 산출물: internal/ws/hub.go, internal/ws/client.go, internal/ws/handler.go, internal/ws/message.go, internal/ws/hub_test.go, internal/http/ws_handlers.go
- 메모: GET /ws/lobby/:id. Hub Register/Unregister/Broadcast, ping/pong, ClientCount.

#### 008 — [BE] 실시간 스냅샷 동기화

- 완료일: 2026-06-20
- 산출물: internal/ws/sync.go, internal/ws/sync_test.go
- 메모: SnapshotSync: 연결/해제 시 participant_count 반영 broadcast. Broadcast()로 상태 변경 push.

#### 009 — [BE] Pixabay API 클라이언트

- 완료일: 2026-06-20
- 산출물: internal/pixabay/client.go, internal/pixabay/types.go, internal/pixabay/errors.go, internal/pixabay/client_test.go
- 메모: Search API 클라이언트. 429 ErrRateLimited, X-RateLimit-* 헤더 파싱, httptest 단위 테스트.

#### 010 — [BE] Pixabay 검색 API

- 완료일: 2026-06-20
- 산출물: internal/http/pixabay_handlers.go, internal/http/admin_middleware.go, internal/http/pixabay_handlers_test.go
- 메모: GET /api/pixabay/search. lobby_id + X-Admin-Token 검증. snake_case JSON 정규화.

#### 011 — [BE] 사진 선택 API

- 완료일: 2026-06-20
- 산출물: internal/lobby/store.go, internal/http/lobby_handlers.go, internal/http/lobby_photos_test.go
- 메모: Admin PUT photos → SELECTING. Store.SetSelectedPhotos + WS snapshot broadcast.

#### 012 — [BE] 사진 순서 랜덤 셔플

- 완료일: 2026-06-20
- 산출물: internal/lobby/shuffle.go, internal/lobby/store.go, internal/http/lobby_handlers.go, internal/http/lobby_ready_test.go
- 메모: Admin POST ready → READY. Fisher-Yates PhotoOrder. Snapshot exposes TotalRounds only, not order.

#### 013 — [BE] 서버 권위 타이머

- 완료일: 2026-06-20
- 산출물: internal/timer/timer.go, internal/lobby/draw_timer.go
- 메모: timer.NewDeadline/IsExpired/Remaining. lobby StartDrawTimer, ClearDrawTimer, IsDrawExpired.

#### 014 — [BE] 세션 진행 API

- 완료일: 2026-06-20
- 산출물: internal/lobby/session.go, internal/http/lobby_handlers.go, internal/http/lobby_session_test.go
- 메모: POST start/next/finish. StartDrawTimer on DRAWING. AdvanceToBetweenRounds for timer handoff (015).

#### 015 — [BE] 타이머 틱·자동 전환

- 완료일: 2026-06-20
- 산출물: internal/lobby/expire.go, internal/timer/scheduler.go, internal/http/server.go, cmd/server/main.go
- 메모: ExpireDrawingTimers store scan. Scheduler ticks every 1s, broadcasts snapshot on expiry. Started in Server.Run.

#### 016 — [BE] CORS·Admin 미들웨어

- 완료일: 2026-06-20
- 산출물: internal/http/cors.go, internal/http/admin_middleware.go, internal/http/router.go, internal/http/server.go, internal/ws/handler.go
- 메모: CORS middleware from CORS_ORIGINS env. requireAdmin on admin routes. WS CheckOrigin aligned with CORS. localhost:5173 preflight tested.

#### 017 — [BE] 백엔드 통합 테스트

- 완료일: 2026-06-20
- 산출물: internal/http/integration_test.go, internal/http/cors_test.go, internal/http/admin_middleware_test.go
- 메모: TestFullSessionFlowHTTPAndWS: end-to-end HTTP + WS with scheduler timer expiry. CORS and admin middleware unit tests.

## Phase B — 프론트엔드 (101-112)

선행 조건: backend 완료 (001-017)

진행: **12 / 12** (100%)

| Index | 상태 | 제목 | deps | 산출물 검증 |
|-------|------|------|------|-------------|
| **101** | ✅ done | [FE] React 프로젝트 초기화 | 017 | ✓ |
| **102** | ✅ done | [FE] 라우팅·로비 접속 | 101 | ✓ |
| **103** | ✅ done | [FE] WebSocket 클라이언트 훅 | 102 | ✓ |
| **104** | ✅ done | [FE] 로비 공통 레이아웃 | 103 | ⚠ missing: frontend/src/lib/phaseMessages.ts |
| **105** | ✅ done | [FE] Admin / Participant UI 분기 | 104 | ✓ |
| **106** | ✅ done | [FE] Pixabay 검색 UI | 105, 010 | ✓ |
| **107** | ✅ done | [FE] 사진 선택 UI | 106, 011 | ✓ |
| **108** | ✅ done | [FE] READY 화면 | 107, 012 | ✓ |
| **109** | ✅ done | [FE] DRAWING 화면 | 108, 013 | ✓ |
| **110** | ✅ done | [FE] BETWEEN / FINISHED 화면 | 109, 014 | ✓ |
| **111** | ✅ done | [FE] 반응형·전체화면 UX | 109 | ✓ |
| **112** | ✅ done | [FE] 프론트엔드 통합·빌드 | 110, 111, 016 | ✓ |

### 완료 항목 상세

#### 101 — [FE] React 프로젝트 초기화

- 완료일: 2026-06-20
- 산출물: frontend/package.json, frontend/vite.config.ts, frontend/eslint.config.js, frontend/.prettierrc, frontend/.env.example, frontend/src/config/env.ts
- 메모: Vite react-ts template. ESLint flat config + Prettier. getApiBase() reads VITE_API_BASE (default localhost:8080).

#### 102 — [FE] 라우팅·로비 접속

- 완료일: 2026-06-20
- 산출물: frontend/src/App.tsx, frontend/src/pages/HomePage.tsx, frontend/src/pages/LobbyPage.tsx, frontend/src/api/lobbyApi.ts, frontend/src/api/client.ts, frontend/src/lib/adminStorage.ts, frontend/src/types/lobby.ts
- 메모: react-router-dom. POST /api/lobbies on home, /lobby/:id join. Admin token in sessionStorage per lobby.

#### 103 — [FE] WebSocket 클라이언트 훅

- 완료일: 2026-06-20
- 산출물: frontend/src/hooks/useLobbySocket.ts, frontend/src/hooks/useServerClock.ts
- 메모: WS /ws/lobby/:id with exponential backoff reconnect. serverTimeOffsetMs from snapshot.server_time.

#### 104 — [FE] 로비 공통 레이아웃

- 완료일: 2026-06-29
- 산출물: frontend/src/components/layout/LobbyLayout.tsx, frontend/src/lib/phaseMessages.ts, frontend/src/components/layout/LanguageSelector.tsx
- 메모: LobbyLayout shows participant count, phase copy, connection badge, loading and reconnect banners. Added manual language selector with browser locale fallback.

#### 105 — [FE] Admin / Participant UI 분기

- 완료일: 2026-06-20
- 산출물: frontend/src/components/admin/AdminControls.tsx
- 메모: AdminControls renders start/next/finish actions only when sessionStorage admin token exists.

#### 106 — [FE] Pixabay 검색 UI

- 완료일: 2026-06-20
- 산출물: frontend/src/components/search/PixabaySearchPanel.tsx, frontend/src/api/pixabayApi.ts
- 메모: Admin search panel with order toggle, pagination, selectable grid, and Pixabay attribution.

#### 107 — [FE] 사진 선택 UI

- 완료일: 2026-06-20
- 산출물: frontend/src/components/phases/PhotoSelectionPanel.tsx
- 메모: Multi-select with recommended count, save photos then POST ready. Participants see waiting copy.

#### 108 — [FE] READY 화면

- 완료일: 2026-06-20
- 산출물: frontend/src/components/phases/ReadyPanel.tsx
- 메모: Shows total round count without previews. Admin start handled by AdminControls.

#### 109 — [FE] DRAWING 화면

- 완료일: 2026-06-20
- 산출물: frontend/src/components/phases/DrawingPanel.tsx
- 메모: Fullscreen-friendly drawing view with server-synced timer bar, large photo, Pixabay credit.

#### 110 — [FE] BETWEEN / FINISHED 화면

- 완료일: 2026-06-20
- 산출물: frontend/src/components/phases/SessionBreakPanels.tsx, frontend/src/components/phases/LobbyPhaseContent.tsx
- 메모: Between-round rest copy and finished summary. Phase router switches views by snapshot.phase.

#### 111 — [FE] 반응형·전체화면 UX

- 완료일: 2026-06-20
- 산출물: frontend/src/index.css
- 메모: Drawing mode hides chrome, uses dark fullscreen stage, responsive grids, 44px touch targets, safe-area padding.

#### 112 — [FE] 프론트엔드 통합·빌드

- 완료일: 2026-06-20
- 산출물: internal/http/static.go, Makefile, README.md
- 메모: make web builds SPA + Go binary. Backend serves frontend/dist with SPA fallback. README documents dev split and reverse proxy.

## Phase C — v2 백엔드 (인증·회원·그림공유·이모지) (201-212)

선행 조건: v1 완료 (001-017, 101-112)

진행: **12 / 12** (100%)

| Index | 상태 | 제목 | deps | 산출물 검증 |
|-------|------|------|------|-------------|
| **201** | ✅ done | [BE] SQLite DB 연결·마이그레이션 | 017 | ✓ |
| **202** | ✅ done | [BE] Keycloak OIDC & 세션 관리 | 201 | ✓ |
| **203** | ✅ done | [BE] 인증 라우트 & 미들웨어 | 202 | ✓ |
| **204** | ✅ done | [BE] 회원 도메인·프로필·회원관리 API | 201, 203 | ✓ |
| **205** | ✅ done | [BE] 하이브리드 로비 권한 통합 | 204 | ✓ |
| **206** | ✅ done | [BE] 세션·라운드 아카이브 영속화 | 201, 205 | ✓ |
| **207** | ✅ done | [BE] 파일 스토리지 & 이미지 파이프라인 | 201 | ✓ |
| **208** | ✅ done | [BE] 라운드 그림 업로드·조회·삭제 API | 205, 206, 207 | ✓ |
| **209** | ✅ done | [BE] 이모지 피드백 API | 208 | ✓ |
| **210** | ✅ done | [BE] 그림·이모지 실시간 WS 이벤트 | 208, 209 | ✓ |
| **211** | ✅ done | [BE] 배포·인프라 설정 업데이트 | 203, 207 | ✓ |
| **212** | ✅ done | [BE] v2 백엔드 통합 테스트 | 209, 210 | ✓ |

### 완료 항목 상세

#### 201 — [BE] SQLite DB 연결·마이그레이션

- 완료일: 2026-12-23
- 산출물: internal/db/db.go, internal/db/migrations.go, internal/db/db_test.go, internal/config/config.go, cmd/server/main.go
- 메모: modernc.org/sqlite pure-Go SQLite driver (WAL, FK ON, busy_timeout). v2 initial schema migration verified with unit tests.

#### 202 — [BE] Keycloak OIDC & 세션 관리

- 완료일: 2026-12-23
- 산출물: internal/auth/session.go, internal/auth/oidc.go, internal/auth/cookie.go, internal/auth/service.go, internal/auth/auth_test.go
- 메모: Keycloak OIDC (go-oidc/v3 + PKCE S256), hashed SQLite session store, HMAC-signed OAuth state cookie, RP-initiated logout, and unit tests.

#### 203 — [BE] 인증 라우트 & 미들웨어

- 완료일: 2026-12-23
- 산출물: internal/user/model.go, internal/user/store.go, internal/http/auth_middleware.go, internal/http/auth_handlers.go, internal/http/auth_handlers_test.go, internal/http/cors.go, internal/http/router.go, internal/http/server.go
- 메모: Auth routes (/auth/login, /auth/callback, /auth/logout, /auth/dev-login, GET /api/me), optional/required/admin middleware, CORS credentials support, and unit tests.

#### 204 — [BE] 회원 도메인·프로필·회원관리 API

- 완료일: 2026-12-23
- 산출물: internal/user/model.go, internal/user/store.go, internal/user/store_test.go, internal/http/user_handlers.go, internal/http/user_handlers_test.go
- 메모: Profile updates (PATCH /api/me), admin member listing/search/pagination (GET /api/admin/users), role/status management with self-demote/suspend guard (PATCH /api/admin/users/:id).

#### 205 — [BE] 하이브리드 로비 권한 통합

- 완료일: 2026-12-23
- 산출물: internal/lobby/model.go, internal/lobby/store.go, internal/http/admin_middleware.go, internal/http/lobby_handlers.go, internal/http/lobby_auth_test.go
- 메모: Lobby HostUserID tracking, login-gated lobby creation when auth is wired, session-based host/site-admin authorization with X-Admin-Token fallback, and guest viewing preserved.

#### 206 — [BE] 세션·라운드 아카이브 영속화

- 완료일: 2026-12-23
- 산출물: internal/archive/store.go, internal/archive/store_test.go, internal/http/lobby_handlers.go, internal/http/server.go, cmd/server/main.go
- 메모: SQLite archive store for lobby metadata and shuffled round references, automatically synced on lobby transitions with archived GET /api/lobbies/:id fallback.

#### 207 — [BE] 파일 스토리지 & 이미지 파이프라인

- 완료일: 2026-12-23
- 산출물: internal/storage/blob.go, internal/storage/image.go, internal/storage/storage_test.go
- 메모: BlobStore interface + atomic LocalDiskStore with path traversal guards; ProcessDrawingImage validates JPEG/PNG/WebP magic bytes, enforces size/pixel limits, applies EXIF orientation, strips metadata, and generates 640px thumbnails.

#### 208 — [BE] 라운드 그림 업로드·조회·삭제 API

- 완료일: 2026-12-23
- 산출물: internal/drawing/model.go, internal/drawing/store.go, internal/drawing/store_test.go, internal/http/drawing_handlers.go, internal/http/drawing_handlers_test.go, cmd/server/main.go
- 메모: SQLite DrawingStore with per-round upsert replacement, multipart upload/gallery/image/thumb/delete/my-drawings endpoints, phase-gated uploads, and revealed-round masking.

#### 209 — [BE] 이모지 피드백 API

- 완료일: 2026-12-23
- 산출물: internal/drawing/reactions.go, internal/drawing/reactions_test.go, internal/http/drawing_handlers.go, internal/http/drawing_handlers_test.go
- 메모: Atomic SQLite ToggleReaction for the 5 fixed emojis (heart, clap, fire, heart_eyes, sparkles) with POST /api/drawings/:drawingId/reactions and hydrated counts.

#### 210 — [BE] 그림·이모지 실시간 WS 이벤트

- 완료일: 2026-12-23
- 산출물: internal/ws/message.go, internal/ws/sync.go, internal/ws/events_test.go, internal/http/drawing_handlers.go
- 메모: BroadcastEvent on SnapshotSync emitting drawing_added, drawing_deleted, and reaction_updated envelopes to subscribed lobby clients.

#### 211 — [BE] 배포·인프라 설정 업데이트

- 완료일: 2026-12-23
- 산출물: deploy/k8s/nginx-sidecar.conf, deploy/k8s/app.yaml, deploy/k8s/secret.example.yaml, docker-compose.yml, frontend/vite.config.ts
- 메모: Added /auth/ proxy & 12m body limit to nginx sidecar and Vite proxy, k8s 10Gi RWO PVC (/data) with Recreate strategy, OIDC Secret keys, and local docker-compose volume + dev-auth env defaults.

#### 212 — [BE] v2 백엔드 통합 테스트

- 완료일: 2026-12-23
- 산출물: internal/http/v2_integration_test.go
- 메모: End-to-end HTTP + WebSocket test verifying OIDC login, hybrid lobby control, timer expiry, drawing upload WS broadcast, emoji reaction WS broadcast, and post-restart SQLite/disk gallery persistence.

## Phase D — v2 프론트엔드 (로그인·회원·그림공유·이모지 UI) (301-310)

선행 조건: v2 백엔드 완료 (201-212)

진행: **10 / 10** (100%)

| Index | 상태 | 제목 | deps | 산출물 검증 |
|-------|------|------|------|-------------|
| **301** | ✅ done | [FE] 인증 컨텍스트 & 헤더 로그인 UI | 203 | ✓ |
| **302** | ✅ done | [FE] 하이브리드 권한 UI 전환 | 301, 205 | ✓ |
| **303** | ✅ done | [FE] 프로필 & 내 그림 히스토리 페이지 | 301, 204, 208 | ✓ |
| **304** | ✅ done | [FE] 관리자 회원관리 페이지 | 301, 204 | ✓ |
| **305** | ✅ done | [FE] 라운드 그림 업로드 UI | 302, 208 | ✓ |
| **306** | ✅ done | [FE] 라운드 그림 함께 보기 갤러리 | 305 | ✓ |
| **307** | ✅ done | [FE] 이모지 피드백 & WS 실시간 동기화 | 306, 209, 210 | ✓ |
| **308** | ✅ done | [FE] 세션 종료 후 전체 아카이브 갤러리 | 306, 307, 206 | ✓ |
| **309** | ✅ done | [FE] 5개 언어 i18n & 접근성 확장 | 303, 304, 308 | ✓ |
| **310** | ✅ done | [FE] v2 프론트엔드 빌드·UX 검증 | 309, 211 | ✓ |

### 완료 항목 상세

#### 301 — [FE] 인증 컨텍스트 & 헤더 로그인 UI

- 완료일: 2026-12-23
- 산출물: frontend/src/types/auth.ts, frontend/src/api/client.ts, frontend/src/api/authApi.ts, frontend/src/contexts/AuthContext.tsx, frontend/src/components/auth/UserMenu.tsx, frontend/src/App.tsx
- 메모: AuthProvider fetching /api/me with credentials: include, FormData support, UserMenu with OIDC + dev-login popover, and suspended account banner.

#### 302 — [FE] 하이브리드 권한 UI 전환

- 완료일: 2026-12-23
- 산출물: frontend/src/types/lobby.ts, frontend/src/pages/HomePage.tsx, frontend/src/pages/LobbyPage.tsx, frontend/src/components/layout/LobbyLayout.tsx
- 메모: HomePage gates lobby creation on login with guest join note; LobbyPage checks host_user_id/site admin role with archived snapshot fallback.

#### 303 — [FE] 프로필 & 내 그림 히스토리 페이지

- 완료일: 2026-12-23
- 산출물: frontend/src/types/drawing.ts, frontend/src/api/drawingApi.ts, frontend/src/components/layout/PageHeader.tsx, frontend/src/pages/ProfilePage.tsx, frontend/src/pages/MyDrawingsPage.tsx
- 메모: Profile editing page (/profile) and paginated personal drawing history (/me/drawings) with session gallery links and delete support.

#### 304 — [FE] 관리자 회원관리 페이지

- 완료일: 2026-12-23
- 산출물: frontend/src/pages/AdminUsersPage.tsx, frontend/src/App.tsx
- 메모: Site admin member management page (/admin/users) with debounced search, role/status filters, inline role/status selects, and self-modification protection.

#### 305 — [FE] 라운드 그림 업로드 UI

- 완료일: 2026-12-23
- 산출물: frontend/src/components/drawings/DrawingUploadBox.tsx
- 메모: File picker + drag-and-drop upload with local preview, optional caption, replace support, and guest sign-in prompt.

#### 306 — [FE] 라운드 그림 함께 보기 갤러리

- 완료일: 2026-12-23
- 산출물: frontend/src/components/drawings/RoundDrawingGallery.tsx
- 메모: Responsive participant sketch grid with author avatars, author/admin delete, and accessible Escape-dismissible lightbox with side-by-side reference photo comparison.

#### 307 — [FE] 이모지 피드백 & WS 실시간 동기화

- 완료일: 2026-12-23
- 산출물: frontend/src/components/drawings/EmojiReactionBar.tsx, frontend/src/hooks/useLobbySocket.ts, frontend/src/pages/LobbyPage.tsx, frontend/src/components/phases/LobbyPhaseContent.tsx, frontend/src/components/phases/SessionBreakPanels.tsx
- 메모: 5-emoji reaction bar (44x44px touch targets) with optimistic updates and live WS synchronization for drawing_added, drawing_deleted, and reaction_updated.

#### 308 — [FE] 세션 종료 후 전체 아카이브 갤러리

- 완료일: 2026-12-23
- 산출물: frontend/src/pages/SessionGalleryPage.tsx, frontend/src/components/phases/SessionBreakPanels.tsx, frontend/src/App.tsx
- 메모: Dedicated /lobby/:id/gallery archive page plus inline round-tabbed FinishedPanel review with late upload and emoji reactions.

#### 309 — [FE] 5개 언어 i18n & 접근성 확장

- 완료일: 2026-12-23
- 산출물: frontend/src/lib/i18nV2.ts, frontend/src/lib/i18n.ts
- 메모: Complete 5-locale (en, ko, ja, pl, zh) translations for auth, profile, member management, uploads, gallery, and emoji feedback with ARIA labels and Escape keyboard handling.

#### 310 — [FE] v2 프론트엔드 빌드·UX 검증

- 완료일: 2026-12-23
- 산출물: frontend/src/index.css
- 메모: Responsive grid layouts, 44px touch targets, prefers-reduced-motion rules, ESLint clean, tsc -b and Vite production build verified.

## 전체 요약

- **전체:** 51 / 51 완료 (100%)
- **Phase A — 백엔드 (001-017):** 17 / 17 (100%)
- **Phase B — 프론트엔드 (101-112):** 12 / 12 (100%)
- **Phase C — v2 백엔드 (인증·회원·그림공유·이모지) (201-212):** 12 / 12 (100%)
- **Phase D — v2 프론트엔드 (로그인·회원·그림공유·이모지 UI) (301-310):** 10 / 10 (100%)

## 다음 작업 후보

현재 선행 작업이 모두 완료된 후보가 없습니다.

## 진도 갱신 방법

1. [`workitems.json`](workitems.json)에서 해당 WorkItem의 `status`를 수정합니다.
   - `pending` · `in_progress` · `done` · `blocked`
2. 완료 시 `completed_at`, `commit`, `artifacts`, `notes`를 채웁니다.
3. 저장 후 `make progress`를 실행합니다.

상세 스펙·API·아키텍처는 [`../PROJECT_PLAN.md`](../PROJECT_PLAN.md) 및 [`../V2_AUTH_GALLERY_PLAN.md`](../V2_AUTH_GALLERY_PLAN.md)를 참고하세요.
