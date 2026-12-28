package httpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/suapapa/croquing/internal/auth"
	"github.com/suapapa/croquing/internal/db"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/storage"
	"github.com/suapapa/croquing/internal/user"
)

func TestUserProfileAndAdminMemberManagement(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	authSvc, err := auth.NewService(auth.NewSQLiteSessionStore(sqlDB), nil, auth.ServiceConfig{
		SessionSecret: "test-secret",
		SessionTTL:    time.Hour,
		CookieSecure:  false,
		DevMode:       true,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	userStore := user.NewSQLiteStore(sqlDB)

	r := newRouterWithDeps(routerDeps{
		store:        lobby.NewMemoryStore(),
		drawDuration: 5 * time.Minute,
		authService:  authSvc,
		userStore:    userStore,
	})

	loginAs := func(nickname, role string) (*http.Cookie, user.User) {
		t.Helper()
		payload := bytes.NewBufferString(`{"nickname":"` + nickname + `","role":"` + role + `"}`)
		req := httptest.NewRequest(http.MethodPost, "/auth/dev-login", payload)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("dev-login %s failed: %d %s", nickname, rec.Code, rec.Body.String())
		}
		var body struct {
			User user.User `json:"user"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode user: %v", err)
		}
		for _, ck := range rec.Result().Cookies() {
			if ck.Name == auth.SessionCookieName {
				return ck, body.User
			}
		}
		t.Fatal("missing session cookie")
		return nil, user.User{}
	}

	adminCookie, adminUser := loginAs("Admin", "admin")
	memberCookie, memberUser := loginAs("Member", "member")

	// Member updates own profile.
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/me", bytes.NewBufferString(`{"nickname":"New Sketcher"}`))
	patchReq.Header.Set("Content-Type", "application/json")
	patchReq.AddCookie(memberCookie)
	patchRec := httptest.NewRecorder()
	r.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("PATCH /api/me = %d, want 200; body=%s", patchRec.Code, patchRec.Body.String())
	}

	// Member cannot list admin users.
	deniedReq := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	deniedReq.AddCookie(memberCookie)
	deniedRec := httptest.NewRecorder()
	r.ServeHTTP(deniedRec, deniedReq)
	if deniedRec.Code != http.StatusForbidden {
		t.Fatalf("member GET /api/admin/users = %d, want 403", deniedRec.Code)
	}

	// Admin lists users.
	listReq := httptest.NewRequest(http.MethodGet, "/api/admin/users?q=Sketcher", nil)
	listReq.AddCookie(adminCookie)
	listRec := httptest.NewRecorder()
	r.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("admin GET /api/admin/users = %d, want 200", listRec.Code)
	}
	var listResp user.ListResult
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode listResp: %v", err)
	}
	if listResp.Total != 1 || listResp.Users[0].ID != memberUser.ID {
		t.Fatalf("unexpected user list: %+v", listResp)
	}

	// Admin cannot suspend themselves.
	selfSuspendReq := httptest.NewRequest(http.MethodPatch, "/api/admin/users/"+adminUser.ID, bytes.NewBufferString(`{"status":"suspended"}`))
	selfSuspendReq.Header.Set("Content-Type", "application/json")
	selfSuspendReq.AddCookie(adminCookie)
	selfSuspendRec := httptest.NewRecorder()
	r.ServeHTTP(selfSuspendRec, selfSuspendReq)
	if selfSuspendRec.Code != http.StatusBadRequest {
		t.Fatalf("self suspend = %d, want 400", selfSuspendRec.Code)
	}

	// Admin suspends member.
	suspendReq := httptest.NewRequest(http.MethodPatch, "/api/admin/users/"+memberUser.ID, bytes.NewBufferString(`{"status":"suspended"}`))
	suspendReq.Header.Set("Content-Type", "application/json")
	suspendReq.AddCookie(adminCookie)
	suspendRec := httptest.NewRecorder()
	r.ServeHTTP(suspendRec, suspendReq)
	if suspendRec.Code != http.StatusOK {
		t.Fatalf("suspend member = %d, want 200; body=%s", suspendRec.Code, suspendRec.Body.String())
	}

	// Suspended member is blocked from PATCH /api/me with 403.
	blockedReq := httptest.NewRequest(http.MethodPatch, "/api/me", bytes.NewBufferString(`{"nickname":"Blocked"}`))
	blockedReq.Header.Set("Content-Type", "application/json")
	blockedReq.AddCookie(memberCookie)
	blockedRec := httptest.NewRecorder()
	r.ServeHTTP(blockedRec, blockedReq)
	if blockedRec.Code != http.StatusForbidden {
		t.Fatalf("suspended PATCH /api/me = %d, want 403", blockedRec.Code)
	}
}

func TestUserAvatarUploadServeReplaceAndDelete(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	authSvc, err := auth.NewService(auth.NewSQLiteSessionStore(sqlDB), nil, auth.ServiceConfig{
		SessionSecret: "test-secret",
		SessionTTL:    time.Hour,
		CookieSecure:  false,
		DevMode:       true,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	userStore := user.NewSQLiteStore(sqlDB)
	blobStore, err := storage.NewLocalDiskStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalDiskStore: %v", err)
	}

	r := newRouterWithDeps(routerDeps{
		store:        lobby.NewMemoryStore(),
		drawDuration: 5 * time.Minute,
		authService:  authSvc,
		userStore:    userStore,
		blobStore:    blobStore,
	})

	loginReq := httptest.NewRequest(http.MethodPost, "/auth/dev-login", bytes.NewBufferString(`{"nickname":"AvatarUser","role":"member"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	r.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("dev-login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var ck *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			ck = c
		}
	}
	if ck == nil {
		t.Fatal("missing session cookie")
	}

	webpBytes, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAUAAAAdQsiJXpv+BiOh/AAA=")
	if err != nil {
		t.Fatalf("decode webp fixture: %v", err)
	}

	uploadAvatar := func(data []byte, filename string) *httptest.ResponseRecorder {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		part, err := w.CreateFormFile("file", filename)
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatalf("part.Write: %v", err)
		}
		if err := w.Close(); err != nil {
			t.Fatalf("writer.Close: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/me/avatar", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.AddCookie(ck)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// Reject non-WebP upload.
	badRec := uploadAvatar([]byte("<html>nope</html>"), "avatar.html")
	if badRec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("non-webp upload = %d, want 415; body=%s", badRec.Code, badRec.Body.String())
	}

	// Upload first WebP avatar.
	rec1 := uploadAvatar(webpBytes, "avatar.webp")
	if rec1.Code != http.StatusOK {
		t.Fatalf("upload 1 = %d, want 200; body=%s", rec1.Code, rec1.Body.String())
	}
	var resp1 struct {
		User user.User `json:"user"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &resp1); err != nil {
		t.Fatalf("decode resp1: %v", err)
	}
	url1 := resp1.User.AvatarURL
	if !strings.HasPrefix(url1, user.AvatarURLPrefix) || !strings.HasSuffix(url1, ".webp") {
		t.Fatalf("unexpected avatar_url: %q", url1)
	}

	// Serve uploaded avatar.
	getReq := httptest.NewRequest(http.MethodGet, url1, nil)
	getRec := httptest.NewRecorder()
	r.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", url1, getRec.Code)
	}
	if ct := getRec.Header().Get("Content-Type"); ct != "image/webp" {
		t.Fatalf("Content-Type = %q, want image/webp", ct)
	}
	if !bytes.Equal(getRec.Body.Bytes(), webpBytes) {
		t.Fatalf("served avatar bytes mismatch")
	}

	// Replace with second avatar; old avatar should be cleaned up.
	rec2 := uploadAvatar(webpBytes, "avatar2.webp")
	if rec2.Code != http.StatusOK {
		t.Fatalf("upload 2 = %d, want 200", rec2.Code)
	}
	var resp2 struct {
		User user.User `json:"user"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
		t.Fatalf("decode resp2: %v", err)
	}
	url2 := resp2.User.AvatarURL
	if url2 == url1 {
		t.Fatalf("expected new avatar url after replace")
	}
	oldRec := httptest.NewRecorder()
	r.ServeHTTP(oldRec, httptest.NewRequest(http.MethodGet, url1, nil))
	if oldRec.Code != http.StatusNotFound {
		t.Fatalf("old avatar after replace = %d, want 404", oldRec.Code)
	}

	// Delete avatar clears user.avatar_url and deletes file.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/me/avatar", nil)
	delReq.AddCookie(ck)
	delRec := httptest.NewRecorder()
	r.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/me/avatar = %d, want 200; body=%s", delRec.Code, delRec.Body.String())
	}
	var delResp struct {
		User user.User `json:"user"`
	}
	if err := json.Unmarshal(delRec.Body.Bytes(), &delResp); err != nil {
		t.Fatalf("decode delResp: %v", err)
	}
	if delResp.User.AvatarURL != "" {
		t.Fatalf("expected empty avatar_url after delete, got %q", delResp.User.AvatarURL)
	}
	goneRec := httptest.NewRecorder()
	r.ServeHTTP(goneRec, httptest.NewRequest(http.MethodGet, url2, nil))
	if goneRec.Code != http.StatusNotFound {
		t.Fatalf("deleted avatar GET = %d, want 404", goneRec.Code)
	}
}
