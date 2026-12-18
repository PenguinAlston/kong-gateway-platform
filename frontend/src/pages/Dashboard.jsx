import { useEffect, useState } from 'react'
import { Card, Col, Row, Statistic, Table, Typography, message } from 'antd'
import { dashboard, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'

const { Title } = Typography

export default function Dashboard() {
  const [data, setData] = useState({ usage_last_7_days: {}, usage_series: [] })
  const [loading, setLoading] = useState(true)
  const { epoch } = useConsole()

  useEffect(() => {
    setLoading(true)
    dashboard.get()
      .then(setData)
      .catch((err) => message.error(errorMessage(err, '加载仪表盘失败')))
      .finally(() => setLoading(false))
  }, [epoch])

  const rows = Object.entries(data.usage_last_7_days || {}).map(([date, count]) => ({ date, count }))
  const total = rows.reduce((sum, row) => sum + Number(row.count || 0), 0)

  return (
    <div>
      <Title level={4}>仪表盘</Title>
      <Row gutter={16} style={{ marginBottom: 24 }}>
        <Col span={6}><Card><Statistic title="租户" value={data.tenant_count || 0} /></Card></Col>
        <Col span={6}><Card><Statistic title="服务" value={data.service_count || 0} /></Card></Col>
        <Col span={6}><Card><Statistic title="路由" value={data.route_count || 0} /></Card></Col>
        <Col span={6}><Card><Statistic title="凭证" value={data.credential_count || 0} /></Card></Col>
      </Row>
      <Row gutter={16} style={{ marginBottom: 24 }}>
        <Col span={8}><Card><Statistic title="近 7 天调用" value={total} /></Card></Col>
        <Col span={8}><Card><Statistic title="统计天数" value={rows.length} /></Card></Col>
        <Col span={8}><Card><Statistic title="日均调用" value={rows.length ? Math.round(total / rows.length) : 0} /></Card></Col>
      </Row>
      <Card title="调用趋势" loading={loading}>
        <Table
          dataSource={data.usage_series?.length ? data.usage_series : rows}
          rowKey="date"
          size="small"
          pagination={false}
          columns={[
            { title: '日期', dataIndex: 'date' },
            { title: '调用量', dataIndex: 'request_count', render: (v, row) => v ?? row.count ?? 0 },
            { title: '错误', dataIndex: 'error_count', render: (v) => v ?? 0 },
            { title: '平均延迟 ms', dataIndex: 'avg_latency_ms', render: (v) => v ?? 0 },
          ]}
        />
      </Card>
    </div>
  )
}
