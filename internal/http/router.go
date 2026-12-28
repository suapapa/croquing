package httpserver

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suapapa/croquing/internal/archive"
	"github.com/suapapa/croquing/internal/auth"
	"github.com/suapapa/croquing/internal/drawing"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/pixabay"
	"github.com/suapapa/croquing/internal/storage"
	"github.com/suapapa/croquing/internal/user"
	"github.com/suapapa/croquing/internal/ws"
)

func init() {
	gin.SetMode(gin.ReleaseMode)
}

type routerDeps struct {
	store         lobby.Store
	drawDuration  time.Duration
	pixabayClient *pixabay.Client
	wsHandler     *ws.Handler
	lobbySync     *ws.SnapshotSync
	corsOrigins   []string
	appName       string
	appLogo       string
	appLogoLink   string
	authService     *auth.Service
	userStore       user.Store
	oidcRedirectURL string
	archiveStore    archive.Store
	drawingStore   drawing.Store
	blobStore      storage.BlobStore
	maxUploadBytes int64
}

func newRouter(store lobby.Store, drawDuration time.Duration, pixabayClient *pixabay.Client, wsHandler *ws.Handler, lobbySync *ws.SnapshotSync, corsOrigins []string, appName string, appLogo string, appLogoLink string) *gin.Engine {
	return newRouterWithDeps(routerDeps{
		store:         store,
		drawDuration:  drawDuration,
		pixabayClient: pixabayClient,
		wsHandler:     wsHandler,
		lobbySync:     lobbySync,
		corsOrigins:   corsOrigins,
		appName:       appName,
		appLogo:       appLogo,
		appLogoLink:   appLogoLink,
	})
}

func newRouterWithDeps(deps routerDeps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(requestLogMiddleware())
	r.Use(corsMiddleware(deps.corsOrigins))
	r.Use(optionalAuth(deps.authService, deps.userStore))

	r.GET("/health", healthHandler)

	authEnabled := deps.authService != nil && deps.authService.OIDCEnabled()
	authDevMode := deps.authService != nil && deps.authService.DevModeEnabled()

	api := r.Group("/api")
	registerConfigRoutes(api, deps.appName, deps.appLogo, deps.appLogoLink, authEnabled, authDevMode)
	registerAuthRoutes(r, api, deps.authService, deps.userStore, deps.oidcRedirectURL)
	registerUserRoutes(api, deps.userStore, deps.blobStore)
	registerLobbyRoutes(api, deps.store, deps.archiveStore, deps.drawDuration, deps.lobbySync, deps.authService != nil)
	registerDrawingRoutes(api, deps.store, deps.archiveStore, deps.drawingStore, deps.blobStore, deps.lobbySync, deps.maxUploadBytes)
	if deps.pixabayClient != nil {
		registerPixabayRoutes(api, deps.store, deps.pixabayClient)
	}

	if deps.wsHandler != nil {
		wsGroup := r.Group("/ws")
		registerWSRoutes(wsGroup, deps.wsHandler)
	}

	if !registerStaticRoutes(r, "", deps.appName, deps.appLogo) {
		r.NoRoute(func(c *gin.Context) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		})
	}

	return r
}

func healthHandler(c *gin.Context) {
	c.String(http.StatusOK, "OK")
}
