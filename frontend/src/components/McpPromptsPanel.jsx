import { useState } from 'react'
import { Button, Form, Input, Table, message } from 'antd'
import FormDrawer from './FormDrawer'
import { PlusOutlined } from '@ant-design/icons'
import { errorMessage, mcp } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from './DangerConfirm'
import EmptyState from './EmptyState'
import LoadError from './LoadError'
import TableRowActions from './TableRowActions'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { parseJSONField } from '../utils/mcp'
import MotionSwitch from './MotionSwitch'

export default function McpPromptsPanel({ server, canWrite }) {
  const [rows, setRows] = useState([])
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
    mcp.listPrompts(server.id)
      .then((items) => setRows(items || []))
      .catch((err) => setError(errorMessage(err, '加载 Prompts 失败')))
      .finally(() => setLoading(false))
  }

  useConsoleLoad(() => {
    if (server) load()
  }, [server?.id])

  const onSave = async (values) => {
    if (saving) return
    let args
    try {
      args = parseJSONField(values.arguments, [])
      if (!Array.isArray(args)) throw new Error('arguments')
    } catch {
      message.error('参数必须是 JSON 数组')
      return
    }
    setSaving(true)
    try {
      const body = { ...values, arguments: args, enabled: values.enabled !== false }
      if (editing) await mcp.updatePrompt(server.id, editing.id, body)
      else await mcp.createPrompt(server.id, body)
      message.success(editing ? 'Prompt 已更新' : 'Prompt 已创建')
      setOpen(false)
      setEditing(null)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存 Prompt 失败'))
    } finally {
      setSaving(false)
    }
  }

  const onDelete = async () => {
    setConfirming(true)
    try {
      await mcp.removePrompt(server.id, pending.id)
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
            form.setFieldsValue({ arguments: '[]', enabled: true })
            setOpen(true)
          }}
        >
          新建 Prompt
        </Button>
      )}
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        size="middle"
        locale={{ emptyText: <EmptyState description="还没有 Prompt。运行时通过 prompts/list 与 prompts/get 暴露已启用条目。" /> }}
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '描述', dataIndex: 'description' },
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
                    await mcp.updatePrompt(server.id, row.id, { ...row, enabled: checked })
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
                    arguments: JSON.stringify(row.arguments || [], null, 2),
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
        ]}
      />
      <FormDrawer
        title={editing ? '编辑 Prompt' : '新建 Prompt'}
        open={open}
        onClose={() => { setOpen(false); setEditing(null) }}
        onSubmit={() => form.submit()}
        confirmLoading={saving}
        width={560}
      >
        <Form form={form} layout="vertical" onFinish={onSave}>
          <Form.Item name="name" label="名称" rules={[{ required: true, pattern: /^[a-zA-Z0-9_.-]{1,64}$/, message: '名称需匹配 MCP 标识规则' }]}>
            <Input autoComplete="off" />
          </Form.Item>
          <Form.Item name="description" label="描述"><Input.TextArea rows={2} /></Form.Item>
          <Form.Item
            name="arguments"
            label="参数 JSON"
            extra='例如 [{"name":"order_id","required":true}]。模板中使用 {{order_id}}。'
            rules={[{
              validator: (_, value) => {
                try {
                  const parsed = parseJSONField(value, [])
                  if (!Array.isArray(parsed)) return Promise.reject(new Error('请输入 JSON 数组'))
                  return Promise.resolve()
                } catch {
                  return Promise.reject(new Error('请输入合法 JSON'))
                }
              },
            }]}
          >
            <Input.TextArea rows={4} />
          </Form.Item>
          <Form.Item name="template" label="模板" rules={[{ required: true, message: '请输入模板' }]}>
            <Input.TextArea rows={10} />
          </Form.Item>
          <Form.Item name="enabled" label="启用" valuePropName="checked"><MotionSwitch /></Form.Item>
        </Form>
      </FormDrawer>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除 MCP Prompt"
        environment={environment}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description={pending ? `将删除 Prompt ${pending.name}。` : ''}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
