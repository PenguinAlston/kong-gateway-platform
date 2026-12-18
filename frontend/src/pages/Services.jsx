import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Button, Form, Input, InputNumber, Modal, Select, Space, Table, Tag, message } from 'antd'
import { EditOutlined, PlusOutlined } from '@ant-design/icons'
import { errorMessage, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import LiveSyncNotice from '../components/LiveSyncNotice'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { ENVIRONMENTS } from '../utils/format'

export default function ServicesPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [confirming, setConfirming] = useState(false)
  const [form] = Form.useForm()
  const { environment, canWrite } = useConsole()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    services.list(environment || undefined)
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

  const onSave = async (values) => {
    try {
      if (editing) await services.update(editing.id, values)
      else await services.create(values)
      message.success(editing ? '已更新，并同步到 Kong' : '已创建，并同步到 Kong')
      setOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存失败'))
    }
  }

  const askDelete = async (row) => {
    try {
      const impact = await services.impact(row.id)
      setPending({ ...row, impact })
    } catch (err) {
      message.error(errorMessage(err, '无法计算删除影响'))
    }
  }

  const onDelete = async () => {
    setConfirming(true)
    try {
      await services.remove(pending.id)
      message.success('已删除')
      setPending(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    } finally {
      setConfirming(false)
    }
  }

  return (
    <div>
      <LiveSyncNotice resource="服务" />
      <Space style={{ marginBottom: 16 }}>
        {canWrite && (
          <Button type="primary" icon={<PlusOutlined />} onClick={() => { setEditing(null); form.resetFields(); setOpen(true) }}>
            新建服务
          </Button>
        )}
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '名称', dataIndex: 'name', render: (value, row) => <Link to={`/services/${row.id}`}>{value}</Link> },
          { title: '环境', dataIndex: 'environment', width: 100, render: (value) => <Tag color={value === 'prod' ? 'red' : 'blue'}>{value}</Tag> },
          { title: '协议', dataIndex: 'protocol', width: 80 },
          { title: '主机', dataIndex: 'host' },
          { title: '端口', dataIndex: 'port', width: 80 },
          { title: '路径', dataIndex: 'path', render: (value) => <Tag>{value}</Tag> },
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <Tag color={value === 'active' ? 'green' : 'default'}>{value}</Tag> },
          { title: '操作', width: 160, render: (_, row) => canWrite ? (
            <Space>
              <Button type="link" size="small" icon={<EditOutlined />} onClick={() => { setEditing(row); setOpen(true) }}>编辑</Button>
              <Button type="link" danger size="small" onClick={() => askDelete(row)}>删除</Button>
            </Space>
          ) : <Link to={`/services/${row.id}`}>查看</Link> },
        ]}
      />
      <Modal
        title={editing ? '编辑服务' : '新建服务'}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={() => form.submit()}
        destroyOnClose
      >
        <Form
          form={form}
          layout="vertical"
          onFinish={onSave}
          initialValues={editing || { protocol: 'http', port: 80, path: '/', environment }}
        >
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="environment" label="环境"><Select options={ENVIRONMENTS} /></Form.Item>
          <Form.Item name="protocol" label="协议"><Select options={[{ value: 'http' }, { value: 'https' }]} /></Form.Item>
          <Form.Item name="host" label="主机" rules={[{ required: true }]}><Input placeholder="backend.internal" /></Form.Item>
          <Form.Item name="port" label="端口"><InputNumber min={1} max={65535} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="path" label="路径"><Input /></Form.Item>
        </Form>
      </Modal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除服务"
        environment={pending?.environment}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description={pending ? `将级联删除 ${pending.impact?.route_count || 0} 条路由和 ${pending.impact?.plugin_count || 0} 个插件。此操作会立即作用到 Kong。` : ''}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
