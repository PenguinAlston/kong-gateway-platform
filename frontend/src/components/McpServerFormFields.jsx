import { Alert, Collapse, Form, Input, InputNumber, Select, Typography } from 'antd'
import FormGrid from './FormGrid'
import { ENVIRONMENTS } from '../utils/format'
import {
  AUTH_OPTIONS,
  MODE_OPTIONS,
  allowedTransportOptions,
  restAdapterRuntimeHelp,
  transportHelp,
} from '../utils/mcp'

const { Paragraph } = Typography

export default function McpServerFormFields({ capabilities, editing }) {
  const form = Form.useFormInstance()
  const mode = Form.useWatch('mode', form)
  const transport = Form.useWatch('transport', form)
  const transportOptions = allowedTransportOptions(capabilities, mode || 'proxy')
  const restAdapterHelp = restAdapterRuntimeHelp(capabilities)
  const sseAllowed = transportOptions.some((item) => item.value === 'sse')

  return (
    <>
      <FormGrid>
        <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]}><Input autoComplete="off" /></Form.Item>
        <Form.Item name="slug" label="Slug" extra="留空则根据名称生成，同一租户和环境内唯一"><Input autoComplete="off" /></Form.Item>
      </FormGrid>
      <Form.Item name="description" label="描述"><Input.TextArea rows={2} /></Form.Item>
      <FormGrid>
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
      </FormGrid>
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
          message={restAdapterHelp.alert}
          description={restAdapterHelp.detail}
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
      {transport === 'sse' && mode === 'rest_adapter' && !sseAllowed && (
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
      <Form.Item name="gateway_path" label="网关路径" extra="留空则使用 /mcp/<租户>/<slug>"><Input placeholder="/mcp/acme/orders" autoComplete="off" /></Form.Item>
      <FormGrid>
        <Form.Item name="auth_type" label="认证方式"><Select options={AUTH_OPTIONS} /></Form.Item>
        <Form.Item name="rate_limit_rpm" label="每分钟限流"><InputNumber min={0} style={{ width: '100%' }} placeholder="0 表示不限流" /></Form.Item>
      </FormGrid>
      <Collapse
        className="advanced-settings"
        ghost
        defaultActiveKey={editing ? ['advanced'] : []}
        items={[{
          key: 'advanced',
          label: '高级设置',
          children: (
            <>
              <FormGrid>
                <Form.Item name="read_timeout_ms" label="读超时 (ms)"><InputNumber min={1000} style={{ width: '100%' }} /></Form.Item>
                <Form.Item name="write_timeout_ms" label="写超时 (ms)"><InputNumber min={1000} style={{ width: '100%' }} /></Form.Item>
              </FormGrid>
              <Form.Item name="connect_timeout_ms" label="连接超时 (ms)"><InputNumber min={1000} style={{ width: '100%' }} /></Form.Item>
              {editing && (
                <Form.Item name="status" label="状态"><Select options={[{ value: 'active', label: 'active' }, { value: 'disabled', label: 'disabled' }]} /></Form.Item>
              )}
            </>
          ),
        }]}
      />
    </>
  )
}
