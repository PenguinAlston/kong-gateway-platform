# Kong Gateway Platform — Task List

> Last updated: 2026-12-19
> Status legend: [ ] todo / [~] in progress / [x] done / [!] blocked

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
- [ ] 开发者门户：API 文档自动生成、SDK 示例、版本文档
- [ ] 计费数据导出：按租户用量生成可开票 CSV
- [ ] 多集群 Kong 统一管理
- [ ] 成本分析与优化建议

## P2 — Commercialization (later)

下列项与上一节 Future / P2 相同，保留作商业化清单：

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
5. MCP-to-API conversion: implemented as the MCP Gateway (`proxy` and `rest_adapter` modes).

---

**Next action**: Architecture review items verified on `b4f4635` are addressed for tenant isolation, Kong ownership tags, shared login rate limiting, debug SSRF depth, audit-after-success, and delete retry states. Long-term control-plane work is recorded above. Remaining work before `v0.1.0` is a live `docker compose up` smoke test, branch protection on `main`, and the version tag.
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

