# 配置中心详细设计

## 1. 目标

管理平台的配置中心负责：
- 所有网关配置（服务、路由、插件、凭证、策略）的统一存储与版本管理
- 支持草稿编辑、发布、回滚
- 对接 Kong Admin API 完成实际下发
- 支持多环境隔离与配置同步

## 2. 核心概念

当前实现里，服务 / 路由 / 插件 / MCP 的保存会立刻写入平台库并同步到 Kong，没有单独的“未生效草稿”。

| 概念 | 说明 |
|------|------|
| 实时生效 | 在控制台保存服务、路由、插件或 MCP 后立即推送到 Kong |
| 版本快照（Snapshot） | 记录某一时刻的完整配置，带版本号，用于对比。新修订包含 `mcp_upstreams`、`mcp_servers`、`mcp_tools` |
| 保存版本快照 | 捕获当前已生效配置，不会再次向 Kong 发布一套新配置，也不会创建 Deployment |
| 回滚（Rollback） | 把平台库和 Kong 恢复到所选快照，并立即生效；同时创建一条 Deployment 任务 |
| Deployment | 一次回滚（以及日后的发布）任务，含 `pending` / `running` / `succeeded` / `failed`、日志和失败原因 |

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
1. 用户保存服务 / 路由 / 插件 / MCP → 平台库写入 → 立即推送 Kong
2. 点击「保存版本快照」→ 记录当前已生效配置（含 MCP），不创建 Deployment
3. 快照用于 Diff 对比，不会改变 Kong 上的实时配置；预览包含 MCP 的新增、更新和删除。`POST /api/v1/config/validate` 检查引用、路由冲突、插件目标和 MCP 协议能力，失败时返回字段错误。`POST /api/v1/config/diff` 对照当前配置或指定修订，复用现有预览
4. 回滚会按所选快照重写平台库并同步 Kong；MCP 资源会重新打标签并下发
5. 失败则标记版本为 failed，并尽量恢复回滚前状态；Deployment 记为 failed 并写入失败原因
6. 回滚到没有 MCP 段的旧快照时，不删除、不改写当前 MCP 资源
```

## 5. 回滚机制

- 选择历史已发布版本
- 生成新的回滚版本（标记 rollback_from）
- 重新下发到 Kong
- 记录审计日志

## 6. 多环境支持

- 每个租户可配置 dev / staging / prod 环境
- 环境间配置可「同步」（从低环境导出到高环境），同步范围包含 MCP Gateway Server、Upstream 和 Tool；目标环境已有 MCP Upstream URL 默认保留
- 生产环境发布可配置审批流（P2）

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
- **定期校验**：后台任务定期比对，发现漂移告警
