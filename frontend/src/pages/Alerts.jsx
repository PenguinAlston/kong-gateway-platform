import { useState } from 'react'
import { Button, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Table, Tabs, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { alertEvents, alertRules, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useConsoleLoad } from '../hooks/useConsoleLoad'

export default function AlertsPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [history, setHistory] = useState({ items: [], total: 0 })
  const [form] = Form.useForm()
  const { canWrite } = useConsole()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    alertRules.list()
      .then((rows) => {
        if (!isCancelled()) setList(rows || [])
      })
      .catch((err) => {
        if (!isCancelled()) message.error(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
    alertEvents.list({ limit: 50, offset: 0 })
      .then((page) => {
        if (!isCancelled()) setHistory(page || { items: [], total: 0 })
      })
      .catch(() => {
        if (!isCancelled()) setHistory({ items: [], total: 0 })
      })
  }
  useConsoleLoad(load)

  const onCreate = async (values) => {
    try {
      await alertRules.create(values)
      message.success('规则已创建')
      setOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '创建失败'))
    }
  }

  const onDelete = async (id) => {
    try {
      await alertRules.remove(id)
      message.success('已删除')
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    }
  }

  return (
    <div>
      <Tabs items={[
        { key: 'rules', label: '规则', children: (
      <div>
      <Space style={{ marginBottom: 16 }}>
        {canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建告警</Button>}
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '指标', dataIndex: 'metric' },
          { title: '阈值', dataIndex: 'threshold' },
          { title: '窗口(分钟)', dataIndex: 'window_minutes' },
          { title: 'Webhook', dataIndex: 'webhook_url' },
          { title: '启用', dataIndex: 'enabled', render: (v) => <Tag color={v ? 'green' : 'default'}>{v ? '是' : '否'}</Tag> },
          { title: '操作', width: 100, render: (_, row) => canWrite ? (
            <Popconfirm title="确认删除？" onConfirm={() => onDelete(row.id)}>
              <Button type="link" danger size="small">删除</Button>
            </Popconfirm>
          ) : null },
        ]}
      />
      <Modal title="新建告警" open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} destroyOnClose>
        <Form form={form} layout="vertical" onFinish={onCreate} initialValues={{ metric: 'error_rate', threshold: 5, window_minutes: 5 }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="metric" label="指标">
            <Select options={[{ value: 'error_rate', label: '错误率 %' }, { value: 'latency_ms', label: '平均延迟 ms' }]} />
          </Form.Item>
          <Form.Item name="threshold" label="阈值" rules={[{ required: true }]}><InputNumber style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="window_minutes" label="冷却窗口（分钟）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="webhook_url" label="Webhook URL" rules={[{ required: true }]}><Input /></Form.Item>
        </Form>
      </Modal>
      </div>
        ) },
        { key: 'history', label: '历史', children: (
          <Table
            rowKey="id"
            dataSource={history.items || []}
            size="middle"
            pagination={false}
            columns={[
              { title: '时间', dataIndex: 'fired_at' },
              { title: '规则', dataIndex: 'rule_name' },
              { title: '指标', dataIndex: 'metric' },
              { title: '阈值', dataIndex: 'threshold' },
              { title: '当前值', dataIndex: 'value' },
              { title: '状态', dataIndex: 'status', render: (value) => <Tag color={value === 'firing' ? 'red' : 'default'}>{value}</Tag> },
              { title: '说明', dataIndex: 'message' },
            ]}
          />
        ) },
      ]} />
    </div>
  )
}
