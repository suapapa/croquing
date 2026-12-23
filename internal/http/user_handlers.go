package httpserver

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/suapapa/croquing/internal/user"
)

type userHandler struct {
	store user.Store
}

type updateProfileRequest struct {
	Nickname  *string `json:"nickname"`
	AvatarURL *string `json:"avatar_url"`
}

type adminUpdateUserRequest struct {
	Role   *user.Role   `json:"role"`
	Status *user.Status `json:"status"`
}

func registerUserRoutes(api *gin.RouterGroup, store user.Store) {
	if store == nil {
		return
	}

	h := &userHandler{store: store}

	api.PATCH("/me", requireAuth(), h.updateMe)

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
	if req.Nickname == nil && req.AvatarURL == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one profile field is required"})
		return
	}

	updated, err := h.store.UpdateProfile(c.Request.Context(), me.ID, user.ProfileUpdateInput{
		Nickname:  req.Nickname,
		AvatarURL: req.AvatarURL,
	})
	if err != nil {
		mapUserStoreError(c, err, "failed to update profile")
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": updated})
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
