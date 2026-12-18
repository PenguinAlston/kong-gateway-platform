import { useEffect, useState } from 'react'
import { Table, Button, Modal, Form, Input, Select, Space, Popconfirm, message, Tag } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { routes, services } from '../api/client'

export default function RoutesPage() {
  const [list, setList] = useState([])
  const [svcList, setSvcList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = () => {
    setLoading(true)
    Promise.all([routes.list(), services.list()]).then(([r, s]) => {
      setList(r); setSvcList(s)
    }).catch(() => {}).finally(() => setLoading(false))
  }
  useEffect(load, [])

  const onCreate = async (values) => {
    try {
      await routes.create({ ...values, paths: values.paths.split('\n').map((p) => p.trim()).filter(Boolean) })
      message.success('创建成功'); setOpen(false); form.resetFields(); load()
    } catch (err) {
      message.error(err?.response?.data?.error || '创建失败')
    }
  }

  const onDelete = async (id) => {
    try { await routes.remove(id); message.success('已删除'); load() } catch (err) { message.error(err?.response?.data?.error || '删除失败') }
  }

  const columns = [
    { title: '名称', dataIndex: 'name' },
    { title: '所属服务', dataIndex: 'service_id' },
    { title: '路径', dataIndex: 'paths', render: (v) => Array.isArray(v) ? v.join(' / ') : v },
    { title: '方法', dataIndex: 'methods', render: (v) => Array.isArray(v) ? v.join(', ') : (v || '全部') },
    { title: '状态', dataIndex: 'status', width: 90, render: (v) => <Tag color={v === 'active' ? 'green' : 'default'}> {v} </Tag> },
    { title: '操作', width: 100, render: (_, r) => (
      <Popconfirm title="确认删除？" onConfirm={() => onDelete(r.id)}><Button type="link" danger size="small">删除</Button></Popconfirm>
    ) },
  ]

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建路由</Button>
      </Space>
      <Table rowKey="id" loading={loading} dataSource={list} columns={columns} size="middle" />
      <Modal title="新建路由" open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} destroyOnClose width={640}>
        <Form form={form} layout="vertical" onFinish={onCreate}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="service_id" label="所属服务" rules={[{ required: true }]}>
            <Select options={svcList.map((s) => ({ value: s.id, label: s.name }))} />
          </Form.Item>
          <Form.Item name="paths" label="路径（每行一个）" rules={[{ required: true }]}>
            <Input.TextArea rows={4} placeholder={"/api/user/**"} />
          </Form.Item>
          <Form.Item name="methods" label="方法（可选）">
            <Select mode="multiple" options={['GET','POST','PUT','DELETE','PATCH'].map((m) => ({ value: m, label: m }))} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
