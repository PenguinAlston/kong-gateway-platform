import { useMemo, useState } from 'react'
import { Alert, Button, Checkbox, Form, Input, Select, Table, Tag, Typography, message } from 'antd'
import FormGrid from '../components/FormGrid'
import FormModal from '../components/FormModal'
import { PlusOutlined } from '@ant-design/icons'
import { apps, errorMessage, mcp, mcpConsumers } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import TableRowActions from '../components/TableRowActions'
import CopyButton from '../components/CopyButton'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'
import { isLoadFailedEmpty } from '../utils/listState'

const { Paragraph } = Typography

export default function McpConsumersPage() {
  const [list, setList] = useState([])
  const [appList, setAppList] = useState([])
  const [servers, setServers] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [confirming, setConfirming] = useState(false)
  const [saving, setSaving] = useState(false)
  const [issuing, setIssuing] = useState(null)
  const [issued, setIssued] = useState(null)
  const [grantTarget, setGrantTarget] = useState(null)
  const [grantServerId, setGrantServerId] = useState('')
  const [grantTools, setGrantTools] = useState([])
  const [grantSelected, setGrantSelected] = useState([])
  const [grantSaving, setGrantSaving] = useState(false)
  const [query, setQuery] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const [issueForm] = Form.useForm()
  const { canWrite, environment } = useConsole()
  const debouncedQuery = useDebouncedValue(query)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([mcpConsumers.list(), apps.list(), mcp.list(environment || undefined)])
      .then(([rows, appRows, serverRows]) => {
        if (!isCancelled()) {
          setList(rows || [])
          setAppList(appRows || [])
          setServers(serverRows || [])
        }
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [reloadKey, environment])

  const filtered = useMemo(
    () => list.filter((row) => matchesQuery([row.name, row.slug, row.app_name, row.kong_username, row.status, row.id], debouncedQuery)),
    [list, debouncedQuery],
  )
  const hideTable = isLoadFailedEmpty(error, list)

  const closeModal = () => {
    confirmDiscard(form, () => {
      setOpen(false)
      setEditing(null)
      form.resetFields()
    })
  }

  const onSave = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      if (editing) await mcpConsumers.update(editing.id, values)
      else await mcpConsumers.create(values)
      message.success(editing ? '已更新 MCP Consumer' : '已创建 MCP Consumer')
      setOpen(false)
      setEditing(null)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存失败'))
    } finally {
      setSaving(false)
    }
  }

  const onDelete = async () => {
    setConfirming(true)
    try {
      await mcpConsumers.remove(pending.id)
      message.success('已删除 MCP Consumer')
      setPending(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    } finally {
      setConfirming(false)
    }
  }

  const onIssue = async (values) => {
    if (!issuing) return
    try {
      const res = await mcpConsumers.issueCredential(issuing.id, values)
      setIssued(res)
      message.success('签发成功')
      issueForm.resetFields()
    } catch (err) {
      message.error(errorMessage(err, '签发失败'))
    }
  }

  const openGrants = async (row) => {
    setGrantTarget(row)
    const first = servers.find((item) => item.mode === 'rest_adapter') || servers[0]
    const serverId = first?.id || ''
    setGrantServerId(serverId)
    await loadGrantTools(row.id, serverId)
  }

  const loadGrantTools = async (consumerId, serverId) => {
    if (!serverId) {
      setGrantTools([])
      setGrantSelected([])
      return
    }
    try {
      const [tools, grants] = await Promise.all([
        mcp.listTools(serverId),
        mcpConsumers.grants(consumerId, serverId),
      ])
      setGrantTools(tools || [])
      setGrantSelected((grants || []).map((item) => item.tool_id))
    } catch (err) {
      message.error(errorMessage(err, '加载授权失败'))
    }
  }

  const onSaveGrants = async () => {
    if (!grantTarget || !grantServerId || grantSaving) return
    setGrantSaving(true)
    try {
      await mcpConsumers.replaceGrants(grantTarget.id, { server_id: grantServerId, tool_ids: grantSelected })
      message.success('已更新 Tool 授权')
      setGrantTarget(null)
    } catch (err) {
      message.error(errorMessage(err, '保存授权失败'))
    } finally {
      setGrantSaving(false)
    }
  }

  const openCreate = () => {
    setEditing(null)
    form.resetFields()
    setOpen(true)
  }

  return (
    <div>
      <PageHeader
        title="MCP Consumer"
        description="MCP 客户端是带凭证的具名身份。创建时绑定或自动生成应用，密钥和 JWT 仍走现有签发流程。"
      />
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="凭证复用应用签发"
        description="每个 MCP Consumer 绑定一个应用。签发 API key 或 JWT 后，把客户端配置中的占位符换成该凭证。Tool 授权按 Consumer 限制可调用的工具子集。"
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        {canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新建 MCP Consumer</Button>}
        <ListSearch value={query} onChange={setQuery} placeholder="搜索名称、标识或 Consumer" />
      </div>
      {hideTable ? null : (
      <Table
        rowKey="id"
        loading={loading}
        dataSource={filtered}
        size="middle"
        scroll={{ x: 1080 }}
        locale={{
          emptyText: (
            <EmptyState
              filtered={Boolean(debouncedQuery)}
              onReset={() => setQuery('')}
              onCreate={canWrite ? openCreate : undefined}
              createLabel="新建 MCP Consumer"
              description={debouncedQuery ? undefined : '还没有 MCP Consumer'}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
          { title: '标识', dataIndex: 'slug', render: (value) => <EllipsisText value={value} maxWidth={140} code /> },
          { title: '应用', dataIndex: 'app_name', render: (value) => <EllipsisText value={value || '-'} maxWidth={160} /> },
          { title: 'Kong Consumer', dataIndex: 'kong_username', render: (value) => <EllipsisText value={value || '-'} maxWidth={220} code /> },
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <Tag color={value === 'active' ? 'green' : 'default'}>{value}</Tag> },
          {
            title: '操作',
            width: 260,
            render: (_, row) => (
              <TableRowActions>
                {canWrite ? <Button type="link" onClick={() => { setEditing(row); form.setFieldsValue(row); setOpen(true) }}>编辑</Button> : null}
                {canWrite ? <Button type="link" onClick={() => { setIssuing(row); setIssued(null); issueForm.resetFields() }}>签发凭证</Button> : null}
                <Button type="link" onClick={() => openGrants(row)}>Tool 授权</Button>
                {canWrite ? <Button type="link" danger className="danger-action" onClick={() => setPending(row)}>删除</Button> : null}
              </TableRowActions>
            ),
          },
        ]}
      />
      )}
      <FormModal
        title={editing ? '编辑 MCP Consumer' : '新建 MCP Consumer'}
        open={open}
        destroyOnClose
        confirmLoading={saving}
        onCancel={closeModal}
        onOk={() => form.submit()}
      >
        <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onSave} initialValues={{ status: 'active' }}>
          <FormGrid>
            <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]}><Input /></Form.Item>
            <Form.Item name="slug" label="标识" extra={editing ? '创建后不能修改标识' : '留空则按名称生成'}>
              <Input disabled={Boolean(editing)} />
            </Form.Item>
          </FormGrid>
          {!editing ? (
            <Form.Item name="app_id" label="绑定应用" extra="留空则自动创建 mcp-{slug} 应用，凭证签发给该应用">
              <Select
                allowClear
                options={appList.filter((item) => item.status === 'active').map((item) => ({ value: item.id, label: `${item.name} (${item.slug})` }))}
              />
            </Form.Item>
          ) : null}
          <Form.Item name="description" label="说明"><Input.TextArea rows={3} /></Form.Item>
          {editing ? (
            <Form.Item name="status" label="状态">
              <Select options={[{ value: 'active', label: 'active' }, { value: 'disabled', label: 'disabled' }]} />
            </Form.Item>
          ) : null}
        </Form>
      </FormModal>
      <FormModal
        title={issuing ? `为 ${issuing.name} 签发凭证` : '签发凭证'}
        open={Boolean(issuing)}
        destroyOnClose
        footer={null}
        onCancel={() => { setIssuing(null); setIssued(null) }}
      >
        <Paragraph type="secondary">凭证签发给该 MCP Consumer 绑定的应用，复用现有 API key / JWT 流程。</Paragraph>
        <Form form={issueForm} layout="vertical" onFinish={onIssue} initialValues={{ type: 'api_key' }}>
          <Form.Item name="name" label="凭证名称" rules={[{ required: true, message: '请输入凭证名称' }]}><Input /></Form.Item>
          <Form.Item name="type" label="类型">
            <Select options={[{ value: 'api_key', label: 'API key' }, { value: 'jwt', label: 'JWT' }]} />
          </Form.Item>
          <Button type="primary" htmlType="submit">签发</Button>
        </Form>
        {issued ? (
          <Alert
            style={{ marginTop: 16 }}
            type="success"
            showIcon
            message="请立即复制密钥，关闭后无法再次查看"
            description={(
              <div>
                <Paragraph copyable={{ text: issued.secret }}>{issued.secret}</Paragraph>
                {issued.key ? <Paragraph>JWT key：{issued.key}</Paragraph> : null}
                <CopyButton text={issued.secret}>复制密钥</CopyButton>
              </div>
            )}
          />
        ) : null}
      </FormModal>
      <FormModal
        title={grantTarget ? `${grantTarget.name} 的 Tool 授权` : 'Tool 授权'}
        open={Boolean(grantTarget)}
        confirmLoading={grantSaving}
        onCancel={() => setGrantTarget(null)}
        onOk={canWrite ? onSaveGrants : () => setGrantTarget(null)}
        okText={canWrite ? '保存授权' : '关闭'}
      >
        <Paragraph type="secondary">默认允许：未配置授权时该 Consumer 可调用全部 Tools；一旦勾选，则只允许所选子集。默认拒绝模式下，未勾选的 Tool 全部拒绝。</Paragraph>
        <Select
          style={{ width: '100%', marginBottom: 12 }}
          value={grantServerId || undefined}
          placeholder="选择 MCP Server"
          options={servers.map((item) => ({ value: item.id, label: `${item.name} (${item.mode})` }))}
          onChange={async (value) => {
            setGrantServerId(value)
            if (grantTarget) await loadGrantTools(grantTarget.id, value)
          }}
        />
        <Checkbox.Group
          style={{ display: 'flex', flexDirection: 'column', gap: 8 }}
          value={grantSelected}
          disabled={!canWrite}
          options={grantTools.map((tool) => ({ value: tool.id, label: tool.name }))}
          onChange={setGrantSelected}
        />
      </FormModal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除 MCP Consumer"
        environment={environment}
        confirmName={pending?.name}
        confirmLoading={confirming}
        okText="确认删除"
        description="删除 MCP Consumer 会同时去掉它的 Tool 授权。绑定的应用和已签发凭证会保留。"
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
