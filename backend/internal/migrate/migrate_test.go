package migrate

import (
	"context"
	"os"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

func TestApplyIsIdempotent(t *testing.T) {
	url := os.Getenv("PLATFORM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PLATFORM_TEST_DATABASE_URL not set")
	}
	db, err := repository.NewDB(url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	if err := Apply(ctx, db); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if err := Apply(ctx, db); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if err := SeedCluster(ctx, db, "http://kong:8001", "http://kong:8000"); err != nil {
		t.Fatalf("seed cluster: %v", err)
	}
	if err := SeedCluster(ctx, db, "http://kong:8001", "http://kong:8000"); err != nil {
		t.Fatalf("seed cluster again: %v", err)
	}

	want := []string{
		"alert_rules",
		"api_catalog",
		"assistant_actions",
		"assistant_conversations",
		"assistant_memories",
		"assistant_messages",
		"api_definitions",
		"api_gateway_mappings",
		"api_subscription_routes",
		"api_subscriptions",
		"audit_logs",
		"config_versions",
		"consumer_apps",
		"credentials",
		"deployments",
		"environments",
		"gateway_targets",
		"gateway_upstreams",
		"kong_clusters",
		"mcp_consumers",
		"mcp_prompts",
		"mcp_resources",
		"mcp_server_upstreams",
		"mcp_servers",
		"mcp_usage_stats",
		"request_logs",
		"mcp_tool_grants",
		"release_approvals",
		"release_policies",
		"mcp_tools",
		"mcp_upstreams",
		"plugins",
		"rate_limits",
		"routes",
		"schema_migrations",
		"services",
		"tenants",
		"usage_stats",
		"users",
	}
	rows, err := db.Pool.Query(ctx, `
		SELECT table_name FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
		ORDER BY table_name`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	defer rows.Close()
	got := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table: %v", err)
		}
		got[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	for _, name := range want {
		if !got[name] {
			t.Errorf("missing table %s", name)
		}
	}

	var clusters int
	if err := db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM kong_clusters WHERE name = 'default'`).Scan(&clusters); err != nil {
		t.Fatalf("count clusters: %v", err)
	}
	if clusters != 1 {
		t.Fatalf("default clusters = %d, want 1", clusters)
	}
	var envs int
	if err := db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM environments`).Scan(&envs); err != nil {
		t.Fatalf("count environments: %v", err)
	}
	if envs != 3 {
		t.Fatalf("environments = %d, want 3", envs)
	}
}
