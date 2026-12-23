# Croquing v2 — 인증(Keycloak) · 회원관리 · 라운드 그림 공유 & 이모지 피드백 계획

> **브랜치:** `feat/auth-and-drawings`  
> **범위:** Phase C (백엔드 WorkItems **201–212**) → Phase D (프론트엔드 WorkItems **301–310**)  
> v1 기본 로비/타이머 스펙은 [PROJECT_PLAN.md](PROJECT_PLAN.md)를 참고한다.

---

## 1. 목표 및 핵심 결정사항

v1은 로그인 없이 링크와 `X-Admin-Token`만으로 동작하는 인메모리 크로키 타이머였다. v2에서는 다음 기능을 추가한다.

1. **Keycloak OIDC 로그인 (하이브리드 접근 정책)**
   - **게스트(미로그인):** 로비 URL로 접속, 실시간 동기화, 레퍼런스 사진 보기, 라운드 그림/이모지 갤러리 열람, 종료 후 레퍼런스 ZIP 다운로드 가능.
   - **회원(로그인 · `active`):** 게스트 권한 + 로비 생성(생성자 = 로비 호스트), 매 라운드 그림 업로드/교체/삭제, 이모지 피드백, 내 프로필·내 그림 히스토리 관리.
   - **사이트 관리자(`admin`):** 회원 권한 + 회원관리 페이지(`/admin/users`)에서 회원 역할/상태 관리, 모든 로비/그림 모더레이션.
2. **앱 내 회원관리**
   - 계정·비밀번호·가입·MFA는 **Keycloak**에 위임한다.
   - 앱 DB(`users`)에는 Keycloak `sub`와 연결된 프로필(닉네임, 아바타), 역할(`member` | `admin`), 상태(`active` | `suspended`), 마지막 로그인 시각을 저장한다.
   - 회원은 `/profile`에서 닉네임·아바타를 수정하고 `/me/drawings`에서 자신이 업로드한 그림 히스토리를 볼 수 있다.
   - 사이트 관리자는 `/admin/users`에서 회원 목록 검색, 역할 변경, 계정 활성/정지(suspended)를 처리할 수 있다.
3. **매 라운드 그림 업로드 · 실시간 함께 보기 · 이모지 피드백**
   - `BETWEEN_ROUNDS`(직전 완료 라운드)와 `FINISHED`(전체 라운드)에서 로그인한 참가자가 그린 그림을 업로드한다.
   - 같은 로비에 접속한 모든 사람(게스트 포함)에게 WebSocket으로 새 그림과 이모지 반응이 즉시 표시된다.
   - 고정 이모지 팔레트(**5종**: `❤️`, `👏`, `🔥`, `😍`, `✨`)로 토글형 피드백을 남긴다.
   - 세션 종료 후에도 라운드별 레퍼런스 + 참가자 그림 + 이모지가 아카이브로 영구 보관된다.
4. **영속 저장소 (SQLite + Local PVC)**
   - 기존 단일 Pod k8s 배포와 `CGO_ENABLED=0` 정적 Go 빌드를 유지하기 위해 **Pure-Go SQLite (`modernc.org/sqlite`, WAL 모드)** + **로컬 볼륨(PVC) 이미지 저장**을 사용한다.
   - 모든 저장소 계층은 Go `interface`로 분리해 추후 PostgreSQL / S3 호환 오브젝트 스토리지로 교체 가능하게 설계한다.

---

## 2. 인증 아키텍처 (Keycloak OIDC · BFF 패턴)

### 2.1 왜 BFF(Backend-for-Frontend) 세션 쿠키인가?

현재 k8s 배포는 nginx 사이드카를 통해 프론트엔드와 백엔드가 **동일 오리진(Same-Origin)** 으로 서빙된다. Go 백엔드가 OIDC 로그인/콜백과 세션 쿠키를 직접 담당하면:

- 브라우저에 OAuth 토큰을 노출하지 않음 (`HttpOnly`, `Secure`, `SameSite=Lax` 쿠키).
- WebSocket 업그레이드(`/ws/lobby/:id`)와 이미지 태그(`<img src="/api/drawings/:id/thumb">`)에 별도 토큰 헤더 없이 인증 쿠키가 자동 포함됨.
- Keycloak Confidential Client (`client_secret` 서버 보관) 사용 가능.

### 2.2 OIDC 로그인/로그아웃 흐름

```
Browser                 Go Backend (BFF)                 Keycloak
  │  GET /auth/login         │                              │
  ├─────────────────────────►│ state + PKCE verifier 쿠키 저장│
  │  302 Redirect            ├─────────────────────────────►│ 로그인 화면
  │◄─────────────────────────┘                              │
  │                                                         │
  │  GET /auth/callback?code=...&state=...                  │
  ├─────────────────────────►│ code + PKCE + client_secret  │
  │                          ├─────────────────────────────►│ Token Endpoint
  │                          │◄─────────────────────────────┤ id_token + access_token
  │                          │ ID Token 검증 + User Upsert   │
  │                          │ auth_sessions 저장            │
  │  302 Redirect (원래 경로)  │ Set-Cookie: croquing_sid    │
  │◄─────────────────────────┘                              │
```

- **로그아웃 (`POST /auth/logout`):** DB에서 `auth_sessions` 삭제, 쿠키 만료, Keycloak `end_session_endpoint` URL 반환(있으면 프론트에서 이동해 SSO 세션까지 종료).
- **로컬 개발 모드 (`AUTH_DEV_MODE=true`):** 외부 Keycloak 없이 테스트 계정으로 로그인할 수 있는 개발 전용 엔드포인트(`POST /auth/dev-login`)를 제공 (프로덕션에서는 기본 `false`).

### 2.3 Keycloak 설정 체크리스트 (운영자 준비 항목)

Keycloak Admin Console에서 아래 설정으로 Client를 등록한다.

| 항목 | 권장 설정 |
|------|-----------|
| **Realm** | 기존 또는 신규 Realm (예: `croquing` 또는 공용 Realm) |
| **Client ID** | `croquing` |
| **Client Protocol** | OpenID Connect |
| **Client Authentication** | **ON** (Confidential client — Client Secret 발급) |
| **Standard Flow (Authorization Code)** | **ON** (PKCE S256 권장) |
| **Direct Access Grants** | OFF |
| **Valid Redirect URIs** | `https://{host}/auth/callback` (로컬: `http://localhost:5173/auth/callback`, `http://localhost:8080/auth/callback`) |
| **Valid Post Logout Redirect URIs** | `https://{host}/*`, `http://localhost:5173/*` |
| **Web Origins** | `https://{host}`, `http://localhost:5173` |
| **Client Roles (선택)** | `admin` (해당 role 보유 시 앱 내 `users.role = 'admin'` 자동 승격) |
| **Scopes** | `openid`, `profile`, `email` |

### 2.4 로비 권한 모델 (v1 → v2 전환)

- **로비 생성 (`POST /api/lobbies`):** 로그인 필수 (`active` 회원). 생성 시 `Lobby.HostUserID = currentUser.ID` 저장.
- **로비 관리 API (사진 선택·ready·시간 변경·start·next·finish):**
  - **주 경로:** 세션 쿠키의 로그인 사용자가 `HostUserID`와 일치하거나 `role == 'admin'`인 경우 허용.
  - **하위 호환:** 기존 테스트/전환 기간을 위해 `X-Admin-Token`도 선택적으로 계속 인식 가능하되, 프론트엔드 UI는 로그인 기반 호스트 판별(`me.id === snapshot.host_user_id || me.role === 'admin'`)을 기본으로 사용한다.
- **정지된 회원(`suspended`):** 세션이 있어도 `RequireAuth`가 `403 Forbidden` 반환 (로그인 상태 조회 `/api/me`에서는 `status: "suspended"` 표시).

---

## 3. 데이터 저장소 & 파일 스토리지

### 3.1 SQLite 스키마 (`DATA_DIR/croquing.db`)

- 드라이버: `modernc.org/sqlite` (Pure Go, `CGO_ENABLED=0` 유지)
- Pragma: `journal_mode=WAL`, `foreign_keys=ON`, `busy_timeout=5000`
- 단일 연결/적정 풀 설정으로 동시 쓰기 경합 방지

```sql
-- 회원
CREATE TABLE users (
    id            TEXT PRIMARY KEY,              -- UUID v4
    keycloak_sub  TEXT NOT NULL UNIQUE,          -- OIDC sub claim
    email         TEXT NOT NULL DEFAULT '',
    nickname      TEXT NOT NULL,
    avatar_url    TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL DEFAULT 'member', -- 'member' | 'admin'
    status        TEXT NOT NULL DEFAULT 'active', -- 'active' | 'suspended'
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL,
    last_login_at DATETIME NOT NULL
);

-- 서버 세션 (BFF 쿠키용)
CREATE TABLE auth_sessions (
    id            TEXT PRIMARY KEY,              -- SHA-256(cookie token)
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    id_token      TEXT NOT NULL DEFAULT '',      -- RP-initiated logout hint
    expires_at    DATETIME NOT NULL,
    created_at    DATETIME NOT NULL
);
CREATE INDEX idx_auth_sessions_expires ON auth_sessions(expires_at);

-- 세션 아카이브 (종료 후에도 갤러리 열람 가능)
CREATE TABLE lobby_archives (
    lobby_id              TEXT PRIMARY KEY,
    host_user_id          TEXT REFERENCES users(id) ON DELETE SET NULL,
    total_rounds          INTEGER NOT NULL DEFAULT 0,
    draw_duration_minutes INTEGER NOT NULL DEFAULT 5,
    phase                 TEXT NOT NULL DEFAULT 'WAITING',
    started_at            DATETIME,
    finished_at           DATETIME,
    created_at            DATETIME NOT NULL
);

-- 라운드별 레퍼런스 사진 (셔플 확정 후 저장, 노출 제어는 서버가 담당)
CREATE TABLE lobby_rounds (
    lobby_id        TEXT NOT NULL REFERENCES lobby_archives(lobby_id) ON DELETE CASCADE,
    round_number    INTEGER NOT NULL,            -- 1-based
    pixabay_id      INTEGER NOT NULL,
    preview_url     TEXT NOT NULL,
    large_image_url TEXT NOT NULL,
    page_url        TEXT NOT NULL,
    width           INTEGER NOT NULL DEFAULT 0,
    height          INTEGER NOT NULL DEFAULT 0,
    photographer    TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (lobby_id, round_number)
);

-- 참가자가 라운드마다 업로드한 그림 (1인당 라운드 1장, 재업로드 시 교체)
CREATE TABLE drawings (
    id           TEXT PRIMARY KEY,               -- UUID v4
    lobby_id     TEXT NOT NULL REFERENCES lobby_archives(lobby_id) ON DELETE CASCADE,
    round_number INTEGER NOT NULL,               -- 1-based
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    file_path    TEXT NOT NULL,                  -- BlobStore 상대 키
    thumb_path   TEXT NOT NULL,                  -- 썸네일 상대 키
    mime_type    TEXT NOT NULL,
    width        INTEGER NOT NULL DEFAULT 0,
    height       INTEGER NOT NULL DEFAULT 0,
    size_bytes   INTEGER NOT NULL DEFAULT 0,
    caption      TEXT NOT NULL DEFAULT '',
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL,
    UNIQUE (lobby_id, round_number, user_id)
);
CREATE INDEX idx_drawings_lobby_round ON drawings(lobby_id, round_number, created_at);
CREATE INDEX idx_drawings_user ON drawings(user_id, created_at DESC);

-- 그림 이모지 피드백
CREATE TABLE drawing_reactions (
    drawing_id TEXT NOT NULL REFERENCES drawings(id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    emoji      TEXT NOT NULL,                    -- 'heart' | 'clap' | 'fire' | 'heart_eyes' | 'sparkles'
    created_at DATETIME NOT NULL,
    PRIMARY KEY (drawing_id, user_id, emoji)
);
CREATE INDEX idx_reactions_drawing ON drawing_reactions(drawing_id);
```

### 3.2 파일 스토리지 (`internal/storage`)

```go
type BlobStore interface {
    Save(ctx context.Context, key string, r io.Reader) error
    Open(ctx context.Context, key string) (io.ReadCloser, error)
    Delete(ctx context.Context, key string) error
}
```

- **구현체:** `LocalDiskStore` (`{DATA_DIR}/uploads/`)
- **경로 규칙:**
  - 원본(정규화): `drawings/{lobby_id}/r{round}/{drawing_id}.{ext}`
  - 썸네일(최대 폭 640px): `drawings/{lobby_id}/r{round}/{drawing_id}_thumb.jpg`
- **보안·검증:**
  - 최대 업로드 크기: `10 MiB` (`MAX_UPLOAD_MB` 환경변수, 기본 10)
  - 허용 포맷: `image/jpeg`, `image/png`, `image/webp` (확장자가 아닌 `http.DetectContentType` + 디코딩 검증)
  - 디코딩/재인코딩 시 EXIF Orientation 반영 및 메타데이터(GPS 등) 스트립
  - 경로 순회 방지 (`filepath.Clean` + 루트 prefix 검증)

### 3.3 인프라 / k8s 변경 사항

- `deploy/k8s/app.yaml`:
  - `PersistentVolumeClaim` (`croquing-data`, 예: `10Gi`, `ReadWriteOnce`) 추가
  - 백엔드 컨테이너는 `readOnlyRootFilesystem: true` 유지, `/data` 경로에만 PVC `volumeMount` 추가 (`fsGroup: 65534` 또는 비루트 쓰기 권한)
  - Nginx ConfigMap에 `/auth/` 프록시 블록과 `client_max_body_size 12m;` 추가
- `deploy/k8s/secret.example.yaml`:
  - `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `OIDC_REDIRECT_URL`, `SESSION_SECRET` 키 추가

---

## 4. API & WebSocket 설계

### 4.1 인증 & 회원 REST API

| Method | Path | 권한 | 설명 |
|--------|------|------|------|
| `GET` | `/auth/login?next=...` | 공개 | Keycloak OIDC 로그인 리다이렉트 |
| `GET` | `/auth/callback` | 공개 | OIDC 코드 교환, 회원 업서트, 세션 쿠키 발급 |
| `POST` | `/auth/logout` | 로그인 | 세션 삭제 + 쿠키 만료 + 선택적 Keycloak 로그아웃 URL 반환 |
| `GET` | `/api/me` | 공개 | 현재 로그인 사용자 정보 (미로그인 시 `{ "authenticated": false }` 또는 `user: null`) |
| `PATCH` | `/api/me` | 회원 | 본인 닉네임·아바타 수정 |
| `GET` | `/api/me/drawings` | 회원 | 내 그림 히스토리 조회 (`?page=1&per_page=20`) |
| `GET` | `/api/admin/users` | 관리자 | 회원 목록 조회 (`?q=&status=&role=&page=1`) |
| `PATCH` | `/api/admin/users/:id` | 관리자 | 회원 `role` / `status` 변경 (자기 자신 정지·강등 방지) |

### 4.2 라운드 그림 & 이모지 REST API

| Method | Path | 권한 | 설명 |
|--------|------|------|------|
| `POST` | `/api/lobbies/:id/rounds/:round/drawings` | 회원 | 그림 업로드 (`multipart/form-data`: `file`, 선택 `caption`). `BETWEEN_ROUNDS`(현재 완료 라운드) 또는 `FINISHED`(모든 라운드) 허용. 동일 라운드 재업로드 시 교체 |
| `GET` | `/api/lobbies/:id/rounds/:round/drawings` | 공개 | 해당 라운드 업로드 그림 목록 + 작성자 정보 + 이모지 집계 + 내 반응 여부 |
| `GET` | `/api/lobbies/:id/gallery` | 공개 | 세션 전체 라운드별 레퍼런스(노출 완료된 라운드만) + 그림 + 이모지 아카이브 |
| `GET` | `/api/drawings/:drawingId/image` | 공개 | 업로드 원본 이미지 서빙 (`Cache-Control: private, max-age=86400`) |
| `GET` | `/api/drawings/:drawingId/thumb` | 공개 | 썸네일 이미지 서빙 |
| `DELETE` | `/api/drawings/:drawingId` | 작성자/관리자 | 그림 삭제 (DB + 디스크 정리) |
| `POST` | `/api/drawings/:drawingId/reactions` | 회원 | `{ "emoji": "heart" }` 토글 → 갱신된 이모지 집계 반환 |

**고정 이모지 팔레트 코드**

| 코드 | 이모지 | 의미 예시 |
|------|--------|-----------|
| `heart` | ❤️ | 좋아요 |
| `clap` | 👏 | 멋져요 |
| `fire` | 🔥 | 열정/대박 |
| `heart_eyes` | 😍 | 취향저격 |
| `sparkles` | ✨ | 분위기/디테일 |

### 4.3 WebSocket 실시간 이벤트 확장

기존 `{"type": "snapshot", "payload": ...}` 외에 아래 이벤트를 동일 `/ws/lobby/:id` 채널로 브로드캐스트한다.

- `drawing_added`: `{ "round_number": 1, "drawing": { ... } }` (업로드 및 교체 시)
- `drawing_deleted`: `{ "round_number": 1, "drawing_id": "..." }`
- `reaction_updated`: `{ "round_number": 1, "drawing_id": "...", "counts": { "heart": 3, "clap": 1 } }`

---

## 5. 환경변수 (v2 추가)

| 변수 | 필수 | 기본값 | 설명 |
|------|------|--------|------|
| `DATA_DIR` | | `./data` | SQLite DB 및 업로드 이미지 루트 경로 |
| `MAX_UPLOAD_MB` | | `10` | 그림 1장 최대 업로드 크기 (MiB) |
| `OIDC_ISSUER_URL` | ✓* | | Keycloak Realm Issuer URL (예: `https://auth.example.com/realms/croquing`) |
| `OIDC_CLIENT_ID` | ✓* | | Keycloak Client ID |
| `OIDC_CLIENT_SECRET` | ✓* | | Keycloak Client Secret |
| `OIDC_REDIRECT_URL` | ✓* | | 콜백 URL (예: `https://croquing.example.com/auth/callback`) |
| `OIDC_ADMIN_ROLE` | | `admin` | 사이트 관리자 자동 부여용 Keycloak Role 이름 |
| `SESSION_SECRET` | ✓* | | 쿠키/상태 서명용 32바이트 이상 시크릿 |
| `SESSION_TTL` | | `168h` | 로그인 세션 유효 기간 (기본 7일) |
| `COOKIE_SECURE` | | `true` | HTTPS 전용 쿠키 여부 (로컬 HTTP 개발 시 `false`) |
| `AUTH_DEV_MODE` | | `false` | `true`이면 OIDC 설정 없이 로컬 개발용 로그인 엔드포인트 활성화 |

\* `AUTH_DEV_MODE=false`인 운영 환경에서 필수.

---

## 6. WorkItem 목록 (v2)

> 진도 추적은 [`docs/progress/workitems.json`](progress/workitems.json) 및 [`docs/progress/PROGRESS.md`](progress/PROGRESS.md)에서 관리한다.  
> "**201 구현해줘**"처럼 번호를 지정해 순차적으로 진행한다.

### Phase C — v2 백엔드 (201–212)

| Index | 제목 | 설명 | deps |
|-------|------|------|------|
| **201** | `[BE]` SQLite DB 연결·마이그레이션 | `modernc.org/sqlite` 도입, `DATA_DIR` 설정, WAL/FK 설정, v2 전체 스키마 마이그레이션 (`internal/db`) | 017 |
| **202** | `[BE]` Keycloak OIDC & 세션 관리 | `go-oidc` + OAuth2 Authorization Code + PKCE, `auth_sessions` DB 저장, HttpOnly 쿠키, RP-initiated logout, `AUTH_DEV_MODE` | 201 |
| **203** | `[BE]` 인증 라우트 & 미들웨어 | `/auth/login`, `/auth/callback`, `/auth/logout`, `GET /api/me`, OptionalAuth/RequireAuth/RequireAdmin 미들웨어 | 202 |
| **204** | `[BE]` 회원 도메인·프로필·회원관리 API | `UserStore`(interface + SQLite), 최초 로그인 자동 프로비저닝, `PATCH /api/me`, `GET/PATCH /api/admin/users` | 201, 203 |
| **205** | `[BE]` 하이브리드 로비 권한 통합 | 로비 생성 로그인 필수 + `HostUserID` 저장, 호스트/사이트 관리자 기반 로비 관리 인증, `LobbySnapshot` 확장 | 204 |
| **206** | `[BE]` 세션·라운드 아카이브 영속화 | `lobby_archives`·`lobby_rounds` SQLite 저장 및 조회, 서버 재시작 후에도 아카이브 갤러리 유지 | 201, 205 |
| **207** | `[BE]` 파일 스토리지 & 이미지 파이프라인 | `BlobStore` + `LocalDiskStore`, MIME/magic-byte 검증, 10MB 제한, EXIF 회전 보정 및 썸네일 생성 | 201 |
| **208** | `[BE]` 라운드 그림 업로드·조회·삭제 API | `DrawingStore`, 라운드 업로드(교체 지원)·목록·갤러리·이미지/썸네일 서빙·삭제·내 그림 히스토리(`GET /api/me/drawings`) | 205, 206, 207 |
| **209** | `[BE]` 이모지 피드백 API | `ReactionStore`, 고정 5종 팔레트 검증, `POST /api/drawings/:id/reactions` 토글, 그림별 카운트 및 `my_reactions` 집계 | 208 |
| **210** | `[BE]` 그림·이모지 실시간 WS 이벤트 | `drawing_added`, `drawing_deleted`, `reaction_updated` WS 이벤트 정의 및 로비 허브 브로드캐스트 | 208, 209 |
| **211** | `[BE]` 배포·인프라 설정 업데이트 | Nginx `/auth/` 프록시 및 `client_max_body_size`, k8s PVC (`/data`) 및 OIDC Secret 템플릿, `docker-compose.yml` 로컬 환경 | 203, 207 |
| **212** | `[BE]` v2 백엔드 통합 테스트 | Mock OIDC + SQLite + LocalDiskStore E2E 테스트 (로그인→로비→라운드→업로드/WS→이모지→아카이브/회원관리) | 209, 210 |

### Phase D — v2 프론트엔드 (301–310)

> **선행 조건:** Phase C (201–212) 완료

| Index | 제목 | 설명 | deps |
|-------|------|------|------|
| **301** | `[FE]` 인증 컨텍스트 & 헤더 로그인 UI | `AuthContext`(`GET /api/me`), `credentials: 'include'`, 로그인/로그아웃·프로필 메뉴, `suspended` 안내 | 203 |
| **302** | `[FE]` 하이브리드 권한 UI 전환 | 비로그인 로비 생성 시 로그인 유도, `host_user_id`/`role` 기반 로비 호스트 제어권 판별 | 301, 205 |
| **303** | `[FE]` 프로필 & 내 그림 히스토리 페이지 | `/profile`(닉네임·아바타 수정), `/me/drawings`(내 라운드 그림 타임라인·세션 링크) | 301, 204, 208 |
| **304** | `[FE]` 관리자 회원관리 페이지 | `/admin/users` — 회원 검색·목록, 역할(`member`/`admin`)·상태(`active`/`suspended`) 변경 | 301, 204 |
| **305** | `[FE]` 라운드 그림 업로드 UI | `BETWEEN_ROUNDS`/`FINISHED`에서 파일 선택·드래그&드롭·모바일 촬영 업로드, 교체·삭제, 게스트 로그인 유도 | 302, 208 |
| **306** | `[FE]` 라운드 그림 함께 보기 갤러리 | 참가자 그림 그리드, 라이트박스(원본 레퍼런스 비교 토글), 작성자 닉네임·아바타 표시 | 305 |
| **307** | `[FE]` 이모지 피드백 & WS 실시간 동기화 | 5종 이모지 토글 버튼(44×44px), 낙관적 UI, `useLobbySocket`에 `drawing_*`/`reaction_updated` 반영 | 306, 209, 210 |
| **308** | `[FE]` 세션 종료 후 전체 아카이브 갤러리 | `FinishedPanel` 확장 및 `/lobby/:id/gallery` 라우트 (라운드별 레퍼런스+그림+이모지 영구 열람) | 306, 307, 206 |
| **309** | `[FE]` 5개 언어 i18n & 접근성 확장 | `en`/`ko`/`ja`/`pl`/`zh` 번역 키 추가, WCAG 2.1 AA 포커스/라이트박스 키보드 제어/aria-live | 303, 304, 308 |
| **310** | `[FE]` v2 프론트엔드 빌드·UX 검증 | 모바일/태블릿 반응형, `prefers-reduced-motion`, ESLint·TypeScript·프로덕션 빌드 검증 | 309, 211 |

---

## 7. 구현 순서 요약

```
201 (SQLite) ──► 202 (OIDC) ──► 203 (Auth Routes) ──► 204 (Users) ──► 205 (Hybrid Lobby Auth)
     │                                                                        │
     ├──► 207 (BlobStore + Image) ───────────────────────────────────────────►├──► 206 (Archive)
     │                                                                        │         │
     │                                                                        ▼         ▼
     └────────────────────────────────────────────────────────────────────► 208 (Drawings API)
                                                                                 │
                                                                                 ▼
                                                                            209 (Reactions API)
                                                                                 │
                                                                                 ▼
                                                                            210 (WS Events)
                                                                                 │
                                                                    211 (Infra) ─┴─► 212 (E2E Tests)
                                                                                          │
                                                                                  [v2 백엔드 완료]
                                                                                          │
                                                     301 ──► 302 ──► 305 ──► 306 ──► 307 ──► 308 ──► 309 ──► 310
                                                      ├──► 303 (Profile / My Drawings)
                                                      └──► 304 (Admin Users)
```

---

*문서 버전: 2026-12-23 · croquing v2 계획*
