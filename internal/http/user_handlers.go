package httpserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/suapapa/croquing/internal/storage"
	"github.com/suapapa/croquing/internal/user"
)

const (
	maxAvatarUploadBytes = 2 << 20 // 2 MiB
	avatarStorageDir     = "avatars/"
)

type userHandler struct {
	store     user.Store
	blobStore storage.BlobStore
}

type updateProfileRequest struct {
	Nickname *string `json:"nickname"`
}

type adminUpdateUserRequest struct {
	Role   *user.Role   `json:"role"`
	Status *user.Status `json:"status"`
}

func registerUserRoutes(api *gin.RouterGroup, store user.Store, blobStore storage.BlobStore) {
	if store == nil {
		return
	}

	h := &userHandler{store: store, blobStore: blobStore}

	api.PATCH("/me", requireAuth(), h.updateMe)
	if blobStore != nil {
		api.POST("/me/avatar", requireAuth(), h.uploadMyAvatar)
		api.DELETE("/me/avatar", requireAuth(), h.deleteMyAvatar)
		api.GET("/avatars/:file", h.serveAvatar)
	}

	admin := api.Group("/admin")
	admin.Use(requireSiteAdmin())
	admin.GET("/users", h.listUsers)
	admin.PATCH("/users/:id", h.updateUser)
}

func (h *userHandler) updateMe(c *gin.Context) {
	me, _ := currentUser(c)

	var req updateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if req.Nickname == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nickname is required"})
		return
	}

	updated, err := h.store.UpdateProfile(c.Request.Context(), me.ID, user.ProfileUpdateInput{
		Nickname: req.Nickname,
	})
	if err != nil {
		mapUserStoreError(c, err, "failed to update profile")
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": updated})
}

func (h *userHandler) uploadMyAvatar(c *gin.Context) {
	me, _ := currentUser(c)

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAvatarUploadBytes+(1<<20))
	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "avatar image file is required"})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read uploaded avatar"})
		return
	}
	defer func() { _ = f.Close() }()

	data, err := storage.ProcessAvatarImage(f, maxAvatarUploadBytes)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrFileTooLarge):
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "avatar image exceeds size limit"})
		case errors.Is(err, storage.ErrUnsupportedFormat):
			c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "avatar image must be WebP format"})
		case errors.Is(err, storage.ErrInvalidImage):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid or oversized avatar image"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process avatar image"})
		}
		return
	}

	filename := uuid.NewString() + ".webp"
	key := avatarStorageDir + filename
	newURL := user.AvatarURLPrefix + filename

	ctx := c.Request.Context()
	if err := h.blobStore.Save(ctx, key, bytes.NewReader(data)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to store avatar image"})
		return
	}

	updated, err := h.store.UpdateProfile(ctx, me.ID, user.ProfileUpdateInput{
		AvatarURL: &newURL,
	})
	if err != nil {
		_ = h.blobStore.Delete(ctx, key)
		mapUserStoreError(c, err, "failed to update profile avatar")
		return
	}

	if me.AvatarURL != updated.AvatarURL {
		h.deleteLocalAvatarIfManaged(ctx, me.AvatarURL)
	}

	c.JSON(http.StatusOK, gin.H{"user": updated})
}

func (h *userHandler) deleteMyAvatar(c *gin.Context) {
	me, _ := currentUser(c)
	empty := ""

	updated, err := h.store.UpdateProfile(c.Request.Context(), me.ID, user.ProfileUpdateInput{
		AvatarURL: &empty,
	})
	if err != nil {
		mapUserStoreError(c, err, "failed to remove profile avatar")
		return
	}

	h.deleteLocalAvatarIfManaged(c.Request.Context(), me.AvatarURL)
	c.JSON(http.StatusOK, gin.H{"user": updated})
}

func (h *userHandler) serveAvatar(c *gin.Context) {
	file := c.Param("file")
	if !isSafeAvatarFilename(file) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid avatar file"})
		return
	}

	rc, err := h.blobStore.Open(c.Request.Context(), avatarStorageDir+file)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "avatar not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to open avatar"})
		return
	}
	defer func() { _ = rc.Close() }()

	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("Content-Type", "image/webp")
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, rc)
}

func (h *userHandler) deleteLocalAvatarIfManaged(ctx context.Context, avatarURL string) {
	if h.blobStore == nil || !strings.HasPrefix(avatarURL, user.AvatarURLPrefix) {
		return
	}
	file := strings.TrimPrefix(avatarURL, user.AvatarURLPrefix)
	if !isSafeAvatarFilename(file) {
		return
	}
	if err := h.blobStore.Delete(ctx, avatarStorageDir+file); err != nil {
		slog.Warn("failed to clean up old avatar blob", "file", file, "err", err)
	}
}

func isSafeAvatarFilename(file string) bool {
	if file == "" || !strings.HasSuffix(file, ".webp") {
		return false
	}
	return !strings.ContainsAny(file, `/\?#`) && !strings.Contains(file, "..")
}

func (h *userHandler) listUsers(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	perPage, _ := strconv.Atoi(c.Query("per_page"))

	result, err := h.store.List(c.Request.Context(), user.ListFilter{
		Query:   c.Query("q"),
		Role:    user.Role(c.Query("role")),
		Status:  user.Status(c.Query("status")),
		Page:    page,
		PerPage: perPage,
	})
	if err != nil {
		mapUserStoreError(c, err, "failed to list users")
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *userHandler) updateUser(c *gin.Context) {
	me, _ := currentUser(c)
	targetID := c.Param("id")

	var req adminUpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if req.Role == nil && req.Status == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "role or status is required"})
		return
	}

	if targetID == me.ID {
		if (req.Role != nil && *req.Role != user.RoleAdmin) || (req.Status != nil && *req.Status != user.StatusActive) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cannot demote or suspend yourself"})
			return
		}
	}

	updated, err := h.store.UpdateRoleStatus(c.Request.Context(), targetID, user.AdminUpdateInput{
		Role:   req.Role,
		Status: req.Status,
	})
	if err != nil {
		mapUserStoreError(c, err, "failed to update user")
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": updated})
}

func mapUserStoreError(c *gin.Context, err error, defaultMsg string) {
	switch {
	case errors.Is(err, user.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
	case errors.Is(err, user.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user input"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": defaultMsg})
	}
}
