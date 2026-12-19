import { useState } from 'react'
import { Button, Card, Descriptions, Form, Input, Select, Space, Tag, Typography, message } from 'antd'
import { debugApi, errorMessage } from '../api/client'
import CopyButton from './CopyButton'
import EllipsisText from './EllipsisText'

const { Paragraph, Text } = Typography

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

export default function DebugPanel({ defaultPath = '/' }) {
  const [form] = Form.useForm()
  const [result, setResult] = useState(null)
  const [loading, setLoading] = useState(false)
  const [curl, setCurl] = useState('')
  const [error, setError] = useState('')

  const onSend = async (values) => {
    if (loading) return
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
      <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onSend} initialValues={{ method: 'GET', path: defaultPath }}>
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
        <Button type="primary" htmlType="submit" loading={loading}>发送请求</Button>
      </Form>
      {error ? <Paragraph type="danger" style={{ marginTop: 12 }}>{error}。可修改参数后重试。</Paragraph> : null}
      {result && (
        <Card style={{ marginTop: 16 }} title="响应" extra={curl ? <CopyButton text={curl}>复制 curl 命令</CopyButton> : null}>
          <Descriptions size="small" column={2}>
            <Descriptions.Item label="状态"><Tag color={result.status_code < 400 ? 'green' : 'red'}>{result.status_code}</Tag></Descriptions.Item>
            <Descriptions.Item label="耗时"><span className="tabular-nums">{result.latency_ms} ms</span></Descriptions.Item>
            <Descriptions.Item label="匹配路由">{result.matched_route ? `${result.matched_route.name} ${(result.matched_route.paths || []).join(', ')}` : '未匹配'}</Descriptions.Item>
            <Descriptions.Item label="URL"><EllipsisText value={result.url} maxWidth={280} code /></Descriptions.Item>
          </Descriptions>
          <Paragraph style={{ marginTop: 12 }} strong>响应头</Paragraph>
          <pre className="debug-pre">{Object.entries(result.headers || {}).map(([key, value]) => `${key}: ${(value || []).join(', ')}`).join('\n')}</pre>
          <Paragraph strong>响应体{result.truncated ? '（已截断）' : ''}</Paragraph>
          <pre className="debug-pre">{result.body_preview}</pre>
          {curl && <pre className="debug-pre">{curl}</pre>}
        </Card>
      )}
    </div>
  )
}
