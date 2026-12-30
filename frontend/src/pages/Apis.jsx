import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Button, Form, Input, Select, Table, message } from 'antd'
import FormGrid from '../components/FormGrid'
import FormModal from '../components/FormModal'
import { EditOutlined, PlusOutlined } from '@ant-design/icons'
import { apis, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import TableRowActions from '../components/TableRowActions'
import StatusTag, { EnvTag } from '../components/StatusTag'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import { ENVIRONMENTS } from '../utils/format'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'
import { isLoadFailedEmpty } from '../utils/listState'

export default function ApisPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [confirming, setConfirming] = useState(false)
  const [saving, setSaving] = useState(false)
  const [query, setQuery] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const { environment, canWrite } = useConsole()
  const debouncedQuery = useDebouncedValue(query)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    apis.list(environment || undefined)
      .then((rows) => {
        if (!isCancelled()) setList(rows || [])
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [reloadKey])

  const filtered = useMemo(
    () => list.filter((row) => matchesQuery([row.name, row.slug, row.description, row.status, row.current_version, row.id], debouncedQuery)),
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
      if (editing) await apis.update(editing.id, values)
      else await apis.create(values)
      message.success(editing ? '已更新 API' : '已创建 API')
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
      await apis.remove(pending.id)
      message.success('已删除')
      setPending(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    } finally {
      setConfirming(false)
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
        title="API 列表"
        description="按业务 API 浏览目录。定义保存元数据和可选 OpenAPI，映射指向已有服务与路由。Kong Service 仍在高级入口。"
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        {canWrite && (
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            新建 API
          </Button>
        )}
        <ListSearch value={query} onChange={setQuery} placeholder="搜索 API 名称、标识或版本" />
      </div>
      {hideTable ? null : (
      <Table
        rowKey="id"
        loading={loading}
        dataSource={filtered}
        size="middle"
        scroll={{ x: 960 }}
        locale={{
          emptyText: (
            <EmptyState
              filtered={Boolean(debouncedQuery)}
              onReset={() => setQuery('')}
              onCreate={canWrite ? openCreate : undefined}
              createLabel="新建 API"
              description={debouncedQuery ? undefined : (
                <>还没有 API。先创建目录条目，再映射已有服务与路由。也可以走 <Link to="/guide">API 接入向导</Link>。</>
              )}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value, row) => <Link to={`/apis/${row.id}`}><EllipsisText value={value} maxWidth={180} /></Link> },
          { title: '标识', dataIndex: 'slug', render: (value) => <EllipsisText value={value} maxWidth={140} code /> },
          { title: '环境', dataIndex: 'environment', width: 100, render: (value) => <EnvTag value={value} /> },
          { title: '版本', dataIndex: 'current_version', width: 90, render: (value) => value || '-' },
          { title: '映射', dataIndex: 'mapping_count', width: 80, className: 'tabular-nums' },
          { title: 'OpenAPI', dataIndex: 'has_openapi', width: 100, render: (value) => value ? '已上传' : <span className="muted-text">未上传</span> },
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <StatusTag value={value} /> },
          { title: '操作', width: 188, render: (_, row) => canWrite ? (
            <TableRowActions>
              <Button type="link" icon={<EditOutlined />} onClick={() => { setEditing(row); form.setFieldsValue(row); setOpen(true) }}>编辑</Button>
              <Button type="link" danger className="danger-action" onClick={() => setPending(row)}>删除</Button>
            </TableRowActions>
          ) : <Link to={`/apis/${row.id}`}>查看</Link> },
        ]}
      />
      )}
      <FormModal
        title={editing ? '编辑 API' : '新建 API'}
        open={open}
        onCancel={closeModal}
        onOk={() => form.submit()}
        confirmLoading={saving}
        destroyOnClose
        maskClosable={!saving}
      >
        <Form
          form={form}
          layout="vertical"
          validateTrigger="onBlur"
          onFinish={onSave}
          initialValues={editing || { environment, status: 'active', access_policy: 'tenant_open' }}
        >
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入 API 名称' }]}><Input autoComplete="off" /></Form.Item>
          <FormGrid>
            <Form.Item name="slug" label="标识" extra="留空则按名称生成"><Input autoComplete="off" /></Form.Item>
            <Form.Item name="environment" label="环境"><Select options={ENVIRONMENTS} /></Form.Item>
          </FormGrid>
          <Form.Item name="description" label="描述"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="access_policy" label="访问策略" extra="创建订阅不会自动改变该策略。">
            <Select options={[
              { value: 'tenant_open', label: '租户开放' },
              { value: 'subscription_required', label: '需要订阅' },
              { value: 'deny_all', label: '全部拒绝' },
            ]} />
          </Form.Item>
          {!editing && <Form.Item name="version" label="初始版本" extra="默认 v1"><Input placeholder="v1" autoComplete="off" /></Form.Item>}
          {editing && (
            <Form.Item name="status" label="状态">
              <Select options={[{ value: 'active', label: '启用' }, { value: 'disabled', label: '停用' }]} />
            </Form.Item>
          )}
        </Form>
      </FormModal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除 API"
        environment={pending?.environment}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description="将删除该 API 的定义、版本和映射。已映射的服务与路由不会被删除。"
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
