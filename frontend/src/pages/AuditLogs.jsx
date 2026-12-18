import { useState } from 'react'
import { Button, Form, Input, Space, Table, message } from 'antd'
import { auditLogs, errorMessage } from '../api/client'
import { useConsoleLoad } from '../hooks/useConsoleLoad'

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
  const [filters, setFilters] = useState({})
  const [form] = Form.useForm()
  const load = (params = filters, offset = 0, isCancelled = () => false) => {
    setLoading(true)
    auditLogs.list({ ...params, limit: 50, offset })
      .then((result) => {
        if (!isCancelled()) setPage(result?.items ? result : { items: result || [], total: (result || []).length, limit: 50, offset })
      })
      .catch((err) => {
        if (!isCancelled()) message.error(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad((isCancelled) => { load({}, 0, isCancelled) })

  const onExport = async (format) => {
    try {
      const doc = await auditLogs.export({ ...filters, format })
      const blob = new Blob([doc.content || ''], { type: format === 'csv' ? 'text/csv;charset=utf-8' : 'application/json' })
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = doc.filename || `audit-logs.${format}`
      link.click()
      URL.revokeObjectURL(url)
    } catch (err) {
      message.error(errorMessage(err, '导出失败'))
    }
  }

  return (
    <div>
      <Form form={form} layout="inline" style={{ marginBottom: 16 }} onFinish={(values) => { setFilters(values); load(values, 0) }}>
        <Form.Item name="action"><Input placeholder="动作，如 service.create" /></Form.Item>
        <Form.Item name="resource_type"><Input placeholder="资源类型" /></Form.Item>
        <Form.Item name="user_id"><Input placeholder="用户 ID" /></Form.Item>
        <Button type="primary" htmlType="submit">筛选</Button>
        <Button onClick={() => onExport('json')}>导出 JSON</Button>
        <Button onClick={() => onExport('csv')}>导出 CSV</Button>
      </Form>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={page.items || []}
        size="middle"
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
              columns={[
                { title: '字段', dataIndex: 'field', width: 180 },
                { title: '变更前', dataIndex: 'before', render: showValue },
                { title: '变更后', dataIndex: 'after', render: showValue },
              ]}
            />
          ),
        }}
        columns={[
          { title: '时间', dataIndex: 'created_at', width: 220 },
          { title: '用户', dataIndex: 'username', width: 120 },
          { title: '动作', dataIndex: 'action', width: 180 },
          { title: '资源', dataIndex: 'resource_type', width: 140 },
          { title: '资源 ID', dataIndex: 'resource_id' },
          { title: '差异字段', dataIndex: 'changes', render: (value) => (value || []).map((item) => item.field).join(', ') },
        ]}
      />
    </div>
  )
}
