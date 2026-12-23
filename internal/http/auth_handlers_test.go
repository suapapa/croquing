package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suapapa/croquing/internal/auth"
	"github.com/suapapa/croquing/internal/db"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/user"
)

type stubOIDCProvider struct {
	identity      auth.Identity
	endSessionURL string
	lastState     string
}

func (s *stubOIDCProvider) AuthCodeURL(state, _ string) string {
	s.lastState = state
	return "https://kc.example.com/auth?state=" + url.QueryEscape(state)
}

func (s *stubOIDCProvider) Exchange(_ context.Context, _, _ string) (auth.Identity, error) {
	return s.identity, nil
}

func (s *stubOIDCProvider) EndSessionURL(idTokenHint, postLogout string) string {
	if s.endSessionURL == "" {
		return ""
	}
	return s.endSessionURL + "?hint=" + idTokenHint + "&next=" + url.QueryEscape(postLogout)
}

func TestOIDCLoginCallbackMeAndLogout(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	provider := &stubOIDCProvider{
		identity: auth.Identity{
			Sub:       "kc-sub-1",
			Email:     "artist@example.com",
			Nickname:  "Artist Kim",
			AvatarURL: "https://example.com/a.png",
			IsAdmin:   true,
			IDToken:   "id-tok-1",
		},
		endSessionURL: "https://kc.example.com/logout",
	}
	authSvc, err := auth.NewService(auth.NewSQLiteSessionStore(sqlDB), provider, auth.ServiceConfig{
		SessionSecret: "unit-test-secret",
		SessionTTL:    time.Hour,
		CookieSecure:  false,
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

	// Unauthenticated /api/me
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/me status = %d, want 200", rec.Code)
	}
	var unauth meResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &unauth); err != nil {
		t.Fatalf("decode me: %v", err)
	}
	if unauth.Authenticated || !unauth.OIDCEnabled {
		t.Fatalf("unexpected unauth response: %+v", unauth)
	}

	// Start login
	loginRec := httptest.NewRecorder()
	r.ServeHTTP(loginRec, httptest.NewRequest(http.MethodGet, "/auth/login?next=/lobby/42", nil))
	if loginRec.Code != http.StatusFound {
		t.Fatalf("GET /auth/login status = %d, want 302", loginRec.Code)
	}
	var stateCookie *http.Cookie
	for _, ck := range loginRec.Result().Cookies() {
		if ck.Name == auth.StateCookieName {
			stateCookie = ck
		}
	}
	if stateCookie == nil {
		t.Fatal("expected state cookie to be set")
	}

	// Callback
	cbReq := httptest.NewRequest(http.MethodGet, "/auth/callback?code=c123&state="+url.QueryEscape(provider.lastState), nil)
	cbReq.AddCookie(stateCookie)
	cbRec := httptest.NewRecorder()
	r.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusFound {
		t.Fatalf("GET /auth/callback status = %d, want 302; body=%s", cbRec.Code, cbRec.Body.String())
	}
	if loc := cbRec.Header().Get("Location"); loc != "/lobby/42" {
		t.Fatalf("Location = %q, want /lobby/42", loc)
	}

	var sidCookie *http.Cookie
	for _, ck := range cbRec.Result().Cookies() {
		if ck.Name == auth.SessionCookieName {
			sidCookie = ck
		}
	}
	if sidCookie == nil || sidCookie.Value == "" {
		t.Fatal("expected session cookie to be set")
	}

	// Authenticated /api/me
	meReq := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	meReq.AddCookie(sidCookie)
	meRec := httptest.NewRecorder()
	r.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /api/me (auth) status = %d, want 200", meRec.Code)
	}
	var authed meResponse
	if err := json.Unmarshal(meRec.Body.Bytes(), &authed); err != nil {
		t.Fatalf("decode authed me: %v", err)
	}
	if !authed.Authenticated || authed.User == nil || authed.User.Role != user.RoleAdmin || authed.User.Nickname != "Artist Kim" {
		t.Fatalf("unexpected authed me response: %+v", authed)
	}

	// Logout
	logoutReq := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	logoutReq.AddCookie(sidCookie)
	logoutRec := httptest.NewRecorder()
	r.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("POST /auth/logout status = %d, want 200", logoutRec.Code)
	}

	// Old cookie is now invalidated
	meAfterReq := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	meAfterReq.AddCookie(sidCookie)
	meAfterRec := httptest.NewRecorder()
	r.ServeHTTP(meAfterRec, meAfterReq)
	var after meResponse
	if err := json.Unmarshal(meAfterRec.Body.Bytes(), &after); err != nil {
		t.Fatalf("decode me after logout: %v", err)
	}
	if after.Authenticated {
		t.Fatal("expected authenticated=false after logout")
	}
}

func TestDevLoginAndAuthMiddlewares(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	authSvc, err := auth.NewService(auth.NewSQLiteSessionStore(sqlDB), nil, auth.ServiceConfig{
		SessionSecret: "dev-secret",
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
	r.GET("/api/protected", requireAuth(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	r.GET("/api/admin-only", requireSiteAdmin(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// Unauthenticated -> 401
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/protected", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("protected without cookie = %d, want 401", rec.Code)
	}

	// Dev login as member
	body := bytes.NewBufferString(`{"nickname":"Member One","role":"member"}`)
	devReq := httptest.NewRequest(http.MethodPost, "/auth/dev-login", body)
	devReq.Header.Set("Content-Type", "application/json")
	devRec := httptest.NewRecorder()
	r.ServeHTTP(devRec, devReq)
	if devRec.Code != http.StatusOK {
		t.Fatalf("dev-login status = %d, want 200; body=%s", devRec.Code, devRec.Body.String())
	}
	var sid *http.Cookie
	for _, ck := range devRec.Result().Cookies() {
		if ck.Name == auth.SessionCookieName {
			sid = ck
		}
	}
	if sid == nil {
		t.Fatal("missing session cookie")
	}

	// Member allowed on /api/protected, forbidden on /api/admin-only
	pReq := httptest.NewRequest(http.MethodGet, "/api/protected", nil)
	pReq.AddCookie(sid)
	pRec := httptest.NewRecorder()
	r.ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusOK {
		t.Fatalf("member /api/protected = %d, want 200", pRec.Code)
	}

	aReq := httptest.NewRequest(http.MethodGet, "/api/admin-only", nil)
	aReq.AddCookie(sid)
	aRec := httptest.NewRecorder()
	r.ServeHTTP(aRec, aReq)
	if aRec.Code != http.StatusForbidden {
		t.Fatalf("member /api/admin-only = %d, want 403", aRec.Code)
	}
}
