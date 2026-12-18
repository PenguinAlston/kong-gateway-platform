import { useEffect, useState } from 'react'
import { Button, Form, Input, Modal, Popconfirm, Select, Space, Table, Tag, Typography, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { credentials, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'

const { Paragraph } = Typography

export default function CredentialsPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [issued, setIssued] = useState(null)
  const [form] = Form.useForm()
  const { epoch, canWrite } = useConsole()

  const load = () => {
    setLoading(true)
    credentials.list()
      .then((rows) => setList(rows || []))
      .catch((err) => message.error(errorMessage(err, '加载失败')))
      .finally(() => setLoading(false))
  }
  useEffect(load, [epoch])

  const onCreate = async (values) => {
    try {
      const res = await credentials.create(values)
      setIssued(res)
      message.success('签发成功')
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '签发失败'))
    }
  }

  const onRevoke = async (id) => {
    try {
      await credentials.revoke(id)
      message.success('已吊销')
      load()
    } catch (err) {
      message.error(errorMessage(err, '吊销失败'))
    }
  }

  const onRotate = async (id) => {
    try {
      const res = await credentials.rotate(id)
      setIssued(res)
      setOpen(true)
      message.success('已轮换')
      load()
    } catch (err) {
      message.error(errorMessage(err, '轮换失败'))
    }
  }

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        {canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={() => { setIssued(null); setOpen(true) }}>签发凭证</Button>}
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '类型', dataIndex: 'type', width: 100 },
          { title: '前缀', dataIndex: 'key_prefix' },
          { title: '状态', dataIndex: 'status', width: 90, render: (v) => <Tag color={v === 'active' ? 'green' : 'default'}>{v}</Tag> },
          { title: '创建时间', dataIndex: 'created_at' },
          { title: '操作', width: 160, render: (_, row) => canWrite && row.status === 'active' ? (
            <Space>
              <Button type="link" size="small" onClick={() => onRotate(row.id)}>轮换</Button>
              <Popconfirm title="确认吊销？" onConfirm={() => onRevoke(row.id)}>
                <Button type="link" danger size="small">吊销</Button>
              </Popconfirm>
            </Space>
          ) : '-' },
        ]}
      />
      <Modal
        title={issued ? '请保存凭证' : '签发凭证'}
        open={open}
        destroyOnClose
        okText={issued ? '关闭' : '签发'}
        onCancel={() => setOpen(false)}
        onOk={() => { if (issued) { setOpen(false); return } form.submit() }}
      >
        {issued ? (
          <div>
            {issued.key && <Paragraph copyable>Issuer: {issued.key}</Paragraph>}
            <Paragraph copyable strong>{issued.secret}</Paragraph>
            <p style={{ color: '#999' }}>关闭后无法再次查看完整密钥。</p>
          </div>
        ) : (
          <Form form={form} layout="vertical" onFinish={onCreate} initialValues={{ type: 'api_key' }}>
            <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
            <Form.Item name="type" label="类型">
              <Select options={[{ value: 'api_key', label: 'API Key' }, { value: 'jwt', label: 'JWT' }]} />
            </Form.Item>
          </Form>
        )}
      </Modal>
    </div>
  )
}
