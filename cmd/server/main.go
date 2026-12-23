package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/suapapa/croquing/internal/archive"
	"github.com/suapapa/croquing/internal/auth"
	"github.com/suapapa/croquing/internal/config"
	"github.com/suapapa/croquing/internal/db"
	"github.com/suapapa/croquing/internal/drawing"
	httpserver "github.com/suapapa/croquing/internal/http"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/logging"
	"github.com/suapapa/croquing/internal/pixabay"
	"github.com/suapapa/croquing/internal/storage"
	"github.com/suapapa/croquing/internal/timer"
	"github.com/suapapa/croquing/internal/user"
	"github.com/suapapa/croquing/internal/ws"
)

func main() {
	logFormat := flag.String("log-format", logging.FormatText, "log output format: text or json")
	flag.Parse()

	logging.Init(*logFormat)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "err", err)
		os.Exit(1)
	}

	dbPath := filepath.Join(cfg.DataDir, "croquing.db")
	database, err := db.Open(context.Background(), dbPath)
	if err != nil {
		slog.Error("failed to open database", "path", dbPath, "err", err)
		os.Exit(1)
	}
	defer func() {
		if err := database.Close(); err != nil {
			slog.Warn("failed to close database", "err", err)
		}
	}()

	sessionTTL, err := time.ParseDuration(cfg.SessionTTL)
	if err != nil {
		slog.Error("invalid SESSION_TTL", "value", cfg.SessionTTL, "err", err)
		os.Exit(1)
	}

	var oidcProvider auth.OIDCProvider
	if cfg.OIDCIssuerURL != "" {
		oidcCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		oidcProvider, err = auth.NewKeycloakOIDCProvider(oidcCtx, auth.OIDCConfig{
			IssuerURL:    cfg.OIDCIssuerURL,
			ClientID:     cfg.OIDCClientID,
			ClientSecret: cfg.OIDCClientSecret,
			RedirectURL:  cfg.OIDCRedirectURL,
			AdminRole:    cfg.OIDCAdminRole,
		})
		cancel()
		if err != nil {
			slog.Error("failed to initialize keycloak oidc provider", "err", err)
			os.Exit(1)
		}
	}

	sessionStore := auth.NewSQLiteSessionStore(database)
	authSvc, err := auth.NewService(sessionStore, oidcProvider, auth.ServiceConfig{
		SessionSecret: cfg.SessionSecret,
		SessionTTL:    sessionTTL,
		CookieSecure:  cfg.CookieSecure,
		DevMode:       cfg.AuthDevMode,
	})
	if err != nil {
		slog.Error("failed to initialize auth service", "err", err)
		os.Exit(1)
	}

	uploadsDir := filepath.Join(cfg.DataDir, "uploads")
	blobStore, err := storage.NewLocalDiskStore(uploadsDir)
	if err != nil {
		slog.Error("failed to initialize blob storage", "dir", uploadsDir, "err", err)
		os.Exit(1)
	}

	userStore := user.NewSQLiteStore(database)
	archiveStore := archive.NewSQLiteStore(database)
	drawingStore := drawing.NewSQLiteStore(database)
	store := lobby.NewMemoryStore()
	pixabayClient := pixabay.NewClient(cfg.PixabayAPIKey)
	lobbySync := ws.NewSnapshotSync(store)
	scheduler := timer.NewScheduler(store, lobbySync, timer.DefaultTickInterval)
	srv, err := httpserver.New(
		cfg,
		store,
		pixabayClient,
		lobbySync,
		scheduler,
		httpserver.WithAuth(authSvc, userStore),
		httpserver.WithArchive(archiveStore),
		httpserver.WithDrawings(drawingStore, blobStore, int64(cfg.MaxUploadMB)<<20),
	)
	if err != nil {
		slog.Error("server init failed", "err", err)
		os.Exit(1)
	}

	slog.Info("starting server",
		"port", cfg.Port,
		"draw_duration", cfg.DrawDuration,
		"log_format", *logFormat,
	)

	if err := srv.Run(); err != nil {
		slog.Error("server failed", "err", err)
		os.Exit(1)
	}
}
