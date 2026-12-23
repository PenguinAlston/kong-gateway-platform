package migrate

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/migrations"
)

// migrationLockKey serializes schema changes across backend replicas.
const migrationLockKey int64 = 0x4b47504d // "KGPM"

// Apply runs every embedded SQL migration that has not been recorded yet.
// Each file executes in one implicit transaction together with its schema_migrations insert.
// schema_migrations.version stores the full filename, so 001_init.sql and
// 001_init_schema.sql can coexist without rewriting historical records.
func Apply(ctx context.Context, db *repository.DB) error {
	conn, err := db.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockKey); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		if _, unlockErr := conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, migrationLockKey); unlockErr != nil {
			log.Printf("release migration lock: %v", unlockErr)
		}
	}()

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
func SeedCluster(ctx context.Context, db *repository.DB, adminURL, proxyURL string) error {
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO kong_clusters (id, name, admin_url, proxy_url, environment, status)
		SELECT $1, 'default', $2, $3, 'dev', 'active'
		WHERE NOT EXISTS (SELECT 1 FROM kong_clusters WHERE name = 'default')`,
		uuid.NewString(), adminURL, proxyURL); err != nil {
		return fmt.Errorf("seed kong cluster: %w", err)
	}
	if _, err := db.Pool.Exec(ctx, `
		UPDATE kong_clusters SET proxy_url = $1
		WHERE name = 'default' AND (proxy_url IS NULL OR proxy_url = '') AND $1 <> ''`, proxyURL); err != nil {
		return fmt.Errorf("seed kong cluster proxy: %w", err)
	}
	if err := BackfillRevisionClusters(ctx, db); err != nil {
		return err
	}
	return nil
}

// BackfillRevisionClusters assigns the default cluster to revisions created before cluster_id was required.
func BackfillRevisionClusters(ctx context.Context, db *repository.DB) error {
	if _, err := db.Pool.Exec(ctx, `
		UPDATE config_versions
		SET cluster_id = (SELECT id FROM kong_clusters WHERE name = 'default' LIMIT 1)
		WHERE (cluster_id IS NULL OR cluster_id = '')
		  AND EXISTS (SELECT 1 FROM kong_clusters WHERE name = 'default')`); err != nil {
		return fmt.Errorf("backfill config version cluster_id: %w", err)
	}
	return nil
}

func sqlLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
