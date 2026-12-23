# 安全与凭证管理详细设计

## 1. 目标

- 管理平台自身安全：登录、权限、会话
- 数据面安全：统一鉴权、凭证管理
- 凭证全生命周期：签发、绑定、吊销、轮换、过期

## 2. 管理平台安全

### 2.1 认证
- 用户名密码 + 验证码
- SSO / OIDC（P1）
- MFA（P2）
- JWT 会话，短过期 + 刷新令牌

### 2.2 授权（RBAC）
- 角色：平台管理员、租户管理员、租户用户、开发者
- 权限点：资源 × 操作（如 route:create, tenant:read）
- 接口级权限校验中间件

### 2.3 传输与存储
- 全站 HTTPS
- 密码 bcrypt 哈希
- 敏感配置（数据库密码、JWT 密钥）环境变量或密钥管理服务注入
- CORS 使用 `CORS_ALLOWED_ORIGINS` 白名单，拒绝未列出的 Origin，并返回 `Vary: Origin`
- Kong Admin API 客户端支持 Bearer Token、Basic Auth 和自定义 API Key 头；凭证不会写入错误信息或审计日志

## 3. 数据面凭证

### 3.1 支持的凭证类型
| 类型 | 适用场景 | Kong 插件 |
|------|----------|----------|
| API Key | 服务间调用、简单集成 | key-auth |
| JWT | 用户级鉴权 | jwt |
| OAuth2 | 第三方授权 | oauth2 |
| 自定义 Token | 对接现有体系 | 自定义插件 |

### 3.2 凭证数据模型
- id, tenant_id, type, name
- key_value（加密存储）、key_hash（检索用）
- associated_entity（绑定的 consumer/user）
- scopes（权限范围）
- expires_at, status（active/revoked）
- created_by, created_at, last_used_at

### 3.3 生命周期
```
申请 → 签发 → 使用 → 轮换/吊销 → 过期清理
```
- 签发：选择应用后由平台生成密钥，并写入该应用的 Kong Consumer 与 key-auth/jwt 凭证。未指定应用时使用租户默认应用。默认应用沿用 `{tenant}--consumer--default`，新建应用使用 `{tenant}--app--{slug}`。
- 订阅：应用可被授权访问某个 API 的映射路由。没有有效订阅时，key-auth / jwt 仍是租户级放行。出现有效订阅后，映射路由挂上 Kong OSS `acl` 插件，只允许已订阅应用的 Consumer。prod 中尚未 Deploy 的路由会先把 ACL 插件记为期望配置，Deploy 后再推到 Kong。
- 吊销：标记 revoked + 调用 Kong 删除，立即生效
- 轮换：生成新密钥，旧密钥保留宽限期（如 24h）后失效
- 过期：定时任务清理过期凭证

## 4. 请求透传

鉴权通过后，Kong 通过 **request-transformer** 插件注入：
- `X-User-ID`
- `X-Tenant-ID`
- `X-Consumer-Custom-ID`
后端服务信任这些 Header（可配置是否允许客户端伪造，默认拒绝）

## 5. 安全基线

- 管理平台 Admin API 不直接暴露公网，仅内网访问
- Kong Admin API 与 Proxy 端口分离，Admin 仅内网
- 所有密钥操作写审计日志
- 凭证查看权限最小化（仅签发人 + 租户管理员）
