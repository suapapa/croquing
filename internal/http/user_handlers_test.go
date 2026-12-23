package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/suapapa/croquing/internal/auth"
	"github.com/suapapa/croquing/internal/db"
	"github.com/suapapa/croquing/internal/lobby"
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
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/me", bytes.NewBufferString(`{"nickname":"New Sketcher","avatar_url":"https://example.com/me.png"}`))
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
