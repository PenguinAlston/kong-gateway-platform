import { useState } from 'react'
import { Button, Form, Input, Modal, Select, Space, Switch, Table, Tag, message } from 'antd'
import { EditOutlined, PlusOutlined } from '@ant-design/icons'
import { errorMessage, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import LiveSyncNotice from '../components/LiveSyncNotice'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { ENVIRONMENTS, parseList, serviceName } from '../utils/format'

const methods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS']

export default function RoutesPage() {
  const [list, setList] = useState([])
  const [svcList, setSvcList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [form] = Form.useForm()
  const { environment, canWrite } = useConsole()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    Promise.all([routes.list(environment || undefined), services.list(environment || undefined)])
      .then(([routeRows, serviceRows]) => {
        if (isCancelled()) return
        setList(routeRows || [])
        setSvcList(serviceRows || [])
      })
      .catch((err) => {
        if (!isCancelled()) message.error(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load)

  const payload = (values) => ({
    ...values,
    paths: String(values.paths || '').split('\n').map((item) => item.trim()).filter(Boolean),
    methods: values.methods || [],
    strip_path: Boolean(values.strip_path),
  })

  const onSave = async (values) => {
    try {
      const body = payload(values)
      if (editing) await routes.update(editing.id, body)
      else await routes.create(body)
      message.success(editing ? '已更新，并同步到 Kong' : '已创建，并同步到 Kong')
      setOpen(false)
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存失败'))
    }
  }

  const onDelete = async () => {
    try {
      await routes.remove(pending.id)
      message.success('已删除')
      setPending(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    }
  }

  const formValues = editing ? {
    ...editing,
    paths: parseList(editing.paths).join('\n'),
    methods: parseList(editing.methods),
  } : { environment, strip_path: true }

  return (
    <div>
      <LiveSyncNotice resource="路由" />
      <Space style={{ marginBottom: 16 }}>
        {canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={() => { setEditing(null); setOpen(true) }}>新建路由</Button>}
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '环境', dataIndex: 'environment', width: 100, render: (value) => <Tag color={value === 'prod' ? 'red' : 'blue'}>{value}</Tag> },
          { title: '服务', dataIndex: 'service_id', render: (value) => serviceName(svcList, value) },
          { title: '路径', dataIndex: 'paths', render: (value) => parseList(value).map((item) => <Tag key={item}>{item}</Tag>) },
          { title: '方法', dataIndex: 'methods', render: (value) => {
            const items = parseList(value)
            return items.length ? items.map((item) => <Tag key={item} color="geekblue">{item}</Tag>) : <Tag>全部</Tag>
          } },
          { title: 'strip_path', dataIndex: 'strip_path', width: 110, render: (value) => <Tag>{value ? '是' : '否'}</Tag> },
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <Tag color={value === 'active' ? 'green' : 'default'}>{value}</Tag> },
          { title: '操作', width: 160, render: (_, row) => canWrite ? (
            <Space>
              <Button type="link" size="small" icon={<EditOutlined />} onClick={() => { setEditing(row); setOpen(true) }}>编辑</Button>
              <Button type="link" danger size="small" onClick={() => setPending(row)}>删除</Button>
            </Space>
          ) : null },
        ]}
      />
      <Modal title={editing ? '编辑路由' : '新建路由'} open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} destroyOnClose width={680}>
        <Form form={form} layout="vertical" onFinish={onSave} initialValues={formValues}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="environment" label="环境"><Select options={ENVIRONMENTS} /></Form.Item>
          <Form.Item name="service_id" label="所属服务" rules={[{ required: true }]}>
            <Select
              showSearch
              optionFilterProp="label"
              options={svcList.filter((item) => !environment || item.environment === environment).map((item) => ({
                value: item.id, label: `${item.name} (${item.environment})`,
              }))}
            />
          </Form.Item>
          <Form.Item name="paths" label="路径（每行一个）" rules={[{ required: true }]}>
            <Input.TextArea rows={4} placeholder="/api/users" />
          </Form.Item>
          <Form.Item name="methods" label="方法">
            <Select mode="multiple" options={methods.map((method) => ({ value: method, label: method }))} />
          </Form.Item>
          <Form.Item name="strip_path" label="strip_path" valuePropName="checked"><Switch /></Form.Item>
        </Form>
      </Modal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除路由"
        environment={pending?.environment}
        confirmName={pending?.name}
        description="删除后 Kong 上的对应路由会立即移除。"
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
