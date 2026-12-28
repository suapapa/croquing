package httpserver

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suapapa/croquing/internal/archive"
	"github.com/suapapa/croquing/internal/auth"
	"github.com/suapapa/croquing/internal/config"
	"github.com/suapapa/croquing/internal/drawing"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/pixabay"
	"github.com/suapapa/croquing/internal/storage"
	"github.com/suapapa/croquing/internal/timer"
	"github.com/suapapa/croquing/internal/user"
	"github.com/suapapa/croquing/internal/ws"
)

const shutdownTimeout = 10 * time.Second

// Server wraps the HTTP listener and Gin router.
type Server struct {
	cfg       *config.Config
	http      *http.Server
	router    *gin.Engine
	lobbySync *ws.SnapshotSync
	scheduler *timer.Scheduler
}

// LobbySync returns the lobby snapshot broadcaster for state-changing handlers.
func (s *Server) LobbySync() *ws.SnapshotSync {
	return s.lobbySync
}

// ServerOption configures optional v2 server dependencies.
type ServerOption func(*routerDeps)

// WithAuth wires the authentication service and user store into the server.
func WithAuth(authSvc *auth.Service, userStore user.Store) ServerOption {
	return func(d *routerDeps) {
		d.authService = authSvc
		d.userStore = userStore
	}
}

// WithArchive wires persistent lobby session archiving into the server.
func WithArchive(archiveStore archive.Store) ServerOption {
	return func(d *routerDeps) {
		d.archiveStore = archiveStore
	}
}

// WithDrawings wires drawing persistence and blob storage into the server.
func WithDrawings(drawingStore drawing.Store, blobStore storage.BlobStore, maxUploadBytes int64) ServerOption {
	return func(d *routerDeps) {
		d.drawingStore = drawingStore
		d.blobStore = blobStore
		d.maxUploadBytes = maxUploadBytes
	}
}

// New builds a Server from configuration and dependencies.
func New(cfg *config.Config, store lobby.Store, pixabayClient *pixabay.Client, lobbySync *ws.SnapshotSync, scheduler *timer.Scheduler, opts ...ServerOption) (*Server, error) {
	drawDuration, err := time.ParseDuration(cfg.DrawDuration)
	if err != nil {
		return nil, fmt.Errorf("parse DRAW_DURATION: %w", err)
	}

	var wsHandler *ws.Handler
	if lobbySync != nil {
		wsHandler = ws.NewHandler(lobbySync, originAllowed(cfg.CORSOrigins))
	}

	deps := routerDeps{
		store:         store,
		drawDuration:  drawDuration,
		pixabayClient: pixabayClient,
		wsHandler:     wsHandler,
		lobbySync:     lobbySync,
		corsOrigins:   cfg.CORSOrigins,
		appName:       cfg.AppName,
		appLogo:         cfg.AppLogo,
		appLogoLink:     cfg.AppLogoLink,
		oidcRedirectURL: cfg.OIDCRedirectURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&deps)
		}
	}

	router := newRouterWithDeps(deps)

	return &Server{
		cfg:       cfg,
		router:    router,
		lobbySync: lobbySync,
		scheduler: scheduler,
		http: &http.Server{
			Addr:    fmt.Sprintf(":%d", cfg.Port),
			Handler: router,
		},
	}, nil
}

// Run starts the HTTP server and blocks until it receives SIGINT or SIGTERM,
// then shuts down gracefully.
func (s *Server) Run() error {
	runCtx, stopScheduler := context.WithCancel(context.Background())
	defer stopScheduler()

	if s.scheduler != nil {
		go s.scheduler.Run(runCtx)
	}

	errCh := make(chan error, 1)

	go func() {
		slog.Info("http server listening", "addr", s.http.Addr)
		if err := s.http.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return fmt.Errorf("listen: %w", err)
	case sig := <-quit:
		slog.Info("shutdown signal received", "signal", sig.String())
	}

	stopScheduler()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer shutdownCancel()

	if err := s.http.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	slog.Info("server stopped")
	return nil
}
