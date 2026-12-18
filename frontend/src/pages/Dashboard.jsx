import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Card, Col, Row, Statistic, Table, Typography, message } from 'antd'
import { dashboard, errorMessage } from '../api/client'
import { useConsoleLoad } from '../hooks/useConsoleLoad'

const { Title } = Typography

export default function Dashboard() {
  const [data, setData] = useState({ usage_last_7_days: {}, usage_series: [], trend: [], service_usage: [], route_usage: [], recent_alerts: [] })
  const [loading, setLoading] = useState(true)

  useConsoleLoad((isCancelled) => {
    setLoading(true)
    dashboard.get()
      .then((payload) => {
        if (!isCancelled()) setData(payload)
      })
      .catch((err) => {
        if (!isCancelled()) message.error(errorMessage(err, '加载仪表盘失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  })

  const series = data.trend?.length ? data.trend : (data.usage_series || [])
  const max = Math.max(1, ...series.map((point) => Number(point.request_count || 0)))
  const total = series.reduce((sum, point) => sum + Number(point.request_count || 0), 0)

  return (
    <div>
      <Title level={4}>仪表盘</Title>
      <Row gutter={16} style={{ marginBottom: 24 }}>
        <Col span={6}><Card><Statistic title="租户" value={data.tenant_count || 0} /></Card></Col>
        <Col span={6}><Card><Statistic title="服务" value={data.service_count || 0} /></Card></Col>
        <Col span={6}><Card><Statistic title="路由" value={data.route_count || 0} /></Card></Col>
        <Col span={6}><Card><Statistic title="凭证" value={data.credential_count || 0} /></Card></Col>
      </Row>
      <Card title="近 7 日调用趋势" loading={loading} style={{ marginBottom: 24 }} extra={<Statistic title="合计" value={total} />}>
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
              <div style={{ marginTop: 8, fontSize: 12 }}>{String(point.date).slice(5)}</div>
              <div style={{ fontSize: 12, color: '#888' }}>{point.request_count || 0}</div>
            </div>
          ))}
        </div>
      </Card>
      <Row gutter={16}>
        <Col span={12}>
          <Card title="按服务" loading={loading}>
            <Table
              size="small"
              pagination={false}
              rowKey={(row) => row.service_id || row.service_name}
              dataSource={data.service_usage || []}
              columns={[
                { title: '服务', dataIndex: 'service_name', render: (value, row) => row.service_id ? <Link to={`/services/${row.service_id}`}>{value || row.service_id}</Link> : (value || '-') },
                { title: '调用', dataIndex: 'request_count' },
                { title: '错误', dataIndex: 'error_count' },
                { title: '延迟 ms', dataIndex: 'avg_latency_ms' },
              ]}
            />
          </Card>
        </Col>
        <Col span={12}>
          <Card title="按路由" loading={loading}>
            <Table
              size="small"
              pagination={false}
              rowKey={(row) => row.route_id || row.route_name}
              dataSource={data.route_usage || []}
              columns={[
                { title: '路由', dataIndex: 'route_name', render: (value) => <Link to="/routes">{value || '-'}</Link> },
                { title: '服务', dataIndex: 'service_name' },
                { title: '调用', dataIndex: 'request_count' },
                { title: '错误', dataIndex: 'error_count' },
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
          rowKey="id"
          dataSource={data.recent_alerts || []}
          columns={[
            { title: '时间', dataIndex: 'fired_at' },
            { title: '规则', dataIndex: 'rule_name' },
            { title: '指标', dataIndex: 'metric' },
            { title: '当前值', dataIndex: 'value' },
            { title: '状态', dataIndex: 'status' },
          ]}
        />
      </Card>
    </div>
  )
}
