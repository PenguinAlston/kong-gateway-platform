import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Alert, Button, Card, Col, Row, Skeleton, Space, Statistic, Table, Tag } from 'antd'
import { dashboard, environments, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import EllipsisText from '../components/EllipsisText'

function formatTime(value) {
  if (!value) return '-'
  return String(value).replace('T', ' ').replace('Z', '')
}

function liveSyncCopy(environment, liveSync, fastApply) {
  if (liveSync === false) {
    return `当前环境 ${environment} 的保存只写入期望配置，不会立即同步到 Kong。请到发布中心校验并 Deploy。凭证变更仍立即生效。`
  }
  if (fastApply) {
    return `当前环境 ${environment}：开发环境快速应用，保存即同步到 Kong。版本快照用于对比和回滚，不会单独发布一套新配置。`
  }
  return `当前环境 ${environment}：保存即同步到 Kong。版本快照用于对比和回滚，不会单独发布一套新配置。`
}

export default function Dashboard() {
  const { environment } = useConsole()
  const [data, setData] = useState({ usage_last_7_days: {}, usage_series: [], trend: [], service_usage: [], route_usage: [], recent_alerts: [] })
  const [envRows, setEnvRows] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)

  useConsoleLoad((isCancelled) => {
    setLoading(true)
    setError('')
    Promise.all([
      dashboard.get(),
      environments.list().catch(() => []),
    ])
      .then(([payload, rows]) => {
        if (isCancelled()) return
        setData(payload || {})
        setEnvRows(rows || [])
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载工作台失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }, [reloadKey])

  const series = data.trend?.length ? data.trend : (data.usage_series || [])
  const max = Math.max(1, ...series.map((point) => Number(point.request_count || 0)))
  const total = series.reduce((sum, point) => sum + Number(point.request_count || 0), 0)
  const currentEnv = envRows.find((row) => row.name === environment)
  const liveSync = currentEnv ? Boolean(currentEnv.live_sync) : environment !== 'prod'
  const fastApply = currentEnv ? Boolean(currentEnv.fast_apply) : environment === 'dev'
  const isEmpty = !loading && !error && Number(data.service_count || 0) === 0 && Number(data.route_count || 0) === 0

  return (
    <div>
      <PageHeader title="工作台" description="从这里接入 API 或 MCP Server，并查看当前环境的用量、告警和保存状态。" />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <Alert
        type={liveSync ? 'info' : 'warning'}
        showIcon
        style={{ marginBottom: 16 }}
        message={liveSync ? (fastApply ? '开发环境快速应用' : '保存即同步') : '保存为期望配置'}
        description={liveSyncCopy(environment, liveSync, fastApply)}
      />
      <Card title="开始接入" style={{ marginBottom: 24 }}>
        {isEmpty ? (
          <EmptyState
            description="当前环境还没有 API。先在 API 列表创建目录并映射服务与路由，或接入一个 MCP Server。"
          />
        ) : (
          <p className="muted-text" style={{ marginTop: 0 }}>继续接入新的 API 或 MCP Server，或查看已有映射。</p>
        )}
        <Space wrap>
          <Link to="/guide"><Button type="primary">接入 API</Button></Link>
          <Link to="/apis"><Button>查看 API 列表</Button></Link>
          <Link to="/services"><Button>服务（高级）</Button></Link>
          <Link to="/mcp"><Button>接入 MCP Server</Button></Link>
        </Space>
      </Card>
      <Row gutter={16} style={{ marginBottom: 24 }}>
        {[
          ['租户', data.tenant_count],
          ['服务', data.service_count],
          ['路由', data.route_count],
          ['凭证', data.credential_count],
        ].map(([title, value]) => (
          <Col span={6} key={title}>
            <Card>
              {loading ? <Skeleton active paragraph={false} /> : <Statistic title={title} value={value || 0} />}
            </Card>
          </Col>
        ))}
      </Row>
      <Card
        title="近 7 日调用趋势"
        loading={loading}
        style={{ marginBottom: 24 }}
        extra={<Statistic title="合计" value={total} />}
      >
        {series.length === 0 && !loading ? (
          <EmptyState description="近 7 日还没有调用数据" />
        ) : (
          <div style={{ display: 'flex', alignItems: 'flex-end', gap: 16, minHeight: 140 }}>
            {series.map((point) => (
              <div key={point.date} style={{ flex: 1, textAlign: 'center' }}>
                <div style={{ height: 100, display: 'flex', alignItems: 'flex-end', justifyContent: 'center' }}>
                  <div
                    title={`${point.request_count || 0} 次`}
                    style={{
                      width: '70%',
                      height: `${Math.max(4, (Number(point.request_count || 0) / max) * 100)}%`,
                      background: '#1677ff',
                      borderRadius: 4,
                    }}
                  />
                </div>
                <div className="timestamp-cell" style={{ marginTop: 8, fontSize: 12 }}>{String(point.date).slice(5)}</div>
                <div className="metric-value muted-text" style={{ fontSize: 12 }}>{point.request_count || 0}</div>
              </div>
            ))}
          </div>
        )}
      </Card>
      <Row gutter={16}>
        <Col span={12}>
          <Card title="按服务" loading={loading}>
            <Table
              size="small"
              pagination={false}
              locale={{ emptyText: <EmptyState description="暂无服务用量" /> }}
              rowKey={(row) => row.service_id || row.service_name}
              dataSource={data.service_usage || []}
              scroll={{ x: 480 }}
              columns={[
                { title: '服务', dataIndex: 'service_name', render: (value, row) => row.service_id ? <Link to={`/services/${row.service_id}`}><EllipsisText value={value || row.service_id} maxWidth={160} /></Link> : (value || '-') },
                { title: '调用', dataIndex: 'request_count', className: 'tabular-nums' },
                { title: '错误', dataIndex: 'error_count', className: 'tabular-nums' },
                { title: '延迟 ms', dataIndex: 'avg_latency_ms', className: 'tabular-nums' },
              ]}
            />
          </Card>
        </Col>
        <Col span={12}>
          <Card title="按路由" loading={loading}>
            <Table
              size="small"
              pagination={false}
              locale={{ emptyText: <EmptyState description="暂无路由用量" /> }}
              rowKey={(row) => row.route_id || row.route_name}
              dataSource={data.route_usage || []}
              scroll={{ x: 480 }}
              columns={[
                { title: '路由', dataIndex: 'route_name', render: (value) => <Link to="/routes"><EllipsisText value={value} maxWidth={140} /></Link> },
                { title: '服务', dataIndex: 'service_name', render: (value) => <EllipsisText value={value} maxWidth={140} /> },
                { title: '调用', dataIndex: 'request_count', className: 'tabular-nums' },
                { title: '错误', dataIndex: 'error_count', className: 'tabular-nums' },
              ]}
            />
          </Card>
        </Col>
      </Row>
      <Card title="最近告警" style={{ marginTop: 16 }} extra={<Link to="/alerts">查看历史</Link>}>
        <Statistic title="24 小时内" value={data.recent_alert_count || 0} />
        <Table
          style={{ marginTop: 12 }}
          size="small"
          pagination={false}
          loading={loading}
          locale={{ emptyText: <EmptyState description="最近没有告警" /> }}
          rowKey="id"
          dataSource={data.recent_alerts || []}
          columns={[
            { title: '时间', dataIndex: 'fired_at', className: 'timestamp-cell', render: formatTime },
            { title: '规则', dataIndex: 'rule_name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
            { title: '指标', dataIndex: 'metric' },
            { title: '当前值', dataIndex: 'value', className: 'tabular-nums' },
            { title: '状态', dataIndex: 'status', render: (value) => <Tag color={value === 'firing' ? 'red' : 'default'}>{value || '-'}</Tag> },
          ]}
        />
      </Card>
    </div>
  )
}
