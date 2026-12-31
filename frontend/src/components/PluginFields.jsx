import { Form, Input, InputNumber, Select } from 'antd'
import FormGrid from './FormGrid'
import { linesOf, parseObject } from '../utils/format'
import MotionSwitch from './MotionSwitch'

export const PLUGIN_OPTIONS = [
  { value: 'rate-limiting', label: 'rate-limiting 限流' },
  { value: 'key-auth', label: 'key-auth 密钥认证' },
  { value: 'jwt', label: 'jwt' },
  { value: 'cors', label: 'cors' },
  { value: 'ip-restriction', label: 'ip-restriction' },
  { value: 'request-transformer', label: 'request-transformer' },
]

function validateJSON(_, value) {
  if (!value || !String(value).trim()) return Promise.resolve()
  try {
    const parsed = JSON.parse(value)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return Promise.reject(new Error('配置必须是 JSON 对象'))
    }
    return Promise.resolve()
  } catch (err) {
    return Promise.reject(new Error(`JSON 无效: ${err.message}`))
  }
}

function listValue(value) {
  if (Array.isArray(value)) return value.join('\n')
  return value || ''
}

export function valuesFromPlugin(plugin) {
  const config = parseObject(plugin?.config)
  const base = {
    name: plugin?.name,
    plugin_name: plugin?.plugin_name,
    enabled: plugin?.enabled !== false,
    target: plugin?.consumer_id ? 'consumer' : (plugin?.route_id ? 'route' : (plugin?.service_id ? 'service' : 'global')),
    service_id: plugin?.service_id || undefined,
    route_id: plugin?.route_id || undefined,
    consumer_id: plugin?.consumer_id || undefined,
    environment: plugin?.environment,
    advanced: !PLUGIN_OPTIONS.some((item) => item.value === plugin?.plugin_name),
    config_text: JSON.stringify(config, null, 2),
    policy: config.policy || 'local',
    limit_by: config.limit_by || 'consumer',
    second: config.second,
    minute: config.minute,
    hour: config.hour,
    key_names: Array.isArray(config.key_names) ? config.key_names.join(',') : 'apikey',
    hide_credentials: Boolean(config.hide_credentials),
    key_claim_name: config.key_claim_name || 'iss',
    secret_is_base64: Boolean(config.secret_is_base64),
    claims_to_verify: config.claims_to_verify || [],
    origins: listValue(config.origins),
    cors_methods: config.methods || [],
    cors_headers: listValue(config.headers),
    credentials: Boolean(config.credentials),
    max_age: config.max_age,
    allow: listValue(config.allow),
    deny: listValue(config.deny),
    add_headers: listValue(config.add?.headers),
    remove_headers: listValue(config.remove?.headers),
  }
  return base
}

function compact(config) {
  const next = {}
  Object.entries(config).forEach(([key, value]) => {
    if (value === undefined || value === null || value === '') return
    if (Array.isArray(value) && value.length === 0) return
    next[key] = value
  })
  return next
}

export function configFromValues(values) {
  if (values.advanced) {
    const parsed = JSON.parse(values.config_text || '{}')
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      throw new Error('配置必须是 JSON 对象')
    }
    return parsed
  }
  switch (values.plugin_name) {
    case 'rate-limiting':
      return compact({
        second: values.second, minute: values.minute, hour: values.hour,
        policy: values.policy || 'local', limit_by: values.limit_by || 'consumer',
      })
    case 'key-auth':
      return compact({
        key_names: String(values.key_names || 'apikey').split(',').map((item) => item.trim()).filter(Boolean),
        hide_credentials: Boolean(values.hide_credentials),
      })
    case 'jwt':
      return compact({
        key_claim_name: values.key_claim_name || 'iss',
        secret_is_base64: Boolean(values.secret_is_base64),
        claims_to_verify: values.claims_to_verify || [],
      })
    case 'cors':
      return compact({
        origins: linesOf(String(values.origins || '').replace(/,/g, '\n')),
        methods: values.cors_methods || [],
        headers: linesOf(String(values.cors_headers || '').replace(/,/g, '\n')),
        credentials: Boolean(values.credentials),
        max_age: values.max_age,
      })
    case 'ip-restriction':
      return compact({ allow: linesOf(values.allow), deny: linesOf(values.deny) })
    case 'request-transformer':
      return compact({
        add: { headers: linesOf(values.add_headers) },
        remove: { headers: linesOf(values.remove_headers) },
      })
    default:
      return {}
  }
}

function StructuredFields({ pluginName }) {
  if (pluginName === 'rate-limiting') {
    return (
      <>
        <FormGrid>
          <Form.Item name="second" label="每秒"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="minute" label="每分钟"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
        </FormGrid>
        <FormGrid>
          <Form.Item name="hour" label="每小时"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="policy" label="策略"><Select options={['local', 'cluster', 'redis'].map((item) => ({ value: item, label: item }))} /></Form.Item>
        </FormGrid>
        <Form.Item name="limit_by" label="限流维度"><Select options={['consumer', 'ip', 'credential'].map((item) => ({ value: item, label: item }))} /></Form.Item>
      </>
    )
  }
  if (pluginName === 'key-auth') {
    return (
      <FormGrid>
        <Form.Item name="key_names" label="密钥头，逗号分隔"><Input /></Form.Item>
        <Form.Item name="hide_credentials" label="隐藏凭证" valuePropName="checked"><MotionSwitch /></Form.Item>
      </FormGrid>
    )
  }
  if (pluginName === 'jwt') {
    return (
      <>
        <FormGrid>
          <Form.Item name="key_claim_name" label="Key Claim"><Input /></Form.Item>
          <Form.Item name="secret_is_base64" label="Secret 为 Base64" valuePropName="checked"><MotionSwitch /></Form.Item>
        </FormGrid>
        <Form.Item name="claims_to_verify" label="校验声明">
          <Select mode="multiple" options={['exp', 'nbf'].map((item) => ({ value: item, label: item }))} />
        </Form.Item>
      </>
    )
  }
  if (pluginName === 'cors') {
    return (
      <>
        <Form.Item name="origins" label="Origins，每行一个"><Input.TextArea rows={3} /></Form.Item>
        <Form.Item name="cors_methods" label="Methods">
          <Select mode="multiple" options={['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS'].map((item) => ({ value: item, label: item }))} />
        </Form.Item>
        <Form.Item name="cors_headers" label="Headers，每行一个"><Input.TextArea rows={3} /></Form.Item>
        <FormGrid>
          <Form.Item name="credentials" label="允许凭证" valuePropName="checked"><MotionSwitch /></Form.Item>
          <Form.Item name="max_age" label="Max Age"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
        </FormGrid>
      </>
    )
  }
  if (pluginName === 'ip-restriction') {
    return (
      <>
        <Form.Item name="allow" label="允许，每行一个"><Input.TextArea rows={3} /></Form.Item>
        <Form.Item name="deny" label="拒绝，每行一个"><Input.TextArea rows={3} /></Form.Item>
      </>
    )
  }
  if (pluginName === 'request-transformer') {
    return (
      <>
        <Form.Item name="add_headers" label="添加 Header，每行 Key:Value"><Input.TextArea rows={3} placeholder="X-Tenant:demo" /></Form.Item>
        <Form.Item name="remove_headers" label="删除 Header，每行一个"><Input.TextArea rows={3} /></Form.Item>
      </>
    )
  }
  return null
}

export default function PluginFields() {
  const form = Form.useFormInstance()
  const advanced = Form.useWatch('advanced', form)
  const pluginName = Form.useWatch('plugin_name', form)
  return (
    <>
      <FormGrid>
        <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
        <Form.Item name="plugin_name" label="插件" rules={[{ required: true }]}>
          <Select showSearch optionFilterProp="label" options={PLUGIN_OPTIONS} />
        </Form.Item>
      </FormGrid>
      <FormGrid>
        <Form.Item name="enabled" label="启用" valuePropName="checked"><MotionSwitch /></Form.Item>
        <Form.Item name="advanced" label="高级 JSON 模式" valuePropName="checked"><MotionSwitch /></Form.Item>
      </FormGrid>
      {advanced ? (
        <Form.Item name="config_text" label="配置 JSON" validateTrigger="onBlur" rules={[{ validator: validateJSON }]}>
          <Input.TextArea rows={8} spellCheck={false} />
        </Form.Item>
      ) : (
        <StructuredFields pluginName={pluginName} />
      )}
    </>
  )
}
