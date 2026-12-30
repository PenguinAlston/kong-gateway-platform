import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Alert, Button, Form, Input, Select, Table, Tag } from 'antd'
import { requestLogs, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import PageHeader from '../components/PageHeader'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import ListFilterSummary from '../components/ListFilterSummary'
import { formatTime } from '../utils/format'
import { isLoadFailedEmpty } from '../utils/listState'

const PAGE_SIZE = 50

function statusColor(status) {
  if (status >= 500) return 'red'
  if (status >= 400) return 'orange'
  if (status >= 200) return 'green'
  return 'default'
}

function filtersFromSearch(searchParams) {
  const page = Number.parseInt(String(searchParams.get('page') || ''), 10)
  return {
    tenant_id: String(searchParams.get('tenant_id') || '').trim(),
    route: String(searchParams.get('route') || '').trim(),
    status: String(searchParams.get('status') || '').trim(),
    kind: String(searchParams.get('kind') || '').trim(),
    request_id: String(searchParams.get('request_id') || '').trim(),
    page: Number.isFinite(page) && page > 0 ? page : 1,
  }
}

function compactFilters(filters) {
  const next = {}
  Object.entries(filters).forEach(([key, value]) => {
    if (key === 'page') {
      if (Number(value) > 1) next.page = String(value)
      return
    }
    if (value) next[key] = value
  })
  return next
}

export default function RequestLogsPage() {
  const { role, tenantID } = useConsole()
  const [searchParams, setSearchParams] = useSearchParams()
  const [page, setPage] = useState({ items: [], total: 0, limit: PAGE_SIZE, offset: 0, retention: '7 days', retention_days: 7 })
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [filters, setFilters] = useState(() => filtersFromSearch(searchParams))
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const searchKey = searchParams.toString()

  const load = (params = filters, offset = 0, isCancelled = () => false) => {
    setLoading(true)
    setError('')
    requestLogs.list({ ...compactFilters({ ...params, page: 1 }), limit: PAGE_SIZE, offset })
      .then((result) => {
        if (!isCancelled()) {
          setPage(result?.items ? result : { items: [], total: 0, limit: PAGE_SIZE, offset, retention: '7 days', retention_days: 7 })
        }
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载请求日志失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }

  useEffect(() => {
    const next = filtersFromSearch(searchParams)
    setFilters(next)
    form.setFieldsValue(next)
    // searchParams is read from the latest URL; searchKey is the stable trigger.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [form, searchKey])

  useConsoleLoad((isCancelled) => {
    const next = filtersFromSearch(searchParams)
    load(next, (next.page - 1) * PAGE_SIZE, isCancelled)
  }, [reloadKey, searchKey])

  const applyFilters = (next) => {
    setFilters(next)
    setSearchParams(compactFilters(next), { replace: true })
  }

  const hasFilters = Boolean(filters.route || filters.status || filters.kind || filters.tenant_id || filters.request_id)
  const retention = page.retention || `${page.retention_days || 7} days`
  const hideTable = isLoadFailedEmpty(error, page.items)
  const resetFilters = () => {
    form.resetFields()
    applyFilters({ tenant_id: '', route: '', status: '', kind: '', request_id: '', page: 1 })
  }

  return (
    <div>
      <PageHeader
        title="请求日志"
        description={`检索最近的 API 与 MCP 请求。可按租户、路由、状态和 Request ID 筛选。日志保留 ${retention}，存储的请求头已去除密钥。`}
      />
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message={`保留 ${retention}`}
        description="Authorization、API Key、Cookie 和运行时密钥不会写入请求日志。超过保留期的记录会被删除。"
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <Form
        form={form}
        layout="inline"
        className="page-toolbar"
        initialValues={filters}
        onFinish={(values) => {
          const next = {
            tenant_id: String(values.tenant_id || '').trim(),
            route: String(values.route || '').trim(),
            status: String(values.status || '').trim(),
            kind: String(values.kind || '').trim(),
            request_id: String(values.request_id || '').trim(),
            page: 1,
          }
          applyFilters(next)
        }}
      >
        {role === 'platform_admin' && !tenantID ? (
          <Form.Item name="tenant_id" label="租户"><Input placeholder="租户 ID" allowClear /></Form.Item>
        ) : null}
        <Form.Item name="request_id" label="Request ID"><Input placeholder="X-Request-ID" allowClear /></Form.Item>
        <Form.Item name="route" label="路由"><Input placeholder="路由 ID、名称或路径" allowClear /></Form.Item>
        <Form.Item name="status" label="状态"><Input placeholder="如 200 或 500" allowClear /></Form.Item>
        <Form.Item name="kind" label="类型">
          <Select
            allowClear
            placeholder="API / MCP"
            style={{ width: 140 }}
            options={[
              { value: 'api', label: 'API' },
              { value: 'mcp', label: 'MCP' },
            ]}
          />
        </Form.Item>
        <Button type="primary" htmlType="submit">筛选</Button>
        <Button onClick={resetFilters}>重置</Button>
      </Form>
      <ListFilterSummary
        failed={Boolean(error) && !(page.items || []).length}
        count={hideTable ? null : (page.total || 0)}
        onReset={resetFilters}
        chips={[
          { key: 'tenant_id', label: '租户', value: filters.tenant_id },
          { key: 'request_id', label: 'Request ID', value: filters.request_id },
          { key: 'route', label: '路由', value: filters.route },
          { key: 'status', label: '状态', value: filters.status },
          { key: 'kind', label: '类型', value: filters.kind === 'mcp' ? 'MCP' : filters.kind === 'api' ? 'API' : '' },
        ]}
      />
      {hideTable ? null : (
        <div className="table-scroll">
        <Table
          rowKey="id"
          loading={loading}
          dataSource={page.items || []}
          size="middle"
          scroll={{ x: 1080 }}
          locale={{
            emptyText: (
              <EmptyState
                filtered={hasFilters}
                onReset={resetFilters}
                description={hasFilters ? undefined : '还没有请求日志'}
              />
            ),
          }}
          pagination={{
            current: filters.page || 1,
            pageSize: page.limit || PAGE_SIZE,
            total: page.total || 0,
            showSizeChanger: false,
            onChange: (current) => applyFilters({ ...filters, page: current }),
          }}
          expandable={{
            expandedRowRender: (row) => (
              <Table
                size="small"
                pagination={false}
                rowKey="name"
                dataSource={Object.entries(row.request_headers || {}).map(([name, value]) => ({ name, value }))}
                locale={{ emptyText: '没有请求头' }}
                columns={[
                  { title: '请求头', dataIndex: 'name', width: 220 },
                  { title: '值', dataIndex: 'value', render: (value) => <EllipsisText value={value} maxWidth={420} /> },
                ]}
              />
            ),
          }}
          columns={[
            { title: '时间', dataIndex: 'created_at', width: 200, className: 'timestamp-cell', render: formatTime },
            { title: 'Request ID', dataIndex: 'request_id', width: 180, render: (value) => <EllipsisText value={value || '-'} maxWidth={160} code /> },
            { title: '租户', dataIndex: 'tenant_id', width: 140, render: (value) => <EllipsisText value={value} maxWidth={120} code /> },
            { title: '类型', dataIndex: 'kind', width: 80, render: (value) => <Tag>{value === 'mcp' ? 'MCP' : 'API'}</Tag> },
            { title: '路由', dataIndex: 'route_name', render: (value, row) => <EllipsisText value={value || row.mcp_server_name || row.path} maxWidth={180} /> },
            { title: '方法', dataIndex: 'method', width: 90 },
            { title: '路径', dataIndex: 'path', render: (value) => <EllipsisText value={value} maxWidth={200} code /> },
            { title: '状态', dataIndex: 'status', width: 90, render: (value) => <Tag color={statusColor(value)}>{value}</Tag> },
            { title: '延迟 ms', dataIndex: 'latency_ms', width: 100, className: 'tabular-nums', align: 'right' },
          ]}
        />
        </div>
      )}
    </div>
  )
}
