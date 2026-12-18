import { useEffect, useState } from 'react'
import { Table, Button, Modal, Form, Input, InputNumber, Select, Space, Popconfirm, message, Tag } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { tenants } from '../api/client'

export default function TenantsPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = () => {
    setLoading(true)
    tenants.list().then(setList).catch(() => {}).finally(() => setLoading(false))
  }
  useEffect(load, [])

  const onCreate = async (values) => {
    try {
      await tenants.create(values)
      message.success('创建成功'); setOpen(false); form.resetFields(); load()
    } catch (err) {
      message.error(err?.response?.data?.error || '创建失败')
    }
  }

  const columns = [
    { title: '名称', dataIndex: 'name' },
    { title: '编码', dataIndex: 'code' },
    { title: '套餐', dataIndex: 'plan' },
    { title: '路由配额', dataIndex: 'quota_routes' },
    { title: 'QPS 配额', dataIndex: 'quota_qps' },
    { title: '状态', dataIndex: 'status', width: 90, render: (v) => <Tag color={v === 'active' ? 'green' : 'default'}> {v} </Tag> },
  ]

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建租户</Button>
      </Space>
      <Table rowKey="id" loading={loading} dataSource={list} columns={columns} size="middle" />
      <Modal title="新建租户" open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} destroyOnClose>
        <Form form={form} layout="vertical" onFinish={onCreate} initialValues={{ plan: 'free', quota_routes: 50, quota_qps: 100 }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="code" label="编码" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="plan" label="套餐"><Select options={[{ value: 'free', label: '免费版' }, { value: 'pro', label: '专业版' }, { value: 'enterprise', label: '企业版' }]} /></Form.Item>
          <Form.Item name="quota_routes" label="路由配额"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="quota_qps" label="QPS 配额"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
