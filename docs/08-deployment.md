# 部署与技术选型详细设计

## 1. 技术选型

| 组件 | 选型 | 理由 |
|------|------|------|
| 管理后端 | Go（Gin）或 Java（Spring Boot） | 团队熟悉度优先，Go 更轻量适合网关周边 |
| 管理前端 | React + Ant Design | 生态成熟，企业后台开发效率高 |
| 平台数据库 | PostgreSQL 17 | 可靠、JSON 支持好、和 Kong 共用技术栈；Kong OSS 3.9 兼容 17，18+ 官方镜像数据目录不兼容当前 Compose 卷挂载 |
| Kong 数据库 | PostgreSQL 17（独立实例或同实例不同库） | Kong 官方推荐；需先执行 `kong migrations bootstrap` |
| 缓存 | Redis 8 | 配额计数、会话、限流辅助 |
| 监控 | Prometheus + Grafana | Kong 原生支持 |
| 日志 | Loki 或 ELK | 按团队现有栈 |
| 部署 | Docker Compose → K8s | 起步简单，后期迁移 |

## 2. Docker Compose 起步版

```yaml
version: '3.8'
services:
  kong-db:
    image: postgres:17.12-alpine
    environment:
      POSTGRES_DB: kong
      POSTGRES_USER: kong
      POSTGRES_PASSWORD: kong
    volumes: [kong-db-data:/var/lib/postgresql/data]

  kong-migrations:
    image: kong:3.9.5
    depends_on: [kong-db]
    command: kong migrations bootstrap
    environment:
      KONG_DATABASE: postgres
      KONG_PG_HOST: kong-db
      KONG_PG_USER: kong
      KONG_PG_PASSWORD: kong

  kong:
    image: kong:3.9.5
    depends_on: [kong-migrations]
    environment:
      KONG_DATABASE: postgres
      KONG_PG_HOST: kong-db
      KONG_PG_USER: kong
      KONG_PG_PASSWORD: kong
    ports: ['8000:8000', '8443:8443', '8001:8001']

  manager-db:
    image: postgres:17.12-alpine
    environment:
      POSTGRES_DB: gateway_manager
      POSTGRES_USER: manager
      POSTGRES_PASSWORD: manager
    volumes: [manager-db-data:/var/lib/postgresql/data]

  manager-backend:
    build: ./backend
    depends_on: [manager-db, kong, redis]
    ports: ['8080:8080']
    environment:
      DATABASE_URL: postgres://manager:manager@manager-db/gateway_manager
      KONG_ADMIN_URL: http://kong:8001
      REDIS_URL: redis://redis:6379
      CORS_ALLOWED_ORIGINS: http://localhost:5173
      # KONG_ADMIN_TOKEN / KONG_ADMIN_API_KEY 按生产 Kong Admin 认证配置

  manager-frontend:
    build: ./frontend
    ports: ['3000:80']

  redis:
    image: redis:8.12.2-alpine

volumes:
  kong-db-data:
  manager-db-data:
```

## 3. 后端项目结构（Go 示例）

```
backend/
├── cmd/server/main.go
├── internal/
│   ├── config/        # 配置加载
│   ├── model/         # 数据模型
│   ├── repository/    # 数据访问
│   ├── service/       # 业务逻辑
│   ├── handler/       # HTTP 接口
│   ├── kong/          # Kong Admin API 客户端
│   ├── middleware/    # 认证、权限、审计中间件
│   └── worker/        # 后台任务（配额重置、过期清理、漂移检测）
├── migrations/        # 数据库迁移
├── Dockerfile
└── go.mod
```

## 4. 数据库迁移

- 使用 golang-migrate 或 goose
- 迁移文件版本化管理
- CI 中自动执行

## 5. 环境规划

| 环境 | 用途 |
|------|------|
| dev | 开发调试 |
| staging | 预发验证 |
| prod | 生产 |

- 每套环境独立 docker-compose 或独立 K8s namespace
- 配置通过环境变量区分，禁止硬编码

## 6. CI/CD

- GitHub Actions：lint → test → build → push 镜像
- 部署：手动审批或自动（staging 自动，prod 审批）

## 7. 后续 K8s 迁移

- Kong Ingress Controller 或 Kong Gateway Operator
- 管理平台部署为 Deployment + Service
- 使用 Helm Chart 打包
