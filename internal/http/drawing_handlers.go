package httpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/suapapa/croquing/internal/archive"
	"github.com/suapapa/croquing/internal/drawing"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/storage"
	"github.com/suapapa/croquing/internal/ws"
)

type drawingHandler struct {
	lobbyStore     lobby.Store
	archiveStore   archive.Store
	drawingStore   drawing.Store
	blobStore      storage.BlobStore
	lobbySync      *ws.SnapshotSync
	maxUploadBytes int64
}

type galleryRoundResponse struct {
	RoundNumber int                     `json:"round_number"`
	Reference   *archive.RoundReference `json:"reference,omitempty"`
	Drawings    []drawing.Drawing       `json:"drawings"`
}

type galleryResponse struct {
	LobbyID     string                 `json:"lobby_id"`
	Phase       lobby.LobbyPhase       `json:"phase"`
	TotalRounds int                    `json:"total_rounds"`
	Rounds      []galleryRoundResponse `json:"rounds"`
}

func registerDrawingRoutes(api *gin.RouterGroup, lobbyStore lobby.Store, archiveStore archive.Store, drawingStore drawing.Store, blobStore storage.BlobStore, lobbySync *ws.SnapshotSync, maxUploadBytes int64) {
	if drawingStore == nil || blobStore == nil {
		return
	}
	if maxUploadBytes <= 0 {
		maxUploadBytes = 10 << 20
	}

	h := &drawingHandler{
		lobbyStore:     lobbyStore,
		archiveStore:   archiveStore,
		drawingStore:   drawingStore,
		blobStore:      blobStore,
		lobbySync:      lobbySync,
		maxUploadBytes: maxUploadBytes,
	}

	api.POST("/lobbies/:id/rounds/:round/drawings", requireAuth(), h.uploadDrawing)
	api.GET("/lobbies/:id/rounds/:round/drawings", h.listRoundDrawings)
	api.GET("/lobbies/:id/gallery", h.getGallery)
	api.GET("/drawings/:drawingId/image", h.serveImage(false))
	api.GET("/drawings/:drawingId/thumb", h.serveImage(true))
	api.DELETE("/drawings/:drawingId", requireAuth(), h.deleteDrawing)
	api.POST("/drawings/:drawingId/reactions", requireAuth(), h.toggleReaction)
	api.GET("/me/drawings", requireAuth(), h.listMyDrawings)
}

type toggleReactionRequest struct {
	Emoji string `json:"emoji" binding:"required"`
}

func (h *drawingHandler) uploadDrawing(c *gin.Context) {
	me, _ := currentUser(c)
	lobbyID := c.Param("id")
	roundNum, err := strconv.Atoi(c.Param("round"))
	if err != nil || roundNum < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "round must be a positive integer"})
		return
	}

	if ok := h.validateUploadAllowed(c, lobbyID, roundNum); !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxUploadBytes+(1<<20))
	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "image file is required"})
		return
	}
	caption := c.PostForm("caption")
	if _, err := drawing.NormalizeCaption(caption); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "caption must be 200 characters or fewer"})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read uploaded file"})
		return
	}
	defer func() { _ = f.Close() }()

	processed, err := storage.ProcessDrawingImage(f, h.maxUploadBytes)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrFileTooLarge):
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "image file exceeds size limit"})
		case errors.Is(err, storage.ErrUnsupportedFormat):
			c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "only JPEG, PNG, and WebP images are supported"})
		case errors.Is(err, storage.ErrInvalidImage):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid or corrupted image"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process image"})
		}
		return
	}

	drawingID := uuid.NewString()
	fileKey := fmt.Sprintf("drawings/%s/r%d/%s.%s", lobbyID, roundNum, drawingID, processed.Ext)
	thumbKey := fmt.Sprintf("drawings/%s/r%d/%s_thumb.jpg", lobbyID, roundNum, drawingID)

	ctx := c.Request.Context()
	if err := h.blobStore.Save(ctx, fileKey, bytes.NewReader(processed.Data)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to store image"})
		return
	}
	if err := h.blobStore.Save(ctx, thumbKey, bytes.NewReader(processed.ThumbData)); err != nil {
		_ = h.blobStore.Delete(ctx, fileKey)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to store thumbnail"})
		return
	}

	created, oldFile, oldThumb, err := h.drawingStore.Upsert(ctx, drawing.UpsertInput{
		ID:          drawingID,
		LobbyID:     lobbyID,
		RoundNumber: roundNum,
		UserID:      me.ID,
		FilePath:    fileKey,
		ThumbPath:   thumbKey,
		MimeType:    processed.MimeType,
		Width:       processed.Width,
		Height:      processed.Height,
		SizeBytes:   int64(len(processed.Data)),
		Caption:     caption,
	})
	if err != nil {
		_ = h.blobStore.Delete(ctx, fileKey)
		_ = h.blobStore.Delete(ctx, thumbKey)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save drawing metadata"})
		return
	}

	if oldFile != "" {
		if delErr := h.blobStore.Delete(ctx, oldFile); delErr != nil {
			slog.Warn("failed to clean up replaced drawing blob", "key", oldFile, "err", delErr)
		}
	}
	if oldThumb != "" {
		if delErr := h.blobStore.Delete(ctx, oldThumb); delErr != nil {
			slog.Warn("failed to clean up replaced thumbnail blob", "key", oldThumb, "err", delErr)
		}
	}

	if h.lobbySync != nil {
		publicDrawing := created
		publicDrawing.MyReactions = make([]string, 0)
		_ = h.lobbySync.BroadcastEvent(lobbyID, ws.MessageTypeDrawingAdded, ws.DrawingAddedPayload{
			RoundNumber: roundNum,
			Drawing:     publicDrawing,
		})
	}

	c.JSON(http.StatusCreated, gin.H{"drawing": created})
}

func (h *drawingHandler) validateUploadAllowed(c *gin.Context, lobbyID string, roundNum int) bool {
	ctx := c.Request.Context()
	if lob, err := h.lobbyStore.Get(ctx, lobbyID); err == nil {
		// Ensure archive row exists so foreign key constraint on drawings succeeds.
		if h.archiveStore != nil {
			_ = h.archiveStore.UpsertLobby(ctx, lob)
		}

		totalRounds := len(lob.PhotoOrder)
		switch lob.Phase {
		case lobby.PhaseBetweenRounds:
			maxAllowed := lob.CurrentRound + 1
			if roundNum > maxAllowed || roundNum > totalRounds {
				c.JSON(http.StatusConflict, gin.H{"error": "cannot upload for a round that has not finished"})
				return false
			}
			return true
		case lobby.PhaseFinished:
			if roundNum > totalRounds {
				c.JSON(http.StatusBadRequest, gin.H{"error": "round exceeds total rounds"})
				return false
			}
			return true
		default:
			c.JSON(http.StatusConflict, gin.H{"error": "drawings can only be uploaded between rounds or after the session ends"})
			return false
		}
	}

	if h.archiveStore != nil {
		arch, err := h.archiveStore.GetLobby(ctx, lobbyID)
		if err == nil {
			if arch.Phase != lobby.PhaseFinished {
				c.JSON(http.StatusConflict, gin.H{"error": "drawings can only be uploaded between rounds or after the session ends"})
				return false
			}
			if roundNum > arch.TotalRounds {
				c.JSON(http.StatusBadRequest, gin.H{"error": "round exceeds total rounds"})
				return false
			}
			return true
		}
	}

	c.JSON(http.StatusNotFound, gin.H{"error": "lobby not found"})
	return false
}

func (h *drawingHandler) listRoundDrawings(c *gin.Context) {
	lobbyID := c.Param("id")
	roundNum, err := strconv.Atoi(c.Param("round"))
	if err != nil || roundNum < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "round must be a positive integer"})
		return
	}

	var viewerID string
	if u, ok := currentUser(c); ok {
		viewerID = u.ID
	}

	list, err := h.drawingStore.ListByLobbyRound(c.Request.Context(), lobbyID, roundNum, viewerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load drawings"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"lobby_id":     lobbyID,
		"round_number": roundNum,
		"drawings":     list,
	})
}

func (h *drawingHandler) getGallery(c *gin.Context) {
	ctx := c.Request.Context()
	lobbyID := c.Param("id")

	phase, totalRounds, revealedRounds, found := h.resolveGalleryState(ctx, lobbyID)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "lobby not found"})
		return
	}

	var viewerID string
	if u, ok := currentUser(c); ok {
		viewerID = u.ID
	}

	refByRound := make(map[int]archive.RoundReference)
	if h.archiveStore != nil {
		if refs, err := h.archiveStore.ListRounds(ctx, lobbyID); err == nil {
			for _, ref := range refs {
				if ref.RoundNumber <= revealedRounds {
					refByRound[ref.RoundNumber] = ref
				}
			}
		}
	}

	allDrawings, err := h.drawingStore.ListByLobby(ctx, lobbyID, viewerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load gallery drawings"})
		return
	}

	drawingsByRound := make(map[int][]drawing.Drawing)
	for _, d := range allDrawings {
		if d.RoundNumber <= revealedRounds {
			drawingsByRound[d.RoundNumber] = append(drawingsByRound[d.RoundNumber], d)
		}
	}

	rounds := make([]galleryRoundResponse, 0, revealedRounds)
	for r := 1; r <= revealedRounds; r++ {
		entry := galleryRoundResponse{
			RoundNumber: r,
			Drawings:    drawingsByRound[r],
		}
		if entry.Drawings == nil {
			entry.Drawings = make([]drawing.Drawing, 0)
		}
		if ref, ok := refByRound[r]; ok {
			refCopy := ref
			entry.Reference = &refCopy
		}
		rounds = append(rounds, entry)
	}

	c.JSON(http.StatusOK, galleryResponse{
		LobbyID:     lobbyID,
		Phase:       phase,
		TotalRounds: totalRounds,
		Rounds:      rounds,
	})
}

func (h *drawingHandler) resolveGalleryState(ctx context.Context, lobbyID string) (lobby.LobbyPhase, int, int, bool) {
	if lob, err := h.lobbyStore.Get(ctx, lobbyID); err == nil {
		total := len(lob.PhotoOrder)
		var revealed int
		switch lob.Phase {
		case lobby.PhaseFinished:
			revealed = total
		case lobby.PhaseBetweenRounds:
			revealed = min(total, lob.CurrentRound+1)
		case lobby.PhaseDrawing:
			revealed = min(total, lob.CurrentRound)
		default:
			revealed = 0
		}
		return lob.Phase, total, revealed, true
	}

	if h.archiveStore != nil {
		if arch, err := h.archiveStore.GetLobby(ctx, lobbyID); err == nil {
			revealed := 0
			if arch.Phase == lobby.PhaseFinished {
				revealed = arch.TotalRounds
			}
			return arch.Phase, arch.TotalRounds, revealed, true
		}
	}

	return "", 0, 0, false
}

func (h *drawingHandler) serveImage(thumb bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		d, err := h.drawingStore.GetByID(ctx, c.Param("drawingId"), "")
		if err != nil {
			if errors.Is(err, drawing.ErrNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": "drawing not found"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load drawing"})
			return
		}

		key := d.FilePath
		contentType := d.MimeType
		if thumb {
			key = d.ThumbPath
			contentType = "image/jpeg"
		}

		rc, err := h.blobStore.Open(ctx, key)
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": "image file not found"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to open image"})
			return
		}
		defer func() { _ = rc.Close() }()

		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.Header("Content-Type", contentType)
		c.Status(http.StatusOK)
		_, _ = io.Copy(c.Writer, rc)
	}
}

func (h *drawingHandler) deleteDrawing(c *gin.Context) {
	me, _ := currentUser(c)
	ctx := c.Request.Context()
	id := c.Param("drawingId")

	existing, err := h.drawingStore.GetByID(ctx, id, me.ID)
	if err != nil {
		if errors.Is(err, drawing.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "drawing not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load drawing"})
		return
	}

	if existing.UserID != me.ID && !me.IsAdmin() {
		c.JSON(http.StatusForbidden, gin.H{"error": "only the author or an admin can delete this drawing"})
		return
	}

	deleted, err := h.drawingStore.Delete(ctx, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete drawing"})
		return
	}

	_ = h.blobStore.Delete(ctx, deleted.FilePath)
	_ = h.blobStore.Delete(ctx, deleted.ThumbPath)

	if h.lobbySync != nil {
		_ = h.lobbySync.BroadcastEvent(deleted.LobbyID, ws.MessageTypeDrawingDeleted, ws.DrawingDeletedPayload{
			RoundNumber: deleted.RoundNumber,
			DrawingID:   deleted.ID,
		})
	}

	c.JSON(http.StatusOK, gin.H{"deleted": true, "id": deleted.ID})
}

func (h *drawingHandler) listMyDrawings(c *gin.Context) {
	me, _ := currentUser(c)
	page, _ := strconv.Atoi(c.Query("page"))
	perPage, _ := strconv.Atoi(c.Query("per_page"))

	result, err := h.drawingStore.ListByUser(c.Request.Context(), me.ID, page, perPage)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load user drawings"})
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *drawingHandler) toggleReaction(c *gin.Context) {
	me, _ := currentUser(c)
	drawingID := c.Param("drawingId")

	var req toggleReactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "emoji is required"})
		return
	}

	result, err := h.drawingStore.ToggleReaction(c.Request.Context(), drawingID, me.ID, req.Emoji)
	if err != nil {
		switch {
		case errors.Is(err, drawing.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "drawing not found"})
		case errors.Is(err, drawing.ErrInvalidInput):
			c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported emoji reaction"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update reaction"})
		}
		return
	}

	if h.lobbySync != nil {
		_ = h.lobbySync.BroadcastEvent(result.LobbyID, ws.MessageTypeReactionUpdated, ws.ReactionUpdatedPayload{
			RoundNumber: result.RoundNumber,
			DrawingID:   result.DrawingID,
			Counts:      result.Counts,
		})
	}

	c.JSON(http.StatusOK, result)
}
