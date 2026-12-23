import { Alert, Descriptions, Tag } from 'antd'
import { useConsole } from '../context/ConsoleContext'
import { debugScopeBlockReason, tenantScopeLabel } from '../utils/debug'

export default function DebugScopeBar({ resourceTenant, resourceEnv, kind = 'api' }) {
  const { tenantID, environment, tenantOptions, user, canWrite } = useConsole()
  const blockReason = debugScopeBlockReason({
    tenantID,
    environment,
    canWrite,
    resourceTenant,
    resourceEnv,
  })
  const pinCopy = kind === 'mcp'
    ? 'MCP 在线调试留在该 Gateway Server 详情页。请求走平台运行时，并沿用当前租户与环境；租户或环境不匹配时不能发送。'
    : '请求只会发到平台配置的 Kong 数据面代理，不能指定任意主机。调试沿用顶栏的租户与环境；租户或环境不匹配时不能发送。'

  return (
    <div style={{ marginBottom: 16 }}>
      <Descriptions size="small" column={3} style={{ marginBottom: 12 }}>
        <Descriptions.Item label="租户">{tenantScopeLabel({ tenantID, tenantOptions, user })}</Descriptions.Item>
        <Descriptions.Item label="环境"><Tag color={environment === 'prod' ? 'red' : 'blue'}>{environment || '-'}</Tag></Descriptions.Item>
        {resourceEnv ? <Descriptions.Item label="资源环境">{resourceEnv}</Descriptions.Item> : null}
      </Descriptions>
      <Alert type="info" showIcon message={kind === 'mcp' ? 'MCP 调试上下文' : 'API 调试固定到 Kong 代理'} description={pinCopy} />
      {blockReason ? <Alert type="warning" showIcon style={{ marginTop: 12 }} message={blockReason} /> : null}
    </div>
  )
}

export function useDebugScope(resourceTenant, resourceEnv) {
  const { tenantID, environment, canWrite } = useConsole()
  const blockReason = debugScopeBlockReason({
    tenantID,
    environment,
    canWrite,
    resourceTenant,
    resourceEnv,
  })
  return { tenantID, environment, canWrite, blockReason, canSend: !blockReason }
}
