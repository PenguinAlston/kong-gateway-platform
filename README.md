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

浏览器跨域来源由 `CORS_ALLOWED_ORIGINS` 白名单控制。Kong Admin API 如需认证，可设置 `KONG_ADMIN_TOKEN`、`KONG_ADMIN_USERNAME`/`KONG_ADMIN_PASSWORD` 或 `KONG_ADMIN_API_KEY`。生产环境设置 `APP_ENV=production`，并提供足够长且非默认的 `JWT_SECRET`、`ADMIN_PASSWORD`、`USAGE_INGEST_TOKEN`、`API_KEY_HASH_SECRET` 和 `MCP_RUNTIME_SECRET`；不要把 Kong Admin `8001` 发布到公网。服务、路由和插件保存后立即同步到 Kong；配置版本快照只用于对比和回滚。

MCP 网关把外部 MCP Server 或平台 REST API 注册为 Kong 路由。`rest_adapter` 模式由 Kong 注入 `X-MCP-Runtime-Secret` 后转发到后端 `POST /mcp/runtime/:server_id`；直接访问该运行时而不经过 Kong 会被拒绝。控制台在线调试走已认证的 `POST /api/v1/mcp/servers/:id/test`。

## 目录结构

```
├── backend/          # Go 管理后端
├── frontend/         # React 管理前端
├── docs/             # 架构与产品文档
└── docker-compose.yml
```
