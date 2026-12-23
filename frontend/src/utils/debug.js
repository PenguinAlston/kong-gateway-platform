export function debugScopeBlockReason({
  tenantID,
  environment,
  canWrite,
  resourceTenant,
  resourceEnv,
}) {
  if (!tenantID) {
    return '请先在顶栏选择租户，再发送调试请求。未匹配的租户上下文不能发送。'
  }
  if (!canWrite) {
    return '当前账号不能发送调试请求。'
  }
  if (resourceTenant && resourceTenant !== tenantID) {
    return '当前租户与资源所属租户不一致，不能发送。'
  }
  if (resourceEnv && environment && resourceEnv !== environment) {
    return `当前环境是 ${environment}，资源属于 ${resourceEnv}，环境不匹配时不能发送。`
  }
  return ''
}

export function tenantScopeLabel({ tenantID, tenantOptions, user }) {
  if (!tenantID) return '未选择租户'
  const named = (tenantOptions || []).find((item) => item.id === tenantID)
  if (named) return `${named.name} (${named.code})`
  if (user?.tenant_id === tenantID) return '当前租户'
  return tenantID
}
