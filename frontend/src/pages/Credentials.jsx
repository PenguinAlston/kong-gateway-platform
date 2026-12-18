import { useState } from 'react'
import { Alert, Button, DatePicker, Form, Input, Modal, Select, Space, Table, Tag, Typography, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { credentials, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useConsoleLoad } from '../hooks/useConsoleLoad'

const { Paragraph } = Typography

export default function CredentialsPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [issued, setIssued] = useState(null)
  const [rotateTarget, setRotateTarget] = useState(null)
  const [rotateStep, setRotateStep] = useState(1)
  const [typed, setTyped] = useState('')
  const [form] = Form.useForm()
  const { canWrite } = useConsole()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    credentials.list()
      .then((rows) => {
        if (!isCancelled()) setList(rows || [])
      })
      .catch((err) => {
        if (!isCancelled()) message.error(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load)

  const onCreate = async (values) => {
    try {
      const res = await credentials.create({
        ...values,
        expires_at: values.expires_at ? values.expires_at.toISOString() : undefined,
      })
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

  const startRotate = (row) => {
    setRotateTarget(row)
    setRotateStep(1)
    setTyped('')
  }

  const confirmRotate = async () => {
    if (rotateStep === 1) {
      setRotateStep(2)
      return
    }
    try {
      const res = await credentials.rotate(rotateTarget.id)
      setIssued(res)
      setOpen(true)
      setRotateTarget(null)
      message.success('已轮换，旧密钥立即失效')
      load()
    } catch (err) {
      message.error(errorMessage(err, '轮换失败'))
    }
  }

  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="凭证按租户隔离"
        description="密钥只属于当前租户，不能跨租户使用。轮换后旧密钥会立即失效。"
      />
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
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <Tag color={value === 'active' ? 'green' : 'default'}>{value}</Tag> },
          { title: '过期时间', dataIndex: 'expires_at', render: (value) => value || '永不过期' },
          { title: '创建时间', dataIndex: 'created_at' },
          { title: '操作', width: 160, render: (_, row) => canWrite && row.status === 'active' ? (
            <Space>
              <Button type="link" size="small" onClick={() => startRotate(row)}>轮换</Button>
              <Button type="link" danger size="small" onClick={() => onRevoke(row.id)}>吊销</Button>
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
            <Form.Item name="expires_at" label="过期时间"><DatePicker showTime style={{ width: '100%' }} /></Form.Item>
          </Form>
        )}
      </Modal>
      <Modal
        title="轮换密钥"
        open={Boolean(rotateTarget)}
        okText={rotateStep === 1 ? '我已了解，继续' : '确认轮换'}
        okButtonProps={{ danger: true, disabled: rotateStep === 2 && typed !== rotateTarget?.name }}
        onCancel={() => setRotateTarget(null)}
        onOk={confirmRotate}
      >
        {rotateStep === 1 ? (
          <Alert type="warning" showIcon message="旧密钥会立即失效" description="正在使用该密钥的调用方会马上收到认证失败。确认后还需要再输入凭证名称。" />
        ) : (
          <div>
            <p>输入凭证名称 <Typography.Text code>{rotateTarget?.name}</Typography.Text> 以完成第二次确认。</p>
            <Input value={typed} onChange={(event) => setTyped(event.target.value)} placeholder={rotateTarget?.name} />
          </div>
        )}
      </Modal>
    </div>
  )
}
