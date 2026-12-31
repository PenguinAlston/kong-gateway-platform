import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Form,
  Input,
  InputNumber,
  Radio,
  Select,
  Skeleton,
  Table,
  Tabs,
  Tag,
  Tooltip,
  message,
} from 'antd'
import FormDrawer from '../components/FormDrawer'
import FormGrid from '../components/FormGrid'
import FormModal from '../components/FormModal'
import { EditOutlined, PlusOutlined } from '@ant-design/icons'
import { errorMessage, plugins, quotas, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import DebugPanel from '../components/DebugPanel'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import MotionSwitch from '../components/MotionSwitch'
import EffectivePoliciesPanel from '../components/EffectivePoliciesPanel'
import ServiceUpstreamPanel from '../components/ServiceUpstreamPanel'
import EllipsisText from '../components/EllipsisText'
import TableRowActions from '../components/TableRowActions'
import PluginFields, { configFromValues, valuesFromPlugin } from '../components/PluginFields'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import useDetailTab from '../hooks/useDetailTab'
import { isSystemPlugin, parseList, parseObject, routeName } from '../utils/format'
import { confirmDiscard } from '../utils/unsaved'
import { deleteHint, saveHint } from '../utils/lifecycle'

const methods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS']

function pluginBelongsToService(plugin, serviceID, routeIDs) {
  if (plugin.service_id === serviceID) return true
  return Boolean(plugin.route_id && routeIDs.has(plugin.route_id))
}

export default function ServiceDetailPage() {
  const { id } = useParams()
  const { environment, canWrite, liveSync } = useConsole()
  const [activeTab, setActiveTab] = useDetailTab(
    ['routes', 'plugins', 'upstream', 'policies', 'quota', 'test'],
    'routes',
  )
  const [service, setService] = useState(null)
  const [routeList, setRouteList] = useState([])
  const [pluginList, setPluginList] = useState([])
  const [policyView, setPolicyView] = useState(null)
  const [quota, setQuota] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [savingRoute, setSavingRoute] = useState(false)
  const [savingRate, setSavingRate] = useState(false)
  const [savingPlugin, setSavingPlugin] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const [routeOpen, setRouteOpen] = useState(false)
  const [editingRoute, setEditingRoute] = useState(null)
  const [pendingRoute, setPendingRoute] = useState(null)
  const [pluginOpen, setPluginOpen] = useState(false)
  const [editingPlugin, setEditingPlugin] = useState(null)
  const [pendingPlugin, setPendingPlugin] = useState(null)
  const [form] = Form.useForm()
  const [rateForm] = Form.useForm()
  const [routeForm] = Form.useForm()
  const [pluginForm] = Form.useForm()
  const pluginTarget = Form.useWatch('target', pluginForm)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      services.get(id),
      routes.list(environment || undefined),
      plugins.list(environment || undefined),
      quotas.get().catch(() => null),
      services.effectivePolicies(id).catch(() => null),
    ])
      .then(([row, routeRows, pluginRows, quotaRow, policies]) => {
        if (isCancelled()) return
        const scopedRoutes = (routeRows || []).filter((item) => item.service_id === id)
        const routeIDs = new Set(scopedRoutes.map((item) => item.id))
        setService(row)
        setRouteList(scopedRoutes)
        setPluginList((pluginRows || []).filter((item) => pluginBelongsToService(item, id, routeIDs)))
        setQuota(quotaRow)
        setPolicyView(policies)
      })
      .catch((err) => {
        if (isCancelled()) return
        setService(null)
        setRouteList([])
        setPluginList([])
        setPolicyView(null)
        setError(errorMessage(err, '加载服务详情失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [id, reloadKey])

  const onRoute = async (values) => {
    if (savingRoute) return
    setSavingRoute(true)
    try {
      await routes.create({
        ...values,
        service_id: id,
        environment: service?.environment || environment,
        paths: String(values.paths || '').split('\n').map((item) => item.trim()).filter(Boolean),
        methods: values.methods || [],
        strip_path: values.strip_path !== false,
      })
      message.success('路由已创建')
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '创建路由失败'))
    } finally {
      setSavingRoute(false)
    }
  }

  const onSaveRoute = async (values) => {
    if (savingRoute) return
    setSavingRoute(true)
    try {
      await routes.update(editingRoute.id, {
        ...values,
        service_id: id,
        environment: values.environment || service?.environment || environment,
        paths: String(values.paths || '').split('\n').map((item) => item.trim()).filter(Boolean),
        methods: values.methods || [],
        strip_path: Boolean(values.strip_path),
      })
      message.success('路由已更新')
      setRouteOpen(false)
      setEditingRoute(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存路由失败'))
    } finally {
      setSavingRoute(false)
    }
  }

  const onDeleteRoute = async () => {
    setConfirming(true)
    try {
      await routes.remove(pendingRoute.id)
      message.success('已删除')
      setPendingRoute(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    } finally {
      setConfirming(false)
    }
  }

  const onRate = async (values) => {
    if (savingRate) return
    setSavingRate(true)
    try {
      await routes.setRateLimit(values.route_id, { second: values.second, minute: values.minute || 0 })
      message.success('限流已保存')
    } catch (err) {
      message.error(errorMessage(err, '更新限流失败'))
    } finally {
      setSavingRate(false)
    }
  }

  const onSavePlugin = async (values) => {
    if (savingPlugin) return
    setSavingPlugin(true)
    try {
      const config = configFromValues(values)
      const body = {
        name: values.name,
        plugin_name: values.plugin_name,
        config,
        enabled: values.enabled !== false,
        environment: service?.environment || environment,
        service_id: id,
      }
      if (values.target === 'route' || editingPlugin?.route_id) {
        body.route_id = values.route_id || editingPlugin.route_id
      }
      if (editingPlugin) await plugins.update(editingPlugin.id, body)
      else await plugins.create(body)
      message.success('已保存')
      setPluginOpen(false)
      setEditingPlugin(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存失败'))
    } finally {
      setSavingPlugin(false)
    }
  }

  const onTogglePlugin = async (row, checked) => {
    try {
      await plugins.update(row.id, {
        name: row.name,
        plugin_name: row.plugin_name,
        config: parseObject(row.config),
        enabled: checked,
        environment: row.environment || service?.environment || environment,
        service_id: row.service_id || id,
        route_id: row.route_id || undefined,
      })
      message.success(checked ? '插件已启用' : '插件已停用')
      load()
    } catch (err) {
      message.error(errorMessage(err, '更新插件失败'))
    }
  }

  const onDeletePlugin = async () => {
    setConfirming(true)
    try {
      await plugins.remove(pendingPlugin.id)
      message.success('已删除')
      setPendingPlugin(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    } finally {
      setConfirming(false)
    }
  }

  const openCreatePlugin = () => {
    setEditingPlugin(null)
    pluginForm.resetFields()
    pluginForm.setFieldsValue({
      enabled: true,
      advanced: false,
      target: 'service',
      service_id: id,
      policy: 'local',
      limit_by: 'consumer',
      key_names: 'apikey',
      key_claim_name: 'iss',
    })
    setPluginOpen(true)
  }

  const firstPath = parseList(routeList[0]?.paths)[0] || '/'

  return (
    <div>
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <PageHeader
        breadcrumbs={[
          { label: '服务列表', to: '/services' },
          { label: service?.name || '服务详情' },
        ]}
        title={service?.name || '服务详情'}
        description={`在此工作区管理该 API 的路由、插件、限流，并做在线测试。日常策略在此编辑。${saveHint(environment, liveSync)}跨服务发现与高级管理仍可使用插件列表。`}
      />
      {loading && !service ? <Skeleton active paragraph={{ rows: 6 }} /> : (
        <>
          <Descriptions size="small" style={{ marginBottom: 16 }} column={3}>
            <Descriptions.Item label="环境">{service?.environment || '-'}</Descriptions.Item>
            <Descriptions.Item label="上游">
              <EllipsisText value={service ? (service.upstream_id ? `Upstream ${service.upstream_id}` : `${service.protocol}://${service.host}:${service.port}${service.path}`) : '-'} maxWidth={360} />
            </Descriptions.Item>
            <Descriptions.Item label="状态">{service?.status ? <Tag color={service.status === 'active' ? 'green' : 'default'}>{service.status}</Tag> : '-'}</Descriptions.Item>
          </Descriptions>
          <Tabs
            activeKey={activeTab}
            onChange={setActiveTab}
            items={[
              {
                key: 'routes',
                label: '路由',
                children: (
                  <>
                    <Table
                      rowKey="id"
                      size="small"
                      loading={loading}
                      dataSource={routeList}
                      pagination={false}
                      locale={{ emptyText: <EmptyState description="该服务还没有路由" /> }}
                      columns={[
                        { title: '名称', dataIndex: 'name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
                        { title: '路径', dataIndex: 'paths', render: (value) => parseList(value).map((item) => <Tag key={item}><EllipsisText value={item} maxWidth={160} /></Tag>) },
                        { title: '方法', dataIndex: 'methods', render: (value) => parseList(value).map((item) => <Tag key={item}>{item}</Tag>) },
                        { title: 'strip_path', dataIndex: 'strip_path', render: (value) => value ? '是' : '否' },
                        {
                          title: '操作',
                          width: 160,
                          render: (_, row) => canWrite ? (
                            <TableRowActions>
                              <Button type="link" icon={<EditOutlined />} onClick={() => {
                                setEditingRoute(row)
                                routeForm.setFieldsValue({
                                  ...row,
                                  paths: parseList(row.paths).join('\n'),
                                  methods: parseList(row.methods),
                                })
                                setRouteOpen(true)
                              }}
                              >
                                编辑
                              </Button>
                              <Button type="link" danger className="danger-action" onClick={() => setPendingRoute(row)}>删除</Button>
                            </TableRowActions>
                          ) : null,
                        },
                      ]}
                    />
                    {canWrite && (
                      <Form form={form} layout="vertical" validateTrigger="onBlur" style={{ marginTop: 16, maxWidth: 640 }} onFinish={onRoute} initialValues={{ strip_path: true }}>
                        <Form.Item name="name" label="路由名称" rules={[{ required: true, message: '请输入路由名称' }]}><Input /></Form.Item>
                        <Form.Item name="paths" label="路径" rules={[{ required: true, message: '请输入路径' }]}><Input placeholder="/api/demo" /></Form.Item>
                        <Form.Item name="methods" label="方法"><Select mode="multiple" placeholder="方法" options={methods.map((item) => ({ value: item, label: item }))} /></Form.Item>
                        <Form.Item name="strip_path" label="strip_path" valuePropName="checked"><MotionSwitch /></Form.Item>
                        <Button type="primary" htmlType="submit" loading={savingRoute}>添加路由</Button>
                      </Form>
                    )}
                    <div style={{ marginTop: 12 }}>
                      <Link to="/routes">打开全部路由（跨服务运维）</Link>
                    </div>
                  </>
                ),
              },
              {
                key: 'plugins',
                label: '插件',
                children: (
                  <>
                    {canWrite && (
                      <Button type="primary" icon={<PlusOutlined />} style={{ marginBottom: 16 }} onClick={openCreatePlugin}>
                        添加插件
                      </Button>
                    )}
                    <Table
                      rowKey="id"
                      size="small"
                      loading={loading}
                      dataSource={pluginList}
                      pagination={false}
                      locale={{ emptyText: <EmptyState description="该服务还没有插件" /> }}
                      columns={[
                        { title: '名称', dataIndex: 'name', render: (value, row) => <span><EllipsisText value={value} maxWidth={160} />{isSystemPlugin(row) && <Tag color="gold" style={{ marginInlineStart: 8 }}>系统托管</Tag>}</span> },
                        { title: '插件', dataIndex: 'plugin_name', render: (value) => <Tag>{value}</Tag> },
                        { title: '挂载', render: (_, row) => row.route_id ? <span>路由 · <EllipsisText value={routeName(routeList, row.route_id)} maxWidth={140} /></span> : '服务' },
                        {
                          title: '启用',
                          dataIndex: 'enabled',
                          width: 80,
                          render: (value, row) => (
                            <MotionSwitch
                              checked={value}
                              disabled={!canWrite}
                              onChange={(checked) => onTogglePlugin(row, checked)}
                            />
                          ),
                        },
                        {
                          title: '操作',
                          width: 188,
                          render: (_, row) => canWrite ? (
                            <TableRowActions>
                              <Button type="link" icon={<EditOutlined />} onClick={() => {
                                setEditingPlugin(row)
                                pluginForm.setFieldsValue(valuesFromPlugin(row))
                                setPluginOpen(true)
                              }}
                              >
                                编辑
                              </Button>
                              {isSystemPlugin(row) ? (
                                <Tooltip title="系统托管插件由配额或凭证自动维护"><Button type="link" disabled className="danger-action">删除</Button></Tooltip>
                              ) : (
                                <Button type="link" danger className="danger-action" onClick={() => setPendingPlugin(row)}>删除</Button>
                              )}
                            </TableRowActions>
                          ) : null,
                        },
                      ]}
                    />
                    <div style={{ marginTop: 12 }}>
                      <Link to="/plugins">打开插件中心（发现与跨服务运维）</Link>
                    </div>
                  </>
                ),
              },
              {
                key: 'upstream',
                label: '负载均衡',
                children: <ServiceUpstreamPanel service={service} canWrite={canWrite} liveSync={liveSync} onChanged={load} />,
              },
              {
                key: 'policies',
                label: '生效策略',
                children: <EffectivePoliciesPanel view={policyView} loading={loading} emptyDescription="还没有可展示的插件" />,
              },
              {
                key: 'quota',
                label: '限流配额',
                children: (
                  <Card>
                    <Alert type="info" showIcon style={{ marginBottom: 16 }} message={`租户路由用量 ${quota ? `${quota.route_count} / ${quota.quota_routes}` : '-'}，QPS 上限 ${quota?.quota_qps ?? '-'}`} />
                    {canWrite && (
                      <Form form={rateForm} layout="vertical" validateTrigger="onBlur" onFinish={onRate} style={{ maxWidth: 420 }}>
                        <Form.Item name="route_id" label="路由" rules={[{ required: true, message: '请选择路由' }]}>
                          <Select options={routeList.map((item) => ({ value: item.id, label: item.name }))} />
                        </Form.Item>
                        <Form.Item name="second" label="每秒" rules={[{ required: true, message: '请输入每秒限流' }]}><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                        <Form.Item name="minute" label="每分钟"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
                        <Button type="primary" htmlType="submit" loading={savingRate}>保存</Button>
                      </Form>
                    )}
                  </Card>
                ),
              },
              {
                key: 'test',
                label: '在线测试',
                children: <DebugPanel defaultPath={firstPath} resourceTenant={service?.tenant_id} resourceEnv={service?.environment} />,
              },
            ]}
          />
        </>
      )}
      <FormModal
        title="编辑路由"
        open={routeOpen}
        onCancel={() => confirmDiscard(routeForm, () => { setRouteOpen(false); setEditingRoute(null) })}
        onOk={() => routeForm.submit()}
        confirmLoading={savingRoute}
        destroyOnClose
        width={680}
      >
        <Form form={routeForm} layout="vertical" validateTrigger="onBlur" onFinish={onSaveRoute}>
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入路由名称' }]}><Input /></Form.Item>
          <Form.Item name="paths" label="路径（每行一个）" rules={[{ required: true, message: '请输入至少一条路径' }]}>
            <Input.TextArea rows={3} placeholder="/api/users" />
          </Form.Item>
          <FormGrid>
            <Form.Item name="methods" label="方法">
              <Select mode="multiple" options={methods.map((method) => ({ value: method, label: method }))} />
            </Form.Item>
            <Form.Item name="strip_path" label="strip_path" valuePropName="checked"><MotionSwitch /></Form.Item>
          </FormGrid>
        </Form>
      </FormModal>
      <FormDrawer
        title={editingPlugin ? '编辑插件' : '添加插件'}
        open={pluginOpen}
        onClose={() => confirmDiscard(pluginForm, () => { setPluginOpen(false); setEditingPlugin(null) })}
        onSubmit={() => pluginForm.submit()}
        confirmLoading={savingPlugin}
        maskClosable={!savingPlugin}
        width={640}
      >
        <Form form={pluginForm} layout="vertical" validateTrigger="onBlur" onFinish={onSavePlugin}>
          {editingPlugin && isSystemPlugin(editingPlugin) && <Alert type="warning" showIcon style={{ marginBottom: 12 }} message="这是系统托管插件，修改配置可能影响认证或限流。" />}
          <PluginFields />
          {!editingPlugin && (
            <Form.Item name="target" label="挂载到">
              <Radio.Group options={[{ value: 'service', label: '当前服务' }, { value: 'route', label: '该服务的路由' }]} />
            </Form.Item>
          )}
          {(!editingPlugin && pluginTarget === 'route') || (editingPlugin && editingPlugin.route_id) ? (
            <Form.Item name="route_id" label="路由" rules={[{ required: true, message: '请选择路由' }]}>
              <Select
                showSearch
                optionFilterProp="label"
                disabled={Boolean(editingPlugin)}
                options={routeList.map((item) => ({ value: item.id, label: item.name }))}
              />
            </Form.Item>
          ) : null}
        </Form>
      </FormDrawer>
      <DangerConfirm
        open={Boolean(pendingRoute)}
        title="删除路由"
        environment={pendingRoute?.environment || service?.environment}
        confirmName={pendingRoute?.name}
        confirmLoading={confirming}
        description={deleteHint(liveSync, '删除后立即生效。', '删除只更新期望配置，需发布后才会生效。')}
        onCancel={() => setPendingRoute(null)}
        onConfirm={onDeleteRoute}
      />
      <DangerConfirm
        open={Boolean(pendingPlugin)}
        title="删除插件"
        environment={pendingPlugin?.environment || service?.environment}
        confirmName={pendingPlugin?.name}
        confirmLoading={confirming}
        description={deleteHint(liveSync, '删除后立即生效。', '删除只更新期望配置，需发布后才会生效。')}
        onCancel={() => setPendingPlugin(null)}
        onConfirm={onDeletePlugin}
      />
    </div>
  )
}
