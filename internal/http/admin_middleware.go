package httpserver

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/suapapa/croquing/internal/lobby"
)

const adminLobbyContextKey = "adminLobby"

func requireAdmin(store lobby.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		lob, ok := authenticateAdminRequest(c, store, adminLobbyID(c))
		if !ok {
			return
		}
		c.Set(adminLobbyContextKey, lob)
		c.Next()
	}
}

func adminLobbyID(c *gin.Context) string {
	if id := c.Param("id"); id != "" {
		return id
	}
	return c.Query("lobby_id")
}

func authenticateAdminRequest(c *gin.Context, store lobby.Store, lobbyID string) (*lobby.Lobby, bool) {
	if lobbyID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "lobby_id is required"})
		return nil, false
	}

	u, hasUser := currentUser(c)
	token := c.GetHeader(lobby.AdminTokenHeader)
	if !hasUser && token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication or admin token is required"})
		return nil, false
	}

	lob, err := store.Get(c.Request.Context(), lobbyID)
	if err != nil {
		if errors.Is(err, lobby.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "lobby not found"})
			return nil, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify admin"})
		return nil, false
	}

	if hasUser {
		if !u.IsActive() {
			c.JSON(http.StatusForbidden, gin.H{"error": "account is suspended"})
			return nil, false
		}
		if u.IsAdmin() || (lob.HostUserID != "" && lob.HostUserID == u.ID) {
			return lob, true
		}
	}

	if token != "" {
		if lobby.ValidateAdminToken(lob, token) {
			return lob, true
		}
		c.JSON(http.StatusForbidden, gin.H{"error": "invalid admin token"})
		return nil, false
	}

	c.JSON(http.StatusForbidden, gin.H{"error": "lobby host or admin role required"})
	return nil, false
}
