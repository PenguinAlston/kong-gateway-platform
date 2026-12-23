# 配置中心详细设计

## 1. 目标

管理平台的配置中心负责：
- 所有网关配置（服务、路由、插件、凭证、策略）的统一存储与版本管理
- 支持草稿编辑、发布、回滚
- 对接 Kong Admin API 完成实际下发
- 支持多环境隔离与配置同步

## 2. 核心概念

`dev` 保持标明的快速应用：保存服务 / 路由 / 插件 / MCP 会立刻写入平台库并同步到 Kong，且跳过审批。`staging` 仍即时同步。`prod` 保存只写入期望配置，不调用 Kong；Deploy 先校验，再走现有推送适配器，读回 Kong 校验通过后才记为成功并记录修订和 Deployment。若租户或平台开启了 prod 审批策略，Deploy 需要与编辑人不同的审批人批准，未授权 Deploy 返回 403。失败的 Deployment 可重试，且不会重复创建 Kong 对象。凭证签发、轮换和吊销仍立即生效。

| 概念 | 说明 |
|------|------|
| 快速应用 | `dev` 保存后立即推送到 Kong，控制台会标明这一点 |
| 期望配置 | `prod` 保存只更新平台库；Kong 保持上一次成功 Deploy 的状态 |
| 版本快照（Snapshot） | 记录某一时刻的完整配置，带版本号，用于对比。新修订包含 `mcp_upstreams`、`mcp_servers`、`mcp_tools` |
| 保存版本快照 | 捕获当前平台配置。`prod` 快照不推 Kong；也不会创建 Deployment |
| Deploy | 校验当前期望配置，推送到 Kong，读回校验通过后记录修订，并创建一条 Deployment |
| 审批 | 策略开启时，prod Deploy 需要另一位管理员批准或拒绝；审计记录 approve / reject |
| 回滚（Rollback） | 只能恢复到成功 Deployment 记录的修订，不能回滚到未发布快照；同时创建一条新的 Deployment 任务 |
| 漂移检测 | 只读对比最近成功修订与默认集群上的 Kong 服务、路由、插件和 MCP 对象。未打平台标签的外来对象只报告，不自动删除。租户范围隔离其他租户对象 |
| Reconcile | 显式创建 Deployment，把最近成功修订重新应用到默认集群，并写审计。不会把当前 prod 草稿静默覆盖到 Kong。开启审批时，prod Reconcile 与 Deploy 一样需要另一位审批人 |
| Deployment | 一次 Deploy、环境提升、回滚或 Reconcile 任务，含 `pending` / `running` / `succeeded` / `failed`、日志、读回校验和失败原因；失败任务可重试 |
| 凭证 | 签发、轮换、吊销仍立即同步 Kong，不进入草稿 Deploy |

旧快照如果没有 MCP 段（`resource_kinds` 不含 MCP），回滚时视为 **MCP 未纳入管理**：只恢复服务、路由和插件，当前 MCP Gateway Server、Upstream 和 Tool 保持不变。

## 3. 数据模型

### 3.1 config_draft（草稿表）
- id, tenant_id, env_id
- resource_type（service/route/plugin/credential/policy）
- resource_id
- content（JSON，配置内容）
- created_by, updated_by, created_at, updated_at

### 3.2 config_version（版本表）
- id, tenant_id, env_id
- version_no（如 v1.0.3）
- snapshot（JSON，完整配置快照）
- status（draft/published/rolled_back）
- published_by, published_at, created_at

### 3.3 config_publish_log（发布记录）
- id, version_id, kong_cluster_id
- action（publish/rollback）
- operator, result, error_msg, created_at

## 4. 保存与快照流程

```
1. `dev` / `staging` 保存服务 / 路由 / 插件 / MCP → 平台库写入 → 立即推送 Kong。`prod` 保存只写平台库
2. 点击「保存版本快照」→ 记录当前平台配置（含 MCP），不创建 Deployment；`prod` 快照不推 Kong
3. 快照用于 Diff 对比。`POST /api/v1/config/validate` 检查引用、路由冲突、插件目标和 MCP 协议能力。`POST /api/v1/config/diff` 对照当前配置或指定修订
4. 点击 Deploy → 先校验，再推送 Kong；成功则记录修订并创建 Deployment。失败则 Kong 回到上一次成功状态（若尚无成功基线，则按当前适配器规则清理本次写入），平台期望配置保留
5. 回滚只能选择成功 Deployment 的修订，按该修订重写平台库并同步 Kong；MCP 资源会重新打标签并下发
6. 失败则标记版本为 failed，并尽量恢复回滚前状态；Deployment 记为 failed 并写入失败原因
7. 回滚到没有 MCP 段的旧快照时，不删除、不改写当前 MCP 资源
8. 凭证签发、轮换、吊销仍立即生效
```

## 5. 回滚机制

- 选择历史成功 Deployment 的修订
- 预览 Diff 后确认；prod 仍需输入修订名
- 生成新的回滚版本（标记 rollback_from）并创建 Deployment
- 重新下发到 Kong 并读回校验
- 记录审计日志

## 6. 多环境支持

- 每个租户可配置 dev / staging / prod 环境
- 环境间配置可「提升」（从低环境导出到高环境），提升会创建目标修订和 Deployment，范围包含 MCP Gateway Server、Upstream 和 Tool；目标环境已有 MCP Upstream URL 默认保留，也可覆盖上游 Host/Port
- 提升到 prod 不再直接拷贝到生产 Kong：先写期望配置并记录修订与 Deployment；若开启审批，需另一位审批人批准后再 Deploy，读回校验通过才算成功

## 7. 导入导出

- 导出：将版本快照转为 decK YAML 格式
- 导入：解析 decK YAML，转为草稿
- 支持批量导入多个资源
- **OpenAPI / Swagger 导入**：`POST /api/v1/routes/import/preview` 与 `POST /api/v1/routes/import`，把 Swagger 2.0 或 OpenAPI 3 文档（JSON / YAML，≤1MB）中的路径导入为某个已有服务的路由：
  - 按路径合并，一条路径下的所有 HTTP 方法合成一条路由
  - 带参数的路径转成 Kong 精确正则（`/users/{id}` → `~/users/[^/]+$`），文档根路径转 `~/?$`，其余保持前缀匹配
  - 路由名取「服务名 + 路径」，重名自动加 `-2`、`-3`；导入的路由 `strip_path=false`
  - 预览返回每条路由的 `create / update / unchanged` 状态、路由配额用量与警告（`$ref` 路径、无可导入操作、与现有路由路径重叠）
  - 导入前做配额预检，新建数超出剩余额度时整体拒绝，不留半成品；导入走与创建路由相同的链路（Kong 推送、系统插件、失败回滚），并记录 `route.import_openapi` 审计

## 8. 与 Kong 的同步策略

- **主动下发**：管理平台是唯一配置源，Kong DB 由平台写入
- **冲突检测**：发布前对比 Kong 当前状态与期望状态
- **漂移检测**：`GET /api/v1/config/drift` 只读列出缺失、多余、字段差异和未标记外来对象
- **Reconcile**：`POST /api/v1/config/reconcile` 显式把最近成功修订重新应用到默认集群，不删除未标记外来对象
