import { useState } from 'react'
import { Alert, Button, Form, Modal, Radio, Select, Space, Table, Tag, Tooltip, message } from 'antd'
import { EditOutlined, PlusOutlined } from '@ant-design/icons'
import { errorMessage, plugins, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import LiveSyncNotice from '../components/LiveSyncNotice'
import PluginFields, { configFromValues, valuesFromPlugin } from '../components/PluginFields'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { isSystemPlugin, routeName, serviceName } from '../utils/format'

export default function PluginsPage() {
  const [list, setList] = useState([])
  const [svcList, setSvcList] = useState([])
  const [routeList, setRouteList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [form] = Form.useForm()
  const { environment, canWrite } = useConsole()
  const target = Form.useWatch('target', form)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    Promise.all([
      plugins.list(environment || undefined),
      services.list(environment || undefined),
      routes.list(environment || undefined),
    ])
      .then(([pluginRows, serviceRows, routeRows]) => {
        if (isCancelled()) return
        setList(pluginRows || [])
        setSvcList(serviceRows || [])
        setRouteList(routeRows || [])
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
      const config = configFromValues(values)
      const body = {
        name: values.name,
        plugin_name: values.plugin_name,
        config,
        enabled: values.enabled !== false,
        environment: values.environment || environment,
      }
      if (values.target === 'route') {
        const route = routeList.find((item) => item.id === values.route_id)
        body.route_id = values.route_id
        body.service_id = route?.service_id || ''
      } else {
        body.service_id = values.service_id
      }
      if (editing) await plugins.update(editing.id, body)
      else await plugins.create(body)
      message.success('已保存，并同步到 Kong')
      setOpen(false)
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存失败'))
    }
  }

  const onDelete = async () => {
    try {
      await plugins.remove(pending.id)
      message.success('已删除')
      setPending(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    }
  }

  return (
    <div>
      <LiveSyncNotice resource="插件" />
      <Space style={{ marginBottom: 16 }}>
        {canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={() => { setEditing(null); setOpen(true) }}>启用插件</Button>}
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '名称', dataIndex: 'name', render: (value, row) => (
            <Space>
              {value}
              {isSystemPlugin(row) && <Tag color="gold">系统托管</Tag>}
            </Space>
          ) },
          { title: '插件', dataIndex: 'plugin_name', render: (value) => <Tag>{value}</Tag> },
          { title: '服务', dataIndex: 'service_id', render: (value) => serviceName(svcList, value) },
          { title: '路由', dataIndex: 'route_id', render: (value) => value ? routeName(routeList, value) : '-' },
          { title: '环境', dataIndex: 'environment', width: 100 },
          { title: '启用', dataIndex: 'enabled', width: 80, render: (value) => <Tag color={value ? 'green' : 'default'}>{value ? '是' : '否'}</Tag> },
          { title: '操作', width: 160, render: (_, row) => canWrite ? (
            <Space>
              <Button type="link" size="small" icon={<EditOutlined />} onClick={() => { setEditing(row); setOpen(true) }}>编辑</Button>
              {isSystemPlugin(row) ? (
                <Tooltip title="系统托管插件由配额或凭证自动维护"><Button type="link" size="small" disabled>删除</Button></Tooltip>
              ) : (
                <Button type="link" danger size="small" onClick={() => setPending(row)}>删除</Button>
              )}
            </Space>
          ) : null },
        ]}
      />
      <Modal title={editing ? '编辑插件' : '启用插件'} open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} destroyOnClose width={720}>
        <Form
          form={form}
          layout="vertical"
          onFinish={onSave}
          initialValues={editing ? valuesFromPlugin(editing) : { enabled: true, advanced: false, environment, target: 'service', policy: 'local', limit_by: 'consumer', key_names: 'apikey', key_claim_name: 'iss' }}
        >
          {editing && isSystemPlugin(editing) && <Alert type="warning" showIcon style={{ marginBottom: 12 }} message="这是系统托管插件，修改配置可能影响认证或限流。" />}
          <PluginFields />
          {!editing && (
            <Form.Item name="target" label="挂载到">
              <Radio.Group options={[{ value: 'service', label: '服务' }, { value: 'route', label: '路由' }]} />
            </Form.Item>
          )}
          {(!editing && target !== 'route') || (editing && !editing.route_id) ? (
            <Form.Item name="service_id" label="服务" rules={[{ required: !editing || !editing.route_id }]}>
              <Select showSearch optionFilterProp="label" options={svcList.map((item) => ({ value: item.id, label: `${item.name} (${item.environment})` }))} />
            </Form.Item>
          ) : null}
          {(!editing && target === 'route') || (editing && editing.route_id) ? (
            <Form.Item name="route_id" label="路由" rules={[{ required: true }]}>
              <Select showSearch optionFilterProp="label" options={routeList.map((item) => ({ value: item.id, label: `${item.name} (${item.environment})` }))} />
            </Form.Item>
          ) : null}
        </Form>
      </Modal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除插件"
        environment={pending?.environment}
        confirmName={pending?.name}
        description="删除后 Kong 上的插件会立即移除。"
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
