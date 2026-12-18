# 多租户详细设计

## 1. 目标

- 管理平台支持多租户，数据与配置完全隔离
- 每个租户拥有独立的网关配置空间
- 租户管理员可自助管理本租户资源
- 平台管理员可跨租户管控

## 2. 租户模型

### 2.1 租户（Tenant）
- id, name, code（唯一标识）
- status（active/suspended/trial）
- plan（套餐：基础版/专业版/企业版）
- quota（路由数上限、QPS 上限、插件数上限）
- created_at, expires_at

### 2.2 租户用户（TenantUser）
- user_id, tenant_id, role（tenant_admin/tenant_user）
- 一个用户可属于多个租户

## 3. 隔离策略

| 层级 | 隔离方式 |
|------|----------|
| 数据层 | 所有业务表带 tenant_id，查询强制过滤 |
| 配置层 | 每个租户的 Service/Route/Plugin 独立命名空间 |
| 运行时 | Kong 侧通过路由标签或独立 workspace 区分（OSS 无 workspace，用命名前缀） |
| 凭证层 | API Key / JWT 密钥按租户隔离签发 |

## 4. 请求识别

三种方式（可组合）：
1. **域名**：`tenantA.gateway.example.com`
2. **路径前缀**：`/t/tenantA/api/...`
3. **Header**：`X-Tenant-ID: tenantA`

推荐：域名 + Header 双模式，域名用于浏览器访问，Header 用于服务间调用。

管理 API 在认证之后由租户中间件解析并校验租户上下文：
- `tenant_admin` / `tenant_user` 只能使用 JWT 中的本租户，伪造的 `X-Tenant-ID`、query `tenant_id` 或租户路径会被拒绝
- `platform_admin` 通过 `X-Tenant-ID` 或 `tenant_id` 选择租户；二者不一致时拒绝
- 写操作必须带已校验的租户上下文，handler 只读取中间件写入的 active tenant，不再信任请求体里的租户覆盖

## 5. 配额与限流

- 租户级 QPS 上限（Kong rate-limiting 插件 + 平台配额校验）
- 资源数量上限（路由、插件、凭证）
- 超限策略：拒绝创建 / 告警 / 自动扩容申请

## 6. 权限模型

| 角色 | 权限 |
|------|------|
| 平台管理员 | 全部租户、用户、套餐、集群管理 |
| 租户管理员 | 本租户的配置、用户、密钥、用量查看 |
| 租户用户 | 本租户的只读 + 有限配置权限 |
| 开发者 | 仅开发者门户：文档、申请 Key、查看自己的调用量 |

## 7. 租户生命周期

```
开通（试用/付费）→ 配置 → 使用 → 配额调整 → 停用/删除
```
- 停用：配置保留但流量拒绝
- 删除：软删除 + 数据保留期（如 30 天）后物理清理

## 8. Kong 侧实现细节

- OSS 版无 workspace，用 **路由命名前缀** 区分租户：`{tenant_code}-service-xxx`
- 或每个租户独立 Kong 实例（适合大客户，P2）
- 插件配置中注入 tenant_id 标签，便于监控聚合
