import { useState } from 'react'
import { Alert, Button, Form, Input, Select, Space, Tabs, Tag, Typography, message } from 'antd'
import { errorMessage, mcp } from '../api/client'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { capabilityStatusLabel, modeCapabilities, parseJSONField } from '../utils/mcp'
import DebugResultCard from './DebugResultCard'
import DebugScopeBar, { useDebugScope } from './DebugScopeBar'

const { Paragraph } = Typography

function mcpResultFailed(payload) {
  const result = payload?.result
  if (!result) return false
  if (typeof result === 'string') {
    try {
      return Boolean(JSON.parse(result)?.error)
    } catch {
      return false
    }
  }
  return Boolean(result.error)
}

function mcpResultText(payload) {
  const result = payload?.result
  if (typeof result === 'string') return result
  return JSON.stringify(result, null, 2)
}

export default function McpDebugPanel({ server, capabilities }) {
  const [tools, setTools] = useState([])
  const [listed, setListed] = useState(null)
  const [result, setResult] = useState(null)
  const [running, setRunning] = useState(false)
  const [form] = Form.useForm()
  const caps = modeCapabilities(capabilities, server?.mode)
  const { environment, blockReason, canSend } = useDebugScope(server?.tenant_id, server?.env)

  useConsoleLoad(() => {
    if (!server) return
    setListed(null)
    setResult(null)
    mcp.listTools(server.id).then((rows) => setTools(rows || [])).catch(() => setTools([]))
  }, [server?.id])

  const runList = async () => {
    if (!canSend || running) return
    setRunning(true)
    try {
      const data = await mcp.test(server.id, { method: 'tools/list', environment })
      setListed(data)
      message.success(`tools/list 完成，耗时 ${data.latency_ms} ms`)
    } catch (err) {
      message.error(errorMessage(err, '调试失败'))
    } finally {
      setRunning(false)
    }
  }

  const runCall = async (values) => {
    if (!canSend || running) return
    let args = {}
    try {
      args = parseJSONField(values.arguments, {})
    } catch {
      message.error('参数不是合法 JSON')
      return
    }
    setRunning(true)
    try {
      const data = await mcp.test(server.id, {
        method: 'tools/call',
        name: values.name,
        arguments: args,
        api_key: values.api_key,
        environment,
      })
      setResult(data)
      message.success(`tools/call 完成，耗时 ${data.latency_ms} ms`)
    } catch (err) {
      message.error(errorMessage(err, '调用失败'))
    } finally {
      setRunning(false)
    }
  }

  return (
    <div>
      <DebugScopeBar resourceTenant={server?.tenant_id} resourceEnv={server?.env} kind="mcp" />
      {caps && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          message="在线调试只覆盖平台运行时已实现的 tools/list 与 tools/call"
          description={`initialize：${capabilityStatusLabel(caps.initialize?.status)}；resources：${capabilityStatusLabel(caps.resources?.status)}；prompts：${capabilityStatusLabel(caps.prompts?.status)}。GET SSE：${capabilityStatusLabel(caps.sse?.status)}。`}
        />
      )}
      <Tabs
        items={[
          {
            key: 'list',
            label: 'tools/list',
            children: (
              <Space direction="vertical" style={{ width: '100%' }}>
                <Button type="primary" loading={running} disabled={!canSend} onClick={runList}>运行 tools/list</Button>
                {listed && (
                  <DebugResultCard
                    title="tools/list 结果"
                    endpoint="tools/list"
                    status={mcpResultFailed(listed) ? 'failed' : 'succeeded'}
                    latencyMs={listed.latency_ms}
                    items={[
                      { label: '方法', value: <Tag>tools/list</Tag> },
                      { label: 'Request ID', value: listed.request_id || '-' },
                      ...(mcpResultFailed(listed) ? [{ label: '失败原因', value: listed.result?.error?.message || listed.result?.error || '调用失败' }] : []),
                    ]}
                    sections={[{
                      title: '响应体',
                      copyText: mcpResultText(listed),
                      content: <pre className="debug-pre">{mcpResultText(listed)}</pre>,
                    }]}
                  />
                )}
              </Space>
            ),
          },
          {
            key: 'call',
            label: 'tools/call',
            children: (
              <Form form={form} layout="vertical" onFinish={runCall} initialValues={{ arguments: '{\n  \n}' }} disabled={!canSend}>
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
                <Button type="primary" htmlType="submit" loading={running} disabled={!canSend || running}>执行 tools/call</Button>
                {result && (
                  <DebugResultCard
                    title="tools/call 结果"
                    endpoint={form.getFieldValue('name') ? `tools/call · ${form.getFieldValue('name')}` : 'tools/call'}
                    status={mcpResultFailed(result) ? 'failed' : 'succeeded'}
                    latencyMs={result.latency_ms}
                    items={[
                      { label: '方法', value: <Tag>tools/call</Tag> },
                      { label: 'Request ID', value: result.request_id || '-' },
                      ...(mcpResultFailed(result) ? [{ label: '失败原因', value: result.result?.error?.message || result.result?.error || '调用失败' }] : []),
                    ]}
                    sections={[{
                      title: '响应体',
                      copyText: mcpResultText(result),
                      content: <pre className="debug-pre">{mcpResultText(result)}</pre>,
                    }]}
                  />
                )}
              </Form>
            ),
          },
        ]}
      />
      {blockReason ? <Paragraph type="secondary" style={{ marginTop: 12 }}>{blockReason}</Paragraph> : null}
    </div>
  )
}
