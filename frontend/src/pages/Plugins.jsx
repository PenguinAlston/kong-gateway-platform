import { useMemo, useState } from 'react'
import { Alert, Button, Form, Radio, Select, Table, Tag, Tooltip, message } from 'antd'
import FormDrawer from '../components/FormDrawer'
import { EditOutlined, PlusOutlined } from '@ant-design/icons'
import { apps, errorMessage, plugins, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import PluginFields, { configFromValues, valuesFromPlugin } from '../components/PluginFields'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import TableRowActions, { ACTIONS_COLUMN } from '../components/TableRowActions'
import RowMoreMenu from '../components/RowMoreMenu'
import StatusTag, { EnvTag } from '../components/StatusTag'
import ListFilterSummary from '../components/ListFilterSummary'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import { isSystemPlugin, routeName, serviceName } from '../utils/format'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'
import { deleteHint, saveHint } from '../utils/lifecycle'
import { isLoadFailedEmpty } from '../utils/listState'

export default function PluginsPage() {
  const [list, setList] = useState([])
  const [svcList, setSvcList] = useState([])
  const [routeList, setRouteList] = useState([])
  const [appList, setAppList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [saving, setSaving] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [query, setQuery] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const { environment, canWrite, liveSync, role } = useConsole()
  const target = Form.useWatch('target', form)
  const debouncedQuery = useDebouncedValue(query)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      plugins.list(environment || undefined),
      services.list(environment || undefined),
      routes.list(environment || undefined),
      apps.list().catch(() => []),
    ])
      .then(([pluginRows, serviceRows, routeRows, appsRows]) => {
        if (isCancelled()) return
        setList(pluginRows || [])
        setSvcList(serviceRows || [])
        setRouteList(routeRows || [])
        setAppList(appsRows || [])
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [reloadKey])

  const filtered = useMemo(
    () => list.filter((row) => matchesQuery([
      row.name,
      row.plugin_name,
      serviceName(svcList, row.service_id),
      row.route_id ? routeName(routeList, row.route_id) : '',
      row.consumer_id,
      row.id,
    ], debouncedQuery)),
    [list, svcList, routeList, appList, debouncedQuery],
  )
  const hideTable = isLoadFailedEmpty(error, list)

  const onSave = async (values) => {
    if (saving) return
    setSaving(true)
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
      } else if (values.target === 'consumer') {
        body.consumer_id = values.consumer_id
        if (values.service_id) body.service_id = values.service_id
        if (values.route_id) {
          const route = routeList.find((item) => item.id === values.route_id)
          body.route_id = values.route_id
          body.service_id = route?.service_id || values.service_id || ''
        }
      } else if (values.target === 'global') {
        body.service_id = ''
        body.route_id = ''
        body.consumer_id = ''
      } else {
        body.service_id = values.service_id
      }
      if (editing) await plugins.update(editing.id, body)
      else await plugins.create(body)
      message.success('已保存')
      setOpen(false)
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存失败'))
    } finally {
      setSaving(false)
    }
  }

  const onDelete = async () => {
    setConfirming(true)
    try {
      await plugins.remove(pending.id)
      message.success('已删除')
      setPending(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    } finally {
      setConfirming(false)
    }
  }

  const openCreate = () => {
    setEditing(null)
    setOpen(true)
  }

  return (
    <div>
      <PageHeader
        title="插件中心"
        description={`用于发现和高级管理。日常策略请到服务详情或 MCP 详情编辑。插件可挂到服务、路由、Consumer 或 Global。Kong OSS 全局插件作用于整个集群。${saveHint(environment, liveSync)}`}
        extra={canWrite ? (
          <div className="page-header-extra">
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>启用插件</Button>
          </div>
        ) : null}
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="插件中心负责发现与跨服务运维"
        description="日常认证、限流和转换请在对应服务详情的插件页签编辑。MCP Gateway Server 的认证和每分钟限流保存在该 Server 上，请到 MCP 详情的策略页签修改。Global 插件仅平台管理员可创建，并作用于整个 Kong 集群（含其他租户和环境）。Consumer 插件绑定应用对应的 Kong Consumer。"
      />
      <div className="page-toolbar">
        <ListSearch value={query} onChange={setQuery} placeholder="搜索插件、服务或路由" />
      </div>
      <ListFilterSummary
        failed={Boolean(error) && list.length === 0}
        count={hideTable ? null : filtered.length}
        onReset={() => setQuery('')}
        chips={[{ key: 'q', label: '搜索', value: debouncedQuery }]}
      />
      {hideTable ? null : (
      <div className="table-scroll">
      <Table
        rowKey="id"
        loading={loading}
        dataSource={filtered}
        size="middle"
        scroll={{ x: 1080 }}
        locale={{
          emptyText: (
            <EmptyState
              filtered={Boolean(debouncedQuery)}
              onReset={() => setQuery('')}
              onCreate={canWrite ? openCreate : undefined}
              createLabel="启用插件"
              description={debouncedQuery ? undefined : '还没有插件。日常策略请到服务详情添加；这里用于跨服务发现和高级管理。'}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value, row) => (
            <span>
              <EllipsisText value={value} maxWidth={160} />
              {isSystemPlugin(row) && <Tag color="gold" style={{ marginInlineStart: 8 }}>系统托管</Tag>}
            </span>
          ) },
          { title: '插件', dataIndex: 'plugin_name', render: (value) => <Tag>{value}</Tag> },
          { title: '作用域', render: (_, row) => {
            if (row.consumer_id) return <Tag>Consumer</Tag>
            if (row.route_id) return <Tag>路由</Tag>
            if (row.service_id) return <Tag>服务</Tag>
            return <Tag color="purple">Global</Tag>
          } },
          { title: '服务', dataIndex: 'service_id', render: (value) => value ? <EllipsisText value={serviceName(svcList, value)} maxWidth={150} /> : '-' },
          { title: '路由', dataIndex: 'route_id', render: (value) => value ? <EllipsisText value={routeName(routeList, value)} maxWidth={150} /> : '-' },
          { title: '环境', dataIndex: 'environment', width: 100, render: (value) => <EnvTag value={value} muted={Boolean(environment)} /> },
          { title: '启用', dataIndex: 'enabled', width: 80, render: (value) => <StatusTag value={value} /> },
          {
            ...ACTIONS_COLUMN,
            width: 168,
            render: (_, row) => canWrite ? (
            <TableRowActions>
              <Button type="link" icon={<EditOutlined />} onClick={() => { setEditing(row); setOpen(true) }}>编辑</Button>
              {isSystemPlugin(row) ? (
                <Tooltip title="系统托管插件由配额或凭证自动维护">
                  <span>
                    <RowMoreMenu items={[{ key: 'delete', label: '删除', danger: true, disabled: true }]} />
                  </span>
                </Tooltip>
              ) : (
                <RowMoreMenu items={[{ key: 'delete', label: '删除', danger: true, onClick: () => setPending(row) }]} />
              )}
            </TableRowActions>
          ) : null },
        ]}
      />
      </div>
      )}
      <FormDrawer
        title={editing ? '编辑插件' : '启用插件'}
        open={open}
        onClose={() => confirmDiscard(form, () => setOpen(false))}
        onSubmit={() => form.submit()}
        confirmLoading={saving}
        maskClosable={!saving}
        width={640}
      >
        <Form
          form={form}
          layout="vertical"
          validateTrigger="onBlur"
          onFinish={onSave}
          initialValues={editing ? valuesFromPlugin(editing) : { enabled: true, advanced: false, environment, target: 'service', policy: 'local', limit_by: 'consumer', key_names: 'apikey', key_claim_name: 'iss' }}
        >
          {editing && isSystemPlugin(editing) && <Alert type="warning" showIcon style={{ marginBottom: 12 }} message="这是系统托管插件，修改配置可能影响认证或限流。" />}
          <PluginFields />
          {!editing && (
            <Form.Item name="target" label="挂载到">
              <Radio.Group options={[
                { value: 'service', label: '服务' },
                { value: 'route', label: '路由' },
                { value: 'consumer', label: 'Consumer' },
                ...(role === 'platform_admin' ? [{ value: 'global', label: 'Global' }] : []),
              ]} />
            </Form.Item>
          )}
          {((!editing && (target === 'service' || target === 'consumer')) || (editing && editing.service_id && !editing.route_id && !editing.consumer_id) || (editing && editing.consumer_id)) ? (
            <Form.Item name="service_id" label="服务" rules={[{ required: (!editing && target === 'service') || (editing && !editing.route_id && !editing.consumer_id && Boolean(editing.service_id)), message: '请选择服务' }]}>
              <Select allowClear={target === 'consumer' || Boolean(editing?.consumer_id)} showSearch optionFilterProp="label" options={svcList.map((item) => ({ value: item.id, label: `${item.name} (${item.environment})` }))} />
            </Form.Item>
          ) : null}
          {(!editing && target === 'route') || (editing && editing.route_id) ? (
            <Form.Item name="route_id" label="路由" rules={[{ required: true, message: '请选择路由' }]}>
              <Select showSearch optionFilterProp="label" options={routeList.map((item) => ({ value: item.id, label: `${item.name} (${item.environment})` }))} />
            </Form.Item>
          ) : null}
          {(!editing && target === 'consumer') || (editing && editing.consumer_id) ? (
            <Form.Item name="consumer_id" label="应用 / Consumer" rules={[{ required: true, message: '请选择应用' }]}>
              <Select showSearch optionFilterProp="label" options={appList.map((item) => ({ value: item.id, label: item.name }))} />
            </Form.Item>
          ) : null}
          {(!editing && target === 'global') || (editing && !editing.service_id && !editing.route_id && !editing.consumer_id) ? (
            <Alert type="warning" showIcon style={{ marginBottom: 12 }} message="Global 插件由 Kong 应用到整个集群，不限于当前租户或环境。" />
          ) : null}
        </Form>
      </FormDrawer>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除插件"
        environment={pending?.environment}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description={deleteHint(liveSync, '删除后立即生效。', '删除只更新期望配置，需发布后才会生效。')}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
