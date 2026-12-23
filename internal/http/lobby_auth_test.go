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

func TestHybridLobbyAuthorization(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	authSvc, err := auth.NewService(auth.NewSQLiteSessionStore(sqlDB), nil, auth.ServiceConfig{
		SessionSecret: "hybrid-test-secret",
		SessionTTL:    time.Hour,
		CookieSecure:  false,
		DevMode:       true,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	userStore := user.NewSQLiteStore(sqlDB)
	lobbyStore := lobby.NewMemoryStore()

	r := newRouterWithDeps(routerDeps{
		store:        lobbyStore,
		drawDuration: 5 * time.Minute,
		authService:  authSvc,
		userStore:    userStore,
	})

	login := func(nick, role string) (*http.Cookie, user.User) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/auth/dev-login", bytes.NewBufferString(`{"nickname":"`+nick+`","role":"`+role+`"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("dev-login failed: %d", rec.Code)
		}
		var out struct {
			User user.User `json:"user"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode user: %v", err)
		}
		for _, ck := range rec.Result().Cookies() {
			if ck.Name == auth.SessionCookieName {
				return ck, out.User
			}
		}
		t.Fatal("missing session cookie")
		return nil, user.User{}
	}

	// Guest cannot create a lobby when auth is active.
	guestCreateRec := httptest.NewRecorder()
	r.ServeHTTP(guestCreateRec, httptest.NewRequest(http.MethodPost, "/api/lobbies", nil))
	if guestCreateRec.Code != http.StatusUnauthorized {
		t.Fatalf("guest create lobby = %d, want 401", guestCreateRec.Code)
	}

	hostCookie, hostUser := login("HostUser", "member")
	otherCookie, _ := login("OtherMember", "member")
	adminCookie, _ := login("SiteAdmin", "admin")

	// Logged-in member creates a lobby and becomes host.
	createReq := httptest.NewRequest(http.MethodPost, "/api/lobbies", nil)
	createReq.AddCookie(hostCookie)
	createRec := httptest.NewRecorder()
	r.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("host create lobby = %d, want 201; body=%s", createRec.Code, createRec.Body.String())
	}
	var created createLobbyResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created.HostUserID != hostUser.ID {
		t.Fatalf("HostUserID = %q, want %q", created.HostUserID, hostUser.ID)
	}

	// Guest can still view the lobby snapshot (hybrid viewing).
	guestGetRec := httptest.NewRecorder()
	r.ServeHTTP(guestGetRec, httptest.NewRequest(http.MethodGet, "/api/lobbies/"+created.ID, nil))
	if guestGetRec.Code != http.StatusOK {
		t.Fatalf("guest GET lobby = %d, want 200", guestGetRec.Code)
	}

	photosBody := `{"photos":[{"pixabay_id":1,"preview_url":"https://a/p.jpg","large_image_url":"https://a/l.jpg","page_url":"https://a/1","width":800,"height":600}]}`

	// Other member cannot control host's lobby.
	otherReq := httptest.NewRequest(http.MethodPut, "/api/lobbies/"+created.ID+"/photos", bytes.NewBufferString(photosBody))
	otherReq.Header.Set("Content-Type", "application/json")
	otherReq.AddCookie(otherCookie)
	otherRec := httptest.NewRecorder()
	r.ServeHTTP(otherRec, otherReq)
	if otherRec.Code != http.StatusForbidden {
		t.Fatalf("other member PUT photos = %d, want 403", otherRec.Code)
	}

	// Host controls lobby with cookie only (no X-Admin-Token needed).
	hostReq := httptest.NewRequest(http.MethodPut, "/api/lobbies/"+created.ID+"/photos", bytes.NewBufferString(photosBody))
	hostReq.Header.Set("Content-Type", "application/json")
	hostReq.AddCookie(hostCookie)
	hostRec := httptest.NewRecorder()
	r.ServeHTTP(hostRec, hostReq)
	if hostRec.Code != http.StatusOK {
		t.Fatalf("host PUT photos = %d, want 200; body=%s", hostRec.Code, hostRec.Body.String())
	}

	// Site admin can also control the lobby.
	adminReadyReq := httptest.NewRequest(http.MethodPost, "/api/lobbies/"+created.ID+"/ready", nil)
	adminReadyReq.AddCookie(adminCookie)
	adminReadyRec := httptest.NewRecorder()
	r.ServeHTTP(adminReadyRec, adminReadyReq)
	if adminReadyRec.Code != http.StatusOK {
		t.Fatalf("site admin POST ready = %d, want 200; body=%s", adminReadyRec.Code, adminReadyRec.Body.String())
	}
}
