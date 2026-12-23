package httpserver

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/suapapa/croquing/internal/auth"
	"github.com/suapapa/croquing/internal/user"
)

const currentUserContextKey = "currentUser"

func optionalAuth(authSvc *auth.Service, userStore user.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		if authSvc == nil || userStore == nil {
			c.Next()
			return
		}

		rawToken, err := c.Cookie(auth.SessionCookieName)
		if err != nil || rawToken == "" {
			c.Next()
			return
		}

		sess, err := authSvc.ValidateSession(c.Request.Context(), rawToken)
		if err != nil {
			c.Next()
			return
		}

		u, err := userStore.GetByID(c.Request.Context(), sess.UserID)
		if err != nil {
			c.Next()
			return
		}

		c.Set(currentUserContextKey, u)
		c.Next()
	}
}

func requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := currentUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			c.Abort()
			return
		}
		if !u.IsActive() {
			c.JSON(http.StatusForbidden, gin.H{"error": "account is suspended"})
			c.Abort()
			return
		}
		c.Next()
	}
}

func requireSiteAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := currentUser(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			c.Abort()
			return
		}
		if !u.IsActive() {
			c.JSON(http.StatusForbidden, gin.H{"error": "account is suspended"})
			c.Abort()
			return
		}
		if !u.IsAdmin() {
			c.JSON(http.StatusForbidden, gin.H{"error": "admin role required"})
			c.Abort()
			return
		}
		c.Next()
	}
}

func currentUser(c *gin.Context) (user.User, bool) {
	v, exists := c.Get(currentUserContextKey)
	if !exists {
		return user.User{}, false
	}
	u, ok := v.(user.User)
	return u, ok
}
