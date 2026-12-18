import { useEffect, useState } from 'react'
import { Table, Button, Modal, Form, Input, Space, Popconfirm, message, Tag, Typography } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { credentials } from '../api/client'

const { Paragraph } = Typography

export default function CredentialsPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [newKey, setNewKey] = useState(null)
  const [form] = Form.useForm()

  const load = () => {
    setLoading(true)
    credentials.list().then(setList).catch(() => {}).finally(() => setLoading(false))
  }
  useEffect(load, [])

  const onCreate = async (values) => {
    try {
      const res = await credentials.create(values)
      setNewKey(res.api_key)
      message.success('创建成功'); form.resetFields(); load()
    } catch (err) {
      message.error(err?.response?.data?.error || '创建失败')
    }
  }

  const onRevoke = async (id) => {
    try { await credentials.revoke(id); message.success('已吊销'); load() } catch (err) { message.error(err?.response?.data?.error || '吊销失败') }
  }

  const columns = [
    { title: '名称', dataIndex: 'name' },
    { title: '类型', dataIndex: 'type', width: 90 },
    { title: '状态', dataIndex: 'status', width: 90, render: (v) => <Tag color={v === 'active' ? 'green' : 'default'}> {v} </Tag> },
    { title: '创建时间', dataIndex: 'created_at' },
    { title: '操作', width: 100, render: (_, r) => r.status === 'active' ? (
      <Popconfirm title="确认吊销？" onConfirm={() => onRevoke(r.id)}><Button type="link" danger size="small">吊销</Button></Popconfirm>
    ) : '-' },
  ]

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => { setNewKey(null); setOpen(true) }}>签发 API Key</Button>
      </Space>
      <Table rowKey="id" loading={loading} dataSource={list} columns={columns} size="middle" />
      <Modal
        title="签发 API Key"
        open={open}
        destroyOnClose
        okText={newKey ? '关闭' : '签发'}
        onCancel={() => setOpen(false)}
        onOk={() => { if (newKey) { setOpen(false); return } form.submit() }}
      >
        {newKey ? (
          <div>
            <Paragraph copyable strong> {newKey} </Paragraph>
            <p style={{ color: '#999' }} >请立即复制保存，关闭后无法再次查看完整密钥。</p>
          </div>
        ) : (
          <Form form={form} layout="vertical" onFinish={onCreate}>
            <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input placeholder="如生产环境调用方" /></Form.Item>
          </Form>
        )}
      </Modal>
    </div>
  )
}
