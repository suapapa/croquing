package httpserver

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/suapapa/croquing/internal/auth"
	"github.com/suapapa/croquing/internal/user"
)

type authHandler struct {
	authSvc         *auth.Service
	userStore       user.Store
	oidcRedirectURL string
}

type meResponse struct {
	Authenticated bool       `json:"authenticated"`
	User          *user.User `json:"user"`
	OIDCEnabled   bool       `json:"oidc_enabled"`
	DevMode       bool       `json:"dev_mode"`
}

type devLoginRequest struct {
	Email    string `json:"email"`
	Nickname string `json:"nickname"`
	Role     string `json:"role"`
}

func registerAuthRoutes(r *gin.Engine, api *gin.RouterGroup, authSvc *auth.Service, userStore user.Store, oidcRedirectURL string) {
	if authSvc == nil || userStore == nil {
		return
	}

	h := &authHandler{
		authSvc:         authSvc,
		userStore:       userStore,
		oidcRedirectURL: oidcRedirectURL,
	}

	authGroup := r.Group("/auth")
	authGroup.GET("/login", h.login)
	authGroup.GET("/callback", h.callback)
	authGroup.POST("/logout", h.logout)
	if authSvc.DevModeEnabled() {
		authGroup.POST("/dev-login", h.devLogin)
	}

	api.GET("/me", h.me)
}

func (h *authHandler) login(c *gin.Context) {
	next := c.Query("next")
	authURL, signedState, err := h.authSvc.StartLogin(next)
	if err != nil {
		if errors.Is(err, auth.ErrOIDCNotConfigured) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "oidc login is not configured"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start login"})
		return
	}

	auth.SetStateCookie(c.Writer, signedState, h.authSvc.CookieSecure())
	c.Redirect(http.StatusFound, authURL)
}

func (h *authHandler) callback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")
	stateCookie, _ := c.Cookie(auth.StateCookieName)
	auth.ClearStateCookie(c.Writer, h.authSvc.CookieSecure())

	identity, next, err := h.authSvc.CompleteLogin(c.Request.Context(), code, state, stateCookie)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrOIDCNotConfigured):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "oidc login is not configured"})
		case errors.Is(err, auth.ErrInvalidState):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid oauth state"})
		default:
			c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication failed"})
		}
		return
	}

	u, err := h.userStore.UpsertFromOIDC(c.Request.Context(), user.OIDCUpsertInput{
		KeycloakSub: identity.Sub,
		Email:       identity.Email,
		Nickname:    identity.Nickname,
		AvatarURL:   identity.AvatarURL,
		IsAdmin:     identity.IsAdmin,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to provision user"})
		return
	}

	rawToken, err := h.authSvc.CreateSession(c.Request.Context(), u.ID, identity.IDToken)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create session"})
		return
	}

	auth.SetSessionCookie(c.Writer, rawToken, h.authSvc.SessionTTL(), h.authSvc.CookieSecure())
	c.Redirect(http.StatusFound, next)
}

func (h *authHandler) logout(c *gin.Context) {
	rawToken, _ := c.Cookie(auth.SessionCookieName)
	postLogout := h.postLogoutURL(c)

	logoutURL, err := h.authSvc.Logout(c.Request.Context(), rawToken, postLogout)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to logout"})
		return
	}

	auth.ClearSessionCookie(c.Writer, h.authSvc.CookieSecure())
	c.JSON(http.StatusOK, gin.H{
		"logged_out": true,
		"logout_url": logoutURL,
	})
}

func (h *authHandler) devLogin(c *gin.Context) {
	if !h.authSvc.DevModeEnabled() {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	var req devLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	nick := strings.TrimSpace(req.Nickname)
	email := strings.TrimSpace(req.Email)
	if nick == "" && email == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nickname or email is required"})
		return
	}
	if nick == "" {
		nick = strings.Split(email, "@")[0]
	}
	if email == "" {
		email = strings.ToLower(strings.ReplaceAll(nick, " ", ".")) + "@dev.local"
	}

	u, err := h.userStore.UpsertFromOIDC(c.Request.Context(), user.OIDCUpsertInput{
		KeycloakSub: "dev:" + strings.ToLower(email),
		Email:       email,
		Nickname:    nick,
		IsAdmin:     strings.EqualFold(strings.TrimSpace(req.Role), string(user.RoleAdmin)),
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create dev user"})
		return
	}

	rawToken, err := h.authSvc.CreateSession(c.Request.Context(), u.ID, "")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create session"})
		return
	}

	auth.SetSessionCookie(c.Writer, rawToken, h.authSvc.SessionTTL(), h.authSvc.CookieSecure())
	c.JSON(http.StatusOK, gin.H{"user": u})
}

func (h *authHandler) me(c *gin.Context) {
	u, ok := currentUser(c)
	resp := meResponse{
		Authenticated: ok,
		OIDCEnabled:   h.authSvc.OIDCEnabled(),
		DevMode:       h.authSvc.DevModeEnabled(),
	}
	if ok {
		resp.User = &u
	}
	c.JSON(http.StatusOK, resp)
}

func (h *authHandler) postLogoutURL(c *gin.Context) string {
	if h.oidcRedirectURL != "" {
		if u, err := url.Parse(h.oidcRedirectURL); err == nil && u.Scheme != "" && u.Host != "" {
			return u.Scheme + "://" + u.Host + "/"
		}
	}
	return baseOriginURL(c) + "/"
}

func baseOriginURL(c *gin.Context) string {
	return requestScheme(c) + "://" + c.Request.Host
}
