import { useState } from 'react'
import { Button, Form, Input, Table, message } from 'antd'
import { auditLogs, errorMessage } from '../api/client'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import PageHeader from '../components/PageHeader'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import { formatTime } from '../utils/format'
import { isLoadFailedEmpty } from '../utils/listState'

function showValue(value) {
  if (value == null) return ''
  if (typeof value === 'string') return value
  try {
    return JSON.stringify(value)
  } catch {
    return String(value)
  }
}

export default function AuditLogsPage() {
  const [page, setPage] = useState({ items: [], total: 0, limit: 50, offset: 0 })
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [filters, setFilters] = useState({})
  const [exporting, setExporting] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()

  const load = (params = filters, offset = 0, isCancelled = () => false) => {
    setLoading(true)
    setError('')
    auditLogs.list({ ...params, limit: 50, offset })
      .then((result) => {
        if (!isCancelled()) setPage(result?.items ? result : { items: result || [], total: (result || []).length, limit: 50, offset })
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad((isCancelled) => { load(filters, 0, isCancelled) }, [reloadKey])

  const onExport = async (format) => {
    setExporting(format)
    try {
      const doc = await auditLogs.export({ ...filters, format })
      const blob = new Blob([doc.content || ''], { type: format === 'csv' ? 'text/csv;charset=utf-8' : 'application/json' })
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = doc.filename || `audit-logs.${format}`
      link.click()
      URL.revokeObjectURL(url)
      message.success(`已导出 ${format.toUpperCase()}`)
    } catch (err) {
      message.error(errorMessage(err, '导出失败'))
    } finally {
      setExporting('')
    }
  }

  const hasFilters = Boolean(filters.action || filters.resource_type || filters.user_id)
  const hideTable = isLoadFailedEmpty(error, page.items)

  return (
    <div>
      <PageHeader title="审计日志" description="按动作、资源类型和用户筛选变更记录，并导出 JSON 或 CSV。" />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <Form
        form={form}
        layout="inline"
        className="page-toolbar"
        onFinish={(values) => {
          const next = {
            action: String(values.action || '').trim(),
            resource_type: String(values.resource_type || '').trim(),
            user_id: String(values.user_id || '').trim(),
          }
          setFilters(next)
          load(next, 0)
        }}
      >
        <Form.Item name="action" label="动作"><Input placeholder="如 service.create" allowClear /></Form.Item>
        <Form.Item name="resource_type" label="资源类型"><Input placeholder="service / route" allowClear /></Form.Item>
        <Form.Item name="user_id" label="用户 ID"><Input placeholder="用户 ID" allowClear /></Form.Item>
        <Button type="primary" htmlType="submit">筛选</Button>
        <Button onClick={() => { form.resetFields(); setFilters({}); load({}, 0) }}>重置</Button>
        <Button loading={exporting === 'json'} onClick={() => onExport('json')}>导出 JSON</Button>
        <Button loading={exporting === 'csv'} onClick={() => onExport('csv')}>导出 CSV</Button>
      </Form>
      {hideTable ? null : (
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
              onReset={() => { form.resetFields(); setFilters({}); load({}, 0) }}
              description={hasFilters ? undefined : '还没有审计记录'}
            />
          ),
        }}
        pagination={{
          current: Math.floor((page.offset || 0) / (page.limit || 50)) + 1,
          pageSize: page.limit || 50,
          total: page.total || 0,
          onChange: (current) => load(filters, (current - 1) * (page.limit || 50)),
        }}
        expandable={{
          expandedRowRender: (row) => (
            <Table
              size="small"
              pagination={false}
              rowKey="field"
              dataSource={row.changes || []}
              locale={{ emptyText: '没有字段级差异' }}
              columns={[
                { title: '字段', dataIndex: 'field', width: 180 },
                { title: '变更前', dataIndex: 'before', render: (value) => <EllipsisText value={showValue(value)} maxWidth={280} /> },
                { title: '变更后', dataIndex: 'after', render: (value) => <EllipsisText value={showValue(value)} maxWidth={280} /> },
              ]}
            />
          ),
        }}
        columns={[
          { title: '时间', dataIndex: 'created_at', width: 220, className: 'timestamp-cell', render: formatTime },
          { title: '用户', dataIndex: 'username', width: 120 },
          { title: '动作', dataIndex: 'action', width: 180, render: (value) => <EllipsisText value={value} maxWidth={160} /> },
          { title: '资源', dataIndex: 'resource_type', width: 140 },
          { title: '资源 ID', dataIndex: 'resource_id', render: (value) => <EllipsisText value={value} maxWidth={180} code /> },
          { title: '差异字段', dataIndex: 'changes', render: (value) => <EllipsisText value={(value || []).map((item) => item.field).join(', ')} maxWidth={220} /> },
        ]}
      />
      )}
    </div>
  )
}
