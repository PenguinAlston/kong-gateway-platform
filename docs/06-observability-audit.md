# 观测与审计详细设计

## 1. 目标

- 流量可观测：请求量、延迟、错误率
- 操作可审计：谁、何时、改了什么
- 问题可定位：日志关联、链路追踪
- 异常可告警：阈值触发通知

## 2. 监控指标

### 2.1 Kong 原生指标（Prometheus 插件）
- kong_http_requests_total（按 route/service/code 分组）
- kong_latency_ms（P50/P95/P99）
- kong_bandwidth_bytes

### 2.2 平台自建指标
- 租户级调用量（Redis 实时 + 时序库落盘）
- API Key 使用频率
- 配置变更频率
- 配额消耗进度

### 2.3 Grafana 仪表盘
- 全局概览（QPS、错误率、延迟）
- 租户维度仪表盘
- 单路由/单服务钻取

## 3. 审计日志

### 3.1 记录范围
- 配置变更（创建/修改/删除/发布/回滚）
- 凭证操作（签发/吊销/轮换）
- 权限变更（角色分配/回收）
- 租户生命周期（开通/停用）
- 登录与认证事件

### 3.2 审计字段
- operator_id, operator_name, tenant_id
- action, resource_type, resource_id
- before_snapshot, after_snapshot
- ip, user_agent, timestamp, result

### 3.3 存储与查询
- 独立审计表（append-only）
- 支持按时间/操作人/资源/动作筛选
- 长期留存策略（如 1 年，可配置）
- 导出合规报告（CSV/JSON）

## 4. 告警

### 4.1 告警规则
- 错误率 > 阈值（如 5%）持续 5 分钟
- P99 延迟 > 阈值
- 配额消耗 > 80%/100%
- Kong 实例宕机 / 健康检查失败
- 配置发布失败

### 4.2 通知渠道
- 邮件、钉钉/企微、Webhook（P1）
- 告警收敛与升级（P2）

## 5. 日志

- 访问日志：Kong http-log 插件 → `POST /api/v1/internal/usage`。REST 路由写入 `usage_stats`；MCP Gateway 路由写入 `mcp_usage_stats`。工作台分别展示近 7 日 REST 与 MCP 调用，以及按 MCP Server 的用量。
- 请求日志：同一 ingest 写入 `request_logs`。`GET /api/v1/request-logs` 可按租户、路由、状态和 `request_id` 分页检索。保留期为 **7 天**。存储的请求头会去掉 Authorization、API Key、Cookie 和运行时密钥。
- 平台日志：结构化 JSON，分级输出
- 日志关联：控制台与 MCP Runtime 传播已校验的 `X-Request-ID`。调试结果和请求日志展示该 ID；不安全的入站值会被丢弃并换成新的 UUID。
