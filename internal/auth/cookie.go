package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const (
	// SessionCookieName is the HttpOnly session cookie name.
	SessionCookieName = "croquing_sid"
	// StateCookieName stores the signed transient OAuth2/PKCE state during login.
	StateCookieName = "croquing_oauth_state"

	stateTTL = 10 * time.Minute
)

// OAuthState holds transient OIDC login parameters signed into a cookie.
type OAuthState struct {
	State     string `json:"state"`
	Verifier  string `json:"verifier"`
	Next      string `json:"next"`
	ExpiresAt int64  `json:"exp"`
}

// EncodeState signs and serializes OAuthState into a cookie value.
func EncodeState(st OAuthState, secret []byte) (string, error) {
	payload, err := json.Marshal(st)
	if err != nil {
		return "", err
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	sig := signPayload(encodedPayload, secret)
	return encodedPayload + "." + sig, nil
}

// DecodeState verifies the HMAC signature and expiry of a signed state cookie.
func DecodeState(raw string, secret []byte, now time.Time) (OAuthState, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 2 {
		return OAuthState{}, ErrInvalidState
	}

	expectedSig := signPayload(parts[0], secret)
	if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
		return OAuthState{}, ErrInvalidState
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return OAuthState{}, ErrInvalidState
	}

	var st OAuthState
	if err := json.Unmarshal(payload, &st); err != nil {
		return OAuthState{}, ErrInvalidState
	}

	if st.State == "" || st.Verifier == "" || now.Unix() > st.ExpiresAt {
		return OAuthState{}, ErrInvalidState
	}

	return st, nil
}

func signPayload(encodedPayload string, secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(encodedPayload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SanitizeNextURL ensures post-login redirect targets are local relative paths only.
func SanitizeNextURL(raw string) string {
	next := strings.TrimSpace(raw)
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\r\n") {
		return "/"
	}
	return next
}

// SetSessionCookie writes the HttpOnly session cookie to the HTTP response.
func SetSessionCookie(w http.ResponseWriter, token string, ttl time.Duration, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie expires the session cookie.
func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// SetStateCookie writes the short-lived OAuth state cookie.
func SetStateCookie(w http.ResponseWriter, signed string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     StateCookieName,
		Value:    signed,
		Path:     "/auth",
		MaxAge:   int(stateTTL.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearStateCookie expires the OAuth state cookie.
func ClearStateCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     StateCookieName,
		Value:    "",
		Path:     "/auth",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}
