import { useState } from 'react'
import { Alert, Button, Form, Input, Table, Tag, message } from 'antd'
import FormModal from './FormModal'
import { PlusOutlined } from '@ant-design/icons'
import { errorMessage, mcp } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from './DangerConfirm'
import EmptyState from './EmptyState'
import LoadError from './LoadError'
import EllipsisText from './EllipsisText'
import TableRowActions from './TableRowActions'
import { useConsoleLoad } from '../hooks/useConsoleLoad'

export default function McpUpstreamsPanel({ server, canWrite, onChanged }) {
  const [rows, setRows] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [pending, setPending] = useState(null)
  const [saving, setSaving] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [form] = Form.useForm()
  const { environment } = useConsole()

  const load = () => {
    if (!server) return
    setLoading(true)
    setError('')
    mcp.listServerUpstreams(server.id)
      .then((items) => setRows(items || []))
      .catch((err) => setError(errorMessage(err, '加载 Upstream 失败')))
      .finally(() => setLoading(false))
  }

  useConsoleLoad(() => {
    if (server) load()
  }, [server?.id])

  const onSave = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      await mcp.attachUpstream(server.id, values)
      message.success('已附加 Upstream')
      setOpen(false)
      form.resetFields()
      load()
      onChanged?.()
    } catch (err) {
      message.error(errorMessage(err, '附加 Upstream 失败'))
    } finally {
      setSaving(false)
    }
  }

  const onDelete = async () => {
    setConfirming(true)
    try {
      await mcp.detachUpstream(server.id, pending.id)
      message.success('已移除')
      setPending(null)
      load()
      onChanged?.()
    } catch (err) {
      message.error(errorMessage(err, '移除失败'))
    } finally {
      setConfirming(false)
    }
  }

  return (
    <div>
      {error ? <LoadError message={error} onRetry={load} /> : null}
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="一个 Gateway Server 可以发布多个 Upstream 的 Tools"
        description="附加第二个 Upstream 后，Tool 名称会加上 namespace 前缀。名称冲突会被拒绝。客户端只向 Gateway Server 认证；运行时不会把客户端凭证转发到源 Upstream。"
      />
      {canWrite && (
        <Button
          type="primary"
          icon={<PlusOutlined />}
          style={{ marginBottom: 16 }}
          onClick={() => {
            form.resetFields()
            setOpen(true)
          }}
        >
          附加 Upstream
        </Button>
      )}
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        size="middle"
        locale={{ emptyText: <EmptyState description="还没有附加 Upstream" /> }}
        columns={[
          { title: 'Namespace', dataIndex: 'namespace', render: (value) => <Tag>{value}</Tag> },
          { title: '名称', render: (_, row) => row.upstream?.name || row.upstream_id },
          {
            title: '连接地址',
            render: (_, row) => (
              server.mode === 'rest_adapter'
                ? '平台内置运行时'
                : <EllipsisText value={row.upstream?.url || '-'} maxWidth={280} />
            ),
          },
          {
            title: '角色',
            dataIndex: 'is_primary',
            width: 100,
            render: (value) => value ? <Tag color="blue">主上游</Tag> : <Tag>附加</Tag>,
          },
          {
            title: '操作',
            width: 120,
            render: (_, row) => canWrite && !row.is_primary ? (
              <TableRowActions>
                <Button type="link" danger onClick={() => setPending(row)}>移除</Button>
              </TableRowActions>
            ) : null,
          },
        ]}
      />
      <FormModal
        title="附加 Upstream"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={() => form.submit()}
        confirmLoading={saving}
        destroyOnClose
      >
        <Form form={form} layout="vertical" onFinish={onSave}>
          <Form.Item name="namespace" label="Namespace" rules={[{ required: true, pattern: /^[a-z0-9][a-z0-9-]{0,31}$/, message: 'Namespace 需为小写字母、数字或连字符' }]}>
            <Input placeholder="orders" autoComplete="off" />
          </Form.Item>
          <Form.Item name="name" label="名称"><Input autoComplete="off" /></Form.Item>
          {server?.mode === 'proxy' ? (
            <Form.Item name="url" label="上游 MCP 地址" rules={[{ required: true, message: '请输入上游 URL' }]}>
              <Input placeholder="http://mcp.internal:8081/mcp" autoComplete="off" />
            </Form.Item>
          ) : (
            <Alert type="info" showIcon message="REST 转 MCP 的附加源仍走平台运行时，Tool 需绑定到对应 Upstream。" />
          )}
        </Form>
      </FormModal>
      <DangerConfirm
        open={Boolean(pending)}
        title="移除附加 Upstream"
        environment={environment}
        confirmName={pending?.namespace}
        confirmLoading={confirming}
        description={pending ? `将移除 namespace ${pending.namespace}。请先把 Tools 改绑到其他 Upstream。` : ''}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
