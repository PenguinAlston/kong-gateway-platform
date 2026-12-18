import { useEffect, useState } from 'react'
import { Button, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Table, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { errorMessage, services } from '../api/client'

const environments = [
  { value: 'dev', label: 'dev' },
  { value: 'staging', label: 'staging' },
  { value: 'prod', label: 'prod' },
]

export default function ServicesPage() {
  const [list, setList] = useState([])
  const [environment, setEnvironment] = useState('')
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = () => {
    setLoading(true)
    services.list(environment || undefined)
      .then((rows) => setList(rows || []))
      .catch((err) => message.error(errorMessage(err, '加载失败')))
      .finally(() => setLoading(false))
  }
  useEffect(load, [environment])

  const onCreate = async (values) => {
    try {
      await services.create(values)
      message.success('创建成功')
      setOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '创建失败'))
    }
  }

  const onDelete = async (id) => {
    try {
      await services.remove(id)
      message.success('已删除')
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    }
  }

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        <Select allowClear placeholder="环境" style={{ width: 140 }} options={environments} onChange={(value) => setEnvironment(value || '')} />
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建服务</Button>
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '环境', dataIndex: 'environment', width: 100 },
          { title: '协议', dataIndex: 'protocol', width: 80 },
          { title: '主机', dataIndex: 'host' },
          { title: '端口', dataIndex: 'port', width: 80 },
          { title: '路径', dataIndex: 'path' },
          { title: '状态', dataIndex: 'status', width: 90, render: (v) => <Tag color={v === 'active' ? 'green' : 'default'}>{v}</Tag> },
          { title: '操作', width: 100, render: (_, row) => (
            <Popconfirm title="确认删除？" onConfirm={() => onDelete(row.id)}>
              <Button type="link" danger size="small">删除</Button>
            </Popconfirm>
          ) },
        ]}
      />
      <Modal title="新建服务" open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} destroyOnClose>
        <Form form={form} layout="vertical" onFinish={onCreate} initialValues={{ protocol: 'http', port: 80, path: '/', environment: 'dev' }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="environment" label="环境"><Select options={environments} /></Form.Item>
          <Form.Item name="protocol" label="协议"><Select options={[{ value: 'http' }, { value: 'https' }]} /></Form.Item>
          <Form.Item name="host" label="主机" rules={[{ required: true }]}><Input placeholder="backend.internal" /></Form.Item>
          <Form.Item name="port" label="端口"><InputNumber min={1} max={65535} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="path" label="路径"><Input /></Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
