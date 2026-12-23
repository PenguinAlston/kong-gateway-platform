import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { Alert, Descriptions, Skeleton, Table, Tag, Typography } from 'antd'
import { ArrowLeftOutlined } from '@ant-design/icons'
import { portal, errorMessage } from '../api/client'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import CopyButton from '../components/CopyButton'
import { useConsoleLoad } from '../hooks/useConsoleLoad'

const { Paragraph } = Typography

export default function PortalDetailPage() {
  const { id } = useParams()
  const [docs, setDocs] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    portal.get(id)
      .then((payload) => {
        if (!isCancelled()) setDocs(payload)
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
  const curl = docs?.gateway_url
    ? `curl -H '${credential.api_key_header || 'apikey'}: <API_KEY>' ${docs.gateway_url}${(docs.endpoints || [])[0]?.path || '/'}`
    : ''

  return (
    <div>
      <div style={{ marginBottom: 16 }}>
        <Link to="/portal"><ArrowLeftOutlined /> 返回开发者门户</Link>
      </div>
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      {loading && !docs ? <Skeleton active paragraph={{ rows: 6 }} /> : (
        <>
          <PageHeader title={api.name || 'API 文档'} description="调用方文档：入口、路径和凭证用法。密钥不会显示在本页。" />
          <Descriptions size="small" style={{ marginBottom: 16 }} column={2}>
            <Descriptions.Item label="标识">{api.slug || '-'}</Descriptions.Item>
            <Descriptions.Item label="版本">{docs?.version || '-'}</Descriptions.Item>
            <Descriptions.Item label="环境">{api.environment || '-'}</Descriptions.Item>
            <Descriptions.Item label="文档来源">{docs?.docs_source === 'openapi' ? '定义 OpenAPI' : '映射路由列表'}</Descriptions.Item>
            <Descriptions.Item label="网关入口" span={2}>
              {docs?.gateway_url || '-'}
              {docs?.gateway_url ? <CopyButton text={docs.gateway_url} /> : null}
            </Descriptions.Item>
            <Descriptions.Item label="描述" span={2}>{api.description || '-'}</Descriptions.Item>
          </Descriptions>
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
          {curl ? (
            <Paragraph copyable={{ text: curl }} style={{ marginBottom: 16 }}>
              示例：<code>{curl}</code>
            </Paragraph>
          ) : null}
          <Table
            rowKey={(row) => `${row.path}-${(row.methods || []).join(',')}`}
            size="middle"
            pagination={false}
            dataSource={docs?.endpoints || []}
            locale={{ emptyText: <EmptyState description="还没有 OpenAPI 路径或映射路由" /> }}
            columns={[
              { title: '路径', dataIndex: 'path' },
              { title: '方法', dataIndex: 'methods', render: (value) => (value || []).map((method) => <Tag key={method}>{method}</Tag>) },
              { title: '来源', dataIndex: 'source', width: 120, render: (value) => (value === 'openapi' ? 'OpenAPI' : '路由') },
            ]}
          />
          {docs?.openapi ? (
            <Paragraph style={{ marginTop: 16 }}>
              <pre style={{ whiteSpace: 'pre-wrap', background: '#fafafa', padding: 12, borderRadius: 6 }}>{docs.openapi}</pre>
            </Paragraph>
          ) : null}
        </>
      )}
    </div>
  )
}
