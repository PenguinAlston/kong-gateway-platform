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
- Kong Admin API: http://localhost:8001

默认管理员账号: `admin` / `admin123`

## 目录结构

```
├── backend/          # Go 管理后端
├── frontend/         # React 管理前端
├── docs/             # 架构与产品文档
└── docker-compose.yml
```
