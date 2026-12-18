# 策略、限流与配额详细设计

## 1. 目标

统一管理所有流量治理策略：
- 限流（Rate Limiting）
- 配额（Quota）
- 访问控制（IP 黑白名单）
- 请求/响应改写
- 熔断与降级（P1）

## 2. 策略模型

### 2.1 通用结构
- id, tenant_id, name, type
- scope（global/service/route/consumer）
- target_id（绑定的服务/路由/消费者）
- rules（JSON，策略具体参数）
- priority（冲突时优先级）
- enabled, created_at, updated_at

### 2.2 策略类型
| 类型 | 参数示例 | Kong 插件映射 |
|------|----------|---------------|
| rate_limit | window=60s, limit=100 | rate-limiting |
| quota | monthly_limit=10000 | 自定义（基于 Redis 计数） |
| ip_acl | whitelist=[...], blacklist=[...] | ip-restriction |
| request_transform | add_headers, remove_headers | request-transformer |
| response_transform | remove_fields | response-transformer |
| circuit_breaker | error_threshold, timeout | 自定义 |

## 3. 限流设计

### 3.1 限流维度
- 按 IP
- 按消费者（API Key / JWT 用户）
- 按租户
- 按路由/接口
- 组合维度（租户 + 接口）

### 3.2 限流算法
- 固定窗口（Kong 默认）
- 滑动窗口（自定义插件，更平滑）
- 令牌桶（高并发场景）

### 3.3 限流响应
- 默认 429 + Retry-After Header
- 可配置自定义响应体
- 超限日志记录

## 4. 配额设计

- 按月/按日重置的调用量上限
- 基于 Redis 原子计数
- 配额消耗可视化（开发者门户 + 管理后台）
- 超限策略：硬阻断 / 软告警 / 自动申请扩容

## 5. 策略冲突与优先级

- 同一资源多条策略时，按 priority 排序执行
- 平台级策略 > 租户级策略 > 路由级策略
- 冲突检测：发布前校验

## 6. 管理界面

- 策略列表（按类型/范围筛选）
- 可视化策略编辑器（表单 + JSON 高级模式）
- 策略生效预览（模拟请求查看命中策略）
