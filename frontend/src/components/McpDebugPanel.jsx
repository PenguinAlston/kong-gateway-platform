import { useState } from 'react'
import { Alert, Button, Form, Input, Select, Space, Tabs, Typography, message } from 'antd'
import { errorMessage, mcp } from '../api/client'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { capabilityStatusLabel, modeCapabilities, parseJSONField } from '../utils/mcp'

const { Text } = Typography

export default function McpDebugPanel({ server, capabilities }) {
  const [tools, setTools] = useState([])
  const [listed, setListed] = useState(null)
  const [result, setResult] = useState(null)
  const [running, setRunning] = useState(false)
  const [form] = Form.useForm()
  const caps = modeCapabilities(capabilities, server?.mode)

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
    <div>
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
    </div>
  )
}
