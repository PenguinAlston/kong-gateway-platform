import { useMemo, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Form,
  InputNumber,
  Select,
  Skeleton,
  Space,
  Tabs,
  Tag,
  Typography,
  message,
} from 'antd'
import FormDrawer from '../components/FormDrawer'
import { ArrowLeftOutlined, ApiOutlined, EditOutlined } from '@ant-design/icons'
import { errorMessage, mcp, mcpConsumers, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import CopyButton from '../components/CopyButton'
import DangerConfirm from '../components/DangerConfirm'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import McpDebugPanel from '../components/McpDebugPanel'
import McpServerFormFields from '../components/McpServerFormFields'
import McpToolsPanel from '../components/McpToolsPanel'
import McpResourcesPanel from '../components/McpResourcesPanel'
import McpPromptsPanel from '../components/McpPromptsPanel'
import McpUpstreamsPanel from '../components/McpUpstreamsPanel'
import DebugResultCard from '../components/DebugResultCard'
import EffectivePoliciesPanel from '../components/EffectivePoliciesPanel'
import { useDebugScope } from '../components/DebugScopeBar'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { confirmDiscard } from '../utils/unsaved'
import {
  AUTH_OPTIONS,
  allowedTransportOptions,
  capabilityStatusLabel,
  clientConfig,
  modeCapabilities,
  modeLabel,
  restAdapterRuntimeHelp,
  runtimeSupportsPrompts,
  runtimeSupportsResources,
  runtimeSupportsTools,
  transportLabel,
} from '../utils/mcp'
import { deleteHint, saveHint } from '../utils/lifecycle'

const { Paragraph, Text } = Typography

function serverUpdateBody(server, patch, environment) {
  return {
    name: server.name,
    slug: server.slug,
    description: server.description,
    env: server.env,
    environment: server.env || environment,
    mode: server.mode,
    transport: server.transport,
    upstream_url: server.upstream_url,
    gateway_path: server.gateway_path,
    auth_type: server.auth_type,
    rate_limit_rpm: server.rate_limit_rpm > 0 ? server.rate_limit_rpm : null,
    read_timeout_ms: server.read_timeout_ms,
    write_timeout_ms: server.write_timeout_ms,
    connect_timeout_ms: server.connect_timeout_ms,
    status: server.status,
    ...patch,
  }
}

export default function McpServerDetailPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const { environment, canWrite, liveSync } = useConsole()
  const [server, setServer] = useState(null)
  const [capabilities, setCapabilities] = useState(null)
  const [svcList, setSvcList] = useState([])
  const [routeList, setRouteList] = useState([])
  const [consumers, setConsumers] = useState([])
  const [toolAuth, setToolAuth] = useState(null)
  const [policyView, setPolicyView] = useState(null)
  const [clientConsumerId, setClientConsumerId] = useState('')
  const [clientSnippet, setClientSnippet] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [editOpen, setEditOpen] = useState(false)
  const [saving, setSaving] = useState(false)
  const [savingPolicy, setSavingPolicy] = useState(false)
  const [testing, setTesting] = useState(false)
  const [connectionResult, setConnectionResult] = useState(null)
  const [pending, setPending] = useState(null)
  const [confirming, setConfirming] = useState(false)
  const [form] = Form.useForm()
  const [policyForm] = Form.useForm()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      mcp.get(id),
      mcp.capabilities(),
      services.list(environment || undefined),
      routes.list(environment || undefined),
      mcpConsumers.list(),
      mcp.toolAuth(id),
      mcp.effectivePolicies(id).catch(() => null),
    ])
      .then(([row, capabilityDoc, serviceRows, routeRows, consumerRows, authDoc, policies]) => {
        if (isCancelled()) return
        setServer(row)
        setCapabilities(capabilityDoc || null)
        setSvcList(serviceRows || [])
        setRouteList(routeRows || [])
        setConsumers(consumerRows || [])
        setToolAuth(authDoc || null)
        setPolicyView(policies)
        policyForm.setFieldsValue({
          auth_type: row.auth_type,
          rate_limit_rpm: row.rate_limit_rpm || 0,
          tool_auth_mode: authDoc?.mode || row.tool_auth_mode || 'allow',
        })
      })
      .catch((err) => {
        if (isCancelled()) return
        setServer(null)
        setPolicyView(null)
        setError(errorMessage(err, '加载 MCP Server 失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [id, reloadKey])

  const caps = modeCapabilities(capabilities, server?.mode)
  const showTools = runtimeSupportsTools(capabilities, server?.mode)
  const showResources = runtimeSupportsResources(capabilities, server?.mode)
  const showPrompts = runtimeSupportsPrompts(capabilities, server?.mode)
  const { environment: scopeEnv, blockReason, canSend } = useDebugScope(server?.tenant_id, server?.env)
  const allowed = allowedTransportOptions(capabilities, server?.mode).map((item) => item.value)
  const onboard = searchParams.get('onboard') === '1'
  const requestedTab = searchParams.get('tab')
  const tabKeys = useMemo(() => {
    const keys = ['overview', 'upstream']
    if (showTools) keys.push('tools')
    if (showResources) keys.push('resources')
    if (showPrompts) keys.push('prompts')
    keys.push('policy')
    keys.push('effective')
    if (showTools) keys.push('debug')
    keys.push('client')
    return keys
  }, [showTools, showResources, showPrompts])
  const activeTab = tabKeys.includes(requestedTab) ? requestedTab : (onboard ? 'client' : 'overview')

  const openTab = (key) => {
    const next = new URLSearchParams(searchParams)
    next.set('tab', key)
    if (onboard) next.set('onboard', '1')
    setSearchParams(next, { replace: true })
  }

  const openEdit = () => {
    form.setFieldsValue({
      ...server,
      env: server.env,
      transport: allowed.includes(server.transport) ? server.transport : 'streamable_http',
      rate_limit_rpm: server.rate_limit_rpm || undefined,
    })
    setEditOpen(true)
  }

  const onSave = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      await mcp.update(id, {
        ...values,
        environment: values.env || environment,
        rate_limit_rpm: values.rate_limit_rpm > 0 ? values.rate_limit_rpm : null,
      })
      message.success('已更新，并同步到 Kong')
      setEditOpen(false)
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存失败'))
    } finally {
      setSaving(false)
    }
  }

  const onSavePolicy = async (values) => {
    if (savingPolicy || !server) return
    setSavingPolicy(true)
    try {
      await mcp.update(id, serverUpdateBody(server, {
        auth_type: values.auth_type,
        rate_limit_rpm: values.rate_limit_rpm > 0 ? values.rate_limit_rpm : null,
      }, environment))
      if (values.tool_auth_mode) {
        await mcp.updateToolAuth(id, { mode: values.tool_auth_mode })
      }
      message.success('策略已更新')
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存策略失败'))
    } finally {
      setSavingPolicy(false)
    }
  }

  const onTestConnection = async () => {
    if (!server || testing || !canSend) return
    setTesting(true)
    try {
      const result = await mcp.test(id, { environment: scopeEnv })
      setConnectionResult(result)
      if (result.error) {
        message.error(result.error)
      } else {
        message.success(`连接测试完成，HTTP ${result.status_code}，耗时 ${result.latency_ms} ms`)
      }
    } catch (err) {
      setConnectionResult(null)
      message.error(errorMessage(err, '连接测试失败'))
    } finally {
      setTesting(false)
    }
  }

  const onDelete = async () => {
    setConfirming(true)
    try {
      await mcp.remove(id)
      message.success('已删除')
      navigate('/mcp')
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    } finally {
      setConfirming(false)
    }
  }

  const tabItems = [
    {
      key: 'overview',
      label: '概览',
      children: server ? (
        <Descriptions size="small" column={2} bordered>
          <Descriptions.Item label="名称">{server.name}</Descriptions.Item>
          <Descriptions.Item label="Slug">{server.slug || '-'}</Descriptions.Item>
          <Descriptions.Item label="环境">{server.env || '-'}</Descriptions.Item>
          <Descriptions.Item label="模式"><Tag color={server.mode === 'rest_adapter' ? 'purple' : 'blue'}>{modeLabel(server.mode)}</Tag></Descriptions.Item>
          <Descriptions.Item label="传输">
            {server.transport === 'sse' && !allowed.includes('sse')
              ? <Tag color="orange">SSE（运行时未启用）</Tag>
              : transportLabel(server.transport)}
          </Descriptions.Item>
          <Descriptions.Item label="状态"><Tag color={server.status === 'active' ? 'green' : 'default'}>{server.status}</Tag></Descriptions.Item>
          <Descriptions.Item label="网关路径"><EllipsisText value={server.gateway_path} maxWidth={280} /></Descriptions.Item>
          <Descriptions.Item label="网关地址">
            <Space>
              <EllipsisText value={server.gateway_url || server.gateway_path} maxWidth={280} />
              <CopyButton text={server.gateway_url || server.gateway_path} size="small">复制</CopyButton>
            </Space>
          </Descriptions.Item>
          <Descriptions.Item label="描述" span={2}>{server.description || '-'}</Descriptions.Item>
          <Descriptions.Item label="Gateway Server ID"><EllipsisText value={server.id} maxWidth={280} /></Descriptions.Item>
          <Descriptions.Item label="Upstream ID"><EllipsisText value={server.upstream_id || server.upstream?.id || '-'} maxWidth={280} /></Descriptions.Item>
        </Descriptions>
      ) : null,
    },
    {
      key: 'upstream',
      label: '上游',
      children: server ? (
        <Card>
          {server.mode === 'rest_adapter' ? (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
              message="REST 转 MCP 使用平台内置运行时"
              description="无需填写外部 MCP 地址。Kong 上游指向运行时，协议能力以服务端能力矩阵为准。"
            />
          ) : (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
              message="代理模式把请求转到上游 MCP"
              description="连接数据保存在 MCP Upstream。测试只访问已存储的上游地址，并复用与在线调试相同的 SSRF 防护。"
            />
          )}
          <Descriptions size="small" column={2} title="MCP Gateway Server" style={{ marginBottom: 16 }}>
            <Descriptions.Item label="名称">{server.name}</Descriptions.Item>
            <Descriptions.Item label="网关路径"><EllipsisText value={server.gateway_path} maxWidth={280} /></Descriptions.Item>
            <Descriptions.Item label="传输">{transportLabel(server.transport)}</Descriptions.Item>
            <Descriptions.Item label="认证">{server.auth_type}</Descriptions.Item>
            <Descriptions.Item label="每分钟限流">{server.rate_limit_rpm > 0 ? `${server.rate_limit_rpm}/min` : '不限流'}</Descriptions.Item>
            <Descriptions.Item label="读超时">{server.read_timeout_ms} ms</Descriptions.Item>
            <Descriptions.Item label="写超时">{server.write_timeout_ms} ms</Descriptions.Item>
            <Descriptions.Item label="连接超时">{server.connect_timeout_ms} ms</Descriptions.Item>
          </Descriptions>
          <Descriptions size="small" column={2} title="MCP Upstream">
            <Descriptions.Item label="Upstream ID"><EllipsisText value={server.upstream?.id || server.upstream_id || '-'} maxWidth={280} /></Descriptions.Item>
            <Descriptions.Item label="名称">{server.upstream?.name || server.name}</Descriptions.Item>
            <Descriptions.Item label="模式">{modeLabel(server.upstream?.mode || server.mode)}</Descriptions.Item>
            <Descriptions.Item label="状态">{server.upstream?.status || '-'}</Descriptions.Item>
            <Descriptions.Item label="连接地址" span={2}>
              {server.mode === 'rest_adapter'
                ? '平台内置运行时'
                : <EllipsisText value={server.upstream?.url || server.upstream_url || '-'} maxWidth={360} />}
            </Descriptions.Item>
          </Descriptions>
          <div style={{ marginTop: 24 }}>
            <McpUpstreamsPanel server={server} canWrite={canWrite} onChanged={() => setReloadKey((value) => value + 1)} />
          </div>
          {server.mode === 'proxy' && (
            <div style={{ marginTop: 16 }}>
              {blockReason ? <Alert type="warning" showIcon style={{ marginBottom: 12 }} message={blockReason} /> : null}
              {canWrite ? (
                <Button icon={<ApiOutlined />} onClick={onTestConnection} loading={testing} disabled={!canSend || testing}>
                  测试上游连接
                </Button>
              ) : (
                <Alert type="info" showIcon message="当前账号不能执行 MCP 连接测试。" />
              )}
              {connectionResult && (
                <DebugResultCard
                  title="连接测试结果"
                  items={[
                    { label: '上游', value: <EllipsisText value={connectionResult.url || '-'} maxWidth={360} /> },
                    { label: '状态码', value: connectionResult.status_code || '-' },
                    { label: '耗时', value: `${connectionResult.latency_ms ?? '-'} ms` },
                    { label: 'Request ID', value: connectionResult.request_id || '-' },
                    { label: '错误', value: connectionResult.error || '-' },
                  ]}
                  sections={connectionResult.body_preview ? [{
                    title: '响应预览',
                    content: <pre className="code-block" style={{ whiteSpace: 'pre-wrap' }}>{connectionResult.body_preview}</pre>,
                  }] : []}
                />
              )}
            </div>
          )}
          {caps && (
            <Paragraph type="secondary" style={{ marginTop: 16 }}>
              Streamable HTTP：{capabilityStatusLabel(caps.streamable_http?.status)}；
              SSE：{capabilityStatusLabel(caps.sse?.status)}；
              JSON-RPC POST：{capabilityStatusLabel(caps.jsonrpc_post?.status)}。
            </Paragraph>
          )}
        </Card>
      ) : null,
    },
    showTools ? {
      key: 'tools',
      label: 'Tools',
      children: <McpToolsPanel server={server} canWrite={canWrite} services={svcList} routes={routeList} />,
    } : null,
    showResources ? {
      key: 'resources',
      label: 'Resources',
      children: <McpResourcesPanel server={server} canWrite={canWrite} />,
    } : null,
    showPrompts ? {
      key: 'prompts',
      label: 'Prompts',
      children: <McpPromptsPanel server={server} canWrite={canWrite} />,
    } : null,
    {
      key: 'policy',
      label: '策略',
      children: server ? (
        <Card>
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 16 }}
            message={`日常策略在此编辑：认证和每分钟限流保存在该 MCP Gateway Server 上。${saveHint(environment, liveSync)}插件中心不管理这些字段。生效集合见「生效策略」页签。`}
          />
          <Descriptions size="small" column={2} style={{ marginBottom: 16 }}>
            <Descriptions.Item label="认证"><Tag>{server.auth_type}</Tag></Descriptions.Item>
            <Descriptions.Item label="每分钟限流">{server.rate_limit_rpm > 0 ? `${server.rate_limit_rpm}/min` : '不限流'}</Descriptions.Item>
            <Descriptions.Item label="Tool 授权默认">{toolAuth?.mode || server.tool_auth_mode || 'allow'}</Descriptions.Item>
            <Descriptions.Item label="授权说明" span={2}>{toolAuth?.grant_effect || '默认允许：未配置授权的 Consumer 可调用全部 Tools。'}</Descriptions.Item>
          </Descriptions>
          {canWrite && (
            <Form form={policyForm} layout="vertical" validateTrigger="onBlur" onFinish={onSavePolicy} style={{ maxWidth: 420 }}>
              <Form.Item name="auth_type" label="认证方式" rules={[{ required: true, message: '请选择认证方式' }]}>
                <Select options={AUTH_OPTIONS} />
              </Form.Item>
              <Form.Item name="rate_limit_rpm" label="每分钟限流">
                <InputNumber min={0} style={{ width: '100%' }} placeholder="0 表示不限流" />
              </Form.Item>
              <Form.Item
                name="tool_auth_mode"
                label="Tool 授权默认"
                extra="allow：默认允许，Consumer 一旦配置授权则只允许该子集。deny：默认拒绝，只能调用已授权 Tools。该策略立即作用于 rest_adapter 运行时。"
              >
                <Select options={[{ value: 'allow', label: 'allow（默认允许）' }, { value: 'deny', label: 'deny（默认拒绝）' }]} />
              </Form.Item>
              <Button type="primary" htmlType="submit" loading={savingPolicy}>保存策略</Button>
            </Form>
          )}
        </Card>
      ) : null,
    },
    {
      key: 'effective',
      label: '生效策略',
      children: <EffectivePoliciesPanel view={policyView} loading={loading} emptyDescription="还没有可展示的 MCP 插件" />,
    },
    showTools ? {
      key: 'debug',
      label: '在线调试',
      children: canWrite
        ? <McpDebugPanel server={server} capabilities={capabilities} />
        : <Alert type="info" showIcon message="当前账号不能执行 MCP 在线调试。" />,
    } : null,
    {
      key: 'client',
      label: '客户端配置',
      children: server ? (
        <Card>
          <Paragraph>将以下片段复制到 Cursor、BISHENG 或 Claude Desktop 的 MCP 配置中，并把占位符替换为该 MCP Consumer 签发的凭证。</Paragraph>
          <Select
            allowClear
            style={{ width: 360, marginBottom: 12 }}
            placeholder="选择 MCP Consumer"
            value={clientConsumerId || undefined}
            options={consumers.map((item) => ({ value: item.id, label: `${item.name} (${item.slug})` }))}
            onChange={async (value) => {
              setClientConsumerId(value || '')
              if (!value) {
                setClientSnippet('')
                return
              }
              try {
                const cfg = await mcp.clientConfig(id, value)
                setClientSnippet(JSON.stringify({ mcpServers: cfg.mcpServers }, null, 2))
              } catch (err) {
                message.error(errorMessage(err, '加载客户端配置失败'))
              }
            }}
          />
          <Paragraph>
            <Text code>{server.gateway_url || server.gateway_path}</Text>
          </Paragraph>
          {server.mode === 'rest_adapter' ? (
            <Paragraph type="secondary">
              {restAdapterRuntimeHelp(capabilities).client}
            </Paragraph>
          ) : (
            <Paragraph type="secondary">
              代理模式把请求转到上游 MCP。Streamable HTTP 与 SSE 是否可用取决于上游，平台当前不探测。
            </Paragraph>
          )}
          {caps && (
            <Paragraph type="secondary">
              能力矩阵：tools {capabilityStatusLabel(caps.tools?.status)}；resources {capabilityStatusLabel(caps.resources?.status)}；prompts {capabilityStatusLabel(caps.prompts?.status)}。
            </Paragraph>
          )}
          <pre className="code-block" style={{ whiteSpace: 'pre-wrap' }}>{clientSnippet || clientConfig(server, consumers.find((item) => item.id === clientConsumerId))}</pre>
          <CopyButton text={clientSnippet || clientConfig(server, consumers.find((item) => item.id === clientConsumerId))}>复制 mcpServers 配置</CopyButton>
        </Card>
      ) : null,
    },
  ].filter(Boolean)

  return (
    <div>
      <div style={{ marginBottom: 16 }}>
        <Link to="/mcp"><ArrowLeftOutlined /> 返回 MCP 列表</Link>
      </div>
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      {loading && !server ? <Skeleton active paragraph={{ rows: 6 }} /> : server ? (
        <>
          <PageHeader
            title={server.name || 'MCP Server 详情'}
            description={`在此工作区查看 Gateway Server 与 Upstream、Tools、策略、调试和客户端配置。日常认证与限流在策略页签编辑。${saveHint(environment, liveSync)}`}
            extra={canWrite ? (
              <Space>
                <Button icon={<EditOutlined />} onClick={openEdit}>编辑</Button>
                <Button danger onClick={() => setPending(server)}>删除</Button>
              </Space>
            ) : null}
          />
          {!showTools && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
              message="当前模式不展示平台 Tools 与在线调试"
              description={caps?.tools?.detail || '平台运行时未实现该模式的 Tools 管理与调试。协议能力以 GET /api/v1/mcp/capabilities 为准。'}
            />
          )}
          {onboard && (
            <Alert
              type="success"
              showIcon
              style={{ marginBottom: 16 }}
              message="MCP Server 已保存，并同步到 Kong"
              description={showTools
                ? '请复制下方客户端配置。REST 转 MCP 还可继续添加 Tools 并做在线调试。'
                : '请复制下方客户端配置，交给 MCP 客户端。代理模式的协议能力取决于上游。'}
              action={showTools ? (
                <Space>
                  <Button size="small" onClick={() => openTab('tools')}>添加 Tools</Button>
                  <Button size="small" onClick={() => openTab('debug')}>在线调试</Button>
                  <Button size="small" type="primary" onClick={() => openTab('client')}>客户端配置</Button>
                </Space>
              ) : (
                <Button size="small" type="primary" onClick={() => openTab('client')}>客户端配置</Button>
              )}
            />
          )}
          <Tabs activeKey={activeTab} onChange={openTab} items={tabItems} />
        </>
      ) : null}
      <FormDrawer
        title="编辑 MCP Server"
        open={editOpen}
        onClose={() => confirmDiscard(form, () => setEditOpen(false))}
        onSubmit={() => form.submit()}
        confirmLoading={saving}
        maskClosable={!saving}
        width={560}
      >
        <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onSave}>
          <McpServerFormFields capabilities={capabilities} editing={server} />
        </Form>
      </FormDrawer>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除 MCP Server"
        environment={pending?.env}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description={pending ? `将删除 ${pending.name} 及其 Kong 服务、路由和插件。${deleteHint(liveSync, '此操作会立即作用到 Kong。', '此操作只更新期望配置，需 Deploy 后才会从 Kong 移除。')}` : ''}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
