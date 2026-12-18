import { useEffect, useState } from 'react'
import { Button, Form, Input, Space, Table, message } from 'antd'
import { auditLogs, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'

export default function AuditLogsPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [form] = Form.useForm()
  const { epoch } = useConsole()

  const load = (params) => {
    setLoading(true)
    auditLogs.list(params)
      .then((page) => setList(page?.items || page || []))
      .catch((err) => message.error(errorMessage(err, '加载失败')))
      .finally(() => setLoading(false))
  }
  useEffect(() => { load() }, [epoch])

  return (
    <div>
      <Form form={form} layout="inline" style={{ marginBottom: 16 }} onFinish={load}>
        <Form.Item name="action"><Input placeholder="动作，如 service.create" /></Form.Item>
        <Form.Item name="resource_type"><Input placeholder="资源类型" /></Form.Item>
        <Form.Item name="user_id"><Input placeholder="用户 ID" /></Form.Item>
        <Button type="primary" htmlType="submit">筛选</Button>
      </Form>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '时间', dataIndex: 'created_at', width: 220 },
          { title: '用户', dataIndex: 'username', width: 120 },
          { title: '动作', dataIndex: 'action', width: 180 },
          { title: '资源', dataIndex: 'resource_type', width: 140 },
          { title: '资源 ID', dataIndex: 'resource_id' },
          { title: '变更前', dataIndex: 'before', render: (v) => <pre style={{ margin: 0, whiteSpace: 'pre-wrap' }}>{formatJSON(v)}</pre> },
          { title: '变更后', dataIndex: 'after', render: (v) => <pre style={{ margin: 0, whiteSpace: 'pre-wrap' }}>{formatJSON(v)}</pre> },
        ]}
      />
    </div>
  )
}

function formatJSON(value) {
  if (value == null) return ''
  if (typeof value === 'string') return value
  try {
    return JSON.stringify(value)
  } catch {
    return String(value)
  }
}
