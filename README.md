# Kong Gateway Platform

基于 Kong OSS 的企业级 API 网关独立产品。

## 快速开始

```bash
cp backend/.env.example backend/.env
docker compose up -d
```

- 前端控制台: http://localhost:5173
- 后端 API: http://localhost:8080
- Kong 代理: http://localhost:8000
- Kong Admin API: http://127.0.0.1:8001（仅本机回环；Compose 内后端走 `http://kong:8001`）

默认管理员账号: `admin` / `admin123`（仅 `APP_ENV=development`）

浏览器跨域来源由 `CORS_ALLOWED_ORIGINS` 白名单控制。Kong Admin API 如需认证，可设置 `KONG_ADMIN_TOKEN`、`KONG_ADMIN_USERNAME`/`KONG_ADMIN_PASSWORD` 或 `KONG_ADMIN_API_KEY`。生产环境设置 `APP_ENV=production`，并提供足够长且非默认的 `JWT_SECRET`、`ADMIN_PASSWORD`、`USAGE_INGEST_TOKEN`、`API_KEY_HASH_SECRET` 和 `MCP_RUNTIME_SECRET`；不要把 Kong Admin `8001` 发布到公网。公网 Admin URL 必须配置 Admin 认证，或显式设置 `KONG_ADMIN_NETWORK_ISOLATED=true`。轮换运行时密钥时，把旧值放到 `MCP_RUNTIME_SECRET_PREVIOUS`，Kong 继续注入新的 `MCP_RUNTIME_SECRET`。`dev` / `staging` 保存后立即生效；`prod` 保存只写期望配置，发布校验后才生效。凭证变更仍立即生效。凭证属于应用（Consumer / App）。API 访问由 `access_policy` 决定：`tenant_open` 保持租户级 key-auth，`subscription_required` 才在映射路由上使用 Kong OSS ACL，`deny_all` 拒绝全部调用。创建订阅不会自动改变策略。配置版本快照用于对比和回滚。

Upstream 管理在 `/upstreams`：一个 Upstream 可挂多个 Target，Kong 3.9.5 负责加权轮询、主动健康检查和 Service 超时重试。健康状态在配置生效后才会显示；未发布的草稿不会显示为已生效。节点级流量指标在接入日志或 Prometheus 之前保持不可用。

MCP 网关把外部 MCP Server 或平台 REST API 注册为 Kong 路由。`rest_adapter` 模式由 Kong 注入 `X-MCP-Runtime-Secret` 后转发到独立进程 `mcp-runtime` 的 `POST /mcp/runtime/:server_id`；直接访问该运行时而不经过 Kong 会被拒绝。管理后端重启不影响这条数据面路径。`MCP_SSE_ENABLED` 默认关闭：运行时只接受 JSON-RPC POST，`GET /mcp/runtime/:server_id` 返回 405，因此 `rest_adapter` 不能保存 `transport=sse`。开启后 GET 打开 SSE 流，DELETE 结束会话，能力矩阵与控制台同步提供 SSE 选项；GET/DELETE 仍要求 Kong 注入的运行时密钥。`initialize` 声明 `tools`、`resources` 与 `prompts`。`proxy` 模式在只有一个 Upstream 时由 Kong 把 GET/POST/DELETE 转到上游；附加多个 Upstream 后改由平台运行时按 namespace 聚合 Tools。平台不实现上游协议；单上游 `proxy` 的 `transport=sse` 只作为客户端提示保存。连接数据存放在 MCP Upstream，Gateway Server 保留路径、认证、限流和协议。代理模式可在详情页对已存储的上游做连接测试。协议能力以 `GET /api/v1/mcp/capabilities` 为准。控制台测试走已认证的 `POST /api/v1/mcp/servers/:id/test`。详见 `docs/12-mcp-gateway.md`。

控制台顶栏提供配置助手。它通过 OpenAI 兼容接口调用模型，用平台工具查看当前租户的配置，写操作先预览再确认。会话和记忆存在平台库，密钥不会写入记忆。配置 `LLM_API_KEY`、`LLM_BASE_URL`、`LLM_MODEL` 后即可使用。详见 `docs/13-ai-assistant.md`。

## 目录结构

```
├── backend/          # Go 管理后端
├── frontend/         # React 管理前端
├── docs/             # 架构与产品文档
└── docker-compose.yml
```
