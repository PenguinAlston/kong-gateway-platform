import { useState } from 'react'
import { Button, Form, Input, InputNumber, Select, Table, Tag, message } from 'antd'
import FormDrawer from './FormDrawer'
import FormGrid from './FormGrid'
import { PlusOutlined } from '@ant-design/icons'
import { errorMessage, mcp } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from './DangerConfirm'
import EmptyState from './EmptyState'
import LoadError from './LoadError'
import EllipsisText from './EllipsisText'
import TableRowActions from './TableRowActions'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { parseList } from '../utils/format'
import { METHOD_OPTIONS, parseJSONField } from '../utils/mcp'
import MotionSwitch from './MotionSwitch'

export default function McpToolsPanel({ server, canWrite, services: svcList, routes: routeList }) {
  const aggregated = Boolean(server?.aggregated || (server?.upstreams || []).length > 1)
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
      const body = { ...values, source_name: values.name, input_schema: inputSchema, param_mapping: paramMapping, enabled: values.enabled !== false }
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
    <div>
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
          aggregated ? { title: '来源', dataIndex: 'upstream_id', render: (value) => (server.upstreams || []).find((item) => item.upstream_id === value)?.namespace || value || '-' } : null,
          { title: '方法', dataIndex: 'http_method', width: 90, render: (value) => <Tag>{value}</Tag> },
          { title: '路径', dataIndex: 'path_template', render: (value) => <EllipsisText value={value} maxWidth={220} /> },
          {
            title: '启用',
            dataIndex: 'enabled',
            width: 80,
            render: (value, row) => (
              <MotionSwitch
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
                    name: row.source_name || row.name,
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
        ].filter(Boolean)}
      />
      <FormDrawer
        title={editing ? '编辑 Tool' : '新建 Tool'}
        open={open}
        onClose={() => { setOpen(false); setEditing(null) }}
        onSubmit={() => form.submit()}
        confirmLoading={saving}
        size="wide"
      >
        <Form form={form} layout="vertical" onFinish={onSave}>
          <FormGrid>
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
          </FormGrid>
          {aggregated ? (
            <Form.Item name="upstream_id" label="来源 Upstream" rules={[{ required: true, message: '请选择来源 Upstream' }]}>
              <Select
                options={(server.upstreams || []).map((item) => ({
                  value: item.upstream_id,
                  label: `${item.namespace} (${item.upstream?.name || item.upstream_id})`,
                }))}
              />
            </Form.Item>
          ) : null}
          <Form.Item
            name="name"
            label="Tool 名称"
            extra={aggregated ? '保存后会加上所选 Upstream 的 namespace 前缀。' : undefined}
            rules={[{ required: true, pattern: /^[a-zA-Z0-9_.-]{1,64}$/, message: '名称需匹配 MCP 标识规则' }]}
          >
            <Input autoComplete="off" />
          </Form.Item>
          <Form.Item name="description" label="描述"><Input.TextArea rows={2} /></Form.Item>
          <FormGrid>
            <Form.Item name="http_method" label="HTTP 方法"><Select options={METHOD_OPTIONS} /></Form.Item>
            <Form.Item name="path_template" label="路径模板" rules={[{ required: true, message: '请输入路径模板' }]}>
              <Input placeholder="/api/v1/orders/{order_id}" autoComplete="off" />
            </Form.Item>
          </FormGrid>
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
          <FormGrid>
            <Form.Item name="timeout_ms" label="超时 (ms)"><InputNumber min={1000} max={120000} style={{ width: '100%' }} /></Form.Item>
            <Form.Item name="enabled" label="启用" valuePropName="checked"><MotionSwitch /></Form.Item>
          </FormGrid>
        </Form>
      </FormDrawer>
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
    </div>
  )
}
