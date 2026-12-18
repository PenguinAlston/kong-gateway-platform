# 配置中心详细设计

## 1. 目标

管理平台的配置中心负责：
- 所有网关配置（服务、路由、插件、凭证、策略）的统一存储与版本管理
- 支持草稿编辑、发布、回滚
- 对接 Kong Admin API 完成实际下发
- 支持多环境隔离与配置同步

## 2. 核心概念

| 概念 | 说明 |
|------|------|
| 草稿（Draft） | 用户在页面编辑的未生效配置 |
| 版本（Version） | 草稿确认后生成的快照，带版本号 |
| 发布（Publish） | 将版本下发到目标 Kong 集群生效 |
| 回滚（Rollback） | 恢复到历史版本并重新发布 |

## 3. 数据模型

### 3.1 config_draft（草稿表）
- id, tenant_id, env_id
- resource_type（service/route/plugin/credential/policy）
- resource_id
- content（JSON，配置内容）
- created_by, updated_by, created_at, updated_at

### 3.2 config_version（版本表）
- id, tenant_id, env_id
- version_no（如 v1.0.3）
- snapshot（JSON，完整配置快照）
- status（draft/published/rolled_back）
- published_by, published_at, created_at

### 3.3 config_publish_log（发布记录）
- id, version_id, kong_cluster_id
- action（publish/rollback）
- operator, result, error_msg, created_at

## 4. 发布流程

```
1. 用户编辑草稿 → 保存
2. 点击「发布」→ 后端生成版本快照
3. 配置校验（必填项、冲突检测、依赖检查）
4. 调用 Kong Admin API 下发
5. 记录发布日志 + 审计
6. 失败则标记版本为 failed，支持重试
```

## 5. 回滚机制

- 选择历史已发布版本
- 生成新的回滚版本（标记 rollback_from）
- 重新下发到 Kong
- 记录审计日志

## 6. 多环境支持

- 每个租户可配置 dev / staging / prod 环境
- 环境间配置可「同步」（从低环境导出到高环境）
- 生产环境发布可配置审批流（P2）

## 7. 导入导出

- 导出：将版本快照转为 decK YAML 格式
- 导入：解析 decK YAML，转为草稿
- 支持批量导入多个资源

## 8. 与 Kong 的同步策略

- **主动下发**：管理平台是唯一配置源，Kong DB 由平台写入
- **冲突检测**：发布前对比 Kong 当前状态与期望状态
- **定期校验**：后台任务定期比对，发现漂移告警
