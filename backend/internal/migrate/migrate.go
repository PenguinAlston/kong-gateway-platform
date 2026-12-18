package migrate

import (
	"context"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/migrations"
)

// Apply runs every embedded SQL migration that has not been recorded yet.
// Each file executes in one implicit transaction together with its schema_migrations insert.
func Apply(ctx context.Context, db *repository.DB) error {
	conn, err := db.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Release()

	pg := conn.Conn().PgConn()
	bootstrap := `CREATE TABLE IF NOT EXISTS schema_migrations (
		version VARCHAR(255) PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`
	if _, err := pg.Exec(ctx, bootstrap).ReadAll(); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		var applied bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&applied); err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if applied {
			continue
		}
		body, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		script := string(body) + "\nINSERT INTO schema_migrations (version) VALUES (" + sqlLiteral(name) + ");\n"
		if _, err := pg.Exec(ctx, script).ReadAll(); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
	}
	return nil
}

// SeedCluster inserts the platform's default Kong cluster row when missing.
func SeedCluster(ctx context.Context, db *repository.DB, adminURL string) error {
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO kong_clusters (id, name, admin_url, environment, status)
		SELECT $1, 'default', $2, 'dev', 'active'
		WHERE NOT EXISTS (SELECT 1 FROM kong_clusters WHERE name = 'default')`,
		uuid.NewString(), adminURL); err != nil {
		return fmt.Errorf("seed kong cluster: %w", err)
	}
	return nil
}

func sqlLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
