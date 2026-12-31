# Kong Gateway Platform — Task List

> Last updated: 2026-12-30
> Status legend: [ ] todo / [~] in progress / [x] done / [!] blocked

---

## UI motion & form layout optimization (2026-12-31)

- [x] Shared MotionSwitch replacing default Switch site-wide (spring-like 180ms ease-out, reduced-motion safe)
- [x] FormModal/FormDrawer + native Modal/Drawer motion alignment, width tiers, scroll fade hints
- [x] FormGrid adaptive columns, full-span fields, form sections, switch rows, multi-row table-input card rows
- [x] Motion tokens unified; Dashboard numbers via NumberFlow if compatible
- [x] Verify `npm run build` (passed 2026-12-31) and preview smoke test (HTTP 200); patch produced for review (no push)

---

## Console UI & UX optimization (6-PR track)

Keep React 18 + JSX + Ant Design 5. Do not change backend APIs, deployment approvals, production safeguards, or RBAC. Full rules: `docs/frontend-ui-guidelines.md`.

- [x] **PR 1 — Docs and guidelines**: fix `form.submit()` in `agents.md`; add agent UI/copy/motion rules; add `docs/frontend-ui-guidelines.md` (and `.en`) with the mandatory self-review checklist
- [x] **PR 2 — Shared primitives**: unified status tags with Chinese labels, Asia/Shanghai time formatter, visual tokens, and reduced-motion-safe transitions
- [x] **PR 3 — Global layout**: responsive drawer navigation, unified detail breadcrumbs, and `?tab=` deep links
- [x] **PR 4 — Operator-first dashboard and honest error states**: reorder the workbench by urgency, keep onboarding compact when data exists, show `—` / unavailable instead of fake zeros, and stop rendering「还没有 xxx」under `LoadError`
- [x] **PR 5 — Remaining console surfaces**: apply the same hierarchy, copy, and shared components to leftover pages without dropping existing links or actions. Clean resource lists, URL-persisted filters, and IME-safe Cmd+K resource search
- [x] **PR 6 — Release center, portal, assistant/debug cards, and login polish**: one PageHeader on `/versions`, tabbed `#sync` / `#deck` / `#drift`, portal descriptions and copyable curl, structured assistant/debug cards, inline login errors, and post-login return to a safe internal path

---

## Base image and toolchain upgrade (2026-12-19)

- [x] Audit every container image, Compose service image, and CI toolchain pin
- [x] Upgrade Dockerfiles, Compose, GitHub Actions, `backend/go.mod`, and deployment docs to the latest stable compatible versions
- [x] Keep Kong OSS on 3.9.5 (latest OSS image) and PostgreSQL on 17.x (Kong-compatible; 18+ changes the official image data directory)
- [x] Add a Kong `migrations bootstrap/up/finish` job so `docker compose up` can start DB-backed Kong
- [x] Verify `go test -race ./...`, `go vet ./...`, `go build ./...`, `npm run build`, Docker builds, `docker compose config`, and a live `docker compose up` smoke test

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
- [x] Config import/export in decK format
- [x] Basic alerting: error-rate and latency thresholds → webhook notification
- [x] Tenant self-service: tenant admin can manage own routes/keys/users without platform admin
- [x] Console pages: Login, Dashboard, Tenants, Services, Routes, Plugins, Credentials, Quotas, Config Versions, Audit Logs, Alerts

## Console UI/UX polish (2026-12-19)

- [x] Audit the React + Ant Design console against the UI/UX 130-term checklist and fix high-impact desktop gaps: hit targets, keyboard/focus, form labels and double-submit guards, loading/empty/error+retry, search debounce, destructive confirms, tabular numbers, ellipsis tooltips, contrast, and reduced motion.

## Console Copy Cleanup (2026-12-20)

- [x] 移除「保存即同步到 Kong」蓝色提示框：服务、路由、插件、配额、服务详情五个页面上的 `LiveSyncNotice`，以及配置版本页同类的「版本快照 ≠ 实时保存」提示框；删除不再使用的 `LiveSyncNotice` 组件
- [x] 重新构建前端并确认页面不再显示这些提示框（线上前端包里已搜不到这些文案，保留项仍在）

## Product & UX Polish (P0 & P1)

控制台给真实的研发、运维和租户管理员使用。本里程碑补齐可用性、安全确认、RBAC 和导航缺口。

### P0 — 写操作安全与变更预览

- [x] **RBAC 收紧**：`tenant_user` 对所有写/删除/发布/回滚/同步/吊销接口返回 `403`；`tenant_admin` 只能改本租户；`platform_admin` 通过 `X-Tenant-ID` 跨租户操作，未选择租户时写请求被明确拒绝
- [x] **快照 / 回滚 / 环境同步预览**：只读 diff，展示 added / updated / deleted / skipped、插件差异，以及跨环境 upstream host/port 差异
- [x] **环境同步增强**：更新已存在的服务和路由（不只创建缺失项）、同步插件，并接受目标环境可选的 upstream host/port 覆盖，避免把 dev 地址原样拷进 prod
- [x] **decK 导入 dry-run**：`?dry_run=true` 校验 YAML，返回计划中的 create / update / conflict，不写平台库也不调 Kong
- [x] **高风险确认**：快照按钮改为「保存版本快照」，并说明服务/路由/插件保存会立即作用到 Kong；删除服务前展示级联的路由和插件数量；prod 下删除或回滚需要输入资源名确认

### P1 — 可观测、导航与配置体验

- [x] **审计补齐与导出**：补上路由更新/删除、插件增删改、配额/限流、租户/用户创建、告警规则 CRUD、decK 导入的审计；保存结构化 before/after，返回字段级 diff；支持分页和 CSV/JSON 导出
- [x] **告警历史落库**：新增幂等迁移 `003_alert_history.sql`（`alert_events`），替代仅内存的触发记录；提供历史查询和最近活跃告警摘要
- [x] **在线调试代理**：`POST /api/v1/debug/request` 只允许打到配置的 Kong 数据面代理地址（拒绝任意 SSRF），返回状态码、耗时、响应头、响应体预览和匹配路由
- [x] **仪表盘趋势**：`GET /api/v1/dashboard` 增加 7 日趋势、按服务/路由用量和下钻，以及最近告警数量与条目
- [x] **顶栏与六组导航**：租户下拉（`GET /tenants`）替换手填 UUID；全局环境 `dev | staging | prod`，prod 有醒目警告；未选租户的平台管理员显示「全部租户」只读条并禁用写操作；接入向导、告警角标、用户/角色菜单；侧栏改为概览、接入管理、访问控制、发布与变更、可观测与审计、组织与权限
- [x] **服务详情页** `/services/:id`：路由 / 插件 / 限流配额 / 在线测试 四个页签
- [x] **行内编辑与可读列表**：服务、路由（含 `strip_path` 和按环境过滤的服务选择）、插件（启用开关，挂到服务或路由）可编辑；列表显示服务名而不是 UUID；路径和方法用 Tag；系统托管插件有徽章
- [x] **结构化插件表单**：`rate-limiting`、`key-auth`、`jwt`、`cors`、`ip-restriction`、`request-transformer` 用表单配置，可切换「高级 JSON 模式」并做客户端 JSON 校验
- [x] **凭证体验**：租户范围说明、`expires_at` 日期选择和列表列、轮换旧密钥立即失效的二次确认
- [x] **业务系统接入向导**：服务 → 路由 → 认证/限流 → 验证，内置毕昇 (BISHENG) 预设
- [x] **在线调试与 curl**：独立调试页和服务详情测试页，调用调试代理，一键复制 curl
- [x] **告警历史与审计 diff UI**：仪表盘趋势与最近告警；告警历史页签；审计字段级 before/after；decK 导入前 dry-run 预览
- [x] **测试**：覆盖 RBAC、预览 diff、增强环境同步、审计钩子、告警历史、调试代理 SSRF 防护、decK dry-run

## Code Review Backlog (commit `982d26d` · 2026-12-19)

> 专家评审总体评分：**7.5 / 10**。认可平台库优先 → 推 Kong → 失败回滚主路径、Kong Client 重试/结构化错误/路径转义、RBAC 清晰度以及产品体验（审计、告警历史、Diff 预览、服务详情页、结构化插件表单）。

### High Priority（生产上线前重点加固）

- [x] **收紧 CORS 策略**：替换当前 `Access-Control-Allow-Origin: *` 全开配置，改为按环境变量配置白名单 Origin
- [x] **Kong Admin API 客户端认证**：为 Kong Admin API 请求增加认证支持（Token / Custom Header / Basic Auth，按集群或环境变量配置）
- [x] **加固删除类操作的回滚逻辑**：优化“先删平台库再删 Kong”在失败时的脆弱回滚（例如先软删/标记或先删 Kong 再提交平台库删除，避免回滚重建丢失关联数据）
- [x] **统一租户隔离中间件校验**：减少对调用方传参的隐式依赖，在中间件层统一解析并强制校验租户上下文与资源归属

### Medium Priority（后续工程质量优化）

- [x] **统一错误处理风格**：规范 handler/service/repository 层的错误码、错误包装与响应结构
- [x] **进一步厘清配置版本与“保存即生效”语义**：在文档与交互上持续减少“版本快照”与“实时生效”的认知混淆
- [x] **均衡测试覆盖**：补齐薄弱模块（含边界条件、回滚路径、前后端联调场景）的自动化测试
- [x] **收敛前端租户/环境切换后的状态刷新**：统一全局上下文驱动的数据刷新机制，避免各页面刷新逻辑分散

## Security & Architecture Review (commit `30a473d` · 2026-12-19)

Verified against `main` at `30a473d`. Confirmed items below were fixed in this change set. P2 items are recorded only.

### P0 — Security

- [x] **Kong Admin API host exposure**: `docker-compose.yml` published `8001:8001` on all interfaces. Bound to `127.0.0.1:8001:8001`; backend still reaches Admin on the Compose network. Production must keep 8001 unpublished and enable Kong Admin auth.
- [x] **Production fail-fast secrets**: `config.Load()` defaulted weak `JWT_SECRET` / `ADMIN_PASSWORD` / `USAGE_INGEST_TOKEN`. Added `APP_ENV` (default `development`); `APP_ENV=production` refuses missing or known-default secrets.
- [x] **`EnsureAdmin()` password validation**: seed path skipped the 8-character check used by `CreateUser`. Admin seed now uses the same validation.
- [x] **API key hashing**: stored hashes were unsalted SHA-256. New credentials use server-keyed HMAC-SHA256; verification still accepts legacy SHA-256 hashes.
- [x] **JWT hardening**: tokens now carry `iss` / `aud` / `jti`; middleware verifies issuer and audience; logout revokes `jti` in Redis; `POST /auth/login` is rate-limited.
- [x] **Debug proxy authorization order**: `POST /debug/request` was on `protected` and sent the live Kong request before tenant route matching. Matching and writer RBAC now happen first; existing SSRF checks remain.
- [x] **Config import write path**: `POST /config/import` sat on `protected`. Non-dry-run already called `AllowWrite`, but the route is now in `mutate`, tenant-scoped, and capped with `http.MaxBytesReader`. Dry-run therefore also requires a writer.
- [x] **Frontend 401/logout session cleanup**: interceptor now clears `tenant_id` with `token`/`user`, and axios has a 15s timeout.

### P1 — Reliability

- [x] **Kong client retries**: `do()` retried POST on 429/502/503/504 and network errors, and `io.ReadAll` was unbounded. Retries are limited to idempotent methods; response bodies are capped.
- [x] **HTTP server timeouts and non-root image**: `http.Server` now sets read/write/idle timeouts; backend runtime image uses `USER appuser`.
- [x] **Migration startup lock**: `migrate.Apply` takes `pg_advisory_lock`. `001_init.sql` and `001_init_schema.sql` share the `001_` prefix; filenames stay unchanged because `schema_migrations.version` stores the full filename.
- [x] **Health checks and CI baseline**: `/healthz` remains liveness; `/readyz` probes Postgres, Redis, and Kong. Go is aligned on 1.23; CI verifies modules without rewriting them and runs `go test -race ./...`.
- [x] **`X-Request-ID` validation**: incoming IDs must be short and use a safe charset; otherwise a UUID is generated.

### P2 — Product / architecture roadmap (record only)

- [ ] Evolve live-save + snapshot into Draft -> Diff -> Approve/Publish -> Rollback workflow + cross-env drift detection/cleanup.
- [ ] Upgrade imperative dual-write to DB single source of truth + async Reconciler.
- [ ] Persist usage metrics beyond Redis 48h TTL (Postgres / Prometheus).
- [ ] Add Kong core primitives (`Upstreams`, `Targets`, `Certificates`, `SNIs`).
- [ ] Document multi-tenant shared Data Plane isolation boundaries vs dedicated Data Plane deployment for strict isolation.

## Architecture Review (static score 6.8/10 · verified on `main` at `b4f4635`)

Earlier hardening from PR #5, PR #6, and PR #7 was left unchanged. Each claim below was checked against current code before editing.

### Near-term verification

- [x] **Tenant boundary — Confirmed & Fixed**: tenant-scoped `List` queries used `($1 = '' OR tenant_id = $1)`, and `authorize()` treated an empty caller tenant as allow-all. Tenant business queries now require a non-empty `tenant_id`. Platform-admin global listing uses explicit `ListAll` / `AllTenants` paths. Migration `004_tenant_integrity.sql` adds composite unique keys and tenant-matching foreign keys only when existing rows are consistent.
- [x] **Kong resource ownership — Confirmed & Fixed**: synced services, routes, plugins, and consumers are tagged with `kgp`, `tenant:`, `env:`, `rid:`, and `rev:`. Update/delete refuse tagged resources owned by another tenant or platform object. Untagged legacy resources created by the platform remain mutable and are retagged on the next successful push.
- [x] **Rate limiting — Confirmed & Fixed**: login limiting was process-local, and Gin trusted forwarded client IPs by default. Login now uses a Redis counter when Redis is available, with a process-local fallback. `TRUSTED_PROXIES` defaults to none, so `X-Forwarded-For` is ignored unless the immediate proxy is configured as trusted.
- [x] **SSRF depth — Confirmed & Fixed**: debug requests were already pinned to the configured Kong proxy and rejected off-proxy redirects. Remaining gaps were proxy environment variables, DNS rebinding to link-local/metadata addresses, and missing resolved-IP checks. The debug client now disables env proxies, dials only validated resolved IPs, and rechecks redirect targets. Private and loopback Kong addresses remain allowed because the data plane runs there.
- [x] **Audit vs publish outcome — Confirmed & Fixed**: a successful Kong sync/publish returned failure when `recordChange` failed. Audit writes after a successful mutation are now best-effort: failures are logged and the caller still sees the successful outcome.
- [x] **Delete lifecycle — Confirmed & Fixed**: `deleting` compensation already existed, but Kong-success / DB-failure left an ambiguous retry state. Deletes now move through `deleting` → `kong_deleted` → row removal, so a retry can skip Kong after the data plane object is gone.

### Roadmap only (do not implement in this change set)

- [ ] Three-plane architecture write-up (control / reconciliation / data plane).
- [ ] Desired State / Observed State / Revision / Deployment / Reconciliation model.
- [ ] Persistent Deployment Jobs, Outbox, environment/cluster publish locks, post-publish read-back, drift detection.
- [ ] PostgreSQL RLS evaluation.
- [ ] Helm/Kubernetes, secret manager, backups/PITR, Redis HA, Prometheus/Grafana/OTel.
- [ ] API Catalog, Policy Center, developer portal.
- [ ] Split GatewayService into modules.

## MCP Gateway (2026-12-19)

- [x] 迁移 `005_mcp_gateway.sql`：`mcp_servers` / `mcp_tools`，复合租户唯一键与租户匹配外键
- [x] MCP Server CRUD：平台库优先 → 推 Kong → 失败回滚；Kong 资源打 `kgp` / `tenant:` / `env:` / `rid:` / `rev:` / `mcp` 标签
- [x] 删除生命周期：`deleting` → `kong_deleted` → 删行，支持 Kong 已清理后的重试
- [x] 认证（`key-auth` / `jwt` / `none`）、每分钟限流、流式超时；`rest_adapter` 由 Kong `request-transformer` 注入运行时密钥
- [x] 内置 MCP Streamable HTTP JSON-RPC 运行时：`initialize` / `tools/list` / `tools/call`，经 Kong 数据面调用并复用 SSRF 防护
- [x] 管理 API 与控制台「MCP 网关」页：列表、表单、客户端配置、Tools 管理、在线调试；`tenant_user` 写操作与测试返回 403

## Future / P2 — 暂不实现

- [ ] SSO / OIDC 登录
- [x] **MCP gateway**：把现有 REST API 映射为 MCP tools，并以带认证和限流的 Kong 服务注册 MCP server。
- [ ] 配置变更审批流（大型企业）
- [ ] 双钥宽限期（凭证轮换后旧密钥短暂并存）
- [ ] AI 代理 / SSE 预设（流式上游、长连接超时、专用插件模板）
- [x] 开发者门户：API 文档自动生成、SDK 示例、版本文档
- [x] 计费数据导出：按租户用量生成可开票 CSV
- [ ] 多集群 Kong 统一管理
- [ ] 成本分析与优化建议

## P2 — Commercialization (later)

下列项与上一节 Future / P2 相同，保留作商业化清单：

- [x] Developer portal: API docs auto-generation, online debugger, SDK samples
- [x] Billing data export: per-tenant usage → invoice-ready CSV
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
5. MCP-to-API conversion: implemented as the MCP Gateway (`proxy` and `rest_adapter` modes).

---

**Next action**: PR3-01 through PR3-18 are implemented on the stacked product-review branches, including optional SSE behind `MCP_SSE_ENABLED`. PRD-02 and PRD-03 documentation alignment is done on the stacked docs branch. Optional PR2-14 remains open. Certificate / SNI from the PR3-16 title is still later work. Remaining ops work before `v0.1.0` is still a live `docker compose up` smoke test, branch protection on `main`, and the version tag.

## Upstream node governance P0 (2026-12-24)

Single-cluster Upstream / Target governance on top of PR3-16. Kong 3.9.5 OSS remains the data plane. Platform stores desired state; observed health comes from Kong Admin API.

- [x] Migration `019_upstream_governance.sql`: health-check JSON, hash/header fields, target management status separate from health, service timeouts and retries
- [x] Active health checks mapped to Kong Upstream `healthchecks`; target health read from `GET /upstreams/{id}/health`
- [x] Service connect/write/read timeouts and retries synced to Kong Service
- [x] Capability matrix lists only algorithms Kong 3.9.5 OSS actually runs; sticky-sessions rejected
- [x] Console Upstream list, create wizard, and detail tabs; metrics shown only when a real source exists
- [x] Validate / Deploy / Verify / Drift include health checks, target weights, and service timeouts
- [x] Tests for health mapping, disabled target weight 0, timeout sync, unsupported algorithm, and prod draft isolation

## Console copy: remove Kong sync wording (2026-12-26)

Production console copy should describe save and publish, not data-plane sync. Backend live-sync / Deploy behavior stays unchanged.

- [x] Replace console success toasts, buttons, banners, and lifecycle hints that say「同步到 Kong」/「作用到 Kong」
- [x] Keep prod save-vs-publish and credential-immediate semantics in product language
- [x] Align README, `docs/02`, `docs/07`, and `docs/12` (and English companions) with the same copy

## Console AI assistant (2026-12-26)

Add a console assistant that can inspect gateway configuration and apply changes from natural language. Writes reuse existing services, RBAC, tenant isolation, save/publish semantics, and audit. Secrets never enter model context or long-term memory.

- [x] Persist conversations, messages, pending actions, and user/tenant memories
- [x] Call an OpenAI-compatible chat completions API with tools; read tools run immediately
- [x] Queue write tools, including API/MCP onboard, plugins, credentials, and prod Deploy, until the operator confirms
- [x] Add a console drawer for chat, confirmation cards, one-time secrets, and memory management
- [x] Document `LLM_BASE_URL` / `LLM_API_KEY` / `LLM_MODEL` and assistant behavior in README and docs
- [x] Keep assistant queries inside the current tenant; require a selected tenant before reading tenant configuration

## Security and reliability hardening (2026-12-27)

Close the verified P0 and P1 gaps, and remove the remaining Bisheng repository description.

- [x] Bind assistant conversations, messages, and memories to the current user and tenant
- [x] Claim a pending assistant action atomically before executing it
- [x] Make API access an explicit policy so the first subscription does not change authorization by itself
- [x] Restore the previous Kong target when a live target update fails after delete
- [x] Serialize deployments per tenant and environment, and fail interrupted running jobs so they can be retried
- [x] Store MCP SSE sessions in Redis so replicas share them
- [x] Enforce MCP tool grants on aggregated proxy tool lists and calls
- [x] Run MCP runtime as its own process, separate from the management API
- [x] Require a production Kong Admin API safety check
- [x] Accept the current and previous MCP runtime secrets during rotation
- [ ] Remove Bisheng from the GitHub repository description. GitHub About still reads “支持 Bisheng 及其他业务系统”; this environment cannot update repository metadata.

## Console modal input UX (2026-12-26)

Make create/edit dialogs usable without long page scrolling. Keep save semantics unchanged.

- [x] Constrain every modal to the viewport: sticky title/actions, scroll only the form body, focus the first field
- [x] Compact high-frequency forms (service, route, plugin, MCP, tenant) and collapse advanced timeout fields
- [x] Move long-text editors (OpenAPI, YAML, MCP Tool/Resource/Prompt, MCP Server edit) into side drawers

## OpenAPI / Swagger Route Import (2026-12-20)

在「全部路由」页导入 Swagger 2.0 / OpenAPI 3 文档：按路径合并为一条路由，带参数的路径转成精确正则，预览后勾选导入到已有的服务。

- [x] **修复路由创建回归**：#8 收紧 `authorize` 后，`applyRouteControls` 以空租户调用 `SetRouteRateLimit` 被拒，设了 QPS 配额的租户（默认 100）无法创建任何路由；内部调用改走不鉴权的 `setRouteRateLimit`，并补回归测试
- [x] 后端：解析 Swagger 2.0 / OpenAPI 3（JSON、YAML），按路径合并、路径参数转正则、路由命名与去重
- [x] 后端：`POST /api/v1/routes/import/preview` 与 `POST /api/v1/routes/import`（`mutate` 组），复用 `applyDeck`，导入前做路由配额预检，记录审计
- [x] 后端：在线调试的路径匹配支持 `~/` 开头的正则路径；实测 Kong 3.9.5 正则路由优先于前缀路由、方法不匹配时回落到前缀，调试匹配与之一致（正则必须 `~/` 开头，`~^` 会被 Kong 拒绝）
- [x] 后端测试：文档解析、路径转换、命名、预览状态、配额预检、按勾选导入、路由创建回归
- [x] 前端：路由页「导入 OpenAPI」弹窗（选择服务、粘贴或上传文档、预览勾选、导入）
- [x] 文档：`docs/02` 导入导出、`docs/07` 路由管理（含英文版）
- [x] 验证：Go 测试（Docker）、重新构建并联调（Swagger 2 与 OpenAPI 3、重复导入全部无变化、正则路径经 Kong 生效、限流插件自动挂载、配额超限整体拒绝，测试资源已清理）；写操作走 `mutate` 组，要求可写角色

---

## Product Review Roadmap (2026-12-23)

Planning-only change set. Verified against `main` at `4669f8e`. Design decisions, the verification table, and protocol / lifecycle facts live in `docs/11-product-review-roadmap.md` (English: `docs/11-product-review-roadmap.md.en`). Do not implement these product slices in the planning PR.

Working defaults (review §12, non-blocking): target users = internal enterprise platform **and** multi-tenant SaaS; finish the **single Kong cluster** experience first while modeling clusters for later multi-cluster; evolve the existing Go + React architecture with no big-bang rewrite.

Already true on `main` (do not reopen): multi-tenant RBAC, env switcher, live-sync CRUD with Kong rollback, snapshot / rollback / env-sync / decK dry-run diffs, OpenAPI route import, service detail tabs, API debug proxy, MCP proxy + rest_adapter runtime, structured plugin forms, audit export, alert history.

### Verification highlights

- [x] MCP UI offers SSE (`McpGateway.jsx`) and the API accepts `transport=sse`, while `MCPRuntimeGET` returns 405 and `pushServer` ignores `Transport`
- [x] Service / route / plugin / MCP server / credential saves write the platform DB and sync Kong immediately; “保存版本快照” captures live state and does not publish a new config set
- [x] Config snapshots and environment sync omit MCP servers and tools

### Phase 1 — Product IA and operation flow

Goal: users know where to start, in what order to work, and which protocol / save semantics are real. Kong Service / Route pages stay as advanced entries.

- [x] **PR1-01** P0 — Align MCP protocol claims with runtime  
  Outcome: UI, API validation, and docs advertise only transports the runtime actually supports.  
  Acceptance: rest_adapter cannot be saved as `sse` unless SSE is implemented; unsupported SSE is hidden or rejected with a clear error; Streamable HTTP copy states POST JSON-RPC and that GET SSE returns 405; capability source is server-side, reused by save and docs; tests cover reject/allow paths.  
  Depends on: none  
  PR slice: MCP transport validation + `McpGateway.jsx` options + handler tests  
  Done: `rest_adapter` rejects `transport=sse`; proxy keeps SSE as an unprobed upstream hint because Kong forwards GET; docs in `README.md` and `docs/12-mcp-gateway.md`.

- [x] **PR1-02** P0 — Server-side MCP capability matrix  
  Outcome: one capability document drives UI, connection/debug errors, and later publish checks.  
  Acceptance: `GET` (or equivalent) returns streamable_http / sse / jsonrpc_post / tools / resources / prompts / initialize for the current runtime; rest_adapter reports GET SSE disabled, resources/prompts unsupported, tools supported; proxy mode reports “depends on upstream, not probed” until PR1-08; console reads this instead of hard-coding SSE as supported.  
  Depends on: PR1-01  
  PR slice: capability API + console consumption  
  Done: `GET /api/v1/mcp/capabilities` is the source of truth; `McpGateway.jsx` reads it for transport options and debug copy.

- [x] **PR1-03** P0 — Navigation shell for seven business domains  
  Outcome: primary nav matches Workbench / API / MCP / Traffic policy / Release / Observability / Platform; old URLs redirect.  
  Acceptance: `Layout.jsx` groups match `docs/11` §6; `/services`, `/routes`, `/plugins`, `/debug`, `/guide`, `/mcp`, `/versions` remain reachable; tenant_user still cannot see org/platform admin items; command palette labels follow the new groups.  
  Depends on: none (docs/11 decisions)  
  PR slice: `Layout.jsx`, `App.jsx` redirects, palette copy  
  Done: sidebar is 工作台 / API 管理 / MCP 管理 / 流量治理 / 发布中心 / 可观测性 / 平台管理; `/apis` lists current Service mappings; old URLs stay routed; `/apis/:id` redirects to `/services/:id`; tenant_user still cannot see 平台管理.

- [x] **PR1-04** P0 — API onboarding starts from a business task, not Kong object names  
  Outcome: the guide and empty states tell the user to create an API (service+route mapping) and then test.  
  Acceptance: `/guide` copy and steps describe API name, backend, path, auth, test; still creates Service + Route under the hood; success state links to service detail and debug; no Catalog tables required yet.  
  Depends on: PR1-03  
  PR slice: `Guide.jsx` + related empty-state copy  
  Done: `/guide` steps are API 名称 → 后端 → 对外路径 → 认证 → 测试; save still creates Service + Route; success links to service detail and `/debug`; API / 服务 / 路由 empty states point at the same task.

- [x] **PR1-05** P1 — Service detail becomes the API workspace (current mapping)  
  Outcome: high-frequency route, plugin, quota, and debug work happens on `/services/:id`.  
  Acceptance: plugin tab can add/edit/enable plugins for that service and its routes; debug stays in-context; list pages remain for cross-service ops; writes still live-sync and keep existing RBAC.  
  Depends on: PR1-03  
  PR slice: `ServiceDetail.jsx` plugin mutations  
  Done: `/services/:id` can create/edit/delete routes, add/edit/enable plugins on the service or its routes, set route rate limits, and debug in-context. `/routes` and `/plugins` remain for cross-service ops. Writes still live-sync and honor `canWrite`.

- [x] **PR1-06** P0 — MCP Gateway Server detail workspace  
  Outcome: `/mcp/:id` holds overview, upstream fields, tools, policy, debug, and client config.  
  Acceptance: list links to detail; rest_adapter tools/debug move out of list-only drawers or drawers open from detail; proxy mode hides tools/debug that runtime does not support; tenant isolation unchanged.  
  Depends on: PR1-03, PR1-01  
  PR slice: MCP detail route + page  
  Done: `/mcp/:id` is the Gateway Server workspace. The list links to detail. Tools and debug live on detail and show only when `GET /api/v1/mcp/capabilities` reports `tools.supported`. Tenant isolation and writer RBAC are unchanged.

- [x] **PR1-07** P0 — MCP onboarding flow  
  Outcome: creating an MCP server follows mode → connection → auth/limit → tools (rest_adapter) → debug → client config.  
  Acceptance: create is a stepped flow or equivalent wizard; proxy requires upstream URL; rest_adapter skips external URL; after save the user lands on detail with client config; save still live-syncs until Phase 2.  
  Depends on: PR1-06, PR1-02  
  PR slice: MCP create wizard  
  Done: `/mcp/new` walks mode → connection → auth/limit, reads transports from `GET /api/v1/mcp/capabilities`, requires an upstream URL for proxy, skips it for rest_adapter, live-syncs on save, and lands on `/mcp/:id?tab=client`. rest_adapter can continue to Tools and debug from detail.

- [x] **PR1-08** P1 — MCP connection test for proxy mode  
  Outcome: operators can test upstream reachability before trusting a proxy server.  
  Acceptance: authenticated test hits only the stored upstream (SSRF controls similar to debug); result shows status/latency/error; rest_adapter continues to use runtime test; tenant_user gets 403 on mutate test if it is a write-class call.  
  Depends on: PR1-06  
  PR slice: proxy test API + detail action  
  Done: `POST /api/v1/mcp/servers/:id/test` on a proxy server posts initialize to the stored Upstream URL only, with debug-style SSRF controls, and returns status/latency/error. rest_adapter still uses the runtime test. The action is on `/mcp/:id`. `tenant_user` gets 403 because the route stays on the writer group.

- [x] **PR1-09** P0 — Split MCP Upstream from MCP Gateway Server (additive schema)  
  Outcome: connection data lives on Upstream; Gateway Server keeps path, auth, limit, protocol.  
  Acceptance: new `mcp_upstreams` (or equivalent) with tenant FK; existing `mcp_servers` rows backfilled; APIs remain backward compatible for one release; UI detail shows both objects; Kong push still uses the resolved upstream URL.  
  Depends on: PR1-06  
  PR slice: migration + model/repo/service + detail fields  
  Done: migration `006_mcp_upstreams.sql` adds `mcp_upstreams` with tenant FK and backfills existing `mcp_servers`. Create/update still accept `upstream_url`. Detail shows both objects. Kong push uses the resolved Upstream URL. Snapshots and env sync stay on services/routes/plugins.

- [x] **PR1-10** P1 — Unify debug entry and context  
  Outcome: API debug and MCP debug share tenant/env context and a common result layout.  
  Acceptance: service detail and `/debug` use the same panel; MCP debug stays on MCP detail; unmatched tenant/env cannot send; copy explains the Kong proxy pin.  
  Depends on: PR1-05, PR1-06  
  PR slice: debug panel reuse + MCP debug placement  
  Done: `/debug` and service detail share `DebugPanel` with tenant/env context and a common result card. MCP debug stays on `/mcp/:id`. Send is blocked without a tenant, without write access, or when resource tenant/env does not match. Copy states that API debug is pinned to the Kong proxy. Debug matching is scoped to the request environment.

- [x] **PR1-11** P1 — Plugin center vs resource policy  
  Outcome: plugin list is discovery / advanced management; resource pages own day-to-day policy edits.  
  Acceptance: plugin page explains scope (service/route only, matching current backend); MCP detail can edit auth and rate limit already stored on the server; no Effective Policies engine yet.  
  Depends on: PR1-05, PR1-06  
  PR slice: Plugins page copy + MCP policy section  
  Done: `/plugins` is labeled 插件中心 and explains service/route scope plus day-to-day edits on service and MCP detail. MCP detail still edits stored auth and rate limit. No Effective Policies engine.

- [x] **PR1-12** P1 — Workbench entry points  
  Outcome: dashboard tells the user how to onboard an API or MCP server and shows current env live-sync status.  
  Acceptance: empty and non-empty dashboard link to guide, services, MCP; prod banner remains until Phase 2 changes save semantics.  
  Depends on: PR1-03  
  PR slice: `Dashboard.jsx`  
  Done: 工作台 shows live-sync status from `GET /environments`, and both empty and non-empty states link to `/guide`, `/services`, and `/mcp`. Prod banner in `Layout.jsx` is unchanged until PR2-07.

### Phase 2 — Enterprise control plane and config release lifecycle

Goal: trusted, auditable, rollback-able publish. Dev may keep labeled fast-apply; prod save must stop meaning “live on Kong” once PR2-07 lands.

- [x] **PR2-01** P0 — Single-cluster inventory  
  Outcome: platform admins can view and edit the default Gateway Cluster (Admin URL, auth, status) without multi-cluster scheduling.  
  Acceptance: API lists/gets/updates `kong_clusters`; runtime uses the default cluster Admin URL (config fallback remains); secrets are not returned in GET; UI under Platform; tenant users cannot manage clusters.  
  Depends on: PR1-03  
  PR slice: cluster API + platform page  
  Done: `GET/PUT /api/v1/clusters` manages the default `kong_clusters` row. Runtime uses the stored Admin URL and auth, with `KONG_ADMIN_URL` / env auth as fallback. GET omits secrets. `/clusters` is under 平台管理 and `platform_admin` only.

- [x] **PR2-02** P0 — Show Control Plane / Data Plane health for the default cluster  
  Outcome: operators see whether Admin API and proxy/health endpoints respond.  
  Acceptance: read API reuses `/readyz` Kong probe plus cluster row `last_health_at`; UI shows healthy/unhealthy; no fake multi-DP inventory.  
  Depends on: PR2-01  
  PR slice: cluster health read + UI  
  Done: `GET /api/v1/clusters/:id/health` reuses `kong.Client.Healthy` and probes the cluster proxy URL, then writes `last_health_at`. The clusters page shows healthy/unhealthy for Control Plane and Data Plane only.

- [x] **PR2-03** P0 — Revision model on top of `config_versions`  
  Outcome: a revision is an immutable snapshot with cluster_id, tenant, env, and included resource kinds.  
  Acceptance: creating a revision never mutates an old row’s snapshot; list/get remain tenant-scoped; MCP servers/tools can be added in PR2-04 without rewriting history.  
  Depends on: PR2-01  
  PR slice: config version immutability + cluster_id required  
  Done: new revisions require `cluster_id` and store `resource_kinds` (`services`, `routes`, `plugins`). Snapshot rows are immutable after insert; later publishes insert a new row. List/get stay tenant-scoped. PR2-04 can append MCP kinds on new revisions only.

- [x] **PR2-04** P0 — Include MCP in revisions, snapshots, and environment sync  
  Outcome: MCP Gateway Servers and tools travel with API config.  
  Acceptance: snapshot/diff/rollback/env sync cover MCP; Kong MCP resources retagged/pushed on rollback; preview shows MCP adds/updates/deletes.  
  Depends on: PR2-03, PR1-09  
  PR slice: snapshot schema + sync/rollback paths + tests  
  Done: new revisions snapshot MCP Gateway Servers, `mcp_upstreams`, and tools. Diff, rollback, and environment sync cover MCP. Rollback retags and pushes Kong MCP objects. Preview shows MCP adds/updates/deletes. Old snapshots without an MCP section leave live MCP unchanged. Tenant scope is unchanged.

- [x] **PR2-05** P0 — Deployment job model  
  Outcome: every publish/rollback is a Deployment with status, logs, and failure reason.  
  Acceptance: table + API list/get; statuses include pending/running/succeeded/failed; existing snapshot button can create a revision without claiming a Deployment until PR2-07.  
  Depends on: PR2-03  
  PR slice: migration + deployment service/API  
  Done: additive `deployments` table and `GET /api/v1/deployments` list/get. Rollback creates a Deployment with pending/running/succeeded/failed, logs, and failure reason. The snapshot button still creates a revision only.

- [x] **PR2-06** P0 — Validate + Diff against a revision  
  Outcome: publish preview checks refs, route conflicts, plugin targets, and MCP protocol capabilities.  
  Acceptance: validate returns field errors; diff reuses current preview; MCP SSE/unsupported capability fails validate when PR1-02 says unsupported.  
  Depends on: PR2-04, PR2-05, PR1-02  
  PR slice: validate endpoint + versions UI  
  Done: `POST /api/v1/config/validate` returns field errors for live config or a stored revision. `POST /api/v1/config/diff` reuses publish/rollback preview, including MCP adds/updates/deletes. rest_adapter SSE fails validate because the PR1-02 matrix marks it unsupported; proxy SSE stays allowed as an upstream hint. Versions UI has 校验 and Diff. Tenant scope and RBAC are unchanged.

- [x] **PR2-07** P0 — Draft save vs Deploy, with prod gate  
  Outcome: prod (and optionally staging) saves desired state without pushing Kong; Deploy runs the existing push/rollback adapter.  
  Acceptance: prod service/route/plugin/MCP server save does not call Kong; Deployment success updates Kong and records revision; failure leaves Kong on last success or rolls back per current adapter rules; **dev fast-apply** remains available and labeled; credentials may stay immediate and are documented as such.  
  Depends on: PR2-06  
  PR slice: write-path split + Deploy action (largest Phase 2 slice; keep UI copy in the same PR)  
  Done: prod service/route/plugin/MCP saves write desired state only. `POST /api/v1/config/deploy` validates, pushes Kong, records a revision, and creates a Deployment. Failure restores Kong to the last success when a baseline exists. Dev keeps labeled fast-apply. Staging still live-syncs. Credentials stay immediate and are documented on the credentials page.

- [x] **PR2-08** P1 — Approve step gated by environment policy  
  Outcome: prod Deploy requires an approver distinct from the editor when the policy is on.  
  Acceptance: policy stored per tenant or platform; unauthorized deploy returns 403; audit records approve/reject; dev fast-apply skips approve.  
  Depends on: PR2-07  
  PR slice: approval fields + RBAC + UI  
  Done: `release_policies` stores a platform default and optional tenant override. When prod approval is on, Deploy without a distinct approver returns 403. Approve and reject write audit records. Dev fast-apply skips approve.

- [x] **PR2-09** P0 — Verify after Deploy and retry failed jobs  
  Outcome: a Deployment reads Kong back for pushed IDs and can retry.  
  Acceptance: verify marks succeeded only if owned Kong objects match desired IDs/fields used today; retry does not duplicate Kong objects; failure reason stored.  
  Depends on: PR2-07  
  PR slice: verify/retry worker or synchronous verify  
  Done: Deploy and rollback read owned Kong objects back and mark succeeded only when IDs and current fields match. Failed publish jobs can be retried without duplicating Kong objects. Failure reason and verify result are stored.

- [x] **PR2-10** P0 — Rollback to last successful Deployment revision  
  Outcome: rollback targets a successful revision, not an arbitrary live snapshot.  
  Acceptance: UI lists successful deployments; rollback creates a new Deployment; prod still requires name confirm; preview diff remains.  
  Depends on: PR2-09  
  PR slice: rollback source change + UI
  Done: rollback preview and apply accept a successful Deployment (or its revision). Undeployed snapshots are rejected. The console lists successful Deployments, keeps Diff preview, still requires prod name confirm, and rollback creates a new Deployment.

- [x] **PR2-11** P1 — Observed state and drift detection  
  Outcome: platform can compare desired revision vs Kong for the default cluster.  
  Acceptance: read-only drift report for services/routes/plugins/MCP Kong objects; untagged foreign objects reported, not auto-deleted; tenant scope respected.  
  Depends on: PR2-09  
  PR slice: Kong list/read adapter + drift API + UI
  Done: `GET /api/v1/config/drift` lists Kong services, routes, and plugins and compares them with the last successful revision. Untagged foreign objects are reported and left in place. Other tenants' tagged objects stay out of the report. The versions page can run the read-only check.

- [x] **PR2-12** P1 — Reconciler for the default cluster  
  Outcome: drift can be repaired by re-applying the last successful revision.  
  Acceptance: reconcile is an explicit Deployment or job; does not run as a silent prod overwrite without audit; uses existing ownership tags.  
  Depends on: PR2-11  
  PR slice: reconcile action
  Done: `POST /api/v1/config/reconcile` creates a reconcile Deployment, re-applies the last successful revision with existing ownership tags, writes audit, and leaves prod drafts unchanged. Untagged foreign objects are not deleted. When prod approval is on, Reconcile requires a distinct approver the same way Deploy does.

- [x] **PR2-13** P1 — Environment promotion uses Deployment  
  Outcome: promoting dev → staging/prod creates a target revision and Deployment instead of live-copying into prod.  
  Acceptance: preview remains; upstream host/port overrides remain; prod promotion follows the same approve/deploy/verify path as PR2-07/08.  
  Depends on: PR2-07, PR2-04  
  PR slice: env sync rewrite onto Deployment
  Done: promotion still previews and accepts upstream host/port overrides, then writes the target environment, records a revision, and creates a Deployment. Prod promotion does not live-copy into Kong; with approval on it leaves a pending Deployment until a distinct approver allows Deploy and verify.

- [ ] **PR2-14** P2 — Outbox / async worker (optional after sync Deploy works)  
  Outcome: Deploy can run out of process with durable jobs.  
  Acceptance: crash mid-deploy leaves a retryable job; no double-create of Kong objects.  
  Depends on: PR2-09  
  PR slice: worker + job lock

### Phase 3 — API and MCP ecosystem

Goal: catalog, consumers, MCP governance, and unified operations on top of the control plane.

- [x] **PR3-01** P1 — API Catalog and Definition mapped to Service/Route  
  Outcome: business users browse APIs without treating Kong Service as the product.  
  Acceptance: CRUD for catalog entries; a definition stores metadata + OpenAPI optional; mapping points at existing services/routes; `/services` remains advanced.  
  Depends on: PR1-03, PR1-05  
  PR slice: catalog schema + API + list/detail
  Done: migration `011_api_catalog.sql` adds `api_catalog`, `api_definitions`, and `api_gateway_mappings`. `/apis` lists catalog entries and `/apis/:id` is the API workspace. Definitions store metadata and optional OpenAPI. Mappings point at existing services/routes. `/services` stays the advanced Kong Service page. Tenant scope and writer RBAC apply.

- [x] **PR3-02** P1 — API versions and OpenAPI on the definition  
  Outcome: an API can keep versions and an uploaded schema.  
  Acceptance: version list on API detail; OpenAPI stored and downloadable; existing route import can attach to a definition.  
  Depends on: PR3-01  
  PR slice: version/schema fields + UI
  Done: API detail lists definition versions. OpenAPI is stored on a version and can be downloaded. Route import accepts `definition_id` and attaches the document plus imported routes to that definition.

- [x] **PR3-03** P1 — API workspace tabs for publish history and traffic  
  Outcome: API detail shows revisions/deployments and usage for mapped routes.  
  Acceptance: tabs read existing dashboard breakdown and Phase 2 deployment list; empty states when no mapping.  
  Depends on: PR3-01, PR2-05  
  PR slice: API detail tabs
  Done: API detail has 发布历史 and 流量 tabs. They read the existing dashboard breakdown and Phase 2 revision/deployment lists, filtered to mapped routes and services. Unmapped APIs show empty states.

- [x] **PR3-04** P1 — Consumer / App  
  Outcome: credentials belong to an application identity, not only the tenant default consumer.  
  Acceptance: App CRUD; issuing a key selects an App; Kong consumer naming stays tenant-safe; existing credentials migrate to a default App.  
  Depends on: PR1-03  
  PR slice: apps table + credential issue flow
  Done: migration `012_consumer_apps.sql` adds `consumer_apps` and attaches existing credentials to a per-tenant default App. `/apps` provides CRUD. Issuing a key selects an App. Default Apps keep `{tenant}--consumer--default`; new Apps use `{tenant}--app--{slug}`. Tenant scope and writer RBAC apply.

- [x] **PR3-05** P1 — API Subscription  
  Outcome: an App is granted access to an API/route set.  
  Acceptance: subscription records; enforcement at least documents current key-auth tenant-wide behavior and adds route ACL if Kong OSS plugins allow; otherwise subscription is inventory until enforcement lands in the same slice’s stated limit.  
  Depends on: PR3-01, PR3-04  
  PR slice: subscription API + UI
  Done: `api_subscriptions` records grant an App an API and optional route set. `GET /subscriptions/enforcement` documents that key-auth stays tenant-wide until the first active subscription. Kong OSS ACL is then applied on mapped routes. Limit: prod ACL plugins on undeployed routes wait for Deploy; consumer ACL group membership is written immediately.

- [x] **PR3-06** P2 — Developer portal (read-only first)  
  Outcome: callers see API docs, endpoint, and how to use a credential.  
  Acceptance: authenticated tenant users can open docs generated from definition OpenAPI or route list; no public anonymous portal required in the first slice.  
  Depends on: PR3-02, PR3-04  
  PR slice: portal pages
  Done: authenticated `/portal` lists catalog APIs. Docs come from definition OpenAPI when present, otherwise the mapped route list. The page shows the gateway endpoint and how to send an API key or JWT. No anonymous portal. Secrets are not displayed.

- [x] **PR3-07** P1 — MCP Consumer  
  Outcome: MCP clients are named identities with credentials.  
  Acceptance: CRUD; client config references the consumer; reuses API key/JWT issuance.  
  Depends on: PR1-06, PR3-04  
  PR slice: MCP consumers
  Done: migration `013_mcp_consumers.sql` adds `mcp_consumers` bound to `consumer_apps`. `/mcp/consumers` provides CRUD. Creating a consumer binds an App or auto-creates `mcp-{slug}`. Client config references the consumer. Credential issue reuses App API key/JWT issuance.

- [x] **PR3-08** P1 — MCP Tool-level authorization  
  Outcome: a consumer can be limited to a subset of tools.  
  Acceptance: runtime `tools/list` and `tools/call` enforce grants; default deny or default allow is explicit in the API; audit records denied calls.  
  Depends on: PR3-07  
  PR slice: grants table + runtime checks
  Done: `mcp_tool_grants` limits a consumer to a tool subset. `GET /mcp/servers/:id/tool-auth` returns `mode` and `default`. Default is **allow**. `deny` is explicit. rest_adapter `tools/list` and `tools/call` enforce grants. Denied calls write `mcp.tool.denied` audit records. Tenant isolation is unchanged.

- [x] **PR3-09** P2 — MCP Resources and Prompts  
  Outcome: rest_adapter can expose resources/prompts only after runtime methods exist.  
  Acceptance: capability matrix flips to supported; UI hidden until then; initialize advertises the new capabilities.  
  Depends on: PR1-02  
  PR slice: runtime methods + UI
  Done: rest_adapter implements `resources/list`, `resources/read`, `resources/templates/list`, `prompts/list`, and `prompts/get`. The capability matrix marks resources and prompts supported. Console tabs stay hidden unless the matrix says supported. `initialize` advertises tools, resources, and prompts. GET SSE remains 405.

- [x] **PR3-10** P2 — Multi-upstream MCP aggregation  
  Outcome: one Gateway Server can publish tools from more than one Upstream with namespacing.  
  Acceptance: tool name conflicts rejected or prefixed; auth boundary documented; runtime routes calls to the source upstream.  
  Depends on: PR1-09, PR3-08  
  PR slice: aggregation model + runtime
  Done: `mcp_server_upstreams` binds extra Upstreams with a namespace. After a second source is attached, rest_adapter tool names are prefixed and collisions are rejected. Aggregated proxy servers run on the platform runtime, which prefixes `tools/list` and routes `tools/call` to the source Upstream. Client credentials are not forwarded. Auth boundary is documented in `docs/12-mcp-gateway.md`.

- [x] **PR3-11** P2 — Optional SSE / full Streamable HTTP  
  Outcome: if product still wants SSE, implement GET stream and DELETE session on the runtime and Kong route, then enable the UI option.  
  Acceptance: capability matrix true; GET no longer 405 when enabled; auth still required via Kong; tests cover enable/disable.  
  Depends on: PR1-01, PR1-02  
  PR slice: runtime SSE (only if product rejects “disable SSE”)
  Done: `MCP_SSE_ENABLED` defaults to false. Disabled keeps rest_adapter GET at 405, DELETE at 405, SSE unsupported, and `transport=sse` rejected. Enabled opens `GET /mcp/runtime/:server_id` as `text/event-stream`, issues `Mcp-Session-Id` on initialize, and accepts DELETE to end the session. Kong still authenticates the caller and injects `X-MCP-Runtime-Secret`. The capability matrix and console transport options follow the switch. Sessions stay in process memory.

- [x] **PR3-12** P1 — MCP analytics  
  Outcome: dashboard/workbench shows MCP request counts separately from REST routes.  
  Acceptance: ingest identifies MCP gateway routes; 7-day series and per-server breakdown; tenant isolation.  
  Depends on: PR1-06  
  PR slice: usage attribution + UI
  Done: ingest looks up MCP Gateway Kong routes after REST routes miss. MCP usage is stored in `mcp_usage_stats`. The workbench shows a separate 7-day MCP series and per-server breakdown. Tenant-scoped queries stay isolated; platform admin without a tenant sees all tenants.

- [x] **PR3-13** P1 — Request logs  
  Outcome: operators can search recent API/MCP requests by tenant, route, status.  
  Acceptance: retention stated; no secrets in stored headers; query API paginated.  
  Depends on: PR3-12  
  PR slice: log store + UI
  Done: `request_logs` stores recent API/MCP requests. `GET /api/v1/request-logs` paginates and filters by tenant, route, and status. Retention is **7 days**. Authorization, API keys, cookies, and runtime secrets are redacted before insert.

- [x] **PR3-14** P2 — Call tracing  
  Outcome: a request id can be followed across Kong and MCP runtime.  
  Acceptance: `X-Request-ID` already validated is propagated; UI shows the id on debug and logs.  
  Depends on: PR3-13  
  PR slice: correlation + UI
  Done: the validated `X-Request-ID` is propagated from debug and MCP Runtime onto Kong calls. Request logs store and filter `request_id`. Debug results and the request log page show the id.

- [x] **PR3-15** P1 — Effective policies view  
  Outcome: API or MCP detail shows service vs route plugins and the resulting enabled set.  
  Acceptance: read-only; system-managed plugins badged; conflicts (duplicate rate-limiting) called out.  
  Depends on: PR1-05, PR1-11  
  PR slice: effective policy API + tab
  Done: `GET` effective-policies APIs power read-only tabs on API, service, and MCP detail. The view lists service vs route plugins and the enabled set, badges system-managed plugins, and calls out duplicate rate-limiting.

- [x] **PR3-16** P2 — Kong Upstream / Target (and later Certificate / SNI)  
  Outcome: backends can be load-balanced without overloading Service.host.  
  Acceptance: Admin API client gains Upstream/Target; UI optional on service detail; live-sync or Deploy path follows the lifecycle then in force.  
  Depends on: PR2-01  
  PR slice: upstream/target CRUD
  Done: Admin API client manages Kong Upstreams and Targets. Migration `018_gateway_upstreams.sql` stores tenant-scoped `gateway_upstreams` and `gateway_targets`, and services may attach an optional `upstream_id`. Bound services push Kong `Service.host` as the Upstream name. Service detail has an optional 负载均衡 tab. Dev/staging live-sync; prod saves stay drafts until Deploy. Snapshots, verify, drift, and environment promotion include the new objects. Certificate / SNI management is left for a later slice.

- [x] **PR3-17** P2 — Plugin scopes Global / Consumer  
  Outcome: if still required, extend plugin targets beyond service/route.  
  Acceptance: validation and Kong push support the new scopes; effective view includes them.  
  Depends on: PR3-15  
  PR slice: plugin scope expansion
  Done: Kong OSS Admin API supports Global plugins (`POST /plugins` with no service/route/consumer) and Consumer plugins (`consumer.id`). Validation, Kong push, and the effective view include both. Global create is `platform_admin` only because a shared cluster applies the plugin to every tenant and environment. Consumer plugins bind a tenant App.

- [x] **PR3-18** P2 — Usage export for billing  
  Outcome: tenant usage CSV for a date range from `usage_stats`.  
  Acceptance: platform_admin or tenant_admin only; no raw secrets.  
  Depends on: none (usage_stats already persisted)  
  PR slice: export endpoint + UI
  Done: `GET /api/v1/usage/export` returns a CSV for a date range from `usage_stats` and `mcp_usage_stats`. `platform_admin` or `tenant_admin` only. The file has counts and latency, no secrets. The workbench can download it.

### Documentation debt found while verifying

- [x] **PRD-01** P1 — Fix English `docs/02-config-management.md.en` so it matches live-sync + snapshot semantics in the Chinese doc  
  Depends on: none  
  PR slice: docs only  
  Done: English `docs/02` now describes live save to Kong, version snapshots for compare/rollback, and that saving a snapshot does not publish a new config set.

- [x] **PRD-02** P2 — Align `docs/07` / `docs/07.en` with the actual JSX console (not the unused TypeScript/Zustand sketch) and add an MCP chapter  
  Depends on: PR1-01  
  PR slice: docs only  
  Done: `docs/07` and `docs/07.en` now describe the JSX + Vite + Ant Design console, `ConsoleContext`, `src/api/client.js`, the seven sidebar domains, and the pages that actually exist, including API catalog, portal, release center, and Kong Upstream/Target on service detail. The unused TypeScript / Zustand / ECharts / ProTable sketch is gone. A new MCP chapter covers `/mcp`, `/mcp/new`, `/mcp/:id`, `/mcp/consumers`, the capability matrix, rest_adapter POST JSON-RPC, optional SSE behind `MCP_SSE_ENABLED`, and Consumers / Tool grants.

- [x] **PRD-03** P2 — Refresh stale checkboxes in `docs/09-roadmap.md` against `task.md`  
  Depends on: none  
  PR slice: docs only  
  Done: `docs/09-roadmap.md` and `docs/09-roadmap.md.en` checkboxes now match `task.md` and the stacked product-review work. Delivered MVP, versioning, quotas, audit, environments, portal, MCP, usage export, and request-id correlation are checked. SSO, Prometheus/Grafana, circuit breakers, tenant suspend/delete, generated SDKs, multi-cluster, Helm, HA docs, and PR2-14 stay open. PR3-11 is optional and defaults off.

### Recommended implementation order

1. PR1-01 → PR1-02 (protocol honesty)
2. PR1-03 → PR1-04, PR1-12 (IA shell)
3. PR1-05, PR1-06 → PR1-07, PR1-10, PR1-11
4. PR1-09 → PR1-08
5. PRD-01 (can land any time after planning)
6. PR2-01 → PR2-02 → PR2-03 → PR2-04 → PR2-05 → PR2-06 → PR2-07
7. PR2-09 → PR2-10 → PR2-13; PR2-08 when prod gate is required
8. PR2-11 → PR2-12; PR2-14 only if sync Deploy is too slow
9. PR3-01 → PR3-02 → PR3-03
10. PR3-04 → PR3-05 → PR3-07 → PR3-08
11. PR3-12 → PR3-13 → PR3-14; PR3-15
12. PR3-06, PR3-09, PR3-10, PR3-11, PR3-16, PR3-17, PR3-18 as capacity allows
13. PRD-02, PRD-03 (docs aligned with the JSX console and current `task.md` checkboxes)

Phase 1 does not wait for Catalog tables. Phase 2 does not wait for multi-cluster. Phase 3 does not start a second control plane.

