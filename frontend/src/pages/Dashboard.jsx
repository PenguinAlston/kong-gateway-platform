import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Card, Col, Row, Skeleton, Statistic, Table, Tag } from 'antd'
import { dashboard, errorMessage } from '../api/client'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import EllipsisText from '../components/EllipsisText'

function formatTime(value) {
  if (!value) return '-'
  return String(value).replace('T', ' ').replace('Z', '')
}

export default function Dashboard() {
  const [data, setData] = useState({ usage_last_7_days: {}, usage_series: [], trend: [], service_usage: [], route_usage: [], recent_alerts: [] })
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)

  useConsoleLoad((isCancelled) => {
    setLoading(true)
    setError('')
    dashboard.get()
      .then((payload) => {
        if (!isCancelled()) setData(payload || {})
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载仪表盘失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }, [reloadKey])

  const series = data.trend?.length ? data.trend : (data.usage_series || [])
  const max = Math.max(1, ...series.map((point) => Number(point.request_count || 0)))
  const total = series.reduce((sum, point) => sum + Number(point.request_count || 0), 0)

  return (
    <div>
      <PageHeader title="仪表盘" description="查看当前租户与环境范围内的用量、延迟和最近告警。" />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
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
