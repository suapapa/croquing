package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suapapa/croquing/internal/archive"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/ws"
)

type lobbyHandler struct {
	store                lobby.Store
	archiveStore         archive.Store
	drawDuration         time.Duration
	lobbySync            *ws.SnapshotSync
	imageFetcher         lobby.ImageFetcher
	imageFetchTTL        time.Duration
	requireAuthForCreate bool
}

type createLobbyResponse struct {
	ID         string `json:"id"`
	AdminToken string `json:"admin_token"`
	HostUserID string `json:"host_user_id,omitempty"`
	JoinURL    string `json:"join_url"`
}

type setPhotosRequest struct {
	Photos []lobby.Photo `json:"photos"`
}

type setDrawDurationRequest struct {
	Minutes int `json:"minutes" binding:"required"`
}

func newLobbyHandler(store lobby.Store, drawDuration time.Duration, lobbySync *ws.SnapshotSync, requireAuthForCreate bool) *lobbyHandler {
	return &lobbyHandler{
		store:                store,
		drawDuration:         drawDuration,
		lobbySync:            lobbySync,
		requireAuthForCreate: requireAuthForCreate,
	}
}

func (h *lobbyHandler) createLobby(c *gin.Context) {
	u, hasUser := currentUser(c)
	if h.requireAuthForCreate {
		if !hasUser {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		if !u.IsActive() {
			c.JSON(http.StatusForbidden, gin.H{"error": "account is suspended"})
			return
		}
	}

	created, err := h.store.Create(c.Request.Context(), h.drawDuration)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create lobby"})
		return
	}

	var hostUserID string
	if hasUser {
		if err := h.store.SetHostUserID(c.Request.Context(), created.ID, u.ID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to assign lobby host"})
			return
		}
		created.HostUserID = u.ID
		hostUserID = u.ID
	}

	h.syncArchive(c.Request.Context(), created.ID)

	c.JSON(http.StatusCreated, createLobbyResponse{
		ID:         created.ID,
		AdminToken: created.AdminToken,
		HostUserID: hostUserID,
		JoinURL:    joinURL(c, created.ID),
	})
}

func (h *lobbyHandler) getLobby(c *gin.Context) {
	id := c.Param("id")
	snapshot, err := h.store.Snapshot(c.Request.Context(), id, 0)
	if err != nil {
		if errors.Is(err, lobby.ErrNotFound) {
			if h.archiveStore != nil {
				if arch, archErr := h.archiveStore.GetLobby(c.Request.Context(), id); archErr == nil {
					c.JSON(http.StatusOK, lobby.LobbySnapshot{
						ID:                  arch.LobbyID,
						HostUserID:          arch.HostUserID,
						Phase:               arch.Phase,
						TotalRounds:         arch.TotalRounds,
						CurrentRound:        arch.TotalRounds,
						DrawDurationMinutes: arch.DrawDurationMinutes,
						ServerTime:          time.Now(),
					})
					return
				}
			}
			c.JSON(http.StatusNotFound, gin.H{"error": "lobby not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get lobby"})
		return
	}

	c.JSON(http.StatusOK, snapshot)
}

func (h *lobbyHandler) setPhotos(c *gin.Context) {
	id := c.Param("id")

	var req setPhotosRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if err := h.store.SetSelectedPhotos(c.Request.Context(), id, req.Photos); err != nil {
		mapLobbyStoreError(c, err, "invalid lobby phase for photo selection", "failed to save photos")
		return
	}

	respondLobbySnapshot(c, h, id)
}

func (h *lobbyHandler) reopenPhotoSelection(c *gin.Context) {
	id := c.Param("id")

	if err := h.store.ReopenPhotoSelection(c.Request.Context(), id); err != nil {
		mapLobbyStoreError(c, err, "invalid lobby phase for reopening photo selection", "failed to reopen photo selection")
		return
	}

	respondLobbySnapshot(c, h, id)
}

func (h *lobbyHandler) markReady(c *gin.Context) {
	id := c.Param("id")

	if err := h.store.MarkReady(c.Request.Context(), id); err != nil {
		mapLobbyStoreError(c, err, "invalid lobby phase for ready", "failed to mark lobby ready")
		return
	}

	respondLobbySnapshot(c, h, id)
}

func (h *lobbyHandler) setDrawDuration(c *gin.Context) {
	id := c.Param("id")

	var req setDrawDurationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if err := h.store.SetDrawDuration(c.Request.Context(), id, req.Minutes); err != nil {
		mapLobbyStoreError(c, err, "invalid lobby phase for draw duration", "failed to set draw duration")
		return
	}

	respondLobbySnapshot(c, h, id)
}

func (h *lobbyHandler) startSession(c *gin.Context) {
	id := c.Param("id")

	if err := h.store.StartSession(c.Request.Context(), id, time.Now()); err != nil {
		mapLobbyStoreError(c, err, "invalid lobby phase for start", "failed to update lobby session")
		return
	}

	respondLobbySnapshot(c, h, id)
}

func (h *lobbyHandler) nextRound(c *gin.Context) {
	id := c.Param("id")

	if err := h.store.NextRound(c.Request.Context(), id, time.Now()); err != nil {
		mapLobbyStoreError(c, err, "invalid lobby phase for next", "failed to update lobby session")
		return
	}

	respondLobbySnapshot(c, h, id)
}

func (h *lobbyHandler) finishSession(c *gin.Context) {
	id := c.Param("id")

	if err := h.store.FinishSession(c.Request.Context(), id); err != nil {
		mapLobbyStoreError(c, err, "invalid lobby phase for finish", "failed to update lobby session")
		return
	}

	respondLobbySnapshot(c, h, id)
}

func (h *lobbyHandler) downloadPhotos(c *gin.Context) {
	id := c.Param("id")

	lob, err := h.store.Get(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, lobby.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "lobby not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get lobby"})
		return
	}

	if lob.Phase != lobby.PhaseFinished {
		c.JSON(http.StatusConflict, gin.H{"error": "photos are only available after the session ends"})
		return
	}

	photos, err := lob.OrderedPhotos()
	if err != nil {
		mapLobbyStoreError(c, err, "photos are not ready for download", "failed to prepare photos")
		return
	}

	baseName := lobby.ArchiveBaseName(time.Now(), lob.ID)
	timeout := h.imageFetchTTL
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
	defer cancel()

	zipData, err := lobby.BuildPhotosZIP(ctx, photos, baseName, h.imageFetcherOrDefault())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "failed to build photo archive"})
		return
	}

	filename := baseName + ".zip"
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "application/zip", zipData)
}

func (h *lobbyHandler) imageFetcherOrDefault() lobby.ImageFetcher {
	if h.imageFetcher != nil {
		return h.imageFetcher
	}

	return lobby.DefaultImageFetcher(&http.Client{Timeout: 30 * time.Second})
}

func mapLobbyStoreError(c *gin.Context, err error, conflictMsg, defaultMsg string) {
	switch {
	case errors.Is(err, lobby.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "lobby not found"})
	case errors.Is(err, lobby.ErrEmptyPhotos):
		c.JSON(http.StatusBadRequest, gin.H{"error": "photos are required"})
	case errors.Is(err, lobby.ErrInvalidDrawDuration):
		c.JSON(http.StatusBadRequest, gin.H{"error": "draw duration must be between 1 and 60 minutes"})
	case errors.Is(err, lobby.ErrPhotosNotReady):
		c.JSON(http.StatusConflict, gin.H{"error": conflictMsg})
	case errors.Is(err, lobby.ErrInvalidTransition):
		c.JSON(http.StatusConflict, gin.H{"error": conflictMsg})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": defaultMsg})
	}
}

func (h *lobbyHandler) syncArchive(ctx context.Context, lobbyID string) {
	if h.archiveStore == nil {
		return
	}
	lob, err := h.store.Get(ctx, lobbyID)
	if err != nil {
		return
	}
	if err := h.archiveStore.UpsertLobby(ctx, lob); err != nil {
		slog.Warn("failed to sync lobby archive", "lobby_id", lobbyID, "err", err)
	}
}

func respondLobbySnapshot(c *gin.Context, h *lobbyHandler, id string) {
	h.syncArchive(c.Request.Context(), id)
	if h.lobbySync != nil {
		if err := h.lobbySync.Broadcast(c.Request.Context(), id); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to broadcast snapshot"})
			return
		}
	}

	participantCount := 0
	if h.lobbySync != nil {
		participantCount = h.lobbySync.Hub().ClientCount(id)
	}

	snapshot, err := h.store.Snapshot(c.Request.Context(), id, participantCount)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get lobby snapshot"})
		return
	}

	c.JSON(http.StatusOK, snapshot)
}

func joinURL(c *gin.Context, lobbyID string) string {
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host + "/lobby/" + lobbyID
}

func registerLobbyRoutes(r *gin.RouterGroup, store lobby.Store, archiveStore archive.Store, drawDuration time.Duration, lobbySync *ws.SnapshotSync, requireAuthForCreate bool) {
	handler := newLobbyHandler(store, drawDuration, lobbySync, requireAuthForCreate)
	handler.archiveStore = archiveStore
	r.POST("/lobbies", handler.createLobby)
	r.GET("/lobbies/:id", handler.getLobby)
	r.GET("/lobbies/:id/photos/download", handler.downloadPhotos)

	admin := r.Group("")
	admin.Use(requireAdmin(store))
	admin.PUT("/lobbies/:id/photos", handler.setPhotos)
	admin.POST("/lobbies/:id/photos/reopen", handler.reopenPhotoSelection)
	admin.POST("/lobbies/:id/ready", handler.markReady)
	admin.PUT("/lobbies/:id/draw-duration", handler.setDrawDuration)
	admin.POST("/lobbies/:id/start", handler.startSession)
	admin.POST("/lobbies/:id/next", handler.nextRound)
	admin.POST("/lobbies/:id/finish", handler.finishSession)
}
