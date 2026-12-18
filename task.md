# Kong Gateway Platform — Task List

> Last updated: 2026-12-19
> Status legend: [ ] todo / [~] in progress / [x] done / [!] blocked

---

## P0 — CI Fixes (blocking everything)

- [ ] **Fix `backend/internal/handler/auth_handler.go`**
  - Import path case wrong: `penguinalston` → `PenguinAlston`
  - Remove non-existent `pkg/response` import
  - Remove trailing `var _ = time.Now` placeholder
- [ ] **Fix `frontend/src/pages/Services.jsx`**
  - Line 3: `import { Plus outlined }` → `import { Plus }`
- [ ] **Fix `frontend/src/pages/Credentials.jsx`**
  - `form提交()` (Chinese mixed into code) → `form submitting()`
  - Remove duplicate `onOk` prop on Modal
- [ ] **Delete `backend/internal/service/gateway_service_iface.go`**
  - Defines a second `GatewayService` struct conflicting with `gateway_service.go`
- [ ] Re-run CI and confirm all three jobs (backend vet/build/test, frontend build, docker dry-run) pass

## P0 — MVP Core (after CI green)

- [ ] Apply `backend/migrations/001_init_schema.sql` against the platform Postgres (7 tables: tenants, users, credentials, kong_clusters, config_versions, audit_logs, usage_stats)
- [ ] Verify `docker compose up` brings up: Kong + Kong DB + manager backend + manager frontend + platform DB + Redis
- [ ] End-to-end smoke test: register tenant → login → create service → create route → issue API key → call through Kong → see usage in dashboard
- [ ] Kong Admin API client: finish route/service sync error handling and retry logic
- [ ] JWT middleware: verify token claims (sub, role, tenant_id) propagate into handlers
- [ ] Seed script: create default platform_admin account on first boot

## P1 — Product Features (next milestone)

- [ ] Quota management: per-tenant route count / QPS limits enforced at gateway layer
- [ ] Audit log: record who changed what, before/after diff, queryable in console
- [ ] Environment management: dev / staging / prod config isolation + sync
- [ ] SSO / OIDC login integration
- [ ] Config import/export in decK format
- [ ] Basic alerting: error-rate and latency thresholds → notification (webhook/email)
- [ ] Tenant self-service: tenant admin can manage own routes/keys without platform admin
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
- [~] CI currently red — 4 known defects listed under P0 fixes above
- [ ] Add branch protection on `main` (require CI pass)
- [ ] Add CODEOWNERS
- [ ] Tag v0.1.0 once CI is green and smoke test passes

## Open Questions

1. Management backend framework: currently Gin — keep or switch?
2. Should platform DB and Kong DB share one Postgres instance in MVP, or stay separate?
3. Kong deployment mode for MVP: DB mode (Postgres) vs DB-less + decK?
4. Frontend: React + Ant Design locked in, or evaluate Vue?
5. When to start the MCP-to-API conversion layer — after P0 CI fixes or after P1 quota/audit?

---

**Next action**: fix the 4 P0 code defects, push, confirm CI green.
