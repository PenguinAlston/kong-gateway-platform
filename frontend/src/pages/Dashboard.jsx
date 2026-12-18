import { useEffect, useState } from 'react'
import { Card, Col, Row, Statistic, Table, Typography } from 'antd'
import { dashboard } from '../api/client'

const { Title } = Typography

export default function Dashboard() {
  const [data, setData] = useState({ usage_last_7_days: {} })
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    dashboard.get().then(setData).catch(() => {}).finally(() => setLoading(false))
  }, [])

  const rows = Object.entries(data.usage_last_7_days || {}).map(([date, count]) => ({ date, count }))

  return (
    <div>
      <Title level={4}>仪表盘</Title>
      <Row gutter={16} style={{ marginBottom: 24 }}>
        <Col span={8}><Card><Statistic title="近7天总调用量" value={rows.reduce((s, r) => s + r.count, 0)} /></Card></Col>
        <Col span={8}><Card><Statistic title="统计天数" value={rows.length} /></Card></Col>
        <Col span={8}><Card><Statistic title="日均调用" value={rows.length ? Math.round(rows.reduce((s, r) => s + r.count, 0) / rows.length) : 0} /></Card></Col>
      </Row>
      <Card title="近7天调用趋势" loading={loading}>
        <Table dataSource={rows} rowKey="date" size="small" pagination={false}
          columns={[{ title: '日期', dataIndex: 'date' }, { title: '调用量', dataIndex: 'count' }]} />
      </Card>
    </div>
  )
}
