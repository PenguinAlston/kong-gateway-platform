export const ASSISTANT_TOOL_LABELS = {
  search_config: '搜索配置',
  list_apis: '列出 API',
  get_api: '查看 API',
  list_services: '列出服务',
  get_service: '查看服务',
  list_routes: '列出路由',
  list_plugins: '列出插件',
  list_upstreams: '列出 Upstream',
  list_mcp_servers: '列出 MCP Server',
  get_mcp_server: '查看 MCP Server',
  list_mcp_tools: '列出 MCP Tool',
  list_mcp_consumers: '列出 MCP Consumer',
  list_apps: '列出应用',
  list_credentials: '列出凭证',
  list_deployments: '列出 Deployment',
  list_config_versions: '列出版本快照',
  detect_drift: '检测漂移',
  list_alerts: '列出告警',
  list_audit_logs: '列出审计日志',
  get_mcp_capabilities: '查看 MCP 能力',
  list_memories: '列出记忆',
  remember: '保存记忆',
  forget_memory: '删除记忆',
  create_api: '创建 API',
  create_service: '创建服务',
  update_service: '更新服务',
  delete_service: '删除服务',
  create_route: '创建路由',
  update_route: '更新路由',
  delete_route: '删除路由',
  set_rate_limit: '设置路由限流',
  create_plugin: '创建插件',
  update_plugin: '更新插件',
  delete_plugin: '删除插件',
  create_upstream: '创建 Upstream',
  create_mcp_server: '创建 MCP Server',
  update_mcp_server: '更新 MCP Server',
  delete_mcp_server: '删除 MCP Server',
  create_mcp_tool: '创建 MCP Tool',
  create_mcp_consumer: '创建 MCP Consumer',
  create_app: '创建应用',
  issue_credential: '签发凭证',
  rotate_credential: '轮换凭证',
  revoke_credential: '吊销凭证',
  validate_config: '校验配置',
  deploy_config: '发布配置',
  rollback_config: '回滚配置',
  reconcile_config: 'Reconcile 配置',
  create_alert: '创建告警规则',
}

export function assistantToolLabel(name) {
  if (!name) return '待确认操作'
  return ASSISTANT_TOOL_LABELS[name] || name
}

function parseMaybeJSON(value) {
  if (!value) return {}
  if (typeof value === 'object') return value
  try {
    return JSON.parse(value)
  } catch {
    return {}
  }
}

function firstReadable(payload, keys) {
  for (const key of keys) {
    const value = payload?.[key]
    if (value == null || value === '') continue
    if (Array.isArray(value) && value.length) return String(value[0])
    if (typeof value === 'object') continue
    return String(value)
  }
  return ''
}

export function assistantTargetLabel(item) {
  const preview = parseMaybeJSON(item?.preview)
  const args = {
    ...parseMaybeJSON(item?.arguments),
    ...parseMaybeJSON(preview.arguments),
  }
  return firstReadable(args, [
    'name',
    'slug',
    'route_name',
    'plugin_name',
    'route_path',
    'path',
    'gateway_path',
    'id',
    'service_id',
    'route_id',
    'server_id',
    'version_id',
  ]) || firstReadable(preview, ['name', 'id'])
}

export function assistantPreviewText(item) {
  const preview = item?.preview ?? item?.arguments ?? {}
  if (typeof preview === 'string') {
    try {
      return JSON.stringify(JSON.parse(preview), null, 2)
    } catch {
      return preview
    }
  }
  try {
    return JSON.stringify(preview, null, 2)
  } catch {
    return String(preview)
  }
}
