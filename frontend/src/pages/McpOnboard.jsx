import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Alert, Button, Form, Input, InputNumber, Radio, Select, Space, Steps, Typography, message } from 'antd'
import { errorMessage, mcp } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { ENVIRONMENTS } from '../utils/format'
import {
  AUTH_OPTIONS,
  MODE_OPTIONS,
  allowedTransportOptions,
  modeLabel,
  runtimeSupportsTools,
  transportHelp,
} from '../utils/mcp'
import { saveHint } from '../utils/lifecycle'

const { Paragraph, Text } = Typography

export default function McpOnboardPage() {
  const navigate = useNavigate()
  const { environment, canWrite, liveSync } = useConsole()
  const [form] = Form.useForm()
  const [step, setStep] = useState(0)
  const [busy, setBusy] = useState(false)
  const [capabilities, setCapabilities] = useState(null)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const mode = Form.useWatch('mode', form) || 'proxy'
  const transportOptions = allowedTransportOptions(capabilities, mode)

  useConsoleLoad((isCancelled) => {
    setError('')
    mcp.capabilities()
      .then((doc) => {
        if (!isCancelled()) setCapabilities(doc || null)
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载 MCP 能力矩阵失败'))
      })
  }, [reloadKey])

  const stepFields = () => {
    if (step === 0) return ['mode']
    if (step === 1) {
      return mode === 'proxy'
        ? ['name', 'transport', 'upstream_url']
        : ['name', 'transport']
    }
    if (step === 2) return ['auth_type']
    return []
  }

  const next = async () => {
    try {
      await form.validateFields(stepFields())
      if (step === 0) {
        const allowed = allowedTransportOptions(capabilities, form.getFieldValue('mode')).map((item) => item.value)
        if (!allowed.includes(form.getFieldValue('transport'))) {
          form.setFieldsValue({ transport: allowed[0] || 'streamable_http' })
        }
      }
      setStep(step + 1)
    } catch (err) {
      if (!err?.errorFields) message.error(errorMessage(err, '请完善当前步骤'))
    }
  }

  const onFinish = async (values) => {
    if (busy || !canWrite) return
    setBusy(true)
    try {
      const created = await mcp.create({
        ...values,
        environment: values.env || environment,
        env: values.env || environment,
        rate_limit_rpm: values.rate_limit_rpm > 0 ? values.rate_limit_rpm : null,
        upstream_url: values.mode === 'rest_adapter' ? '' : values.upstream_url,
      })
      message.success('已创建')
      navigate(`/mcp/${created.id}?tab=client&onboard=1`)
    } catch (err) {
      message.error(errorMessage(err, '保存失败'))
    } finally {
      setBusy(false)
    }
  }

  const showTools = runtimeSupportsTools(capabilities, mode)

  return (
    <div>
      <div style={{ marginBottom: 16 }}>
        <Link to="/mcp">返回 MCP 列表</Link>
      </div>
      <PageHeader
        title="MCP 接入向导"
        description={`按模式、连接、认证与限流创建 Gateway Server。${saveHint(environment, liveSync)}保存后打开详情页的客户端配置。REST 转 MCP 随后可在详情中添加 Tools 并调试。`}
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      {!canWrite && <Alert type="warning" showIcon message="当前账号不能创建资源。请使用租户管理员，或先在顶栏选择租户。" />}
      <Steps
        style={{ margin: '24px 0' }}
        current={step}
        items={[
          { title: '模式' },
          { title: '连接' },
          { title: '认证与限流' },
          { title: '保存' },
        ]}
      />
      <Form
        form={form}
        layout="vertical"
        validateTrigger="onBlur"
        onFinish={onFinish}
        initialValues={{
          mode: 'proxy',
          transport: 'streamable_http',
          auth_type: 'key-auth',
          env: environment,
          read_timeout_ms: 300000,
          write_timeout_ms: 300000,
          connect_timeout_ms: 10000,
        }}
        style={{ maxWidth: 640 }}
        disabled={!canWrite}
      >
        <div style={{ display: step === 0 ? 'block' : 'none' }}>
          <Form.Item name="mode" label="接入模式" rules={[{ required: true, message: '请选择模式' }]}>
            <Radio.Group options={MODE_OPTIONS} />
          </Form.Item>
          {mode === 'rest_adapter' ? (
            <Alert
              type="info"
              showIcon
              message="REST 转 MCP 使用平台内置运行时"
              description="无需填写外部 MCP 地址。协议选项读取 GET /api/v1/mcp/capabilities。保存后可在详情页添加 Tools、调试并复制客户端配置。"
            />
          ) : (
            <Alert
              type="info"
              showIcon
              message="代理模式转发到上游 MCP"
              description="必须填写上游 URL。平台不探测上游协议。保存后打开详情页复制客户端配置。"
            />
          )}
        </div>
        <div style={{ display: step === 1 ? 'block' : 'none' }}>
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]}><Input autoComplete="off" /></Form.Item>
          <Form.Item name="slug" label="Slug" extra="留空则根据名称生成，同一租户和环境内唯一"><Input autoComplete="off" /></Form.Item>
          <Form.Item name="description" label="描述"><Input.TextArea rows={2} /></Form.Item>
          <Form.Item name="env" label="环境"><Select options={ENVIRONMENTS} /></Form.Item>
          <Form.Item name="transport" label="传输协议" extra={transportHelp(capabilities, mode)} rules={[{ required: true, message: '请选择传输协议' }]}>
            <Select options={transportOptions} />
          </Form.Item>
          {mode === 'proxy' ? (
            <Form.Item name="upstream_url" label="上游 MCP 地址" rules={[{ required: true, message: '请输入上游 MCP Server URL' }]}>
              <Input placeholder="http://mcp.internal:8081/mcp" autoComplete="off" />
            </Form.Item>
          ) : (
            <Paragraph type="secondary">REST 转 MCP 会把 Kong 上游指向平台内置运行时，无需填写外部地址。</Paragraph>
          )}
          <Form.Item name="gateway_path" label="网关路径" extra="留空则使用 /mcp/<租户>/<slug>"><Input placeholder="/mcp/acme/orders" autoComplete="off" /></Form.Item>
          <Form.Item name="read_timeout_ms" label="读超时 (ms)"><InputNumber min={1000} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="write_timeout_ms" label="写超时 (ms)"><InputNumber min={1000} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="connect_timeout_ms" label="连接超时 (ms)"><InputNumber min={1000} style={{ width: '100%' }} /></Form.Item>
        </div>
        <div style={{ display: step === 2 ? 'block' : 'none' }}>
          <Form.Item name="auth_type" label="认证方式" rules={[{ required: true, message: '请选择认证方式' }]}>
            <Select options={AUTH_OPTIONS} />
          </Form.Item>
          <Form.Item name="rate_limit_rpm" label="每分钟限流">
            <InputNumber min={0} style={{ width: '100%' }} placeholder="0 表示不限流" />
          </Form.Item>
        </div>
        {step === 3 && (
          <Alert
            type="info"
            showIcon
            message={`将在 ${form.getFieldValue('env') || environment} 创建 ${modeLabel(form.getFieldValue('mode'))}：${form.getFieldValue('name') || ''}`}
            description={showTools
              ? `${saveHint(form.getFieldValue('env') || environment, liveSync)}随后打开详情页的客户端配置；请继续添加 Tools 并做在线调试。`
              : `${saveHint(form.getFieldValue('env') || environment, liveSync)}随后打开详情页的客户端配置。代理模式不提供平台 Tools 与运行时调试。`}
          />
        )}
        <Space style={{ marginTop: 24 }}>
          {step > 0 && <Button onClick={() => setStep(step - 1)}>上一步</Button>}
          {step < 3 && <Button type="primary" onClick={next} disabled={!canWrite}>下一步</Button>}
          {step === 3 && <Button type="primary" onClick={() => form.submit()} loading={busy} disabled={!canWrite || busy}>保存并打开客户端配置</Button>}
        </Space>
        <Text type="secondary" style={{ display: 'block', marginTop: 12 }}>当前环境：{environment}。协议选项以服务端能力矩阵为准。</Text>
      </Form>
    </div>
  )
}
