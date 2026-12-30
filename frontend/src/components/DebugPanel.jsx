import { useState } from 'react'
import { Button, Form, Input, Select, Space, Tag, Typography, message } from 'antd'
import { debugApi, errorMessage } from '../api/client'
import CopyButton from './CopyButton'
import DebugResultCard from './DebugResultCard'
import DebugScopeBar, { useDebugScope } from './DebugScopeBar'
import EllipsisText from './EllipsisText'

const { Paragraph } = Typography

function headerMap(text) {
  const headers = {}
  String(text || '').split('\n').forEach((line) => {
    const index = line.indexOf(':')
    if (index <= 0) return
    const key = line.slice(0, index).trim()
    const value = line.slice(index + 1).trim()
    if (key) headers[key] = value
  })
  return headers
}

function shellQuote(value) {
  return `'${String(value).replace(/'/g, `'\\''`)}'`
}

export function buildCurl(values, url) {
  const parts = [`curl -X ${values.method || 'GET'}`]
  if (values.api_key) parts.push(`-H ${shellQuote(`apikey: ${values.api_key}`)}`)
  Object.entries(headerMap(values.headers)).forEach(([key, value]) => {
    parts.push(`-H ${shellQuote(`${key}: ${value}`)}`)
  })
  if (values.body) parts.push(`--data ${shellQuote(values.body)}`)
  parts.push(shellQuote(url || values.path || '/'))
  return parts.join(' \\\n  ')
}

export default function DebugPanel({ defaultPath = '/', resourceTenant, resourceEnv }) {
  const [form] = Form.useForm()
  const [result, setResult] = useState(null)
  const [loading, setLoading] = useState(false)
  const [curl, setCurl] = useState('')
  const [error, setError] = useState('')
  const { environment, blockReason, canSend } = useDebugScope(resourceTenant, resourceEnv)

  const onSend = async (values) => {
    if (loading || !canSend) return
    setLoading(true)
    setError('')
    try {
      const response = await debugApi.send({
        method: values.method,
        path: values.path,
        query: values.query,
        headers: headerMap(values.headers),
        api_key: values.api_key,
        body: values.body,
        environment,
      })
      setResult(response)
      setCurl(buildCurl(values, response.url))
    } catch (err) {
      const text = errorMessage(err, '调试请求失败')
      setError(text)
      message.error(text)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div>
      <DebugScopeBar resourceTenant={resourceTenant} resourceEnv={resourceEnv} kind="api" />
      <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onSend} initialValues={{ method: 'GET', path: defaultPath }} disabled={!canSend}>
        <Space align="start" wrap>
          <Form.Item name="method" label="方法">
            <Select style={{ width: 120 }} options={['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((item) => ({ value: item, label: item }))} />
          </Form.Item>
          <Form.Item name="path" label="路径" rules={[{ required: true, message: '请输入路径' }]} style={{ minWidth: 280 }}>
            <Input placeholder="/api/users" />
          </Form.Item>
        </Space>
        <Form.Item name="query" label="Query"><Input placeholder="limit=10" /></Form.Item>
        <Form.Item name="api_key" label="API Key"><Input.Password placeholder="可选，将作为 apikey 头发送" autoComplete="off" /></Form.Item>
        <Form.Item name="headers" label="请求头，每行 Key: Value"><Input.TextArea rows={3} placeholder="X-Request-ID: demo" /></Form.Item>
        <Form.Item name="body" label="请求体"><Input.TextArea rows={4} /></Form.Item>
        <Button type="primary" htmlType="submit" loading={loading} disabled={!canSend || loading}>发送请求</Button>
      </Form>
      {blockReason ? <Paragraph type="secondary" style={{ marginTop: 12 }}>{blockReason}</Paragraph> : null}
      {error ? <Paragraph type="danger" style={{ marginTop: 12 }}>{error}。可修改参数后重试。</Paragraph> : null}
      {result && (
        <DebugResultCard
          title="调试结果"
          endpoint={result.matched_route?.name || result.url || '调试请求'}
          status={result.status_code < 400 ? 'succeeded' : 'failed'}
          latencyMs={result.latency_ms}
          extra={curl ? <CopyButton text={curl}>复制 curl 命令</CopyButton> : null}
          items={[
            { label: '状态码', value: <Tag color={result.status_code < 400 ? 'green' : 'red'}>{result.status_code}</Tag> },
            { label: 'Request ID', value: result.request_id ? <EllipsisText value={result.request_id} maxWidth={220} code /> : '-' },
            { label: '匹配路由', value: result.matched_route ? `${result.matched_route.name} ${(result.matched_route.paths || []).join(', ')}` : '未匹配' },
            { label: 'URL', value: <EllipsisText value={result.url} maxWidth={280} code /> },
            ...(result.status_code >= 400 ? [{ label: '失败原因', value: `请求失败，状态码 ${result.status_code}` }] : []),
          ]}
          sections={[
            {
              title: '响应头',
              copyText: Object.entries(result.headers || {}).map(([key, value]) => `${key}: ${(value || []).join(', ')}`).join('\n'),
              content: <pre className="debug-pre">{Object.entries(result.headers || {}).map(([key, value]) => `${key}: ${(value || []).join(', ')}`).join('\n')}</pre>,
            },
            {
              title: `响应体${result.truncated ? '（已截断）' : ''}`,
              copyText: result.body_preview || '',
              content: <pre className="debug-pre">{result.body_preview}</pre>,
            },
            ...(curl ? [{ title: 'curl', copyText: curl, content: <pre className="debug-pre">{curl}</pre> }] : []),
          ]}
        />
      )}
    </div>
  )
}
