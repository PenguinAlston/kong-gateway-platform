import { useMemo, useState } from 'react'
import { useParams } from 'react-router-dom'
import { Alert, Collapse, Descriptions, Select, Skeleton, Space, Table, Tag } from 'antd'
import { portal, errorMessage } from '../api/client'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import CodeBlock from '../components/CodeBlock'
import EllipsisText from '../components/EllipsisText'
import { EnvTag } from '../components/StatusTag'
import { useConsoleLoad } from '../hooks/useConsoleLoad'

function joinGatewayPath(base, path) {
  const root = String(base || '').replace(/\/$/, '')
  const suffix = String(path || '/')
  if (!root) return suffix
  return `${root}${suffix.startsWith('/') ? suffix : `/${suffix}`}`
}

function endpointKey(row, method) {
  return `${method || (row.methods || [])[0] || 'GET'} ${row.path}`
}

function flattenOperations(endpoints) {
  const rows = []
  ;(endpoints || []).forEach((endpoint) => {
    const methods = (endpoint.methods || []).length ? endpoint.methods : ['GET']
    methods.forEach((method) => {
      rows.push({
        key: endpointKey(endpoint, method),
        method,
        path: endpoint.path,
        source: endpoint.source,
      })
    })
  })
  return rows
}

function buildCurl({ gatewayUrl, header, method, path }) {
  if (!gatewayUrl) return ''
  return `curl -X ${method || 'GET'} -H '${header || 'apikey'}: <API_KEY>' ${joinGatewayPath(gatewayUrl, path)}`
}

export default function PortalDetailPage() {
  const { id } = useParams()
  const [docs, setDocs] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [selectedOp, setSelectedOp] = useState('')

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    portal.get(id)
      .then((payload) => {
        if (!isCancelled()) {
          setDocs(payload)
          setSelectedOp('')
        }
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [reloadKey])

  const api = docs?.api || {}
  const credential = docs?.credential || {}
  const operations = useMemo(() => flattenOperations(docs?.endpoints), [docs])
  const activeOp = operations.find((item) => item.key === selectedOp) || operations[0]
  const curl = buildCurl({
    gatewayUrl: docs?.gateway_url,
    header: credential.api_key_header,
    method: activeOp?.method,
    path: activeOp?.path || (docs?.endpoints || [])[0]?.path || '/',
  })

  return (
    <div>
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <PageHeader
        breadcrumbs={[
          { label: '开发者门户', to: '/portal' },
          { label: api.name || 'API 文档' },
        ]}
        title={api.name || 'API 文档'}
        description="调用方文档：入口、路径和凭证用法。密钥不会显示在本页。"
      />
      {loading && !docs ? <Skeleton active paragraph={{ rows: 6 }} /> : (
        <>
          <Descriptions size="small" style={{ marginBottom: 16 }} column={2}>
            <Descriptions.Item label="标识"><EllipsisText value={api.slug || '-'} maxWidth={220} code /></Descriptions.Item>
            <Descriptions.Item label="版本">{docs?.version || '-'}</Descriptions.Item>
            <Descriptions.Item label="环境"><EnvTag value={api.environment} /></Descriptions.Item>
            <Descriptions.Item label="文档来源">{docs?.docs_source === 'openapi' ? '定义 OpenAPI' : '映射路由列表'}</Descriptions.Item>
            <Descriptions.Item label="描述" span={2}>{api.description || '-'}</Descriptions.Item>
          </Descriptions>
          <div className="portal-endpoint-block">
            <div className="portal-endpoint-label">网关入口</div>
            {docs?.gateway_url ? <CodeBlock text={docs.gateway_url} copyLabel="复制入口" /> : <span>-</span>}
          </div>
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 16 }}
            message="如何使用凭证"
            description={(
              <div>
                <div>API Key：请求头 <Tag>{credential.api_key_header || 'apikey'}</Tag> {credential.api_key_hint}</div>
                <div>JWT：请求头 <Tag>{credential.jwt_header || 'Authorization'}</Tag> {credential.jwt_hint}</div>
                <div>{credential.issue_hint}</div>
              </div>
            )}
          />
          {operations.length > 0 ? (
            <Space wrap style={{ marginBottom: 12 }}>
              <span>选择操作</span>
              <Select
                style={{ minWidth: 280, maxWidth: '100%' }}
                value={activeOp?.key}
                onChange={setSelectedOp}
                options={operations.map((item) => ({
                  value: item.key,
                  label: `${item.method} ${item.path}`,
                }))}
                showSearch
                optionFilterProp="label"
              />
            </Space>
          ) : null}
          {curl ? (
            <div className="portal-endpoint-block">
              <div className="portal-endpoint-label">curl 示例</div>
              <CodeBlock text={curl} copyLabel="复制 curl" />
            </div>
          ) : null}
          <Table
            rowKey={(row) => `${row.path}-${(row.methods || []).join(',')}`}
            size="middle"
            pagination={false}
            dataSource={docs?.endpoints || []}
            locale={{ emptyText: <EmptyState description="还没有 OpenAPI 路径或映射路由" /> }}
            columns={[
              { title: '路径', dataIndex: 'path', render: (value) => <EllipsisText value={value} maxWidth={360} code /> },
              { title: '方法', dataIndex: 'methods', render: (value) => (value || []).map((method) => <Tag key={method}>{method}</Tag>) },
              { title: '来源', dataIndex: 'source', width: 120, render: (value) => (value === 'openapi' ? 'OpenAPI' : '路由') },
            ]}
          />
          {docs?.openapi ? (
            <Collapse
              className="portal-openapi"
              items={[{
                key: 'openapi',
                label: '原始 OpenAPI',
                children: <CodeBlock text={docs.openapi} copyLabel="复制 OpenAPI" />,
              }]}
            />
          ) : null}
        </>
      )}
    </div>
  )
}
