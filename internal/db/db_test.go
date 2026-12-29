package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenAndMigrate(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name string
		path func(t *testing.T) string
	}{
		{
			name: "in-memory",
			path: func(t *testing.T) string { return ":memory:" },
		},
		{
			name: "file-on-disk",
			path: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "nested", "croquing.db")
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.path(t)
			sqlDB, err := Open(ctx, p)
			if err != nil {
				t.Fatalf("Open(%q) error = %v", p, err)
			}
			defer func() { _ = sqlDB.Close() }()

			// Re-running Migrate must be idempotent.
			if err := Migrate(ctx, sqlDB); err != nil {
				t.Fatalf("second Migrate error = %v", err)
			}

			expectedTables := []string{
				"goose_db_version",
				"users",
				"auth_sessions",
				"lobby_archives",
				"lobby_rounds",
				"drawings",
				"drawing_reactions",
			}
			for _, tbl := range expectedTables {
				var name string
				err := sqlDB.QueryRowContext(
					ctx,
					`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`,
					tbl,
				).Scan(&name)
				if err != nil {
					t.Errorf("expected table %q to exist: %v", tbl, err)
				}
			}
		})
	}
}

func TestMigrateDownAndUp(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open error = %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	provider, err := NewMigrationProvider(sqlDB)
	if err != nil {
		t.Fatalf("NewMigrationProvider error = %v", err)
	}

	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("DownTo(0) error = %v", err)
	}

	droppedTables := []string{
		"users",
		"auth_sessions",
		"lobby_archives",
		"lobby_rounds",
		"drawings",
		"drawing_reactions",
	}
	for _, tbl := range droppedTables {
		var name string
		err := sqlDB.QueryRowContext(
			ctx,
			`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`,
			tbl,
		).Scan(&name)
		if err != sql.ErrNoRows {
			t.Errorf("expected table %q to be dropped, got err=%v", tbl, err)
		}
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("re-apply Up error = %v", err)
	}

	ver, err := provider.GetDBVersion(ctx)
	if err != nil {
		t.Fatalf("GetDBVersion error = %v", err)
	}
	if ver != 1 {
		t.Fatalf("expected db version 1, got %d", ver)
	}
}

func TestMigratePreservesExistingLegacyTables(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "legacy.db")

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	now := time.Now().UTC()
	if _, err := rawDB.ExecContext(ctx, `
CREATE TABLE users (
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
);`); err != nil {
		t.Fatalf("create legacy users table: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx,
		`INSERT INTO users (id, keycloak_sub, email, nickname, role, status, created_at, updated_at, last_login_at)
		 VALUES ('u-legacy', 'sub-legacy', 'legacy@example.com', 'Legacy', 'member', 'active', ?, ?, ?)`,
		now, now, now,
	); err != nil {
		t.Fatalf("insert legacy user: %v", err)
	}
	_ = rawDB.Close()

	sqlDB, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open legacy db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	var nick string
	if err := sqlDB.QueryRowContext(ctx, `SELECT nickname FROM users WHERE id = 'u-legacy'`).Scan(&nick); err != nil {
		t.Fatalf("query legacy user after goose migration: %v", err)
	}
	if nick != "Legacy" {
		t.Fatalf("expected nickname Legacy, got %q", nick)
	}
}

func TestForeignKeysAndConstraints(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open error = %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	now := time.Now().UTC()

	// Insert user, lobby archive, drawing, and reaction.
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO users (id, keycloak_sub, email, nickname, role, status, created_at, updated_at, last_login_at)
		 VALUES ('u1', 'sub-1', 'a@example.com', 'Alice', 'member', 'active', ?, ?, ?)`,
		now, now, now,
	); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	// Duplicate keycloak_sub must fail.
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO users (id, keycloak_sub, email, nickname, role, status, created_at, updated_at, last_login_at)
		 VALUES ('u2', 'sub-1', 'b@example.com', 'Bob', 'member', 'active', ?, ?, ?)`,
		now, now, now,
	); err == nil {
		t.Fatal("expected duplicate keycloak_sub insert to fail")
	}

	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO lobby_archives (lobby_id, host_user_id, total_rounds, draw_duration_minutes, phase, created_at)
		 VALUES ('l1', 'u1', 3, 5, 'BETWEEN_ROUNDS', ?)`,
		now,
	); err != nil {
		t.Fatalf("insert lobby_archive: %v", err)
	}

	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO drawings (id, lobby_id, round_number, user_id, file_path, thumb_path, mime_type, created_at, updated_at)
		 VALUES ('d1', 'l1', 1, 'u1', 'a.jpg', 'a_t.jpg', 'image/jpeg', ?, ?)`,
		now, now,
	); err != nil {
		t.Fatalf("insert drawing: %v", err)
	}

	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO drawing_reactions (drawing_id, user_id, emoji, created_at)
		 VALUES ('d1', 'u1', 'heart', ?)`,
		now,
	); err != nil {
		t.Fatalf("insert reaction: %v", err)
	}

	// Deleting drawing must cascade-delete reactions.
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM drawings WHERE id = 'd1'`); err != nil {
		t.Fatalf("delete drawing: %v", err)
	}

	var remaining int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(1) FROM drawing_reactions WHERE drawing_id = 'd1'`).Scan(&remaining); err != nil {
		t.Fatalf("count reactions: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("expected 0 reactions after cascade delete, got %d", remaining)
	}
}
