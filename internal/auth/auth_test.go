package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/suapapa/croquing/internal/db"
)

type fakeOIDCProvider struct {
	authURL       string
	identity      Identity
	exchangeErr   error
	endSessionURL string
	lastState     string
	lastVerifier  string
	lastCode      string
}

func (f *fakeOIDCProvider) AuthCodeURL(state, pkceVerifier string) string {
	f.lastState = state
	f.lastVerifier = pkceVerifier
	if f.authURL != "" {
		return f.authURL + "?state=" + state
	}
	return "https://auth.example.com/auth?state=" + state
}

func (f *fakeOIDCProvider) Exchange(_ context.Context, code, pkceVerifier string) (Identity, error) {
	f.lastCode = code
	if f.exchangeErr != nil {
		return Identity{}, f.exchangeErr
	}
	if pkceVerifier != f.lastVerifier {
		return Identity{}, errors.New("pkce verifier mismatch")
	}
	return f.identity, nil
}

func (f *fakeOIDCProvider) EndSessionURL(idTokenHint, postLogoutRedirectURI string) string {
	if f.endSessionURL == "" {
		return ""
	}
	return f.endSessionURL + "?id_token_hint=" + idTokenHint + "&post_logout_redirect_uri=" + postLogoutRedirectURI
}

func TestSQLiteSessionStore(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO users (id, keycloak_sub, email, nickname, role, status, created_at, updated_at, last_login_at)
		 VALUES ('u1', 'sub-1', 'u1@example.com', 'User One', 'member', 'active', ?, ?, ?)`,
		now, now, now,
	); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	store := NewSQLiteSessionStore(sqlDB)
	store.now = func() time.Time { return now }

	raw, sess, err := store.Create(ctx, "u1", "id-tok-1", time.Hour)
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if raw == "" || sess.ID == raw {
		t.Fatalf("expected hashed session ID distinct from raw token")
	}

	got, err := store.Get(ctx, raw)
	if err != nil {
		t.Fatalf("Get error = %v", err)
	}
	if got.UserID != "u1" || got.IDToken != "id-tok-1" {
		t.Fatalf("unexpected session: %+v", got)
	}

	// Advance clock past expiration.
	store.now = func() time.Time { return now.Add(2 * time.Hour) }
	if _, err := store.Get(ctx, raw); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after expiry, got %v", err)
	}

	// Create and explicitly delete.
	store.now = func() time.Time { return now }
	raw2, _, err := store.Create(ctx, "u1", "", time.Hour)
	if err != nil {
		t.Fatalf("Create second session: %v", err)
	}
	if err := store.Delete(ctx, raw2); err != nil {
		t.Fatalf("Delete error = %v", err)
	}
	if _, err := store.Get(ctx, raw2); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after delete, got %v", err)
	}
}

func TestStateCookieAndSanitizeNextURL(t *testing.T) {
	secret := []byte("super-secret-signing-key-32-bytes")
	now := time.Unix(1700000000, 0)

	signed, err := EncodeState(OAuthState{
		State:     "st-1",
		Verifier:  "ver-1",
		Next:      "/lobby/abc",
		ExpiresAt: now.Add(5 * time.Minute).Unix(),
	}, secret)
	if err != nil {
		t.Fatalf("EncodeState error = %v", err)
	}

	decoded, err := DecodeState(signed, secret, now)
	if err != nil {
		t.Fatalf("DecodeState error = %v", err)
	}
	if decoded.State != "st-1" || decoded.Verifier != "ver-1" || decoded.Next != "/lobby/abc" {
		t.Fatalf("unexpected decoded state: %+v", decoded)
	}

	// Tampered signature must fail.
	if _, err := DecodeState(signed+"x", secret, now); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("expected ErrInvalidState for tampered cookie, got %v", err)
	}

	// Expired state must fail.
	if _, err := DecodeState(signed, secret, now.Add(10*time.Minute)); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("expected ErrInvalidState for expired cookie, got %v", err)
	}

	nextTests := []struct {
		in   string
		want string
	}{
		{"", "/"},
		{"/lobby/123?tab=gallery", "/lobby/123?tab=gallery"},
		{"https://evil.example.com", "/"},
		{"//evil.example.com/path", "/"},
		{"/ok\r\nSet-Cookie: bad", "/"},
	}
	for _, tc := range nextTests {
		if got := SanitizeNextURL(tc.in); got != tc.want {
			t.Errorf("SanitizeNextURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestKeycloakClaimsAdminRole(t *testing.T) {
	tests := []struct {
		name      string
		claims    keycloakClaims
		wantAdmin bool
		wantNick  string
	}{
		{
			name: "realm admin role",
			claims: func() keycloakClaims {
				var c keycloakClaims
				c.Sub = "sub-a"
				c.Name = "Alice Kim"
				c.RealmAccess.Roles = []string{"member", "admin"}
				return c
			}(),
			wantAdmin: true,
			wantNick:  "Alice Kim",
		},
		{
			name: "client admin role fallback username",
			claims: func() keycloakClaims {
				var c keycloakClaims
				c.Sub = "sub-b"
				c.PreferredUsername = "bob_draw"
				c.ResourceAccess = map[string]struct {
					Roles []string `json:"roles"`
				}{
					"croquing": {Roles: []string{"admin"}},
				}
				return c
			}(),
			wantAdmin: true,
			wantNick:  "bob_draw",
		},
		{
			name: "regular member email prefix fallback",
			claims: func() keycloakClaims {
				var c keycloakClaims
				c.Sub = "sub-c"
				c.Email = "charlie@example.com"
				return c
			}(),
			wantAdmin: false,
			wantNick:  "charlie",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := identityFromKeycloakClaims(tc.claims, "croquing", "admin", "raw-id-tok")
			if id.IsAdmin != tc.wantAdmin {
				t.Errorf("IsAdmin = %v, want %v", id.IsAdmin, tc.wantAdmin)
			}
			if id.Nickname != tc.wantNick {
				t.Errorf("Nickname = %q, want %q", id.Nickname, tc.wantNick)
			}
		})
	}
}

func TestServiceLoginAndLogoutFlow(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	now := time.Now().UTC()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO users (id, keycloak_sub, email, nickname, role, status, created_at, updated_at, last_login_at)
		 VALUES ('u1', 'kc-1', 'a@example.com', 'Alice', 'member', 'active', ?, ?, ?)`,
		now, now, now,
	); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	provider := &fakeOIDCProvider{
		identity: Identity{
			Sub:      "kc-1",
			Email:    "a@example.com",
			Nickname: "Alice",
			IDToken:  "id-tok-xyz",
		},
		endSessionURL: "https://auth.example.com/logout",
	}

	svc, err := NewService(NewSQLiteSessionStore(sqlDB), provider, ServiceConfig{
		SessionSecret: "test-secret-key",
		SessionTTL:    time.Hour,
		CookieSecure:  false,
	})
	if err != nil {
		t.Fatalf("NewService error = %v", err)
	}

	authURL, signedState, err := svc.StartLogin("/lobby/room-1")
	if err != nil {
		t.Fatalf("StartLogin error = %v", err)
	}
	if !strings.Contains(authURL, provider.lastState) {
		t.Fatalf("expected authURL to contain state, got %q", authURL)
	}

	identity, next, err := svc.CompleteLogin(ctx, "auth-code-1", provider.lastState, signedState)
	if err != nil {
		t.Fatalf("CompleteLogin error = %v", err)
	}
	if identity.Sub != "kc-1" || next != "/lobby/room-1" {
		t.Fatalf("unexpected CompleteLogin result: %+v, next=%q", identity, next)
	}

	rawToken, err := svc.CreateSession(ctx, "u1", identity.IDToken)
	if err != nil {
		t.Fatalf("CreateSession error = %v", err)
	}

	logoutURL, err := svc.Logout(ctx, rawToken, "https://croquing.example.com/")
	if err != nil {
		t.Fatalf("Logout error = %v", err)
	}
	if !strings.Contains(logoutURL, "id_token_hint=id-tok-xyz") {
		t.Fatalf("expected logout URL to include id_token_hint, got %q", logoutURL)
	}

	if _, err := svc.ValidateSession(ctx, rawToken); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected session to be invalidated after logout, got %v", err)
	}
}
