package auth

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"
)

// ServiceConfig configures the authentication Service.
type ServiceConfig struct {
	SessionSecret string
	SessionTTL    time.Duration
	CookieSecure  bool
	DevMode       bool
}

// Service coordinates OIDC flows and BFF session persistence.
type Service struct {
	sessions     SessionStore
	oidc         OIDCProvider
	secret       []byte
	sessionTTL   time.Duration
	cookieSecure bool
	devMode      bool
	now          func() time.Time
}

// NewService constructs a Service. If SessionSecret is empty, an ephemeral random
// secret is generated (suitable for local/dev mode).
func NewService(sessions SessionStore, oidcProvider OIDCProvider, cfg ServiceConfig) (*Service, error) {
	if sessions == nil {
		return nil, fmt.Errorf("auth service requires a session store")
	}

	ttl := cfg.SessionTTL
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}

	var secret []byte
	if cfg.SessionSecret != "" {
		secret = []byte(cfg.SessionSecret)
	} else {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return nil, fmt.Errorf("generate ephemeral session secret: %w", err)
		}
	}

	return &Service{
		sessions:     sessions,
		oidc:         oidcProvider,
		secret:       secret,
		sessionTTL:   ttl,
		cookieSecure: cfg.CookieSecure,
		devMode:      cfg.DevMode,
		now:          func() time.Time { return time.Now().UTC() },
	}, nil
}

// OIDCEnabled reports whether an OIDC provider is configured.
func (s *Service) OIDCEnabled() bool {
	return s.oidc != nil
}

// DevModeEnabled reports whether local development login endpoints are enabled.
func (s *Service) DevModeEnabled() bool {
	return s.devMode
}

// CookieSecure reports whether auth cookies should include the Secure attribute.
func (s *Service) CookieSecure() bool {
	return s.cookieSecure
}

// SessionTTL returns the configured session duration.
func (s *Service) SessionTTL() time.Duration {
	return s.sessionTTL
}

// StartLogin creates PKCE state, signs the state cookie, and returns the Keycloak redirect URL.
func (s *Service) StartLogin(next string) (authURL, signedState string, err error) {
	if s.oidc == nil {
		return "", "", ErrOIDCNotConfigured
	}

	state, err := generateRandomToken(24)
	if err != nil {
		return "", "", fmt.Errorf("generate oauth state: %w", err)
	}
	verifier, err := generateRandomToken(32)
	if err != nil {
		return "", "", fmt.Errorf("generate pkce verifier: %w", err)
	}

	st := OAuthState{
		State:     state,
		Verifier:  verifier,
		Next:      SanitizeNextURL(next),
		ExpiresAt: s.now().Add(stateTTL).Unix(),
	}
	signedState, err = EncodeState(st, s.secret)
	if err != nil {
		return "", "", fmt.Errorf("encode oauth state: %w", err)
	}

	return s.oidc.AuthCodeURL(state, verifier), signedState, nil
}

// CompleteLogin verifies the OAuth state cookie and exchanges the authorization code.
func (s *Service) CompleteLogin(ctx context.Context, code, stateParam, signedStateCookie string) (Identity, string, error) {
	if s.oidc == nil {
		return Identity{}, "", ErrOIDCNotConfigured
	}
	if code == "" || stateParam == "" || signedStateCookie == "" {
		return Identity{}, "", ErrInvalidState
	}

	st, err := DecodeState(signedStateCookie, s.secret, s.now())
	if err != nil {
		return Identity{}, "", ErrInvalidState
	}
	if st.State != stateParam {
		return Identity{}, "", ErrInvalidState
	}

	identity, err := s.oidc.Exchange(ctx, code, st.Verifier)
	if err != nil {
		return Identity{}, "", err
	}

	return identity, SanitizeNextURL(st.Next), nil
}

// CreateSession persists a new BFF session and returns its raw cookie token.
func (s *Service) CreateSession(ctx context.Context, userID, idToken string) (string, error) {
	rawToken, _, err := s.sessions.Create(ctx, userID, idToken, s.sessionTTL)
	if err != nil {
		return "", err
	}
	return rawToken, nil
}

// ValidateSession verifies a raw cookie token against the session store.
func (s *Service) ValidateSession(ctx context.Context, rawToken string) (Session, error) {
	return s.sessions.Get(ctx, rawToken)
}

// Logout deletes the server session and returns an optional RP-initiated logout URL.
func (s *Service) Logout(ctx context.Context, rawToken, postLogoutRedirect string) (string, error) {
	var idTokenHint string
	if rawToken != "" {
		if sess, err := s.sessions.Get(ctx, rawToken); err == nil {
			idTokenHint = sess.IDToken
		}
		if err := s.sessions.Delete(ctx, rawToken); err != nil {
			return "", err
		}
	}

	if s.oidc == nil {
		return "", nil
	}
	return s.oidc.EndSessionURL(idTokenHint, postLogoutRedirect), nil
}
