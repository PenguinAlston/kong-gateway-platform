import { useState } from 'react'
import { Button, Card, Descriptions, Form, Input, Select, Space, Tag, Typography, message } from 'antd'
import { CopyOutlined } from '@ant-design/icons'
import { debugApi, errorMessage } from '../api/client'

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

  const onSend = async (values) => {
    setLoading(true)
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
      message.error(errorMessage(err, '调试请求失败'))
    } finally {
      setLoading(false)
    }
  }

  const onCopy = async () => {
    try {
      await navigator.clipboard.writeText(curl)
      message.success('已复制 curl 命令')
    } catch (err) {
      message.error('复制失败')
    }
  }

  return (
    <div>
      <Form form={form} layout="vertical" onFinish={onSend} initialValues={{ method: 'GET', path: defaultPath }}>
        <Space align="start">
          <Form.Item name="method" label="方法">
            <Select style={{ width: 120 }} options={['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((item) => ({ value: item, label: item }))} />
          </Form.Item>
          <Form.Item name="path" label="路径" rules={[{ required: true }]} style={{ minWidth: 280 }}>
            <Input placeholder="/api/users" />
          </Form.Item>
        </Space>
        <Form.Item name="query" label="Query"><Input placeholder="limit=10" /></Form.Item>
        <Form.Item name="api_key" label="API Key"><Input.Password placeholder="可选，将作为 apikey 头发送" /></Form.Item>
        <Form.Item name="headers" label="请求头，每行 Key: Value"><Input.TextArea rows={3} placeholder="X-Request-ID: demo" /></Form.Item>
        <Form.Item name="body" label="请求体"><Input.TextArea rows={4} /></Form.Item>
        <Button type="primary" htmlType="submit" loading={loading}>发送请求</Button>
      </Form>
      {result && (
        <Card style={{ marginTop: 16 }} title="响应" extra={<Button icon={<CopyOutlined />} onClick={onCopy}>复制 curl 命令</Button>}>
          <Descriptions size="small" column={2}>
            <Descriptions.Item label="状态"><Tag color={result.status_code < 400 ? 'green' : 'red'}>{result.status_code}</Tag></Descriptions.Item>
            <Descriptions.Item label="耗时">{result.latency_ms} ms</Descriptions.Item>
            <Descriptions.Item label="匹配路由">{result.matched_route ? `${result.matched_route.name} ${ (result.matched_route.paths || []).join(', ') }` : '未匹配'}</Descriptions.Item>
            <Descriptions.Item label="URL"><Text code>{result.url}</Text></Descriptions.Item>
          </Descriptions>
          <Paragraph style={{ marginTop: 12 }} strong>响应头</Paragraph>
          <pre style={{ whiteSpace: 'pre-wrap' }}>{Object.entries(result.headers || {}).map(([key, value]) => `${key}: ${(value || []).join(', ')}`).join('\n')}</pre>
          <Paragraph strong>响应体{result.truncated ? '（已截断）' : ''}</Paragraph>
          <pre style={{ whiteSpace: 'pre-wrap' }}>{result.body_preview}</pre>
          {curl && <pre style={{ whiteSpace: 'pre-wrap' }}>{curl}</pre>}
        </Card>
      )}
    </div>
  )
}
