export const MODE_OPTIONS = [
  { value: 'proxy', label: '代理外部 MCP' },
  { value: 'rest_adapter', label: 'REST 转 MCP' },
]

export const AUTH_OPTIONS = [
  { value: 'key-auth', label: 'key-auth' },
  { value: 'jwt', label: 'jwt' },
  { value: 'none', label: '无认证' },
]

export const METHOD_OPTIONS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((value) => ({ value, label: value }))

export function modeLabel(mode) {
  return mode === 'rest_adapter' ? 'REST 转 MCP' : '代理外部 MCP'
}

export function transportLabel(value) {
  return value === 'sse' ? 'SSE' : 'Streamable HTTP'
}

export function capabilityStatusLabel(status) {
  if (status === 'supported') return '已支持'
  if (status === 'depends_on_upstream') return '取决于上游，平台未探测'
  return '未支持'
}

export function modeCapabilities(matrix, mode) {
  return matrix?.modes?.[mode] || null
}

export function allowedTransportOptions(matrix, mode) {
  const caps = modeCapabilities(matrix, mode)
  const allowed = caps?.allowed_transports?.length ? caps.allowed_transports : ['streamable_http']
  return allowed.map((value) => ({ value, label: transportLabel(value) }))
}

export function transportHelp(matrix, mode) {
  const caps = modeCapabilities(matrix, mode)
  if (!caps) {
    return '传输选项以服务端能力矩阵为准。能力接口不可用时仅允许 Streamable HTTP。'
  }
  if (mode === 'rest_adapter') {
    return `Streamable HTTP：${capabilityStatusLabel(caps.streamable_http?.status)}，客户端使用 POST JSON-RPC。SSE：${capabilityStatusLabel(caps.sse?.status)}，内置运行时 GET 返回 405。`
  }
  return `代理模式不由平台实现协议。Streamable HTTP：${capabilityStatusLabel(caps.streamable_http?.status)}；SSE：${capabilityStatusLabel(caps.sse?.status)}。Kong 转发 GET/POST/DELETE，是否可用取决于上游。`
}

export function runtimeSupportsTools(matrix, mode) {
  return Boolean(modeCapabilities(matrix, mode)?.tools?.supported)
}

export function runtimeSupportsResources(matrix, mode) {
  return Boolean(modeCapabilities(matrix, mode)?.resources?.supported)
}

export function runtimeSupportsPrompts(matrix, mode) {
  return Boolean(modeCapabilities(matrix, mode)?.prompts?.supported)
}

export function clientConfig(server, consumer) {
  const headers = server.auth_type === 'jwt'
    ? { Authorization: 'Bearer <JWT>' }
    : server.auth_type === 'none'
      ? {}
      : { apikey: '<API_KEY>' }
  const entry = {
    url: server.gateway_url || server.gateway_path,
    headers,
  }
  if (consumer?.slug) {
    entry.consumer = consumer.slug
    entry.consumer_id = consumer.id
    entry.app_id = consumer.app_id
  }
  return JSON.stringify({
    mcpServers: {
      [server.slug || server.name]: entry,
    },
  }, null, 2)
}

export function parseJSONField(value, fallback) {
  if (value && typeof value === 'object') return value
  const text = String(value || '').trim()
  if (!text) return fallback
  return JSON.parse(text)
}
