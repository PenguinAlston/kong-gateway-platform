# 演进路线图

对照根目录 `task.md` 与当前分支已实现能力刷新。勾选表示该项在本仓库已经落地；未勾选表示仍未完成，或只完成了原文中的一部分。产品评审切片的完整清单见 `task.md` 的 Product Review Roadmap，以及 `docs/11-product-review-roadmap.md`。

## Phase 1：MVP（4-6 周）

**目标**：跑通「配置 → 调用 → 看到数据」闭环

- [x] 项目初始化与 docs
- [x] 管理后端骨架（Go + Gin + PostgreSQL）
- [x] 管理前端骨架（React + Ant Design + JSX）
- [x] 服务 / 路由 CRUD + Kong Admin API 下发
- [x] API Key 签发与 key-auth 插件对接（同时支持 JWT）
- [x] 基础限流（rate-limiting）
- [x] 多租户数据隔离（tenant_id）
- [x] 简单发布：`dev` / `staging` 保存即下发。`prod` 已改为期望配置 + Deploy，见 Phase 2
- [x] 用户登录 + 基础 RBAC（`platform_admin` / `tenant_admin` / `tenant_user`）
- [x] 最小开发者门户：已登录租户用户可查看只读文档、网关入口和凭证用法。没有匿名申请 Key 表单
- [x] 基础用量统计：用量写入 Postgres `usage_stats`，工作台展示近 7 日趋势。Redis 仍用于登录限流等短时计数
- [x] Docker Compose 启动文件与健康检查。`task.md` 仍把一次完整的 live `docker compose up` 冒烟列为待验证

**原计划不做、后来已补上**：版本回滚、配额、审计、环境管理、告警。SSO 仍未做。

## Phase 2：V1.1（4-6 周）

- [x] 配置版本管理：修订快照、校验、Diff、Deploy、读回校验、回滚到成功 Deployment。`prod` 保存只写期望配置
- [x] 配额管理：租户路由数 / QPS 配额，经 Kong `rate-limiting` 执行
- [x] 操作审计：结构化 before/after、分页查询、CSV/JSON 导出
- [x] 环境管理（dev/staging/prod 隔离与提升）
- [ ] SSO / OIDC 对接
- [ ] 凭证轮换与过期清理：轮换已落地，旧密钥立即失效；可设置 `expires_at`。后台过期清理任务尚未实现
- [x] 策略中心：插件中心支持 IP 控制、请求改写、限流、认证、CORS；日常策略在服务详情和 MCP 详情编辑。生效策略为只读视图
- [x] 租户自助管理界面

## Phase 3：V1.2（4-6 周）

- [ ] 监控告警（Prometheus + Grafana + 告警规则）：错误率 / 延迟阈值和 Webhook 告警、告警历史已落地。Prometheus 与 Grafana 未接入
- [x] 配置导入导出（decK），含导入 dry-run
- [ ] 健康检查与熔断配置：默认集群 Control Plane / Data Plane 健康已展示。Kong Upstream 健康检查和熔断表单未做
- [x] 日志关联（request_id 贯穿）：调试、MCP Runtime 和请求日志使用已校验的 `X-Request-ID`
- [ ] 租户生命周期管理（开通/停用/删除流程）：可创建租户和用户并列出状态。停用与删除流程未做
- [x] 帮助文档与接入指南：`docs/`、API 接入向导、MCP 接入向导

## Phase 4：V2.0（6-8 周）

- [ ] 开发者门户增强（SDK、在线调试、版本管理）：只读门户、OpenAPI / 路由文档、curl 示例和控制台在线调试已落地。生成 SDK 与高级版本化门户仍未做
- [x] 计费数据与账单导出：按日期范围导出用量 CSV
- [ ] 配置变更审批流：prod Deploy / Reconcile 可要求另一位审批人。面向大型企业的完整审批流仍未做
- [ ] 成本分析与优化建议
- [ ] 多集群统一管理：默认可管理单集群清单与健康。跨集群调度未做
- [ ] K8s / Helm 部署支持
- [ ] 高可用方案文档

## 产品评审之后已落地、原路线图未单列的能力

这些项已在 `task.md` 勾选，便于对照当前控制台：

- [x] MCP 网关：`proxy` 与 `rest_adapter`、能力矩阵、接入向导、详情工作区、Consumer、Tool 授权、Resources / Prompts、多上游聚合、可选 SSE（`MCP_SSE_ENABLED`，默认关闭）
- [x] API 目录、定义版本、OpenAPI、订阅、应用（Consumer / App）
- [x] MCP 用量、请求日志（保留 7 天）、调用追踪
- [x] Kong Upstream / Target 负载均衡（Certificate / SNI 仍未做）
- [x] 插件范围扩展到 Global / Consumer
- [x] 单集群清单、漂移检测与 Reconcile
- [x] 控制台文档 `docs/07` 已按当前 JSX 页面重写，并补上 MCP 章节
- [x] 控制台配置助手：查询配置、自然语言变更需确认、会话与长期记忆。模型走 OpenAI 兼容接口

## 仍未完成

- [x] **PR3-11** 可选 SSE / 完整 Streamable HTTP。`MCP_SSE_ENABLED` 默认关闭，此时 `rest_adapter` GET 仍返回 405；开启后 GET 推流、DELETE 结束会话
- [ ] **PR2-14** 可选 Outbox / 异步 Deploy worker
- [ ] SSO / OIDC
- [ ] 双钥宽限期
- [ ] AI 代理 / SSE 预设
- [ ] 多集群 Kong 统一管理
- [ ] 成本分析
- [ ] Certificate / SNI
- [ ] `main` 分支保护、live Compose 冒烟、`v0.1.0` 标签

## 风险与依赖

- Kong OSS 无 workspace，多租户运行时隔离依赖命名前缀和资源标签
- 在线调试已固定打到平台配置的 Kong 代理，并拒绝离开该代理的重定向
- 配额按租户路由数和 QPS 执行；高并发下的精确计数仍需结合实际流量观察
- `prod` 保存不再等于 Kong 已生效；发布必须以 Deploy 和读回校验为准
