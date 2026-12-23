import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Alert, Button, Card, Col, DatePicker, Row, Skeleton, Space, Statistic, Table, Tag, message } from 'antd'
import { dashboard, environments, errorMessage, usage } from '../api/client'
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

function UsageTrend({ series, max, empty, color }) {
  if (!series.length) {
    return <EmptyState description={empty} />
  }
  return (
    <div style={{ display: 'flex', alignItems: 'flex-end', gap: 16, minHeight: 140 }}>
      {series.map((point) => (
        <div key={point.date} style={{ flex: 1, textAlign: 'center' }}>
          <div style={{ height: 100, display: 'flex', alignItems: 'flex-end', justifyContent: 'center' }}>
            <div
              title={`${point.request_count || 0} 次`}
              style={{
                width: '70%',
                height: `${Math.max(4, (Number(point.request_count || 0) / max) * 100)}%`,
                background: color,
                borderRadius: 4,
              }}
            />
          </div>
          <div className="timestamp-cell" style={{ marginTop: 8, fontSize: 12 }}>{String(point.date).slice(5)}</div>
          <div className="metric-value muted-text" style={{ fontSize: 12 }}>{point.request_count || 0}</div>
        </div>
      ))}
    </div>
  )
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
  const { environment, role } = useConsole()
  const canExport = role === 'platform_admin' || role === 'tenant_admin'
  const [exportRange, setExportRange] = useState(null)
  const [exporting, setExporting] = useState(false)
  const [data, setData] = useState({ usage_last_7_days: {}, usage_series: [], trend: [], service_usage: [], route_usage: [], mcp_usage_series: [], mcp_server_usage: [], recent_alerts: [] })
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
  const mcpSeries = data.mcp_usage_series || []
  const max = Math.max(1, ...series.map((point) => Number(point.request_count || 0)))
  const mcpMax = Math.max(1, ...mcpSeries.map((point) => Number(point.request_count || 0)))
  const total = series.reduce((sum, point) => sum + Number(point.request_count || 0), 0)
  const mcpTotal = Number(data.mcp_request_count || mcpSeries.reduce((sum, point) => sum + Number(point.request_count || 0), 0))
  const currentEnv = envRows.find((row) => row.name === environment)
  const liveSync = currentEnv ? Boolean(currentEnv.live_sync) : environment !== 'prod'
  const fastApply = currentEnv ? Boolean(currentEnv.fast_apply) : environment === 'dev'
  const isEmpty = !loading && !error && Number(data.service_count || 0) === 0 && Number(data.route_count || 0) === 0

  const onExport = async () => {
    setExporting(true)
    try {
      const params = {}
      if (exportRange?.[0]) params.from = exportRange[0].format('YYYY-MM-DD')
      if (exportRange?.[1]) params.to = exportRange[1].format('YYYY-MM-DD')
      const doc = await usage.export(params)
      const blob = new Blob([doc.content || ''], { type: 'text/csv;charset=utf-8' })
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = doc.filename || 'usage.csv'
      link.click()
      URL.revokeObjectURL(url)
      message.success('已导出用量 CSV')
    } catch (err) {
      message.error(errorMessage(err, '导出失败'))
    } finally {
      setExporting(false)
    }
  }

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
      {canExport ? (
        <Card title="用量导出" style={{ marginBottom: 24 }}>
          <Space wrap>
            <DatePicker.RangePicker value={exportRange} onChange={setExportRange} />
            <Button type="primary" loading={exporting} onClick={onExport}>导出 CSV</Button>
          </Space>
          <p className="muted-text" style={{ marginBottom: 0, marginTop: 12 }}>按日期范围导出 usage_stats 与 MCP 用量。仅平台管理员和租户管理员可导出，文件不含密钥。</p>
        </Card>
      ) : null}
      <Row gutter={16} style={{ marginBottom: 24 }}>
        <Col span={12}>
          <Card
            title="近 7 日 REST 调用"
            loading={loading}
            extra={<Statistic title="合计" value={total} />}
          >
            <UsageTrend series={series} max={max} empty="近 7 日还没有 REST 调用数据" color="#1677ff" />
          </Card>
        </Col>
        <Col span={12}>
          <Card
            title="近 7 日 MCP 调用"
            loading={loading}
            extra={<Statistic title="合计" value={mcpTotal} />}
          >
            <UsageTrend series={mcpSeries} max={mcpMax} empty="近 7 日还没有 MCP 调用数据" color="#13c2c2" />
          </Card>
        </Col>
      </Row>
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
      <Card title="按 MCP Server" loading={loading} style={{ marginTop: 16 }}>
        <Table
          size="small"
          pagination={false}
          locale={{ emptyText: <EmptyState description="暂无 MCP 用量" /> }}
          rowKey={(row) => row.mcp_server_id || row.mcp_server_name}
          dataSource={data.mcp_server_usage || []}
          scroll={{ x: 480 }}
          columns={[
            { title: 'MCP Server', dataIndex: 'mcp_server_name', render: (value, row) => row.mcp_server_id ? <Link to={`/mcp/${row.mcp_server_id}`}><EllipsisText value={value || row.mcp_server_id} maxWidth={200} /></Link> : (value || '-') },
            { title: '调用', dataIndex: 'request_count', className: 'tabular-nums' },
            { title: '错误', dataIndex: 'error_count', className: 'tabular-nums' },
            { title: '延迟 ms', dataIndex: 'avg_latency_ms', className: 'tabular-nums' },
          ]}
        />
      </Card>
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
