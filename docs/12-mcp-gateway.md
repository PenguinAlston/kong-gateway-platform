# MCP 网关协议与能力

本文描述当前运行时真实支持的 MCP 传输与方法。控制台、保存校验和文档都以服务端能力矩阵为准，不把未实现的选项写成已支持。

## 1. 能力矩阵

已登录用户可读取：

```http
GET /api/v1/mcp/capabilities
```

响应按模式给出 `streamable_http`、`sse`、`jsonrpc_post`、`initialize`、`tools`、`resources`、`prompts`。每项包含：

- `status`：`supported` / `unsupported` / `depends_on_upstream`
- `supported`：仅当平台运行时自己实现该能力时为 `true`
- `probed`：平台是否探测过上游
- `detail`：英文说明，供 API 调用方使用

保存 MCP Server 时复用同一矩阵：`allowed_transports` 之外的组合会被拒绝。

## 2. rest_adapter

平台内置运行时把 REST 路由映射为 MCP Tools。

| 能力 | 当前状态 |
|------|----------|
| Streamable HTTP | 默认支持 POST JSON-RPC。`MCP_SSE_ENABLED=false` 时 `GET /mcp/runtime/:server_id` 返回 **405**，`Allow: POST`。开启后 GET 打开 SSE 流 |
| SSE | 默认 **未支持**，不能保存 `transport=sse`。`MCP_SSE_ENABLED=true` 时矩阵标为 supported，可保存该传输 |
| JSON-RPC POST | 支持。Kong 注入 `X-MCP-Runtime-Secret` 后转发到运行时 |
| initialize | 支持，capabilities 声明 `tools`、`resources`、`prompts`。SSE 开启时响应带 `Mcp-Session-Id` |
| tools | 支持 `tools/list` 与 `tools/call` |
| resources / prompts | 支持 `resources/list`、`resources/read`、`resources/templates/list`、`prompts/list`、`prompts/get` |
| DELETE 会话结束 | 默认返回 405。SSE 开启后 `DELETE /mcp/runtime/:server_id` 结束会话 |

`MCP_SSE_ENABLED` 默认 `false`，能力矩阵、保存校验和控制台选项与运行时一致。关闭时 rest_adapter GET 仍返回 405，消息为 `GET SSE stream is not enabled on this runtime; send JSON-RPC with POST`。开启后：

- Kong 路由继续允许 `GET` / `POST` / `DELETE`。
- GET / DELETE 与 POST 一样要求 Kong 注入的 `X-MCP-Runtime-Secret`。直接访问后端会被拒绝。
- GET 返回 `text/event-stream`，发送 heartbeat；`transport=sse` 时额外发送 `endpoint` 事件，地址为该 Server 的网关路径。
- 会话保存在 Redis 中，空闲 30 分钟后过期。多副本共享同一会话；测试环境没有 Redis 时回退到进程内存。
- 聚合后的 `proxy` Gateway Server 走平台运行时，因此开启 SSE 后也可 GET/DELETE；平台不把上游 SSE 再复用到这条流上。

客户端默认仍可只用 Streamable HTTP 的 POST JSON-RPC。

## 3. proxy

`proxy` 模式把 Kong Service 指向上游 MCP URL。平台运行时不处理这些请求。

- Kong 路由转发 `GET`、`POST`、`DELETE`。
- 平台不实现 Streamable HTTP 或 SSE，也不探测上游是否支持这些协议。
- 能力矩阵把 proxy 的各项标为 `depends_on_upstream`，`probed=false`。
- 允许保存 `transport=streamable_http` 或 `transport=sse`，该字段只作为客户端提示，不改变 Kong 插件或转发方法。
- 已认证的连接测试 `POST /api/v1/mcp/servers/:id/test` 只访问该 Gateway Server 已存储的 Upstream URL，复用与在线调试相同的 SSRF 防护（禁用环境代理、只拨号已校验解析地址、重定向不得离开该上游源）。结果返回状态码、耗时和错误。该测试不探测 Streamable HTTP / SSE 等协议能力，能力矩阵仍为 `depends_on_upstream` 且 `probed=false`。
- `rest_adapter` 继续使用运行时 `tools/list` / `tools/call` 测试，不走上游连接测试。

## 4. 控制台

MCP 网关列表、`/mcp/new` 接入向导与 `/mcp/:id` 详情页读取 `/mcp/capabilities`：

- `rest_adapter` 的传输选项读取能力矩阵。SSE 关闭时只提供 Streamable HTTP，并说明 POST JSON-RPC 与 GET 405；开启后出现 SSE 选项，并说明 GET 流与 DELETE 会话。
- `proxy` 可保留 SSE 选项，但文案写明取决于上游、平台未探测。
- 新建走分步向导：模式 → 连接 → 认证/限流 → 保存。`proxy` 必须填写上游 URL；`rest_adapter` 跳过外部地址。`dev` / `staging` 保存后立即生效；`prod` 保存只写期望配置，需发布后才会生效。随后打开 `/mcp/:id` 的客户端配置。
- 列表链接到详情。详情同时展示 MCP Gateway Server（路径、认证、限流、协议）和 MCP Upstream（连接地址）。仅当能力矩阵 `tools.supported=true` 时展示 Tools 与在线调试。仅当 `resources.supported=true` / `prompts.supported=true` 时展示 Resources 与 Prompts。
- 代理模式在 `/mcp/:id` 提供「测试上游连接」。`tenant_user` 对该写类测试返回 403。
- MCP 在线调试留在详情页，与 API 调试共用租户/环境上下文和结果布局。未选择租户，或 Server 环境与顶栏环境不一致时不能发送。
- 在线调试仍只覆盖平台运行时已实现的 `tools/list` 与 `tools/call`。Resources 与 Prompts 通过详情页签管理，运行时方法已实现。
- 认证和每分钟限流在详情页策略页签编辑；插件中心只做发现与高级管理。

连接数据存放在 `mcp_upstreams`，Gateway Server 通过 `upstream_id` 引用。现有 `mcp_servers.upstream_url` 在一个发布周期内继续读写，创建/更新接口保持兼容。Kong 下发使用解析后的 Upstream URL。新配置快照、Diff、回滚和环境同步覆盖 MCP Gateway Server、Upstream 和 Tool。没有 MCP 段的旧快照回滚时不改动当前 MCP 资源。

## 5. MCP Consumer 与 Tool 授权

MCP 客户端是具名身份，记录在 `mcp_consumers`。每个 Consumer 绑定一个 `consumer_apps` 应用；未指定 `app_id` 时自动创建 `mcp-{slug}` 应用。API key / JWT 仍走现有签发接口，也可 `POST /api/v1/mcp/consumers/:id/credentials`。

- `GET/POST /api/v1/mcp/consumers`、`GET/PUT/DELETE /api/v1/mcp/consumers/:id`
- `GET /api/v1/mcp/servers/:id/client-config?consumer_id=` 返回引用该 Consumer 的客户端配置
- `GET/PUT /api/v1/mcp/servers/:id/tool-auth` 读写 `tool_auth_mode`
- `GET/PUT /api/v1/mcp/consumers/:id/grants` 读写 Tool 授权

`tool_auth_mode` 的默认值是 **`allow`**，并在 API 中明确返回 `mode` 与 `default`：

- `allow`：未识别调用方、以及尚未配置授权的 Consumer，可以看到全部已启用 Tools。某个 Consumer 一旦有授权记录，就只能使用该子集。
- `deny`：默认拒绝。未识别调用方看不到 Tools；Consumer 只能调用已授权 Tools。

`rest_adapter` 运行时的 `tools/list` 与 `tools/call` 执行上述授权。被拒绝的 `tools/call` 写入审计 `mcp.tool.denied`。控制台在线调试是管理操作，不按 Consumer 授权过滤。`proxy` 模式把请求转到上游，平台运行时不过滤 Tools。授权与 `tool_auth_mode` 立即生效，不进入配置快照。回滚 MCP Server 时会保留仍能匹配的授权记录。

租户隔离与写权限保持不变：能力接口走已认证只读路由；创建/更新仍要求可写角色。

## 6. Resources 与 Prompts

`rest_adapter` 运行时在实现对应 JSON-RPC 方法之后，才把能力矩阵中的 `resources` / `prompts` 标为 `supported`。控制台读取该矩阵：未支持时隐藏入口。

- `GET/POST /api/v1/mcp/servers/:id/resources`、`PUT/DELETE /api/v1/mcp/servers/:id/resources/:resource_id`
- `GET/POST /api/v1/mcp/servers/:id/prompts`、`PUT/DELETE /api/v1/mcp/servers/:id/prompts/:prompt_id`

Resource 保存 URI、MIME 和文本内容。Prompt 保存参数列表和模板，`prompts/get` 用 `{{argument}}` 替换。这些对象只属于 `rest_adapter` Gateway Server，并进入配置快照。`proxy` 模式不由平台实现 Resources / Prompts。

## 7. 多上游聚合

一个 Gateway Server 可以通过 `mcp_server_upstreams` 附加多个同模式、同租户、同环境的 Upstream。每个绑定有唯一 `namespace`。

- `GET /api/v1/mcp/servers/:id/upstreams`
- `POST /api/v1/mcp/servers/:id/upstreams` 附加（可新建 URL，或引用尚未绑定的 Upstream）
- `DELETE /api/v1/mcp/servers/:id/upstreams/:binding_id` 移除附加源；主上游不能移除

附加第二个 Upstream 后：

- `rest_adapter` Tool 的对外名称变为 `{namespace}.{source_name}`。若发布名冲突，保存被拒绝。
- `proxy` 模式改为走平台运行时。`tools/list` 合并各源并加前缀；`tools/call` 按前缀路由到源 Upstream。
- 单上游 `proxy` 仍由 Kong 直接转发，行为与原来一致。

认证边界：客户端只向 Gateway Server 做 Kong `key-auth` / `jwt` / `none` 认证。聚合运行时访问源 Upstream 时只使用已存储的 Upstream URL，并复用 SSRF 防护。客户端 API key / JWT **不会**转发到源 Upstream。本切片不保存上游密钥。`rest_adapter` 的 Tool 授权仍按发布后的 Tool 名执行。聚合 `proxy` 发现的上游 Tools 也按发布名走同一套 Consumer 与 Tool grant：`allow` 且该 Consumer 没有 grant 时放行；`deny` 或已有 grant 时，只有平台登记了同名 Tool 且已授权才允许调用。

## 8. MCP 用量与请求日志

配置了 `USAGE_INGEST_URL` 后，MCP Gateway 路由会挂上 Kong `http-log`。ingest 用 Kong Route ID 识别 MCP Server，把调用计入 `mcp_usage_stats`，不与 REST `usage_stats` 混在一起。工作台展示近 7 日 MCP 序列和按 Server 的用量，并遵守现有租户隔离。

同一批事件写入 `request_logs`。控制台「请求日志」和 `GET /api/v1/request-logs` 可按租户、路由、状态和 Request ID 检索 API 与 MCP 请求。日志保留 **7 天**。入库前会脱敏密钥类请求头。

调用追踪：已校验的 `X-Request-ID` 会从 Kong 传到 MCP Runtime，并在 Runtime 调用 REST 路由时继续带上。在线调试结果展示该 ID。MCP 详情的「生效策略」页签只读列出路由插件、系统托管徽章和最终启用集合。
