import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Alert, Button, DatePicker, Segmented, Skeleton, Space, Table, message } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import { dashboard, environments, errorMessage, usage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import useMediaQuery from '../hooks/useMediaQuery'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import EllipsisText from '../components/EllipsisText'
import StatusTag from '../components/StatusTag'
import NumberFlow from '@number-flow/react'
import { formatTime } from '../utils/format'

const EMPTY_DASHBOARD = {
  usage_last_7_days: {},
  usage_series: [],
  trend: [],
  service_usage: [],
  route_usage: [],
  mcp_usage_series: [],
  mcp_server_usage: [],
  recent_alerts: [],
}

function metricText(value, unavailable) {
  if (unavailable) return '—'
  if (value == null || value === '') return '—'
  return value
}

function requestLogsPath({ route, kind }) {
  const params = new URLSearchParams()
  if (route) params.set('route', route)
  if (kind) params.set('kind', kind)
  const query = params.toString()
  return query ? `/request-logs?${query}` : '/request-logs'
}

function compareNumber(left, right, key) {
  return Number(left?.[key] || 0) - Number(right?.[key] || 0)
}

function UsageTrend({ series, max, empty, color, unavailable }) {
  if (unavailable) {
    return <div className="muted-text">用量数据暂不可用</div>
  }
  if (!series.length) {
    return <EmptyState description={empty} />
  }
  return (
    <div className="dashboard-trend">
      {series.map((point) => (
        <div key={point.date} className="dashboard-trend-point">
          <div className="dashboard-trend-bar-wrap">
            <div
              title={`${point.request_count || 0} 次`}
              className="dashboard-trend-bar"
              style={{
                height: `${Math.max(4, (Number(point.request_count || 0) / max) * 100)}%`,
                background: color,
              }}
            />
          </div>
          <div className="timestamp-cell dashboard-trend-date">{String(point.date).slice(5)}</div>
          <div className="metric-value muted-text dashboard-trend-count">{metricText(point.request_count, false)}</div>
        </div>
      ))}
    </div>
  )
}

function saveStatusCopy(environment, liveSync) {
  if (liveSync === false) {
    return `当前环境 ${environment} 的保存只写入期望配置。请到发布中心发布后才会生效。凭证变更仍立即生效。`
  }
  return `当前环境 ${environment}：保存后立即生效。版本快照用于对比和回滚，不会单独发布一套新配置。`
}

export default function Dashboard() {
  const { environment, role } = useConsole()
  const compact = useMediaQuery('(max-width: 1100px)')
  const canExport = role === 'platform_admin' || role === 'tenant_admin'
  const [exportRange, setExportRange] = useState(null)
  const [exporting, setExporting] = useState(false)
  const [data, setData] = useState(EMPTY_DASHBOARD)
  const [hasData, setHasData] = useState(false)
  const [envRows, setEnvRows] = useState([])
  const [envError, setEnvError] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [updatedAt, setUpdatedAt] = useState(null)
  const [reloadKey, setReloadKey] = useState(0)
  const [usageKind, setUsageKind] = useState('route')

  useConsoleLoad((isCancelled) => {
    setLoading(true)
    setError('')
    setEnvError('')
    Promise.allSettled([dashboard.get(), environments.list()]).then(([dashResult, envResult]) => {
      if (isCancelled()) return
      if (dashResult.status === 'fulfilled') {
        setData(dashResult.value || EMPTY_DASHBOARD)
        setHasData(true)
        setUpdatedAt(new Date())
      } else {
        setError(errorMessage(dashResult.reason, '加载工作台失败'))
      }
      if (envResult.status === 'fulfilled') {
        setEnvRows(envResult.value || [])
        setEnvError('')
      } else {
        setEnvError(errorMessage(envResult.reason, '环境配置加载失败'))
      }
      setLoading(false)
    })
  }, [reloadKey])

  const unavailable = Boolean(error) && !hasData
  const series = data.trend?.length ? data.trend : (data.usage_series || [])
  const mcpSeries = data.mcp_usage_series || []
  const max = Math.max(1, ...series.map((point) => Number(point.request_count || 0)))
  const mcpMax = Math.max(1, ...mcpSeries.map((point) => Number(point.request_count || 0)))
  const total = series.reduce((sum, point) => sum + Number(point.request_count || 0), 0)
  const mcpTotal = data.mcp_request_count == null
    ? mcpSeries.reduce((sum, point) => sum + Number(point.request_count || 0), 0)
    : Number(data.mcp_request_count)
  const currentEnv = envRows.find((row) => row.name === environment)
  const envUnknown = Boolean(envError) || (!loading && !currentEnv)
  const liveSync = currentEnv ? Boolean(currentEnv.live_sync) : environment !== 'prod'
  const isEmpty = hasData && !error && Number(data.service_count || 0) === 0 && Number(data.route_count || 0) === 0
  const firingAlerts = (data.recent_alerts || []).filter((row) => row.status === 'firing')
  const recentAlerts = useMemo(() => {
    const rows = [...(data.recent_alerts || [])]
    rows.sort((left, right) => {
      if (left.status === 'firing' && right.status !== 'firing') return -1
      if (left.status !== 'firing' && right.status === 'firing') return 1
      return 0
    })
    return rows
  }, [data.recent_alerts])

  const usageRows = useMemo(() => {
    if (usageKind === 'service') {
      return (data.service_usage || []).map((row) => ({
        ...row,
        key: row.service_id || row.service_name,
        kind: 'service',
        name: row.service_name || row.service_id,
      }))
    }
    if (usageKind === 'mcp') {
      return (data.mcp_server_usage || []).map((row) => ({
        ...row,
        key: row.mcp_server_id || row.mcp_server_name,
        kind: 'mcp',
        name: row.mcp_server_name || row.mcp_server_id,
      }))
    }
    return (data.route_usage || []).map((row) => ({
      ...row,
      key: row.route_id || row.route_name,
      kind: 'route',
      name: row.route_name || row.route_id,
    }))
  }, [data.mcp_server_usage, data.route_usage, data.service_usage, usageKind])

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

  const resourceItems = [
    { key: 'tenant', title: '租户', value: data.tenant_count, to: role === 'platform_admin' ? '/tenants' : null },
    { key: 'service', title: '服务', value: data.service_count, to: '/services' },
    { key: 'route', title: '路由', value: data.route_count, to: '/routes' },
    { key: 'credential', title: '凭证', value: data.credential_count, to: '/credentials' },
  ]

  const errorLogsLink = (row) => {
    const count = metricText(row.error_count, unavailable)
    if (unavailable || count === '—' || Number(row.error_count || 0) <= 0) {
      return <span className="tabular-nums">{count}</span>
    }
    if (row.kind === 'route') {
      return <Link className="dashboard-error-link" to={requestLogsPath({ route: row.route_id || row.route_name, kind: 'api' })}>{count}</Link>
    }
    if (row.kind === 'mcp') {
      return <Link className="dashboard-error-link" to={requestLogsPath({ route: row.mcp_server_id || row.mcp_server_name, kind: 'mcp' })}>{count}</Link>
    }
    const relatedRoute = (data.route_usage || [])
      .filter((item) => item.service_name && item.service_name === row.service_name)
      .sort((left, right) => Number(right.error_count || 0) - Number(left.error_count || 0))[0]
    if (relatedRoute) {
      return <Link className="dashboard-error-link" to={requestLogsPath({ route: relatedRoute.route_id || relatedRoute.route_name, kind: 'api' })}>{count}</Link>
    }
    return <Link className="dashboard-error-link" to={requestLogsPath({ kind: 'api' })}>{count}</Link>
  }

  return (
    <div className="dashboard-page">
      <PageHeader
        title="工作台"
        description="先看告警和用量，再决定接入、排障或发布。"
        extra={(
          <Space wrap className="dashboard-header-extra">
            <span className="muted-text timestamp-cell">
              最后更新 {updatedAt ? formatTime(updatedAt) : '—'}
            </span>
            <Button icon={<ReloadOutlined />} onClick={() => setReloadKey((value) => value + 1)} loading={loading}>
              刷新
            </Button>
            {hasData && !isEmpty ? (
              <>
                <Link to="/guide"><Button type="primary">接入 API</Button></Link>
                <Link to="/mcp/new"><Button>接入 MCP Server</Button></Link>
              </>
            ) : null}
          </Space>
        )}
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      {envError ? (
        <Alert
          type="warning"
          showIcon
          className="mb-md"
          message="环境配置暂不可用"
          description="当前无法确认该环境是立即生效还是需要发布。请稍后重试，不要把保存状态当成已知。"
        />
      ) : null}
      {environment === 'prod' ? (
        <p className="dashboard-prod-line">
          当前为 prod，保存与发布的区别见顶部提示。发布请到 <Link to="/versions">发布中心</Link>。
        </p>
      ) : envError ? null : !envUnknown ? (
        <Alert
          type={liveSync ? 'info' : 'warning'}
          showIcon
          className="mb-md"
          message={liveSync ? '保存后立即生效' : '保存为期望配置'}
          description={saveStatusCopy(environment, liveSync)}
        />
      ) : (
        <Alert
          type="warning"
          showIcon
          className="mb-md"
          message="保存状态未知"
          description="环境配置未返回当前环境，无法判断保存后是否立即生效。"
        />
      )}
      {isEmpty ? (
        <section className="dashboard-panel mb-lg">
          <h2 className="dashboard-section-title">开始接入</h2>
          <EmptyState description="当前环境还没有 API。先在 API 列表创建目录并映射服务与路由，或接入一个 MCP Server。" />
          <Space wrap>
            <Link to="/guide"><Button type="primary">接入 API</Button></Link>
            <Link to="/apis"><Button>查看 API 列表</Button></Link>
            <Link to="/services"><Button>服务（高级）</Button></Link>
            <Link to="/mcp/new"><Button>接入 MCP Server</Button></Link>
          </Space>
        </section>
      ) : null}

      <section className="dashboard-section">
        <div className="dashboard-section-header">
          <h2 className="dashboard-section-title">最近告警</h2>
          <Space>
            <span className="muted-text tabular-nums">
              告警中 {unavailable ? '—' : metricText(data.recent_alert_count ?? firingAlerts.length, false)}
            </span>
            <Link to="/alerts">查看历史</Link>
          </Space>
        </div>
        {unavailable ? (
          <div className="dashboard-panel muted-text">告警数据暂不可用</div>
        ) : (
          <Table
            size="small"
            pagination={false}
            loading={loading && !hasData}
            locale={{ emptyText: <EmptyState description="最近没有告警" /> }}
            rowKey="id"
            dataSource={recentAlerts}
            scroll={compact ? undefined : { x: 720 }}
            columns={[
              { title: '时间', dataIndex: 'fired_at', className: 'timestamp-cell', render: formatTime },
              { title: '规则', dataIndex: 'rule_name', render: (value) => <EllipsisText value={value} maxWidth={compact ? 140 : 160} /> },
              ...(compact ? [] : [{ title: '指标', dataIndex: 'metric' }]),
              ...(compact ? [] : [{ title: '当前值', dataIndex: 'value', align: 'right', className: 'tabular-nums' }]),
              { title: '状态', dataIndex: 'status', render: (value) => <StatusTag value={value} /> },
            ]}
          />
        )}
      </section>

      <section className="dashboard-section">
        <div className="resource-strip">
          {resourceItems.map((item) => {
            const value = loading && !hasData ? null : metricText(item.value, unavailable)
            const body = (
              <>
                <span className="resource-strip-label">{item.title}</span>
                {loading && !hasData ? <Skeleton.Button active size="small" /> : (
                  <span className="resource-strip-value tabular-nums">{typeof value === 'number' ? <NumberFlow value={value} /> : value}</span>
                )}
              </>
            )
            if (item.to) {
              return <Link key={item.key} to={item.to} className="resource-strip-item">{body}</Link>
            }
            return <div key={item.key} className="resource-strip-item">{body}</div>
          })}
        </div>
      </section>

      <section className="dashboard-section">
        <div className="dashboard-section-header">
          <h2 className="dashboard-section-title">近 7 日调用</h2>
        </div>
        {canExport ? (
          <div className="dashboard-export page-toolbar">
            <DatePicker.RangePicker value={exportRange} onChange={setExportRange} />
            <Button type="primary" loading={exporting} onClick={onExport}>导出 CSV</Button>
            <span className="muted-text">按日期范围导出 REST 与 MCP 用量。仅平台管理员和租户管理员可导出，文件不含密钥。</span>
          </div>
        ) : null}
        <div className="dashboard-trend-grid">
          <div className="dashboard-panel">
            <div className="dashboard-section-header">
              <h3 className="dashboard-panel-title">REST 调用</h3>
              <span className="tabular-nums">合计 {unavailable ? '—' : (loading && !hasData ? '—' : total)}</span>
            </div>
            {loading && !hasData ? <Skeleton active paragraph={{ rows: 4 }} /> : (
              <UsageTrend series={series} max={max} empty="近 7 日还没有 REST 调用数据" color="#1677ff" unavailable={unavailable} />
            )}
          </div>
          <div className="dashboard-panel">
            <div className="dashboard-section-header">
              <h3 className="dashboard-panel-title">MCP 调用</h3>
              <span className="tabular-nums">合计 {unavailable ? '—' : (loading && !hasData ? '—' : mcpTotal)}</span>
            </div>
            {loading && !hasData ? <Skeleton active paragraph={{ rows: 4 }} /> : (
              <UsageTrend series={mcpSeries} max={mcpMax} empty="近 7 日还没有 MCP 调用数据" color="#13c2c2" unavailable={unavailable} />
            )}
          </div>
        </div>
      </section>

      <section className="dashboard-section">
        <div className="dashboard-section-header">
          <h2 className="dashboard-section-title">用量 Top 10</h2>
          <Segmented
            value={usageKind}
            onChange={setUsageKind}
            options={[
              { value: 'route', label: '按路由' },
              { value: 'service', label: '按服务' },
              { value: 'mcp', label: '按 MCP Server' },
            ]}
          />
        </div>
        {unavailable ? (
          <div className="dashboard-panel muted-text">用量明细暂不可用</div>
        ) : (
          <Table
            key={usageKind}
            size="small"
            loading={loading && !hasData}
            rowKey="key"
            dataSource={usageRows}
            scroll={compact ? undefined : { x: 640 }}
            pagination={{
              pageSize: 10,
              hideOnSinglePage: true,
              showSizeChanger: false,
            }}
            locale={{
              emptyText: (
                <EmptyState
                  description={usageKind === 'mcp' ? '暂无 MCP 用量' : usageKind === 'service' ? '暂无服务用量' : '暂无路由用量'}
                />
              ),
            }}
            columns={[
              {
                title: usageKind === 'mcp' ? 'MCP Server' : usageKind === 'service' ? '服务' : '路由',
                dataIndex: 'name',
                render: (_, row) => {
                  const label = compact
                    ? <span className="dashboard-usage-name">{row.name || '-'}</span>
                    : <EllipsisText value={row.name} maxWidth={180} />
                  if (row.kind === 'service' && row.service_id) {
                    return <Link to={`/services/${row.service_id}`}>{label}</Link>
                  }
                  if (row.kind === 'mcp' && row.mcp_server_id) {
                    return <Link to={`/mcp/${row.mcp_server_id}`}>{label}</Link>
                  }
                  if (row.kind === 'route') {
                    return <Link to="/routes">{label}</Link>
                  }
                  return label
                },
              },
              ...(usageKind === 'route' && !compact ? [{
                title: '服务',
                dataIndex: 'service_name',
                render: (value) => <EllipsisText value={value} maxWidth={140} />,
              }] : []),
              {
                title: '调用',
                dataIndex: 'request_count',
                align: 'right',
                className: 'tabular-nums',
                defaultSortOrder: 'descend',
                sorter: (left, right) => compareNumber(left, right, 'request_count'),
              },
              {
                title: '错误',
                dataIndex: 'error_count',
                align: 'right',
                className: 'tabular-nums',
                sorter: (left, right) => compareNumber(left, right, 'error_count'),
                render: (_, row) => errorLogsLink(row),
              },
              {
                title: '延迟 ms',
                dataIndex: 'avg_latency_ms',
                align: 'right',
                className: 'tabular-nums',
                sorter: (left, right) => compareNumber(left, right, 'avg_latency_ms'),
                render: (value) => metricText(value, false),
              },
            ]}
          />
        )}
      </section>
    </div>
  )
}
