package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type migration struct {
	version int
	name    string
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		name:    "v2_initial_schema",
		sql: `
CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    keycloak_sub  TEXT NOT NULL UNIQUE,
    email         TEXT NOT NULL DEFAULT '',
    nickname      TEXT NOT NULL,
    avatar_url    TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL DEFAULT 'member',
    status        TEXT NOT NULL DEFAULT 'active',
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL,
    last_login_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS auth_sessions (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    id_token      TEXT NOT NULL DEFAULT '',
    expires_at    DATETIME NOT NULL,
    created_at    DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_expires ON auth_sessions(expires_at);

CREATE TABLE IF NOT EXISTS lobby_archives (
    lobby_id              TEXT PRIMARY KEY,
    host_user_id          TEXT REFERENCES users(id) ON DELETE SET NULL,
    total_rounds          INTEGER NOT NULL DEFAULT 0,
    draw_duration_minutes INTEGER NOT NULL DEFAULT 5,
    phase                 TEXT NOT NULL DEFAULT 'WAITING',
    started_at            DATETIME,
    finished_at           DATETIME,
    created_at            DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS lobby_rounds (
    lobby_id        TEXT NOT NULL REFERENCES lobby_archives(lobby_id) ON DELETE CASCADE,
    round_number    INTEGER NOT NULL,
    pixabay_id      INTEGER NOT NULL,
    preview_url     TEXT NOT NULL,
    large_image_url TEXT NOT NULL,
    page_url        TEXT NOT NULL,
    width           INTEGER NOT NULL DEFAULT 0,
    height          INTEGER NOT NULL DEFAULT 0,
    photographer    TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (lobby_id, round_number)
);

CREATE TABLE IF NOT EXISTS drawings (
    id           TEXT PRIMARY KEY,
    lobby_id     TEXT NOT NULL REFERENCES lobby_archives(lobby_id) ON DELETE CASCADE,
    round_number INTEGER NOT NULL,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    file_path    TEXT NOT NULL,
    thumb_path   TEXT NOT NULL,
    mime_type    TEXT NOT NULL,
    width        INTEGER NOT NULL DEFAULT 0,
    height       INTEGER NOT NULL DEFAULT 0,
    size_bytes   INTEGER NOT NULL DEFAULT 0,
    caption      TEXT NOT NULL DEFAULT '',
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL,
    UNIQUE (lobby_id, round_number, user_id)
);
CREATE INDEX IF NOT EXISTS idx_drawings_lobby_round ON drawings(lobby_id, round_number, created_at);
CREATE INDEX IF NOT EXISTS idx_drawings_user ON drawings(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS drawing_reactions (
    drawing_id TEXT NOT NULL REFERENCES drawings(id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    emoji      TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    PRIMARY KEY (drawing_id, user_id, emoji)
);
CREATE INDEX IF NOT EXISTS idx_reactions_drawing ON drawing_reactions(drawing_id);
`,
	},
}

// Migrate applies all unapplied schema migrations in order.
func Migrate(ctx context.Context, sqlDB *sql.DB) error {
	const createTable = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    applied_at DATETIME NOT NULL
);`
	if _, err := sqlDB.ExecContext(ctx, createTable); err != nil {
		return fmt.Errorf("create schema_migrations table: %w", err)
	}

	for _, m := range migrations {
		var count int
		if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(1) FROM schema_migrations WHERE version = ?`, m.version).Scan(&count); err != nil {
			return fmt.Errorf("check migration %d: %w", m.version, err)
		}
		if count > 0 {
			continue
		}

		tx, err := sqlDB.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d (%s): %w", m.version, m.name, err)
		}

		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("execute migration %d (%s): %w", m.version, m.name, err)
		}

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
			m.version, m.name, time.Now().UTC(),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d (%s): %w", m.version, m.name, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d (%s): %w", m.version, m.name, err)
		}
	}

	return nil
}
