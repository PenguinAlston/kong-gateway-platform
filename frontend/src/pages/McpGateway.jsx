import { useMemo, useState } from 'react'
import {
  Alert, Button, Drawer, Form, Input, InputNumber, Modal, Select, Space, Switch, Table, Tabs, Tag, Typography, message,
} from 'antd'
import { CopyOutlined, EditOutlined, PlayCircleOutlined, PlusOutlined, ToolOutlined } from '@ant-design/icons'
import { errorMessage, mcp, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import CopyButton from '../components/CopyButton'
import DangerConfirm from '../components/DangerConfirm'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import TableRowActions from '../components/TableRowActions'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import { ENVIRONMENTS, parseList } from '../utils/format'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'

const { Paragraph, Text } = Typography

const MODE_OPTIONS = [
  { value: 'proxy', label: '代理外部 MCP' },
  { value: 'rest_adapter', label: 'REST 转 MCP' },
]
const AUTH_OPTIONS = [
  { value: 'key-auth', label: 'key-auth' },
  { value: 'jwt', label: 'jwt' },
  { value: 'none', label: '无认证' },
]
const METHOD_OPTIONS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((value) => ({ value, label: value }))

function modeLabel(mode) {
  return mode === 'rest_adapter' ? 'REST 转 MCP' : '代理外部 MCP'
}

function transportLabel(value) {
  return value === 'sse' ? 'SSE' : 'Streamable HTTP'
}

function capabilityStatusLabel(status) {
  if (status === 'supported') return '已支持'
  if (status === 'depends_on_upstream') return '取决于上游，平台未探测'
  return '未支持'
}

function modeCapabilities(matrix, mode) {
  return matrix?.modes?.[mode] || null
}

function allowedTransportOptions(matrix, mode) {
  const caps = modeCapabilities(matrix, mode)
  const allowed = caps?.allowed_transports?.length ? caps.allowed_transports : ['streamable_http']
  return allowed.map((value) => ({ value, label: transportLabel(value) }))
}

function transportHelp(matrix, mode) {
  const caps = modeCapabilities(matrix, mode)
  if (!caps) {
    return '传输选项以服务端能力矩阵为准。能力接口不可用时仅允许 Streamable HTTP。'
  }
  if (mode === 'rest_adapter') {
    return `Streamable HTTP：${capabilityStatusLabel(caps.streamable_http?.status)}，客户端使用 POST JSON-RPC。SSE：${capabilityStatusLabel(caps.sse?.status)}，内置运行时 GET 返回 405。`
  }
  return `代理模式不由平台实现协议。Streamable HTTP：${capabilityStatusLabel(caps.streamable_http?.status)}；SSE：${capabilityStatusLabel(caps.sse?.status)}。Kong 转发 GET/POST/DELETE，是否可用取决于上游。`
}

function clientConfig(server) {
  const headers = server.auth_type === 'jwt'
    ? { Authorization: 'Bearer <JWT>' }
    : server.auth_type === 'none'
      ? {}
      : { apikey: '<API_KEY>' }
  return JSON.stringify({
    mcpServers: {
      [server.slug || server.name]: {
        url: server.gateway_url || server.gateway_path,
        headers,
      },
    },
  }, null, 2)
}

function parseJSONField(value, fallback) {
  if (value && typeof value === 'object') return value
  const text = String(value || '').trim()
  if (!text) return fallback
  return JSON.parse(text)
}

export default function McpGatewayPage() {
  const [list, setList] = useState([])
  const [capabilities, setCapabilities] = useState(null)
  const [svcList, setSvcList] = useState([])
  const [routeList, setRouteList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [saving, setSaving] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [query, setQuery] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [configServer, setConfigServer] = useState(null)
  const [toolsServer, setToolsServer] = useState(null)
  const [debugServer, setDebugServer] = useState(null)
  const [form] = Form.useForm()
  const { environment, canWrite } = useConsole()
  const mode = Form.useWatch('mode', form)
  const transport = Form.useWatch('transport', form)
  const debouncedQuery = useDebouncedValue(query)
  const transportOptions = allowedTransportOptions(capabilities, mode || 'proxy')

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      mcp.list(environment || undefined),
      mcp.capabilities(),
      services.list(environment || undefined),
      routes.list(environment || undefined),
    ])
      .then(([rows, capabilityDoc, serviceRows, routeRows]) => {
        if (isCancelled()) return
        setList(rows || [])
        setCapabilities(capabilityDoc || null)
        setSvcList(serviceRows || [])
        setRouteList(routeRows || [])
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
      row.name, row.slug, row.mode, row.transport, row.gateway_path, row.auth_type, row.status, row.id,
    ], debouncedQuery)),
    [list, debouncedQuery],
  )

  const closeModal = () => {
    confirmDiscard(form, () => {
      setOpen(false)
      setEditing(null)
      form.resetFields()
    })
  }

  const openCreate = () => {
    setEditing(null)
    form.resetFields()
    form.setFieldsValue({
      mode: 'proxy',
      transport: 'streamable_http',
      auth_type: 'key-auth',
      env: environment,
      read_timeout_ms: 300000,
      write_timeout_ms: 300000,
      connect_timeout_ms: 10000,
    })
    setOpen(true)
  }

  const openEdit = (row) => {
    setEditing(row)
    const allowed = allowedTransportOptions(capabilities, row.mode).map((item) => item.value)
    form.setFieldsValue({
      ...row,
      env: row.env,
      transport: allowed.includes(row.transport) ? row.transport : 'streamable_http',
      rate_limit_rpm: row.rate_limit_rpm || undefined,
    })
    setOpen(true)
  }

  const onSave = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      const body = {
        ...values,
        environment: values.env || environment,
        rate_limit_rpm: values.rate_limit_rpm > 0 ? values.rate_limit_rpm : null,
      }
      if (editing) await mcp.update(editing.id, body)
      else await mcp.create(body)
      message.success(editing ? '已更新，并同步到 Kong' : '已创建，并同步到 Kong')
      setOpen(false)
      setEditing(null)
      form.resetFields()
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
      await mcp.remove(pending.id)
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
      <PageHeader
        title="MCP 网关"
        description="将外部 MCP Server 或平台 REST API 注册为带认证和限流的 Kong 入口，供 Cursor、BISHENG、Claude Desktop 等客户端接入。"
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        {canWrite && (
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            新建 MCP Server
          </Button>
        )}
        <ListSearch value={query} onChange={setQuery} placeholder="搜索名称、路径、模式或状态" />
      </div>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={filtered}
        size="middle"
        scroll={{ x: 1280 }}
        locale={{
          emptyText: (
            <EmptyState
              filtered={Boolean(debouncedQuery)}
              onReset={() => setQuery('')}
              onCreate={canWrite ? openCreate : undefined}
              createLabel="新建 MCP Server"
              description={debouncedQuery ? undefined : '还没有 MCP Server。创建后即可配置认证、限流，并通过网关接入客户端。'}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
          { title: '模式', dataIndex: 'mode', width: 130, render: (value) => <Tag color={value === 'rest_adapter' ? 'purple' : 'blue'}>{modeLabel(value)}</Tag> },
          {
            title: '传输',
            dataIndex: 'transport',
            width: 180,
            render: (value, row) => {
              const allowed = allowedTransportOptions(capabilities, row.mode).map((item) => item.value)
              if (value === 'sse' && !allowed.includes('sse')) {
                return <Tag color="orange">SSE（运行时未启用）</Tag>
              }
              return transportLabel(value)
            },
          },
          {
            title: '网关地址',
            dataIndex: 'gateway_url',
            render: (value, row) => (
              <Space>
                <EllipsisText value={value || row.gateway_path} maxWidth={220} />
                <CopyButton text={value || row.gateway_path} size="small">复制</CopyButton>
              </Space>
            ),
          },
          { title: '认证', dataIndex: 'auth_type', width: 100, render: (value) => <Tag>{value}</Tag> },
          { title: '限流', dataIndex: 'rate_limit_rpm', width: 90, className: 'tabular-nums', render: (value) => (value > 0 ? `${value}/min` : '-') },
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <Tag color={value === 'active' ? 'green' : 'default'}>{value}</Tag> },
          {
            title: '操作',
            width: 360,
            render: (_, row) => (
              <TableRowActions>
                {row.mode === 'rest_adapter' && (
                  <Button type="link" icon={<ToolOutlined />} onClick={() => setToolsServer(row)}>Tools</Button>
                )}
                <Button type="link" icon={<CopyOutlined />} onClick={() => setConfigServer(row)}>客户端配置</Button>
                {row.mode === 'rest_adapter' && canWrite && (
                  <Button type="link" icon={<PlayCircleOutlined />} onClick={() => setDebugServer(row)}>在线调试</Button>
                )}
                {canWrite && <Button type="link" icon={<EditOutlined />} onClick={() => openEdit(row)}>编辑</Button>}
                {canWrite && <Button type="link" danger className="danger-action" onClick={() => setPending(row)}>删除</Button>}
              </TableRowActions>
            ),
          },
        ]}
      />

      <Modal
        title={editing ? '编辑 MCP Server' : '新建 MCP Server'}
        open={open}
        onCancel={closeModal}
        onOk={() => form.submit()}
        confirmLoading={saving}
        destroyOnClose
        maskClosable={!saving}
        width={640}
      >
        <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onSave}>
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]}><Input autoComplete="off" /></Form.Item>
          <Form.Item name="slug" label="Slug" extra="留空则根据名称生成，同一租户和环境内唯一"><Input autoComplete="off" /></Form.Item>
          <Form.Item name="description" label="描述"><Input.TextArea rows={2} /></Form.Item>
          <Form.Item name="env" label="环境"><Select options={ENVIRONMENTS} /></Form.Item>
          <Form.Item name="mode" label="模式" rules={[{ required: true }]}>
            <Select
              options={MODE_OPTIONS}
              disabled={Boolean(editing)}
              onChange={(nextMode) => {
                const allowed = allowedTransportOptions(capabilities, nextMode).map((item) => item.value)
                if (!allowed.includes(form.getFieldValue('transport'))) {
                  form.setFieldsValue({ transport: allowed[0] || 'streamable_http' })
                }
              }}
            />
          </Form.Item>
          <Form.Item
            name="transport"
            label="传输协议"
            extra={transportHelp(capabilities, mode || 'proxy')}
          >
            <Select options={transportOptions} />
          </Form.Item>
          {mode === 'rest_adapter' && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
              message="REST 转 MCP 仅支持 Streamable HTTP 的 POST JSON-RPC"
              description="内置运行时的 GET 返回 405，SSE 未启用。Resources 与 Prompts 当前未实现。"
            />
          )}
          {mode !== 'rest_adapter' && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
              message="代理模式的协议能力取决于上游 MCP"
              description="Kong 会把 GET、POST、DELETE 转发到上游。平台不实现 SSE，也不探测上游是否支持 Streamable HTTP 或 SSE。选择 SSE 只保存客户端提示。"
            />
          )}
          {transport === 'sse' && mode === 'rest_adapter' && (
            <Alert type="warning" showIcon style={{ marginBottom: 16 }} message="当前运行时不能保存 rest_adapter + SSE" />
          )}
          {mode !== 'rest_adapter' && (
            <Form.Item name="upstream_url" label="上游 MCP 地址" rules={[{ required: true, message: '请输入上游 MCP Server URL' }]}>
              <Input placeholder="http://mcp.internal:8081/mcp" autoComplete="off" />
            </Form.Item>
          )}
          {mode === 'rest_adapter' && (
            <Paragraph type="secondary">REST 转 MCP 会把 Kong 上游指向平台内置运行时，无需填写外部地址。</Paragraph>
          )}
          <Form.Item name="gateway_path" label="网关路径" extra="留空则使用 /mcp/&lt;租户&gt;/&lt;slug&gt;"><Input placeholder="/mcp/acme/orders" autoComplete="off" /></Form.Item>
          <Form.Item name="auth_type" label="认证方式"><Select options={AUTH_OPTIONS} /></Form.Item>
          <Form.Item name="rate_limit_rpm" label="每分钟限流"><InputNumber min={0} style={{ width: '100%' }} placeholder="0 表示不限流" /></Form.Item>
          <Form.Item name="read_timeout_ms" label="读超时 (ms)"><InputNumber min={1000} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="write_timeout_ms" label="写超时 (ms)"><InputNumber min={1000} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="connect_timeout_ms" label="连接超时 (ms)"><InputNumber min={1000} style={{ width: '100%' }} /></Form.Item>
          {editing && (
            <Form.Item name="status" label="状态"><Select options={[{ value: 'active', label: 'active' }, { value: 'disabled', label: 'disabled' }]} /></Form.Item>
          )}
        </Form>
      </Modal>

      <Modal
        title="客户端接入配置"
        open={Boolean(configServer)}
        onCancel={() => setConfigServer(null)}
        footer={<Button onClick={() => setConfigServer(null)}>关闭</Button>}
        destroyOnClose
      >
        {configServer && (
          <>
            <Paragraph>将以下片段复制到 Cursor、BISHENG 或 Claude Desktop 的 MCP 配置中，并把占位符替换为平台签发的凭证。</Paragraph>
            <Paragraph>
              <Text code>{configServer.gateway_url}</Text>
            </Paragraph>
            {configServer.mode === 'rest_adapter' ? (
              <Paragraph type="secondary">
                REST 转 MCP 请使用 Streamable HTTP：客户端向该地址 POST JSON-RPC。GET SSE 返回 405。initialize 仅声明 tools；Resources 与 Prompts 未实现。
              </Paragraph>
            ) : (
              <Paragraph type="secondary">
                代理模式把请求转到上游 MCP。Streamable HTTP 与 SSE 是否可用取决于上游，平台当前不探测。
              </Paragraph>
            )}
            <pre className="code-block" style={{ whiteSpace: 'pre-wrap' }}>{clientConfig(configServer)}</pre>
            <CopyButton text={clientConfig(configServer)}>复制 mcpServers 配置</CopyButton>
          </>
        )}
      </Modal>

      <ToolsDrawer
        server={toolsServer}
        canWrite={canWrite}
        services={svcList}
        routes={routeList}
        onClose={() => setToolsServer(null)}
      />
      <DebugDrawer server={debugServer} capabilities={capabilities} onClose={() => setDebugServer(null)} />

      <DangerConfirm
        open={Boolean(pending)}
        title="删除 MCP Server"
        environment={pending?.env}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description={pending ? `将删除 ${pending.name} 及其 Kong 服务、路由和插件。此操作会立即作用到 Kong。` : ''}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}

function ToolsDrawer({ server, canWrite, services: svcList, routes: routeList, onClose }) {
  const [tools, setTools] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [saving, setSaving] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [form] = Form.useForm()
  const { environment } = useConsole()

  const load = () => {
    if (!server) return
    setLoading(true)
    setError('')
    mcp.listTools(server.id)
      .then((rows) => setTools(rows || []))
      .catch((err) => setError(errorMessage(err, '加载 Tools 失败')))
      .finally(() => setLoading(false))
  }

  useConsoleLoad(() => {
    if (server) load()
  }, [server?.id])

  const prefillFromRoute = (routeID) => {
    const route = routeList.find((item) => item.id === routeID)
    if (!route) return
    const paths = parseList(route.paths)
    const methods = parseList(route.methods)
    form.setFieldsValue({
      service_id: route.service_id,
      path_template: paths[0] || '/',
      http_method: methods[0] || 'GET',
      name: form.getFieldValue('name') || route.name.replace(/[^a-zA-Z0-9_.-]/g, '_').slice(0, 64),
    })
  }

  const onSave = async (values) => {
    if (saving) return
    let inputSchema
    let paramMapping
    try {
      inputSchema = parseJSONField(values.input_schema, { type: 'object', properties: {} })
      paramMapping = parseJSONField(values.param_mapping, {})
    } catch {
      message.error('JSON Schema 或参数映射不是合法 JSON')
      return
    }
    setSaving(true)
    try {
      const body = { ...values, input_schema: inputSchema, param_mapping: paramMapping, enabled: values.enabled !== false }
      if (editing) await mcp.updateTool(server.id, editing.id, body)
      else await mcp.createTool(server.id, body)
      message.success(editing ? 'Tool 已更新' : 'Tool 已创建')
      setOpen(false)
      setEditing(null)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存 Tool 失败'))
    } finally {
      setSaving(false)
    }
  }

  const onDelete = async () => {
    setConfirming(true)
    try {
      await mcp.removeTool(server.id, pending.id)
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
    <Drawer title={server ? `${server.name} · MCP Tools` : 'MCP Tools'} open={Boolean(server)} onClose={onClose} width={860} destroyOnClose>
      {error ? <LoadError message={error} onRetry={load} /> : null}
      {canWrite && (
        <Button
          type="primary"
          icon={<PlusOutlined />}
          style={{ marginBottom: 16 }}
          onClick={() => {
            setEditing(null)
            form.resetFields()
            form.setFieldsValue({
              http_method: 'GET',
              timeout_ms: 30000,
              enabled: true,
              input_schema: '{\n  "type": "object",\n  "properties": {}\n}',
              param_mapping: '{}',
            })
            setOpen(true)
          }}
        >
          新建 Tool
        </Button>
      )}
      <Table
        rowKey="id"
        loading={loading}
        dataSource={tools}
        size="middle"
        locale={{ emptyText: <EmptyState description="还没有 Tool，可从现有路由预填创建" /> }}
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '方法', dataIndex: 'http_method', width: 90, render: (value) => <Tag>{value}</Tag> },
          { title: '路径', dataIndex: 'path_template', render: (value) => <EllipsisText value={value} maxWidth={220} /> },
          {
            title: '启用',
            dataIndex: 'enabled',
            width: 80,
            render: (value, row) => (
              <Switch
                checked={value}
                disabled={!canWrite}
                onChange={async (checked) => {
                  try {
                    await mcp.updateTool(server.id, row.id, { ...row, enabled: checked })
                    load()
                  } catch (err) {
                    message.error(errorMessage(err, '更新失败'))
                  }
                }}
              />
            ),
          },
          {
            title: '操作',
            width: 160,
            render: (_, row) => canWrite ? (
              <TableRowActions>
                <Button type="link" onClick={() => {
                  setEditing(row)
                  form.setFieldsValue({
                    ...row,
                    input_schema: JSON.stringify(row.input_schema || { type: 'object', properties: {} }, null, 2),
                    param_mapping: JSON.stringify(row.param_mapping || {}, null, 2),
                  })
                  setOpen(true)
                }}
                >
                  编辑
                </Button>
                <Button type="link" danger onClick={() => setPending(row)}>删除</Button>
              </TableRowActions>
            ) : null,
          },
        ]}
      />
      <Modal
        title={editing ? '编辑 Tool' : '新建 Tool'}
        open={open}
        onCancel={() => { setOpen(false); setEditing(null) }}
        onOk={() => form.submit()}
        confirmLoading={saving}
        destroyOnClose
        width={680}
      >
        <Form form={form} layout="vertical" onFinish={onSave}>
          <Form.Item name="route_id" label="从路由预填">
            <Select
              allowClear
              showSearch
              optionFilterProp="label"
              options={routeList.map((item) => ({ value: item.id, label: item.name }))}
              onChange={prefillFromRoute}
            />
          </Form.Item>
          <Form.Item name="service_id" label="绑定服务">
            <Select allowClear options={svcList.map((item) => ({ value: item.id, label: item.name }))} />
          </Form.Item>
          <Form.Item name="name" label="Tool 名称" rules={[{ required: true, pattern: /^[a-zA-Z0-9_.-]{1,64}$/, message: '名称需匹配 MCP 标识规则' }]}>
            <Input autoComplete="off" />
          </Form.Item>
          <Form.Item name="description" label="描述"><Input.TextArea rows={2} /></Form.Item>
          <Form.Item name="http_method" label="HTTP 方法"><Select options={METHOD_OPTIONS} /></Form.Item>
          <Form.Item name="path_template" label="路径模板" rules={[{ required: true, message: '请输入路径模板' }]}>
            <Input placeholder="/api/v1/orders/{order_id}" autoComplete="off" />
          </Form.Item>
          <Form.Item
            name="input_schema"
            label="inputSchema JSON"
            rules={[{
              validator: (_, value) => {
                try {
                  parseJSONField(value, { type: 'object' })
                  return Promise.resolve()
                } catch {
                  return Promise.reject(new Error('请输入合法 JSON'))
                }
              },
            }]}
          >
            <Input.TextArea rows={6} />
          </Form.Item>
          <Form.Item
            name="param_mapping"
            label="参数映射 JSON"
            extra="可指定 in=path|query|header|body。留空则按默认规则映射。"
            rules={[{
              validator: (_, value) => {
                try {
                  parseJSONField(value, {})
                  return Promise.resolve()
                } catch {
                  return Promise.reject(new Error('请输入合法 JSON'))
                }
              },
            }]}
          >
            <Input.TextArea rows={4} />
          </Form.Item>
          <Form.Item name="timeout_ms" label="超时 (ms)"><InputNumber min={1000} max={120000} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="enabled" label="启用" valuePropName="checked"><Switch /></Form.Item>
        </Form>
      </Modal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除 MCP Tool"
        environment={environment}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description={pending ? `将删除 Tool ${pending.name}。` : ''}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </Drawer>
  )
}

function DebugDrawer({ server, capabilities, onClose }) {
  const [tools, setTools] = useState([])
  const [listed, setListed] = useState(null)
  const [result, setResult] = useState(null)
  const [running, setRunning] = useState(false)
  const [form] = Form.useForm()

  useConsoleLoad(() => {
    if (!server) return
    setListed(null)
    setResult(null)
    mcp.listTools(server.id).then((rows) => setTools(rows || [])).catch(() => setTools([]))
  }, [server?.id])

  const runList = async () => {
    setRunning(true)
    try {
      const data = await mcp.test(server.id, { method: 'tools/list' })
      setListed(data)
      message.success(`tools/list 完成，耗时 ${data.latency_ms} ms`)
    } catch (err) {
      message.error(errorMessage(err, '调试失败'))
    } finally {
      setRunning(false)
    }
  }

  const runCall = async (values) => {
    let args = {}
    try {
      args = parseJSONField(values.arguments, {})
    } catch {
      message.error('参数不是合法 JSON')
      return
    }
    setRunning(true)
    try {
      const data = await mcp.test(server.id, { method: 'tools/call', name: values.name, arguments: args, api_key: values.api_key })
      setResult(data)
      message.success(`tools/call 完成，耗时 ${data.latency_ms} ms`)
    } catch (err) {
      message.error(errorMessage(err, '调用失败'))
    } finally {
      setRunning(false)
    }
  }

  return (
    <Drawer title={server ? `${server.name} · 在线调试` : '在线调试'} open={Boolean(server)} onClose={onClose} width={720} destroyOnClose>
      {modeCapabilities(capabilities, 'rest_adapter') && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          message="在线调试只覆盖 rest_adapter 的 tools/list 与 tools/call"
          description={`initialize：${capabilityStatusLabel(modeCapabilities(capabilities, 'rest_adapter').initialize?.status)}；resources：${capabilityStatusLabel(modeCapabilities(capabilities, 'rest_adapter').resources?.status)}；prompts：${capabilityStatusLabel(modeCapabilities(capabilities, 'rest_adapter').prompts?.status)}。GET SSE：${capabilityStatusLabel(modeCapabilities(capabilities, 'rest_adapter').sse?.status)}。`}
        />
      )}
      <Tabs
        items={[
          {
            key: 'list',
            label: 'tools/list',
            children: (
              <Space direction="vertical" style={{ width: '100%' }}>
                <Button type="primary" loading={running} onClick={runList}>运行 tools/list</Button>
                {listed && (
                  <>
                    <Text type="secondary">耗时 {listed.latency_ms} ms</Text>
                    <pre style={{ whiteSpace: 'pre-wrap' }}>{JSON.stringify(listed.result, null, 2)}</pre>
                  </>
                )}
              </Space>
            ),
          },
          {
            key: 'call',
            label: 'tools/call',
            children: (
              <Form form={form} layout="vertical" onFinish={runCall} initialValues={{ arguments: '{\n  \n}' }}>
                <Form.Item name="name" label="Tool" rules={[{ required: true, message: '请选择 Tool' }]}>
                  <Select options={tools.filter((item) => item.enabled).map((item) => ({ value: item.name, label: item.name }))} />
                </Form.Item>
                <Form.Item name="api_key" label="API Key（可选）"><Input.Password autoComplete="off" /></Form.Item>
                <Form.Item
                  name="arguments"
                  label="JSON 参数"
                  rules={[{
                    validator: (_, value) => {
                      try {
                        parseJSONField(value, {})
                        return Promise.resolve()
                      } catch {
                        return Promise.reject(new Error('请输入合法 JSON'))
                      }
                    },
                  }]}
                >
                  <Input.TextArea rows={6} />
                </Form.Item>
                <Button type="primary" htmlType="submit" loading={running}>执行 tools/call</Button>
                {result && (
                  <div style={{ marginTop: 16 }}>
                    <Text type="secondary">耗时 {result.latency_ms} ms</Text>
                    <pre style={{ whiteSpace: 'pre-wrap' }}>{JSON.stringify(result.result, null, 2)}</pre>
                  </div>
                )}
              </Form>
            ),
          },
        ]}
      />
    </Drawer>
  )
}
