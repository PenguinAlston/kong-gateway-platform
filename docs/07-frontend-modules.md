# 前端控制台模块划分

本文描述当前仓库里真实运行的控制台。页面使用 React JSX，状态保存在 `ConsoleContext`。

## 1. 技术选型

- React 18 + JSX + Vite
- Ant Design 5.x 与 `@ant-design/icons`
- React Router 6
- React Context：`frontend/src/context/ConsoleContext.jsx` 保存登录用户、角色、租户、环境和写权限
- Axios：全部请求走 `frontend/src/api/client.js`，注入 `Authorization` 与 `X-Tenant-ID`，401 时清理会话，超时 15 秒
- dayjs：凭证过期时间等日期选择
- 工作台用量趋势用页面内的柱状条渲染

开发服务器端口 `5173`，`/api/` 代理到后端 `8080`。生产构建命令是 `npm run build`。

## 2. 目录结构

```
frontend/src/
├── api/client.js              # 唯一 API 客户端
├── components/                # 布局、调试、MCP 面板、表格与确认组件
│   ├── Layout.jsx             # 侧栏 + 顶栏
│   ├── CommandPalette.jsx     # Ctrl/Cmd+K 快速跳转
│   ├── DebugPanel.jsx         # API 在线调试
│   ├── McpDebugPanel.jsx      # MCP 在线调试
│   ├── EffectivePoliciesPanel.jsx
│   ├── ServiceUpstreamPanel.jsx
│   ├── OpenAPIImportModal.jsx
│   ├── FormModal.jsx          # 视口内弹窗：标题和操作固定，内容区滚动
│   ├── FormDrawer.jsx         # 长文本与复杂配置侧栏
│   ├── FormGrid.jsx           # 相关字段两列排布
│   ├── AssistantDrawer.jsx    # 配置助手：查询、确认写入、记忆
│   └── PluginFields.jsx
├── context/ConsoleContext.jsx
├── hooks/                     # useConsoleLoad、useDebouncedValue
├── pages/                     # 每个路由对应一个 JSX 页面
├── utils/                     # 生命周期文案、MCP 能力、搜索、格式化
├── styles/console.css
├── App.jsx                    # 路由表
└── main.jsx
```

页面文件：`Login.jsx`、`Dashboard.jsx`、`Apis.jsx`、`ApiDetail.jsx`、`Portal.jsx`、`PortalDetail.jsx`、`Guide.jsx`、`Services.jsx`、`ServiceDetail.jsx`、`Upstreams.jsx`、`UpstreamCreate.jsx`、`UpstreamDetail.jsx`、`Routes.jsx`、`Debug.jsx`、`McpGateway.jsx`、`McpOnboard.jsx`、`McpServerDetail.jsx`、`McpConsumers.jsx`、`Apps.jsx`、`Credentials.jsx`、`Quotas.jsx`、`Plugins.jsx`、`ConfigVersions.jsx`、`Alerts.jsx`、`RequestLogs.jsx`、`AuditLogs.jsx`、`Tenants.jsx`、`Clusters.jsx`。

## 3. 导航与角色

侧栏按七个业务域分组：工作台、API 管理、MCP 管理、流量治理、发布中心、可观测性、平台管理。

| 分组 | 路由 |
|------|------|
| 工作台 | `/` |
| API 管理 | `/apis`、`/apis/:id`、`/portal`、`/portal/:id`、`/guide`、`/services`、`/services/:id`、`/upstreams`、`/upstreams/new`、`/upstreams/:id`、`/routes`、`/debug` |
| MCP 管理 | `/mcp`、`/mcp/new`、`/mcp/:id`、`/mcp/consumers` |
| 流量治理 | `/apps`、`/credentials`、`/quotas`、`/plugins` |
| 发布中心 | `/versions`（含 `#sync`、`#deck`、`#drift`） |
| 可观测性 | `/alerts`、`/request-logs`、`/audit` |
| 平台管理 | `/tenants`、`/clusters`（仅 `platform_admin`） |

角色：

- `platform_admin`：顶栏选择租户；未选租户时列表是跨租户只读视图，写操作被禁用。可管理默认网关集群，并可创建 Global 插件。
- `tenant_admin`：管理本租户资源。
- `tenant_user`：只读。看不到平台管理。创建、修改、删除、发布、回滚、同步、吊销和 MCP 调试返回拒绝。

顶栏还有环境切换 `dev | staging | prod`、接入向导、配置助手、告警角标、用户菜单和快速跳转。`prod` 有醒目警告。`dev` / `staging` 保存后立即生效。`prod` 保存只写期望配置，需到发布中心发布。凭证签发、轮换和吊销始终立即生效。

## 4. 保存语义

`frontend/src/utils/lifecycle.js` 按当前环境给出保存/删除提示：

- `dev`：保存后立即生效
- `staging`：保存后立即生效
- `prod`：保存只写入期望配置，需校验并发布后才会生效

删除服务前会展示级联的路由和插件数量。`prod` 下删除或回滚需要输入资源名确认。

## 5. 页面模块详情

### 5.1 登录 `/login`

用户名密码登录。成功后写入 token 与用户信息；租户用户同时写入 `tenant_id`。登录失败原因显示在表单内。未登录访问站内路径会带到 `/login`，登录后回到原来的安全相对路径。已登录访问 `/login` 会回到工作台或原来的安全相对路径。

### 5.2 工作台 `/`

- 接入入口：API 接入向导、API 列表、服务（高级）、MCP Server
- 当前环境保存状态（立即生效 / 期望配置）
- 租户、服务、路由、凭证计数
- 近 7 日 REST 调用与 MCP 调用分开展示
- 按服务、按路由、按 MCP Server 的用量
- 最近告警
- `platform_admin` 与 `tenant_admin` 可按日期范围导出用量 CSV（不含密钥）

### 5.3 API 列表 `/apis` 与 API 详情 `/apis/:id`

业务用户从 API 目录开始浏览。

- 列表：名称、标识、状态、当前版本；可新建、编辑、删除
- 详情页签：定义、版本、映射、生效策略、订阅、发布历史、流量
- 定义可保存元数据，并上传/下载 OpenAPI
- 映射指向已有服务和路由
- 订阅把应用授权到该 API 及可选路由集合。访问范围由 `access_policy` 决定：`tenant_open` 保持租户级 key-auth，`subscription_required` 才使用 Kong OSS ACL，创建订阅不会自动改变策略
- 发布历史读取修订与 Deployment；流量读取仪表盘用量。未映射时显示空状态

### 5.4 开发者门户 `/portal`、`/portal/:id`

已登录租户用户可查看只读文档。列表展示 API 说明。文档优先使用定义上的 OpenAPI，否则使用映射路由列表。页面用可复制代码块展示网关入口和 curl 示例，可按操作生成 curl，原始 OpenAPI 默认折叠。不提供匿名公开门户，也不显示密钥。

### 5.5 API 接入向导 `/guide`

步骤：API 名称 → 后端 → 对外路径 → 认证 → 测试。保存时创建 Service 与 Route，可选签发凭证，并尽量写入 API 目录映射。内置毕昇（BISHENG）预设。成功后链接到 API 详情、服务详情和在线调试。

### 5.6 服务（高级）`/services` 与服务详情 `/services/:id`

`/services` 管理 Kong Service：名称、协议、主机、端口、路径。列表可搜索，删除前展示级联影响。

`/services/:id` 是当前 API 映射的工作区，页签包括：

- 路由：创建、编辑、删除该服务下的路由
- 插件：挂到当前服务或该服务的路由；结构化表单覆盖 `rate-limiting`、`key-auth`、`jwt`、`cors`、`ip-restriction`、`request-transformer`，可切换高级 JSON
- 负载均衡：可选绑定 Kong Upstream / Target。绑定后 Service.host 使用 Upstream 名称。完整的节点、健康检查和超时配置在 `/upstreams/:id`
- 生效策略：只读列出服务与路由插件、系统托管徽章，并提示重复的 rate-limiting
- 限流配额
- 在线测试：与 `/debug` 共用 `DebugPanel`

### 5.7 Upstreams `/upstreams`

`/upstreams` 列出当前环境的 Upstream、关联 Service、算法、节点数和观测到的健康计数。未发布的草稿显示为未观测。

`/upstreams/new` 按基本信息、后端节点、健康检查与超时三步创建，最后预览将写入的 Kong Upstream、Targets、healthchecks 和 Service 超时。

`/upstreams/:id` 页签：

- Overview：算法、关联服务、同步状态、健康计数
- Targets：管理状态与健康状态分列。禁用节点会以权重 0 生效
- Load Balancing：只展示 Kong 3.9.5 OSS 实际支持的算法
- Health Checks：主动/被动检查配置，以及 Kong `GET /upstreams/{id}/health` 的观测结果
- Failover：连接/读/写超时和 retries，同步到关联 Service。非幂等重试不会显示为已由 Kong 执行
- Metrics：当前没有节点级指标来源时明确说明，不展示虚构数字

### 5.8 全部路由 `/routes`

跨服务的高级路由列表。显示服务名、路径 Tag、方法和 `strip_path`。支持「导入 OpenAPI」：选择服务，粘贴或上传 Swagger 2.0 / OpenAPI 3，预览新建 / 更新 / 无变化后勾选导入；超配额时预览标红并整体拒绝。导入可附到 API 定义。

### 5.9 在线调试 `/debug`

高级入口。请求只打到平台配置的 Kong 数据面代理，沿用顶栏租户与环境。未选择租户，或路径在当前租户与环境下匹配不到路由时不能发送。结果包含状态码、耗时、响应头、响应体预览、匹配路由、`X-Request-ID` 和可复制 curl。

### 5.10 插件中心 `/plugins`

用于发现和高级管理。日常策略在服务详情或 MCP 详情编辑。插件可挂到服务、路由、Consumer 或 Global。Global 仅 `platform_admin` 可创建，因为共享集群上的全局插件作用于所有租户和环境。系统托管插件有徽章，不能从本页删除。

### 5.11 应用 `/apps` 与凭证 `/credentials`

应用是凭证所属的调用方身份。默认应用承接迁移前的租户凭证，Kong Consumer 名为 `{tenant}--consumer--default`；新建应用使用 `{tenant}--app--{slug}`。

凭证页签发、轮换、吊销当前租户应用下的 API Key 或 JWT。签发时选择应用，可设置 `expires_at`。密钥明文只展示一次。轮换后旧密钥立即失效，操作需二次确认。凭证变更始终立即生效。

### 5.11 配额与限流 `/quotas`

查看租户路由数 / QPS 配额，并设置路由限流。

### 5.12 配置版本与回滚 `/versions`

发布中心页面顶部展示当前环境、审批状态和 Deploy；Deploy 不可用时写明原因。版本发布、漂移检测、环境同步和 decK 导入导出分页签展示，`#sync`、`#deck`、`#drift` 仍可深链。页面包含：

- 保存版本快照：记录当前服务、路由、插件、MCP 与 Upstream/Target，并创建供后续 Diff 使用的修订
- 校验与 Diff
- 发布：先校验，再生效，校验通过后记为成功。失败任务可重试
- prod 审批：策略开启时，Deploy 与 Reconcile 需要与编辑人不同的审批人
- 成功 Deployment 列表与回滚：只能回滚到成功 Deployment 的修订
- 漂移检测：只读对比最近成功修订与默认集群；未打平台标签的外来对象只报告
- Reconcile：显式创建 Deployment，重新应用最近成功修订
- 环境提升：预览后写入目标环境并创建 Deployment；可覆盖上游 Host/Port
- decK YAML 导出，以及导入前 dry-run 预览

### 5.13 告警 `/alerts`、请求日志 `/request-logs`、审计 `/audit`

- 告警：错误率与延迟阈值、Webhook、规则启用开关、历史页签
- 请求日志：按租户、路由、状态、类型（API / MCP）和 Request ID 检索。保留 7 天。Authorization、API Key、Cookie 和运行时密钥不入库
- 审计：按动作、资源类型和用户筛选，展示字段级 before/after，可导出 JSON 或 CSV

### 5.14 租户与用户 `/tenants`、网关集群 `/clusters`

- 平台管理员可创建租户（套餐、路由配额、QPS 配额、初始租户管理员）。租户管理员可为本租户添加用户。当前页面提供开通和列表，没有停用/删除流程
- `/clusters` 仅平台管理员可编辑默认 Gateway Cluster 的 Admin URL、认证和状态，并查看 Control Plane / Data Plane 健康。当前仍是单集群

## 6. MCP 管理

协议细节以 `docs/12-mcp-gateway.md` 和服务端 `GET /api/v1/mcp/capabilities` 为准。控制台读取该矩阵，不把未实现的传输写成已支持。

### 6.1 MCP 网关列表 `/mcp`

列出当前环境的 Gateway Server：名称、模式、传输、网关地址、认证、限流、状态。名称链接到详情。可写角色可编辑或删除。新建跳转到 `/mcp/new`。

`rest_adapter` 的传输选项读取能力矩阵。`MCP_SSE_ENABLED` 关闭时只提供 Streamable HTTP；若历史数据仍是 `sse`，列表显示「SSE（运行时未启用）」。开启后可选 SSE。`proxy` 可保留 SSE 作为客户端提示，文案写明取决于上游、平台未探测。

### 6.2 MCP 接入向导 `/mcp/new`

步骤：模式 → 连接 → 认证与限流 → 保存。传输选项读取能力矩阵。`proxy` 必须填写上游 URL；`rest_adapter` 跳过外部地址。保存后打开 `/mcp/:id?tab=client`。`rest_adapter` 随后可在详情中添加 Tools 并调试。

### 6.3 MCP Server 详情 `/mcp/:id`

页签：

- 概览：Gateway Server 字段与网关地址
- 上游：展示 MCP Upstream；可附加多个同模式 Upstream 并设置 namespace。`proxy` 提供「测试上游连接」，只访问已存储 URL
- Tools / Resources / Prompts：仅当能力矩阵对应项 `supported=true` 时显示。当前 `rest_adapter` 支持这三项；`proxy` 不由平台实现
- 策略：编辑认证、每分钟限流和 Tool 授权默认（`allow` / `deny`）
- 生效策略：只读
- 在线调试：仅当 `tools.supported=true`。覆盖 `tools/list` 与 `tools/call`。未选择租户，或 Server 环境与顶栏不一致时不能发送
- 客户端配置：可选择 MCP Consumer，复制 Cursor / BISHENG / Claude Desktop 片段

`rest_adapter` 的 Streamable HTTP 使用 POST JSON-RPC。`MCP_SSE_ENABLED` 默认关闭，此时内置运行时 `GET /mcp/runtime/:server_id` 返回 405。开启后 GET 打开 SSE 流，DELETE 结束会话，控制台按能力矩阵提供 SSE 选项。

### 6.4 MCP Consumer `/mcp/consumers`

MCP 客户端是具名身份，绑定一个应用。可签发 API Key 或 JWT，并按 Gateway Server 配置 Tool 授权子集。`rest_adapter` 运行时执行授权；默认 `allow`，`deny` 为显式拒绝。被拒绝的调用写入审计。

## 7. 交互规范

当前控制台实际遵循：

- 列表页：防抖搜索、加载骨架、空状态引导、失败可重试
- 写操作：`tenant_user` 与未选租户的平台管理员看不到或不能提交写按钮
- 危险操作：`DangerConfirm`；prod 删除/回滚需输入资源名
- 表单：失焦校验、提交 loading、关闭未保存表单时确认丢弃
- 弹窗：限制在视口内，标题和保存/取消固定，仅内容区滚动，打开后聚焦第一个输入框
- 短表单：相关字段两列排布；超时等高级项默认收起
- 长文本：OpenAPI、YAML、MCP Tool/Resource/Prompt 以及 MCP Server 编辑使用侧栏抽屉
- 长文本：省略号 + Tooltip
- 数字列：等宽数字
- 键盘：跳到主要内容、Ctrl/Cmd+K 快速跳转
- 配置助手：顶栏打开侧栏。查询立即执行，范围只含当前租户；写操作先出预览，确认后才调用现有保存/发布接口。密钥只展示一次。记忆按用户和租户保存，不能写入密钥
- 空状态：说明下一步，并在可写时提供创建入口
