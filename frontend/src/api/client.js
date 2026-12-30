import axios from 'axios'
import { safeInternalPath } from '../utils/safePath'

const client = axios.create({ baseURL: '/api/v1', timeout: 15000 })

const clearSession = () => {
  localStorage.removeItem('token')
  localStorage.removeItem('user')
  localStorage.removeItem('tenant_id')
}

client.interceptors.request.use((config) => {
  const token = localStorage.getItem('token')
  if (token) config.headers.Authorization = `Bearer ${token}`
  const tenantID = localStorage.getItem('tenant_id')
  if (tenantID) config.headers['X-Tenant-ID'] = tenantID
  return config
})

client.interceptors.response.use(
  (res) => res,
  (err) => {
    if (err.response?.status === 401 && !err.config?.url?.includes('/auth/login')) {
      clearSession()
      const next = safeInternalPath(`${window.location.pathname}${window.location.search}${window.location.hash}`)
      window.location.href = `/login?next=${encodeURIComponent(next)}`
    }
    return Promise.reject(err)
  }
)

export const isAuthenticated = () => !!localStorage.getItem('token')

export const currentUser = () => {
  try {
    return JSON.parse(localStorage.getItem('user') || 'null')
  } catch {
    return null
  }
}

export const auth = {
  login: (data) => client.post('/auth/login', data).then((r) => r.data),
  me: () => client.get('/auth/me').then((r) => r.data),
  logout: () => client.post('/auth/logout').then((r) => r.data),
}

export { clearSession }

export const dashboard = {
  get: () => client.get('/dashboard').then((r) => r.data),
}

export const usage = {
  export: (params) => client.get('/usage/export', { params }).then((r) => r.data),
}

export const portal = {
  list: (environment) => client.get('/portal', { params: { environment } }).then((r) => r.data),
  get: (id) => client.get(`/portal/apis/${id}`).then((r) => r.data),
}

export const requestLogs = {
  list: (params) => client.get('/request-logs', { params }).then((r) => r.data),
}

export const policies = {
  service: (id) => client.get(`/services/${id}/effective-policies`).then((r) => r.data),
  api: (id) => client.get(`/apis/${id}/effective-policies`).then((r) => r.data),
  mcp: (id) => client.get(`/mcp/servers/${id}/effective-policies`).then((r) => r.data),
}

export const clusters = {
  list: () => client.get('/clusters').then((r) => r.data),
  get: (id) => client.get(`/clusters/${id}`).then((r) => r.data),
  update: (id, data) => client.put(`/clusters/${id}`, data).then((r) => r.data),
  health: (id) => client.get(`/clusters/${id}/health`).then((r) => r.data),
  defaultHealth: () => client.get('/clusters/default/health').then((r) => r.data),
}

export const tenants = {
  list: () => client.get('/tenants').then((r) => r.data),
  create: (data) => client.post('/tenants', data).then((r) => r.data),
  get: (id) => client.get(`/tenants/${id}`).then((r) => r.data),
  updateQuota: (id, data) => client.put(`/tenants/${id}/quota`, data).then((r) => r.data),
}

export const users = {
  list: () => client.get('/users').then((r) => r.data),
  create: (data) => client.post('/users', data).then((r) => r.data),
}

export const apis = {
  list: (environment) => client.get('/apis', { params: { environment } }).then((r) => r.data),
  get: (id) => client.get(`/apis/${id}`).then((r) => r.data),
  create: (data) => client.post('/apis', data).then((r) => r.data),
  update: (id, data) => client.put(`/apis/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/apis/${id}`).then((r) => r.data),
  listDefinitions: (id) => client.get(`/apis/${id}/definitions`).then((r) => r.data),
  createDefinition: (id, data) => client.post(`/apis/${id}/definitions`, data).then((r) => r.data),
  updateDefinition: (id, definitionId, data) => client.put(`/apis/${id}/definitions/${definitionId}`, data).then((r) => r.data),
  removeDefinition: (id, definitionId) => client.delete(`/apis/${id}/definitions/${definitionId}`).then((r) => r.data),
  getOpenapi: (id, definitionId) => client.get(`/apis/${id}/definitions/${definitionId}/openapi`).then((r) => r.data),
  putOpenapi: (id, definitionId, data) => client.put(`/apis/${id}/definitions/${definitionId}/openapi`, data).then((r) => r.data),
  removeOpenapi: (id, definitionId) => client.delete(`/apis/${id}/definitions/${definitionId}/openapi`).then((r) => r.data),
  listMappings: (id) => client.get(`/apis/${id}/mappings`).then((r) => r.data),
  createMapping: (id, data) => client.post(`/apis/${id}/mappings`, data).then((r) => r.data),
  removeMapping: (id, mappingId) => client.delete(`/apis/${id}/mappings/${mappingId}`).then((r) => r.data),
  publishHistory: (id) => client.get(`/apis/${id}/publish-history`).then((r) => r.data),
  traffic: (id) => client.get(`/apis/${id}/traffic`).then((r) => r.data),
  effectivePolicies: (id) => client.get(`/apis/${id}/effective-policies`).then((r) => r.data),
}

export const services = {
  list: (environment) => client.get('/services', { params: { environment } }).then((r) => r.data),
  get: (id) => client.get(`/services/${id}`).then((r) => r.data),
  impact: (id) => client.get(`/services/${id}/impact`).then((r) => r.data),
  effectivePolicies: (id) => client.get(`/services/${id}/effective-policies`).then((r) => r.data),
  create: (data) => client.post('/services', data).then((r) => r.data),
  update: (id, data) => client.put(`/services/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/services/${id}`).then((r) => r.data),
  attachUpstream: (id, data) => client.post(`/services/${id}/upstream`, data).then((r) => r.data),
  detachUpstream: (id) => client.delete(`/services/${id}/upstream`).then((r) => r.data),
  enableLoadBalance: (id) => client.post(`/services/${id}/load-balance`).then((r) => r.data),
}

export const gatewayUpstreams = {
  capabilities: () => client.get('/upstreams/capabilities').then((r) => r.data),
  list: (environment) => client.get('/upstreams', { params: { environment } }).then((r) => r.data),
  get: (id) => client.get(`/upstreams/${id}`).then((r) => r.data),
  create: (data) => client.post('/upstreams', data).then((r) => r.data),
  update: (id, data) => client.put(`/upstreams/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/upstreams/${id}`).then((r) => r.data),
  listTargets: (id) => client.get(`/upstreams/${id}/targets`).then((r) => r.data),
  createTarget: (id, data) => client.post(`/upstreams/${id}/targets`, data).then((r) => r.data),
  updateTarget: (id, targetId, data) => client.put(`/upstreams/${id}/targets/${targetId}`, data).then((r) => r.data),
  removeTarget: (id, targetId) => client.delete(`/upstreams/${id}/targets/${targetId}`).then((r) => r.data),
  health: (id) => client.get(`/upstreams/${id}/health`).then((r) => r.data),
  metrics: (id) => client.get(`/upstreams/${id}/metrics`).then((r) => r.data),
  updateHealthCheck: (id, data) => client.put(`/upstreams/${id}/health-check`, data).then((r) => r.data),
  updateFailover: (id, data) => client.put(`/upstreams/${id}/failover-policy`, data).then((r) => r.data),
  validate: (id) => client.post(`/upstreams/${id}/validate`).then((r) => r.data),
}

export const routes = {
  list: (environment) => client.get('/routes', { params: { environment } }).then((r) => r.data),
  create: (data) => client.post('/routes', data).then((r) => r.data),
  update: (id, data) => client.put(`/routes/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/routes/${id}`).then((r) => r.data),
  setRateLimit: (id, data) => client.put(`/routes/${id}/rate-limit`, data).then((r) => r.data),
  importPreview: (data) => client.post('/routes/import/preview', data).then((r) => r.data),
  importOpenapi: (data) => client.post('/routes/import', data).then((r) => r.data),
}

export const plugins = {
  list: (environment) => client.get('/plugins', { params: { environment } }).then((r) => r.data),
  create: (data) => client.post('/plugins', data).then((r) => r.data),
  update: (id, data) => client.put(`/plugins/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/plugins/${id}`).then((r) => r.data),
}

export const credentials = {
  list: () => client.get('/credentials').then((r) => r.data),
  create: (data) => client.post('/credentials', data).then((r) => r.data),
  rotate: (id) => client.post(`/credentials/${id}/rotate`).then((r) => r.data),
  revoke: (id) => client.post(`/credentials/${id}/revoke`).then((r) => r.data),
}

export const apps = {
  list: () => client.get('/apps').then((r) => r.data),
  get: (id) => client.get(`/apps/${id}`).then((r) => r.data),
  create: (data) => client.post('/apps', data).then((r) => r.data),
  update: (id, data) => client.put(`/apps/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/apps/${id}`).then((r) => r.data),
  subscriptions: (id) => client.get(`/apps/${id}/subscriptions`).then((r) => r.data),
}

export const subscriptions = {
  list: (params) => client.get('/subscriptions', { params }).then((r) => r.data),
  get: (id) => client.get(`/subscriptions/${id}`).then((r) => r.data),
  enforcement: () => client.get('/subscriptions/enforcement').then((r) => r.data),
  create: (data) => client.post('/subscriptions', data).then((r) => r.data),
  update: (id, data) => client.put(`/subscriptions/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/subscriptions/${id}`).then((r) => r.data),
  listByApi: (id) => client.get(`/apis/${id}/subscriptions`).then((r) => r.data),
  createForApi: (id, data) => client.post(`/apis/${id}/subscriptions`, data).then((r) => r.data),
}

export const quotas = {
  get: () => client.get('/quotas').then((r) => r.data),
}

export const configVersions = {
  list: (environment) => client.get('/config/versions', { params: { environment } }).then((r) => r.data),
  publish: (data) => client.post('/config/publish', data).then((r) => r.data),
  previewPublish: (data) => client.post('/config/publish/preview', data).then((r) => r.data),
  validate: (data) => client.post('/config/validate', data).then((r) => r.data),
  diff: (data) => client.post('/config/diff', data).then((r) => r.data),
  rollback: (payload) => client.post('/config/rollback', payload).then((r) => r.data),
  deploy: (data) => client.post('/config/deploy', data).then((r) => r.data),
  drift: (environment) => client.get('/config/drift', { params: { environment } }).then((r) => r.data),
  reconcile: (data) => client.post('/config/reconcile', data).then((r) => r.data),
  previewRollback: (payload) => client.post('/config/rollback/preview', payload).then((r) => r.data),
  exportYaml: (environment) => client.get('/config/export', { params: { environment } }).then((r) => r.data),
  importYaml: (data, dryRun = false) => client.post('/config/import', data, { params: dryRun ? { dry_run: true } : {} }).then((r) => r.data),
}

export const deployments = {
  list: (environment) => client.get('/deployments', { params: { environment } }).then((r) => r.data),
  get: (id) => client.get(`/deployments/${id}`).then((r) => r.data),
  verify: (id) => client.post(`/deployments/${id}/verify`).then((r) => r.data),
  retry: (id) => client.post(`/deployments/${id}/retry`).then((r) => r.data),
}

export const releasePolicy = {
  get: () => client.get('/release-policy').then((r) => r.data),
  update: (data) => client.put('/release-policy', data).then((r) => r.data),
}

export const releaseApprovals = {
  list: (environment) => client.get('/release-approvals', { params: { environment } }).then((r) => r.data),
  request: (data) => client.post('/release-approvals', data).then((r) => r.data),
  requestReconcile: (data) => client.post('/release-approvals', { ...(data || {}), action: 'reconcile' }).then((r) => r.data),
  approve: (id) => client.post(`/release-approvals/${id}/approve`).then((r) => r.data),
  reject: (id, data) => client.post(`/release-approvals/${id}/reject`, data || {}).then((r) => r.data),
}

export const environments = {
  list: () => client.get('/environments').then((r) => r.data),
  sync: (data) => client.post('/environments/sync', data).then((r) => r.data),
  preview: (data) => client.post('/environments/sync/preview', data).then((r) => r.data),
}

export const auditLogs = {
  list: (params) => client.get('/audit-logs', { params }).then((r) => r.data),
  export: (params) => client.get('/audit-logs/export', { params }).then((r) => r.data),
}

export const alertRules = {
  list: () => client.get('/alert-rules').then((r) => r.data),
  create: (data) => client.post('/alert-rules', data).then((r) => r.data),
  update: (id, data) => client.put(`/alert-rules/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/alert-rules/${id}`).then((r) => r.data),
}

export const alertEvents = {
  list: (params) => client.get('/alert-events', { params }).then((r) => r.data),
  summary: () => client.get('/alert-events/summary').then((r) => r.data),
}

export const debugApi = {
  send: (data) => client.post('/debug/request', data).then((r) => r.data),
}

export const mcp = {
  capabilities: () => client.get('/mcp/capabilities').then((r) => r.data),
  list: (environment) => client.get('/mcp/servers', { params: { environment } }).then((r) => r.data),
  get: (id) => client.get(`/mcp/servers/${id}`).then((r) => r.data),
  listUpstreams: (environment) => client.get('/mcp/upstreams', { params: { environment } }).then((r) => r.data),
  getUpstream: (id) => client.get(`/mcp/upstreams/${id}`).then((r) => r.data),
  create: (data) => client.post('/mcp/servers', data).then((r) => r.data),
  update: (id, data) => client.put(`/mcp/servers/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/mcp/servers/${id}`).then((r) => r.data),
  listTools: (id) => client.get(`/mcp/servers/${id}/tools`).then((r) => r.data),
  createTool: (id, data) => client.post(`/mcp/servers/${id}/tools`, data).then((r) => r.data),
  updateTool: (id, toolId, data) => client.put(`/mcp/servers/${id}/tools/${toolId}`, data).then((r) => r.data),
  removeTool: (id, toolId) => client.delete(`/mcp/servers/${id}/tools/${toolId}`).then((r) => r.data),
  listResources: (id) => client.get(`/mcp/servers/${id}/resources`).then((r) => r.data),
  createResource: (id, data) => client.post(`/mcp/servers/${id}/resources`, data).then((r) => r.data),
  updateResource: (id, resourceId, data) => client.put(`/mcp/servers/${id}/resources/${resourceId}`, data).then((r) => r.data),
  removeResource: (id, resourceId) => client.delete(`/mcp/servers/${id}/resources/${resourceId}`).then((r) => r.data),
  listPrompts: (id) => client.get(`/mcp/servers/${id}/prompts`).then((r) => r.data),
  createPrompt: (id, data) => client.post(`/mcp/servers/${id}/prompts`, data).then((r) => r.data),
  updatePrompt: (id, promptId, data) => client.put(`/mcp/servers/${id}/prompts/${promptId}`, data).then((r) => r.data),
  removePrompt: (id, promptId) => client.delete(`/mcp/servers/${id}/prompts/${promptId}`).then((r) => r.data),
  listServerUpstreams: (id) => client.get(`/mcp/servers/${id}/upstreams`).then((r) => r.data),
  attachUpstream: (id, data) => client.post(`/mcp/servers/${id}/upstreams`, data).then((r) => r.data),
  detachUpstream: (id, bindingId) => client.delete(`/mcp/servers/${id}/upstreams/${bindingId}`).then((r) => r.data),
  test: (id, data) => client.post(`/mcp/servers/${id}/test`, data, { timeout: 60000 }).then((r) => r.data),
  clientConfig: (id, consumerId) => client.get(`/mcp/servers/${id}/client-config`, { params: consumerId ? { consumer_id: consumerId } : {} }).then((r) => r.data),
  toolAuth: (id) => client.get(`/mcp/servers/${id}/tool-auth`).then((r) => r.data),
  effectivePolicies: (id) => client.get(`/mcp/servers/${id}/effective-policies`).then((r) => r.data),
  updateToolAuth: (id, data) => client.put(`/mcp/servers/${id}/tool-auth`, data).then((r) => r.data),
}

export const mcpConsumers = {
  list: () => client.get('/mcp/consumers').then((r) => r.data),
  get: (id) => client.get(`/mcp/consumers/${id}`).then((r) => r.data),
  create: (data) => client.post('/mcp/consumers', data).then((r) => r.data),
  update: (id, data) => client.put(`/mcp/consumers/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/mcp/consumers/${id}`).then((r) => r.data),
  issueCredential: (id, data) => client.post(`/mcp/consumers/${id}/credentials`, data).then((r) => r.data),
  grants: (id, serverId) => client.get(`/mcp/consumers/${id}/grants`, { params: serverId ? { server_id: serverId } : {} }).then((r) => r.data),
  replaceGrants: (id, data) => client.put(`/mcp/consumers/${id}/grants`, data).then((r) => r.data),
}

export const assistant = {
  status: () => client.get('/assistant/status').then((r) => r.data),
  conversations: () => client.get('/assistant/conversations').then((r) => r.data),
  conversation: (id) => client.get(`/assistant/conversations/${id}`).then((r) => r.data),
  chat: (data) => client.post('/assistant/chat', data, { timeout: 120000 }).then((r) => r.data),
  confirm: (id, data) => client.post(`/assistant/actions/${id}/confirm`, data || {}, { timeout: 120000 }).then((r) => r.data),
  reject: (id) => client.post(`/assistant/actions/${id}/reject`).then((r) => r.data),
  memories: () => client.get('/assistant/memories').then((r) => r.data),
  remember: (data) => client.post('/assistant/memories', data).then((r) => r.data),
  forget: (id) => client.delete(`/assistant/memories/${id}`).then((r) => r.data),
}

export const errorMessage = (err, fallback) => err?.response?.data?.error || fallback

export default client
