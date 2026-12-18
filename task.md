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
- [x] Config import/export in decK format
- [x] Basic alerting: error-rate and latency thresholds → webhook notification
- [x] Tenant self-service: tenant admin can manage own routes/keys/users without platform admin
- [x] Console pages: Login, Dashboard, Tenants, Services, Routes, Plugins, Credentials, Quotas, Config Versions, Audit Logs, Alerts

## Product & UX Polish (P0 & P1)

控制台给真实的研发、运维和租户管理员使用。本里程碑补齐可用性、安全确认、RBAC 和导航缺口。

### P0 — 写操作安全与变更预览

- [x] **RBAC 收紧**：`tenant_user` 对所有写/删除/发布/回滚/同步/吊销接口返回 `403`；`tenant_admin` 只能改本租户；`platform_admin` 通过 `X-Tenant-ID` 跨租户操作，未选择租户时写请求被明确拒绝
- [x] **快照 / 回滚 / 环境同步预览**：只读 diff，展示 added / updated / deleted / skipped、插件差异，以及跨环境 upstream host/port 差异
- [x] **环境同步增强**：更新已存在的服务和路由（不只创建缺失项）、同步插件，并接受目标环境可选的 upstream host/port 覆盖，避免把 dev 地址原样拷进 prod
- [x] **decK 导入 dry-run**：`?dry_run=true` 校验 YAML，返回计划中的 create / update / conflict，不写平台库也不调 Kong
- [ ] **高风险确认**：快照按钮改为「保存版本快照」，并说明服务/路由/插件保存会立即作用到 Kong；删除服务前展示级联的路由和插件数量；prod 下删除或回滚需要输入资源名确认

### P1 — 可观测、导航与配置体验

- [x] **审计补齐与导出**：补上路由更新/删除、插件增删改、配额/限流、租户/用户创建、告警规则 CRUD、decK 导入的审计；保存结构化 before/after，返回字段级 diff；支持分页和 CSV/JSON 导出
- [x] **告警历史落库**：新增幂等迁移 `003_alert_history.sql`（`alert_events`），替代仅内存的触发记录；提供历史查询和最近活跃告警摘要
- [x] **在线调试代理**：`POST /api/v1/debug/request` 只允许打到配置的 Kong 数据面代理地址（拒绝任意 SSRF），返回状态码、耗时、响应头、响应体预览和匹配路由
- [x] **仪表盘趋势**：`GET /api/v1/dashboard` 增加 7 日趋势、按服务/路由用量和下钻，以及最近告警数量与条目
- [ ] **顶栏与六组导航**：租户下拉（`GET /tenants`）替换手填 UUID；全局环境 `dev | staging | prod`，prod 有醒目警告；未选租户的平台管理员显示「全部租户」只读条并禁用写操作；接入向导、告警角标、用户/角色菜单；侧栏改为概览、接入管理、访问控制、发布与变更、可观测与审计、组织与权限
- [ ] **服务详情页** `/services/:id`：路由 / 插件 / 限流配额 / 在线测试 四个页签
- [ ] **行内编辑与可读列表**：服务、路由（含 `strip_path` 和按环境过滤的服务选择）、插件（启用开关，挂到服务或路由）可编辑；列表显示服务名而不是 UUID；路径和方法用 Tag；系统托管插件有徽章
- [ ] **结构化插件表单**：`rate-limiting`、`key-auth`、`jwt`、`cors`、`ip-restriction`、`request-transformer` 用表单配置，可切换「高级 JSON 模式」并做客户端 JSON 校验
- [ ] **凭证体验**：租户范围说明、`expires_at` 日期选择和列表列、轮换旧密钥立即失效的二次确认
- [ ] **业务系统接入向导**：服务 → 路由 → 认证/限流 → 验证，内置毕昇 (BISHENG) 预设
- [ ] **在线调试与 curl**：独立调试页和服务详情测试页，调用调试代理，一键复制 curl
- [ ] **告警历史与审计 diff UI**：仪表盘趋势与最近告警；告警历史页签；审计字段级 before/after；decK 导入前 dry-run 预览
- [ ] **测试**：覆盖 RBAC、预览 diff、增强环境同步、审计钩子、告警历史、调试代理 SSRF 防护、decK dry-run

## Future / P2 — 暂不实现

- [ ] SSO / OIDC 登录
- [ ] **MCP gateway**：把现有 REST API 映射为 MCP tools，并以带认证和限流的 Kong 服务注册 MCP server。等 API 网关核心稳定后再做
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
5. MCP-to-API conversion: deferred until the API gateway core is stable.

---

**Next action**: finish the Product & UX Polish checklist (P0 RBAC, previews, env sync, decK dry-run, then P1 observability and console UX). SSO, approval workflows, dual-key grace periods, AI proxy/SSE presets, MCP, and commercialization stay under Future/P2. Tag v0.1.0 only after a live `docker compose up` smoke test. Branch protection on `main` still needs a repository admin.
