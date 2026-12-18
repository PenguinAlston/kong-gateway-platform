import { useEffect, useState } from 'react'
import { Table, Button, Modal, Form, Input, InputNumber, Select, Space, Popconfirm, message, Tag } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { services } from '../api/client'

export default function ServicesPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = () => {
    setLoading(true)
    services.list().then(setList).catch(() => {}).finally(() => setLoading(false))
  }
  useEffect(load, [])

  const onCreate = async (values) => {
    try {
      await services.create(values)
      message.success('创建成功')
      setOpen(false); form.resetFields(); load()
    } catch (err) {
      message.error(err?.response?.data?.error || '创建失败')
    }
  }

  const onDelete = async (id) => {
    try {
      await services.remove(id)
      message.success('已删除')
      load()
    } catch (err) {
      message.error(err?.response?.data?.error || '删除失败')
    }
  }

  const columns = [
    { title: '名称', dataIndex: 'name' },
    { title: '协议', dataIndex: 'protocol', width: 80 },
    { title: '主机', dataIndex: 'host' },
    { title: '端口', dataIndex: 'port', width: 80 },
    { title: '路径', dataIndex: 'path' },
    { title: '状态', dataIndex: 'status', width: 90, render: (v) => <Tag color={v === 'active' ? 'green' : 'default'}> {v} </Tag> },
    { title: '操作', width: 100, render: (_, r) => (
      <Popconfirm title="确认删除？" onConfirm={() => onDelete(r.id)}><Button type="link" danger size="small">删除</Button></Popconfirm>
    ) },
  ]

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建服务</Button>
      </Space>
      <Table rowKey="id" loading={loading} dataSource={list} columns={columns} size="middle" />
      <Modal title="新建服务" open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} destroyOnClose>
        <Form form={form} layout="vertical" onFinish={onCreate} initialValues={{ protocol: 'http', port: 80, path: '/' }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="protocol" label="协议"><Select options={[{ value: 'http' }, { value: 'https' }]} /></Form.Item>
          <Form.Item name="host" label="主机" rules={[{ required: true }]}><Input placeholder="如 backend.internal" /></Form.Item>
          <Form.Item name="port" label="端口"><InputNumber min={1} max={65535} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="path" label="路径"><Input /></Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
