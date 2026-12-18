# Kong Gateway Platform — Task List

> Last updated: 2026-12-18
> Status legend: [ ] todo / [~] in progress / [x] done / [!] blocked

---

## P0 — CI Fixes (blocking everything)

- [x] **Review fixes for commit `69db6d84` (auth compile + import grouping)**
  - `backend/internal/handler/auth_handler.go`: remove unused `internal/model` import; remove unused `github.com/google/uuid` import and `var _ = uuid.Nil`; group imports stdlib → third-party → internal (`PenguinAlston`)
  - `backend/internal/repository/user_repo.go`: add `FindByID(ctx context.Context, id string) (*model.User, error)` matching `FindByUsername` (`WHERE id = $1`); group imports stdlib → third-party → internal
  - `backend/cmd/server/main.go`: group imports stdlib → third-party (`gin`) → internal; handle `EnsureAdmin` error with `log.Printf` instead of `_ =`
  - Keep `main.go` routes as `69db6d84` left them: do not re-add `protected.GET("/auth/me", handler.Me(userRepo))` (frontend only calls `/auth/login`; `Me` stays available on the handler)
- [x] **Fix `backend/internal/handler/auth_handler.go` import path / response pkg**
  - Import path already uses `PenguinAlston`; non-existent `pkg/response` import already removed in `69db6d84`
- [x] **Fix `frontend/src/pages/Services.jsx`**
  - Line 3 already `import { Plus } from '@ant-design/icons'`
- [x] **Fix `frontend/src/pages/Credentials.jsx`**
  - `form submitting()` replaced with `form.submit()`
  - Modal keeps a single `onOk` prop
  - Icon import uses `PlusOutlined`
- [x] **Fix remaining frontend build blockers**
  - `Services.jsx`, `Routes.jsx`, `Tenants.jsx` call `form.submit()`
  - Ant Design icons use PascalCase `Outlined` suffix
  - Route elements are JSX tags (`<Dashboard />`)
- [x] **Define `handler.Dashboard`**
  - `GET /api/v1/dashboard` returns the last 7 days of usage
- [x] **Delete `backend/internal/service/gateway_service_iface.go`**
  - Removed; no duplicate `GatewayService` struct remains
- [x] Re-run local `go vet`, `go build`, `go test`, and `npm run build` (CI jobs run on the pull request)

## P0 — MVP Core (after CI green)

- [x] Apply `backend/migrations/001_init.sql`, `001_init_schema.sql`, and `002_gateway_resources.sql` on backend startup (tenants, users, credentials, kong_clusters, config_versions, audit_logs, usage_stats, plus services, routes, plugins, environments, rate limits, alert rules)
- [ ] Verify `docker compose up` brings up: Kong + Kong DB + manager backend + manager frontend + platform DB + Redis (compose file defines separate platform Postgres and Kong Postgres, healthchecks, and env vars; live boot still needs a Docker daemon)
- [ ] End-to-end smoke test: register tenant → login → create service → create route → issue API key → call through Kong → see usage in dashboard
- [x] Kong Admin API client: services, routes, plugins, consumers, key-auth, JWT, health, structured errors, and retry with backoff
- [x] Service, route, and plugin CRUD saves the platform DB first and rolls the row back when the Kong push fails
- [x] Config versions: snapshot, publish, list, and rollback to a previous version
- [x] JWT middleware: `sub`, `role`, and `tenant_id` are strings on the request context; HS256 only
- [x] API key and JWT credentials: issue, list, rotate, and revoke, synced to Kong consumers and `key-auth` / `jwt` plugins, with platform rollback if Kong fails
- [x] Multi-tenant isolation: tenant users only access their tenant; `platform_admin` can operate across tenants
- [x] Seed script: create default platform_admin account on first boot (after migrations; default cluster row seeded too)

## P1 — Product Features (next milestone)

- [x] Quota management: per-tenant route count / QPS limits enforced at gateway layer (`rate-limiting` plugin)
- [x] Audit log: record who changed what, before/after diff, queryable in console
- [x] Environment management: dev / staging / prod config isolation + sync
- [ ] SSO / OIDC login integration
- [x] Config import/export in decK format
- [x] Basic alerting: error-rate and latency thresholds → webhook notification
- [x] Tenant self-service: tenant admin can manage own routes/keys/users without platform admin
- [x] Console pages: Login, Dashboard, Tenants, Services, Routes, Plugins, Credentials, Quotas, Config Versions, Audit Logs, Alerts
- [ ] **MCP gateway (P1, not core)**: wrap existing REST APIs as MCP tools via OpenAPI mapping; register MCP servers as Kong services with auth + rate limiting. Deferred until API gateway core is stable.

## P2 — Commercialization (later)

- [ ] Developer portal: API docs auto-generation, online debugger, SDK samples
- [ ] Billing data export: per-tenant usage → invoice-ready CSV
- [ ] Config change approval flow for large enterprises
- [ ] Multi-cluster Kong management from one console
- [ ] Cost analysis and optimization suggestions
- [ ] Advanced developer portal: versioned docs, SDKs

## Ops / Process

- [x] Repository created: `kong-gateway-platform`
- [x] 10 architecture + product docs pushed under `docs/`
- [x] Go backend skeleton (models, repos, services, handlers, JWT, Kong client)
- [x] React frontend skeleton (6 pages, sidebar, API client, Docker)
- [x] GitHub Actions CI workflow (Go + npm + docker dry-run)
- [x] P0 compile and frontend build blockers cleared (`handler.Dashboard`, `form.submit()`, icon imports, JSX tags)
- [ ] Add branch protection on `main` (require CI pass)
- [x] Add CODEOWNERS
- [ ] Tag v0.1.0 once CI is green and smoke test passes

## Open Questions

1. Management backend framework: Gin. Decision: keep Gin.
2. Platform DB and Kong DB: separate Postgres services in `docker-compose.yml`.
3. Kong deployment mode: DB mode (Postgres).
4. Frontend: React + Ant Design.
5. MCP-to-API conversion: deferred until the API gateway core is stable.

---

**Next action**: open the pull request, wait for GitHub Actions, then tag v0.1.0 after a live `docker compose up` smoke test. Branch protection on `main` still needs a repository admin.
