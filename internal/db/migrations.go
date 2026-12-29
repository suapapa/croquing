package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// MigrationsFS returns the embedded goose SQL migration filesystem.
func MigrationsFS() (fs.FS, error) {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("open embedded migrations fs: %w", err)
	}
	return sub, nil
}

// NewMigrationProvider creates a goose migration provider bound to sqlDB
// using the embedded SQLite migrations.
func NewMigrationProvider(sqlDB *sql.DB) (*goose.Provider, error) {
	sub, err := MigrationsFS()
	if err != nil {
		return nil, err
	}
	provider, err := goose.NewProvider(
		goose.DialectSQLite3,
		sqlDB,
		sub,
		goose.WithDisableGlobalRegistry(true),
	)
	if err != nil {
		return nil, fmt.Errorf("create goose migration provider: %w", err)
	}
	return provider, nil
}

// Migrate applies all pending goose schema migrations in order.
func Migrate(ctx context.Context, sqlDB *sql.DB) error {
	provider, err := NewMigrationProvider(sqlDB)
	if err != nil {
		return err
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply goose migrations: %w", err)
	}
	return nil
}
