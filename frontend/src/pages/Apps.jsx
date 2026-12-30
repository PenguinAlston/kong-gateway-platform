import { useMemo, useState } from 'react'
import { Alert, Button, Form, Input, Select, Table, message } from 'antd'
import FormGrid from '../components/FormGrid'
import FormModal from '../components/FormModal'
import { PlusOutlined } from '@ant-design/icons'
import { apps, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import TableRowActions, { ACTIONS_COLUMN } from '../components/TableRowActions'
import RowMoreMenu from '../components/RowMoreMenu'
import StatusTag from '../components/StatusTag'
import ListFilterSummary from '../components/ListFilterSummary'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'
import { isLoadFailedEmpty } from '../utils/listState'

export default function AppsPage() {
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
  const { canWrite, environment } = useConsole()
  const debouncedQuery = useDebouncedValue(query)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    apps.list()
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
    () => list.filter((row) => matchesQuery([row.name, row.slug, row.description, row.status, row.kong_username, row.id], debouncedQuery)),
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
      if (editing) await apps.update(editing.id, values)
      else await apps.create(values)
      message.success(editing ? '已更新应用' : '已创建应用')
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
      await apps.remove(pending.id)
      message.success('已删除应用')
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
        title="应用"
        description="应用是凭证所属的调用方身份。签发密钥时选择应用；默认应用承接迁移前的租户凭证。"
        extra={canWrite ? (
          <div className="page-header-extra">
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新建应用</Button>
          </div>
        ) : null}
      />
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="Kong Consumer 按租户隔离命名"
        description="默认应用继续使用 {tenant}--consumer--default。新建应用使用 {tenant}--app--{slug}，不会跨租户复用 Consumer。"
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        <ListSearch value={query} onChange={setQuery} placeholder="搜索应用名称、标识或 Consumer" />
      </div>
      <ListFilterSummary
        failed={Boolean(error) && list.length === 0}
        count={hideTable ? null : filtered.length}
        onReset={() => setQuery('')}
        chips={[{ key: 'q', label: '搜索', value: debouncedQuery }]}
      />
      {hideTable ? null : (
      <div className="table-scroll">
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
              createLabel="新建应用"
              description={debouncedQuery ? undefined : '还没有应用'}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value, row) => <EllipsisText value={row.is_default ? `${value}（默认）` : value} maxWidth={180} /> },
          { title: '标识', dataIndex: 'slug', render: (value) => <EllipsisText value={value} maxWidth={140} code /> },
          { title: 'Kong Consumer', dataIndex: 'kong_username', render: (value) => <EllipsisText value={value} maxWidth={220} code /> },
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <StatusTag value={value} /> },
          { title: '说明', dataIndex: 'description', render: (value) => <EllipsisText value={value || '-'} maxWidth={220} /> },
          {
            ...ACTIONS_COLUMN,
            width: 160,
            render: (_, row) => canWrite ? (
              <TableRowActions>
                <Button type="link" onClick={() => { setEditing(row); form.setFieldsValue(row); setOpen(true) }}>编辑</Button>
                {row.is_default ? null : (
                  <RowMoreMenu items={[{ key: 'delete', label: '删除', danger: true, onClick: () => setPending(row) }]} />
                )}
              </TableRowActions>
            ) : '-',
          },
        ]}
      />
      </div>
      )}
      <FormModal
        title={editing ? '编辑应用' : '新建应用'}
        open={open}
        destroyOnClose
        confirmLoading={saving}
        onCancel={closeModal}
        onOk={() => form.submit()}
      >
        <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onSave} initialValues={{ status: 'active' }}>
          <FormGrid>
            <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入应用名称' }]}><Input /></Form.Item>
            <Form.Item name="slug" label="标识" extra={editing ? '创建后不能修改标识' : '留空则按名称生成'}>
              <Input disabled={Boolean(editing)} />
            </Form.Item>
          </FormGrid>
          <Form.Item name="description" label="说明"><Input.TextArea rows={3} /></Form.Item>
          {editing ? (
            <Form.Item name="status" label="状态">
              <Select options={[{ value: 'active', label: '启用' }, { value: 'disabled', label: '停用' }]} />
            </Form.Item>
          ) : null}
        </Form>
      </FormModal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除应用"
        environment={environment}
        confirmName={pending?.name}
        confirmLoading={confirming}
        okText="确认删除"
        description="删除前请先吊销该应用下的有效凭证。默认应用不能删除。"
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
