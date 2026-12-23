# 产品评审路线图（2026-12-23）

**对照代码**：`main` @ `4669f8e`（Merge pull request #12）  
**评审原文**：产品与架构评审（导航、API/MCP 页面、MCP Handler、配置生命周期、领域模型）  
**任务清单**：根目录 `task.md` 中的 `Product Review Roadmap (2026-12-23)`  
**本文范围**：核对评审结论、记录工作默认决策、给出后续实现所依赖的领域模型 / 导航 / 生命周期约定。本文件不改产品功能。

---

## 1. 工作默认决策（评审第 12 节未决项）

这些默认值用于拆任务，不阻塞后续实现。若产品负责人改口，只改对应任务，不推翻整条路线。

| 议题 | 工作默认 | 对实现的约束 |
|------|----------|--------------|
| 目标用户 | 企业内部平台与多租户 SaaS 兼顾 | 继续用现有 `platform_admin` / `tenant_admin` / `tenant_user`；租户隔离保持强制 |
| 部署架构 | 先把**单 Kong 集群**体验做完整，同时把集群建模成一等对象，便于以后加多集群 | 运行时仍指向当前 `KONG_ADMIN_URL`；`kong_clusters` 从种子行演进为可管理资源，不先做跨集群调度 |
| 改造方式 | 不推翻现有 Go + React 架构 | 增量抽象 API Catalog、MCP Upstream、Revision / Deployment；保留 Service / Route / Plugin 作为高级入口 |

产品定位工作表述：**Enterprise API & MCP Governance Platform**。Kong OSS 继续只负责数据面流量。

---

## 2. 核对方法

对照当前仓库核对了：

- 前端导航与路由：`frontend/src/components/Layout.jsx`、`frontend/src/App.jsx`
- 页面：服务、路由、插件、调试、向导、MCP、凭证、配额、版本、仪表盘、租户
- API 客户端：`frontend/src/api/client.js`
- 后端路由：`backend/cmd/server/main.go`
- Handler / Service / Repository / Migration
- MCP Runtime：`backend/internal/handler/mcp_handler.go`、`backend/internal/service/mcp_runtime.go`、`mcp_service.go`
- 配置版本：`backend/internal/service/config_service.go`、`docs/02-config-management.md`
- 文档：`docs/01`–`docs/10` 及英文 companion

结论标记：

- **Confirmed**：与当前代码一致
- **Partially true**：方向对，但已有部分能力或表述过宽
- **Already addressed**：评审提出的问题在当前 `main` 上已经处理
- **Not applicable**：与当前实现或本仓库范围不符

---

## 3. 重点核对：SSE 与保存即同步

### 3.1 MCP UI 提供 SSE，但 `MCPRuntimeGET` 返回 405 — **Confirmed**

| 层 | 事实 | 位置 |
|----|------|------|
| UI | 传输协议选项包含 `SSE` | `frontend/src/pages/McpGateway.jsx` `TRANSPORT_OPTIONS` |
| 校验 | 后端接受 `streamable_http` 或 `sse` | `mcp_service.go` `prepareServer`；`005_mcp_gateway.sql` `mcp_servers_transport_check` |
| 下发 | `pushServer` **不读取** `Transport`，Kong Route 固定允许 `GET`/`POST`/`DELETE` | `mcp_service.go` `pushMCPRoute` |
| Runtime GET | 返回 **405**，`Allow: POST`，消息为 `GET SSE stream is not enabled on this runtime; send JSON-RPC with POST` | `mcp_handler.go` `MCPRuntimeGET`；`main.go` 注册 `GET /mcp/runtime/:server_id` |
| 测试 | `TestMCPRuntimeGETReturns405` | `mcp_handler_test.go` |

补充：

- `rest_adapter` 的 JSON-RPC 只处理 `initialize` / `ping` / `tools/list` / `tools/call`；`resources/*` 与 `prompts/*` 返回 method not found。
- 控制台在线调试只覆盖 `tools/list` 与 `tools/call`，且仅 `rest_adapter`。
- `proxy` 模式把流量转到外部 MCP URL；平台 Runtime 不实现 SSE。选 SSE 只改库存字段，不改变 Kong 插件或 Runtime 行为。
- 后端未注册 `DELETE /mcp/runtime/:server_id`。Streamable HTTP 会话结束若走 DELETE，当前 Runtime 接不住。

因此：协议能力必须以服务端真实能力为准。Phase 1 先让 UI / 校验 / 文档与 Runtime 一致；SSE 要么禁用并标明未实现，要么单独立项补齐，不能只留一个下拉选项。

### 3.2 保存操作是否立即同步到 Kong — **Confirmed：会立即同步**

| 操作 | 行为 | 位置 |
|------|------|------|
| 创建/更新服务 | 先写平台库，再 `pushService`；失败回滚平台行 | `gateway_service.go` `CreateService` / `UpdateService` |
| 路由、插件、限流 | 同样 live-sync | `CreateRoute` / `UpdateRoute` / `CreatePlugin` / 配额接口 |
| MCP Server 创建/更新 | 先写库，再 `pushServer`（Kong Service / Route / 认证 / 限流 / request-transformer） | `mcp_service.go` `CreateServer` / `UpdateServer` |
| MCP Tool 创建/更新 | 只写平台库；Runtime 读库，不经过 Kong 对象 | `CreateTool` / `UpdateTool` |
| 凭证签发/轮换/吊销 | 立即写 Kong Consumer 与 key-auth / jwt | `credential_service.go` |
| 「保存版本快照」 | 捕获**当前已生效**配置，不再向 Kong 发布一套新配置 | `config_service.go` `Publish`（`previous == nil` 时不 `Replace`）；`ConfigVersions.jsx` |
| 回滚 | 按快照重写平台库并 `Reconcile` 到 Kong | `config_service.go` `Rollback` |
| 环境 API | 三个环境都返回 `live_sync: true` | `product_handler.go` `ListEnvironments` |
| 控制台文案 | 服务页、向导、prod 横幅、MCP 保存成功提示均写明立即同步 | `Services.jsx`、`Guide.jsx`、`Layout.jsx`、`McpGateway.jsx` |

`docs/02-config-management.md` 中文版已写明「保存即生效、快照用于对比和回滚」。英文 companion `docs/02-config-management.md.en` 仍描述 Draft → Publish，与实现不符，列入文档债。

配置快照 `model.Snapshot` 只含 Services / Routes / Plugins，**不含 MCP Server / Tool**。环境同步同样不搬 MCP。这是已核实缺口，不是评审原文逐条写出的，但会挡住「MCP 发布历史」和跨环境提升。

---

## 4. 评审条目核对表

### 4.1 总体与信息架构

| ID | 评审主张 | 结论 | 证据 |
|----|----------|------|------|
| V-01 | 已有多租户、多环境、Service/Route/Plugin、API Key/JWT、配额限流、快照回滚、环境同步、审计告警 | Confirmed | 迁移 `001`–`005`；对应页面与 handler |
| V-02 | 已有 REST 转 MCP、外部 MCP 代理、Tools 管理与在线调试 | Confirmed | `mcp_service.go`、`mcp_runtime.go`、`McpGateway.jsx` |
| V-03 | 领域模型、用户心智、配置生命周期尚未统一 | Confirmed | 导航按 Kong 对象分组；保存即生效与快照并存 |
| V-04 | 当前导航为概览 / 接入管理 / 访问控制 / 发布与变更 / 可观测与审计 / 组织与权限 | Confirmed | `Layout.jsx` `menuFor` |
| V-05 | 用户不确定从接入向导、服务与路由还是全部路由开始 | Confirmed | `/guide` 在顶栏；`/services` 与 `/routes` 并列 |
| V-06 | Service、Route 既有独立列表也在详情出现 | Confirmed | `/services`、`/routes`、`/services/:id` |
| V-07 | 插件是独立菜单，配置场景却围绕具体资源 | Partially true | 独立页 `Plugins.jsx` 可挂到服务或路由；服务详情插件页签只读，不能在详情里新建插件 |
| V-08 | 在线调试既是独立入口也出现在资源详情 | Confirmed | `/debug` 与 `ServiceDetail.jsx`「在线测试」；MCP 调试在抽屉且仅 rest_adapter |
| V-09 | MCP 与 API 并列接入，但治理能力未复用成统一任务流 | Confirmed | MCP 在「接入管理」下；凭证/配额/版本页不出现 MCP |
| V-10 | 凭证、配额与具体 API / 应用 / MCP 客户端的关联弱 | Confirmed | 凭证按租户签发，默认一个 Kong Consumer；无 App / Subscription / MCP Consumer |

### 4.2 API 领域模型

| ID | 评审主张 | 结论 | 证据 |
|----|----------|------|------|
| V-11 | Service / Route 是当前主业务抽象 | Confirmed | 无 API Catalog 表或页面 |
| V-12 | 需要 API Catalog / Definition / Version / OpenAPI / Gateway Mapping | Confirmed（缺口） | 仅有 OpenAPI **路由导入**到已有服务：`routes/import` |
| V-13 | 接入向导应按「创建 API → 定义 → 后端 → 入口 → 策略 → 测试 → 发布 → 交付」 | Partially true | `Guide.jsx` 四步：服务 → 路由 → 认证限流 → 验证；无 Catalog、无草稿发布、交付停在路径与凭证 |
| V-14 | API 详情应含定义、策略、发布历史、流量、订阅 | Partially true | 服务详情仅路由 / 插件 / 限流配额 / 在线测试 |
| V-15 | 底层 Service / Route 页可保留为高级入口 | Already addressed（作为现状） | 页面已存在；缺的是上层 Catalog，不是删除这些页 |

### 4.3 MCP 领域模型与协议

| ID | 评审主张 | 结论 | 证据 |
|----|----------|------|------|
| V-16 | MCP Server 同时承担模式、传输、上游、路径、认证、限流 | Confirmed | `mcp_servers` 单表；表单同一 Modal |
| V-17 | 应区分 Upstream、Gateway Server、Tool、Resource、Prompt、Policy、Consumer、Deployment | Confirmed（缺口） | 仅 `mcp_servers` + `mcp_tools` |
| V-18 | UI 提供 SSE，Runtime GET 未启用 | Confirmed | 见 §3.1 |
| V-19 | Streamable HTTP / JSON-RPC POST / Tools 需按 Runtime 核实 | Partially true | rest_adapter：POST JSON-RPC 可用；GET SSE 明确 405；initialize 只声明 `tools`；proxy 模式依赖上游，平台不探测协议 |
| V-20 | Resources / Prompts | Confirmed（未实现） | Runtime `dispatch` 无对应 method；UI 无入口 |
| V-21 | MCP 详情页工作区 | Partially true | 列表 + Tools 抽屉 + 调试抽屉 + 客户端配置 Modal；无 `/mcp/:id` |
| V-22 | 接入流程含连接测试、能力发现、Tool 级授权、发布 | Confirmed（缺口） | 无连接测试；proxy 模式无 Tools 发现；无 Tool ACL；保存即推 Kong |

协议能力矩阵（当前真实状态）：

| 能力 | UI 声明 | 后端实现 | 发布前校验 |
|------|---------|----------|------------|
| Streamable HTTP | 有选项，默认值 | rest_adapter：POST JSON-RPC；GET 405；无 DELETE | 无协议能力校验 |
| SSE | 有选项 | Runtime 明确未启用；`Transport` 不参与 Kong 下发 | 无 |
| JSON-RPC POST | 客户端配置给出 URL | `MCPRuntimePOST` + secret | 仅 rest_adapter 需要 runtime secret |
| Tools List / Call | rest_adapter 有调试 | Runtime 与 `POST /mcp/servers/:id/test` | 测试拒绝非 rest_adapter |
| Resources / Prompts | 无 | 未实现 | 无 |
| initialize | 调试 UI 未提供 | Runtime 已实现，capabilities 仅 `tools` | 无 |

### 4.4 配置生命周期

| ID | 评审主张 | 结论 | 证据 |
|----|----------|------|------|
| V-23 | 保存仍直接同步 Kong，与快照/回滚形成两套模型 | Confirmed | 见 §3.2 |
| V-24 | 生产环境改超时后点保存会立刻影响流量 | Confirmed | prod 横幅写明保存立即作用到 Kong；无 prod 草稿闸门 |
| V-25 | 已有 Diff 预览、回滚预览、环境同步预览、decK dry-run | Already addressed | `PreviewPublish` / `PreviewRollback` / `PreviewSync` / import dry-run |
| V-26 | Desired / Observed / Revision / Deployment / Reconciliation / Drift | Partially true | 平台库是事实上的 desired；`Reconcile` 只在回滚时把快照推回 Kong；无 Observed 读回、无 Drift、无 Deployment 任务表。`config_versions` 接近 Revision，但「publish」实际是快照 |
| V-27 | 回滚应指向历史成功发布 | Partially true | 可回滚到历史快照并再同步 Kong；快照记录的是当时 live 状态，不是独立发布产物 |
| V-28 | 开发环境可快速应用，但须与生产发布模型区分 | Confirmed（缺口） | 三角色环境一律 `live_sync: true` |

### 4.5 插件与策略

| ID | 评审主张 | 结论 | 证据 |
|----|----------|------|------|
| V-29 | 独立插件页必要，但日常应在资源上配置 | Partially true | 插件页可绑定服务/路由；详情页不能添加插件 |
| V-30 | 作用域至少 Global / Service / Route / Consumer | Partially true | 实现只允许 Service 或 Route：`plugin must target a service or route`。凭证路径会 `EnsureTenantPlugins` 挂认证插件 |
| V-31 | 结构化表单覆盖常见插件 | Already addressed | `PluginFields.jsx`：rate-limiting、key-auth、jwt、cors、ip-restriction、request-transformer |
| V-32 | Effective Policies 视图 | Confirmed（缺口） | 无继承/覆盖/最终生效预览 |
| V-33 | OAuth | Confirmed（缺口） | 认证仅 key-auth / jwt / none |

### 4.6 基础设施、可观测、文档

| ID | 评审主张 | 结论 | 证据 |
|----|----------|------|------|
| V-34 | 需要 Gateway Cluster / Control Plane / Data Plane 建模 | Partially true | `kong_clusters` 表存在，启动只 seed `default`；Kong Client 使用配置里的单一 `KONG_ADMIN_URL`；控制台无集群页。`/readyz` 探测 Postgres / Redis / Kong |
| V-35 | Upstream / Target 作为一等对象 | Confirmed（缺口） | Service 直接存 host/port/path；Kong Client 无 Upstreams/Targets/Certificates/SNIs |
| V-36 | Tenant、Environment、Cluster 必须分层 | Partially true | 租户与环境（dev/staging/prod 全局枚举）已分开；环境不是租户子资源；集群未进入产品模型 |
| V-37 | API 与 MCP 运营视角需统一 | Partially true | 仪表盘有 7 日用量、按服务/路由下钻、告警；用量来自 Kong 路由日志写入 `usage_stats`。无 MCP 调用分析、无请求日志检索、无追踪 |
| V-38 | 用量只在 Redis 保留 48h | Partially true / 部分过时 | Redis 计数仍 48h TTL；仪表盘读 Postgres `usage_stats`，日汇总已落库 |
| V-39 | 文档描述了草稿发布 | Partially true | 中文 `docs/02` 已改成 live-sync 说明；英文 `docs/02.en` 仍写 Draft/Publish。`docs/07` 仍写 TypeScript/Zustand，与当前 JSX 控制台不符。`docs/` 无 MCP 专章 |

### 4.7 评审未单列、但核对中确认的缺口

| ID | 缺口 | 结论 | 证据 |
|----|------|------|------|
| V-40 | MCP 不在配置快照与环境同步范围内 | Confirmed | `model.Snapshot`；`sync.go` 无 MCP |
| V-41 | `transport=sse` 可通过保存并显示在列表 | Confirmed | 列表渲染 `SSE` |
| V-42 | MCP 保存在 prod 同样立即生效 | Confirmed | `CreateServer` → `pushServer`；删除确认写「立即作用到 Kong」 |
| V-43 | 无集群管理 API | Confirmed | `main.go` 无 `/clusters` |
| V-44 | 英文配置文档与实现不一致 | Confirmed | `docs/02-config-management.md.en` §2–§4 |

---

## 5. 领域模型决策（后续任务依赖）

在不大重写的前提下，采用「上层业务对象 + 底层 Kong 映射」：

```text
Tenant
  ├── Environment (dev | staging | prod)     # 先保持全局三环境；后续可变成租户可启用集合
  ├── API Catalog
  │     └── API Definition / Version
  │           └── Gateway Mapping → Service / Route / Policy
  ├── MCP Catalog
  │     ├── MCP Upstream                    # 后端真实 MCP 或 rest_adapter 运行时
  │     └── MCP Gateway Server              # 对外入口：路径、认证、限流、协议
  │           └── MCP Tool (+ 日后 Resource / Prompt)
  ├── Consumer / App                        # Phase 3；先从现有租户级 Credential 演进
  └── Credential

Gateway Cluster                             # 先完整管理 default 单集群
  ├── Admin URL / 认证
  └── Data Plane 健康（readyz 已有 Kong 探测）
```

约定：

1. **API Catalog ≠ Kong Service。** Catalog 是业务目录；Service 描述上游连接；Route 描述匹配。一个 Definition 可映射多条 Route。
2. **MCP Upstream ≠ MCP Gateway Server。** 现有 `mcp_servers` 行先视为 Gateway Server；`upstream_url` / rest_adapter 运行时地址抽成 Upstream。proxy 与 rest_adapter 仍是接入模式，不是两个产品。
3. **Tool 属于 Gateway Server。** 继续用现有 `mcp_tools`；补来源、启用状态已有字段。聚合多上游放到 Phase 3。
4. **Policy 先不新建引擎。** Phase 1 把现有 Plugin 下沉到 API/MCP 详情；Phase 3 再做 Effective Policies。Kong 作用域以当前实现为准：先 Service / Route，Global / Consumer 单独立项。
5. **Credential 继续租户级。** App / Subscription / MCP Consumer 在 Phase 3 引入，不在 Phase 1 拆凭证模型。
6. **Cluster 先单集群做完。** 所有发布任务带 `cluster_id`，默认 `default`。多集群调度不进 Phase 1。
7. **Kong 原生页保留。** `/services`、`/routes`、`/plugins` 降为高级/运维入口，不删除。

---

## 6. 导航决策

Phase 1 把一级导航改成业务域，旧路径做重定向，避免书签失效。

```text
工作台          /                     现仪表盘；后续加待发布与 MCP 摘要
API 管理        /apis                 Catalog（Phase 3 完整；Phase 1 可先用服务列表过渡）
                /services /routes     高级：Kong Service / Route
                /guide                API 接入向导
MCP 管理        /mcp  /mcp/:id        Gateway Server 列表与详情
流量治理        /credentials /quotas /plugins
发布中心        /versions             快照 → 日后 Revision / Deployment
可观测性        /alerts /audit        日后 API/MCP Analytics
平台管理        /tenants              日后 /clusters /environments
```

原则：

- 一级表达业务域，二级表达该域任务。
- 高频操作进详情页。
- 发布、观测、身份、集群对 API 与 MCP 共用。
- 接入向导留在 API 管理，同时保留顶栏入口。
- 在线调试：资源详情内为默认上下文；`/debug` 留作高级入口。

完整七组信息架构以评审第 7 节为目标态。Phase 1 只改导航壳、重定向和详情工作区，不一次做完 Catalog / Portal / 多集群页。

---

## 7. 生命周期决策

当前唯一真实模型是 **live-sync**。在 Phase 2 落地前：

- 文案、环境 API、英文文档必须继续承认「保存即生效」。
- 「保存版本快照」不得被说成发布。
- prod 保存仍立即生效；Phase 1 不假装已有审批。

Phase 2 目标模型：

```text
Draft → Validate → Diff → Approve(按环境策略) → Deploy → Verify → Succeeded/Failed
                                                              ↘ Rollback 到历史成功 Revision
```

| 概念 | 含义 | 与现状关系 |
|------|------|------------|
| Desired State | 平台希望 Kong 达到的配置 | 今日平台库行；Phase 2 把「已保存」和「已部署」分开 |
| Observed State | 从 Kong Admin 读回的实际配置 | 今日仅按 ID Get 单对象做所有权检查 |
| Revision | 不可变配置版本 | 从 `config_versions` 演进；纳入 MCP |
| Deployment | 把某 Revision 部署到 Cluster + Environment 的一次任务 | 新建；含状态、日志、重试 |
| Reconcile | 将目标 Revision 推到 Kong | 复用现有 `push*` / `Reconcile`，改为由 Deployment 调用 |
| Drift | 平台外修改 Kong | 新增读回对比 |

过渡策略（禁止大爆炸切换）：

1. 先做集群模型、Revision 不可变、Deployment 记录，**dev 仍可 live-sync**。
2. prod（以及可配置的 staging）改为保存草稿，发布走 Deployment。
3. 开发环境提供明确标注的快速应用，默认关闭于 prod。
4. 回滚指向历史 **成功 Deployment** 的 Revision。
5. 凭证轮换等安全操作可保持立即生效，但必须在发布模型里单独标明，避免和路由配置混为一谈。

`agents.md` 现行约定「先写平台库再推 Kong，失败回滚平台库」在 live-sync 阶段继续有效。切到 Draft 后，推 Kong 只发生在 Deploy。

---

## 8. 任务分解原则

- 稳定 ID：`PR1-xx` / `PR2-xx` / `PR3-xx`，文档债用 `PRD-xx`。
- 一条任务对应一个可评审 PR 切片。
- 依赖写在 `task.md`。
- 已完成能力不重开任务，只在核对表标记 Already addressed。
- 实现顺序：先协议诚实与导航/详情，再控制面发布，再生态。单集群先做完。

推荐实现顺序见 `task.md` 该节末尾。
