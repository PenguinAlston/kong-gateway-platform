import { useCallback, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Button, Collapse, Form, Input, InputNumber, Select, Table, message } from 'antd'
import FormGrid from '../components/FormGrid'
import FormModal from '../components/FormModal'
import { EditOutlined, PlusOutlined } from '@ant-design/icons'
import { errorMessage, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import ListFilterSummary from '../components/ListFilterSummary'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import TableRowActions, { ACTIONS_COLUMN } from '../components/TableRowActions'
import RowMoreMenu from '../components/RowMoreMenu'
import StatusTag, { EnvTag, statusLabel } from '../components/StatusTag'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { clampPage, useListQueryState, useSyncedSearchQuery } from '../hooks/useListQueryState'
import { ENVIRONMENTS } from '../utils/format'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'
import { deleteHint, saveHint } from '../utils/lifecycle'
import { isLoadFailedEmpty } from '../utils/listState'

const LIST_DEFAULTS = { q: '', status: '', page: 1 }
const PAGE_SIZE = 10

export default function ServicesPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [confirming, setConfirming] = useState(false)
  const [saving, setSaving] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const { environment, canWrite, liveSync } = useConsole()
  const [params, setParams] = useListQueryState(LIST_DEFAULTS)
  const commitQuery = useCallback((value) => setParams({ q: value }), [setParams])
  const [query, setQuery, debouncedQuery] = useSyncedSearchQuery(params.q, commitQuery)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    services.list(environment || undefined)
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
    () => list.filter((row) => {
      if (!matchesQuery([row.name, row.host, row.path, row.protocol, row.status, row.id], debouncedQuery)) return false
      if (params.status && row.status !== params.status) return false
      return true
    }),
    [list, debouncedQuery, params.status],
  )
  const hideTable = isLoadFailedEmpty(error, list)
  const hasFilters = Boolean(debouncedQuery || params.status)
  const currentPage = clampPage(params.page, filtered.length, PAGE_SIZE)

  const resetFilters = () => {
    setQuery('')
    setParams({ q: '', status: '', page: 1 })
  }

  const closeModal = () => {
    confirmDiscard(form, () => {
      setOpen(false)
      form.resetFields()
    })
  }

  const onSave = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      if (editing) await services.update(editing.id, values)
      else await services.create(values)
      message.success(editing ? '已更新' : '已创建')
      setOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存失败'))
    } finally {
      setSaving(false)
    }
  }

  const askDelete = async (row) => {
    try {
      const impact = await services.impact(row.id)
      setPending({ ...row, impact })
    } catch (err) {
      message.error(errorMessage(err, '无法计算删除影响'))
    }
  }

  const onDelete = async () => {
    setConfirming(true)
    try {
      await services.remove(pending.id)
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
        title="服务"
        description={`高级入口：管理 Kong Service。日常接入请从 API 列表或接入向导开始。${saveHint(environment, liveSync)}`}
        extra={canWrite ? (
          <div className="page-header-extra">
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新建服务</Button>
          </div>
        ) : null}
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        <ListSearch value={query} onChange={setQuery} placeholder="搜索服务名称、主机或路径" />
        <Select
          allowClear
          placeholder="状态"
          style={{ width: 140 }}
          value={params.status || undefined}
          onChange={(value) => setParams({ status: value || '' })}
          options={[
            { value: 'active', label: '启用' },
            { value: 'disabled', label: '停用' },
            { value: 'inactive', label: '停用' },
          ]}
        />
      </div>
      <ListFilterSummary
        failed={Boolean(error) && list.length === 0}
        count={hideTable ? null : filtered.length}
        onReset={resetFilters}
        chips={[
          { key: 'q', label: '搜索', value: debouncedQuery },
          { key: 'status', label: '状态', value: params.status ? statusLabel(params.status) : '' },
        ]}
      />
      {hideTable ? null : (
      <div className="table-scroll">
      <Table
        rowKey="id"
        loading={loading}
        dataSource={filtered}
        size="middle"
        scroll={{ x: 960 }}
        pagination={{
          current: currentPage,
          pageSize: PAGE_SIZE,
          total: filtered.length,
          showSizeChanger: false,
          onChange: (page) => setParams({ page }, { resetPage: false }),
        }}
        locale={{
          emptyText: (
            <EmptyState
              filtered={hasFilters}
              onReset={resetFilters}
              onCreate={canWrite ? openCreate : undefined}
              createLabel="新建服务"
              description={hasFilters ? undefined : (
                <>还没有服务。创建后即可配置路由和插件，或从 <Link to="/guide">API 接入向导</Link> 按业务任务接入。</>
              )}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value, row) => <Link to={`/services/${row.id}`}><EllipsisText value={value} maxWidth={180} /></Link> },
          { title: '环境', dataIndex: 'environment', width: 100, render: (value) => <EnvTag value={value} muted={Boolean(environment)} /> },
          { title: '协议', dataIndex: 'protocol', width: 80 },
          { title: '主机', dataIndex: 'host', render: (value) => <EllipsisText value={value} maxWidth={180} code /> },
          { title: '端口', dataIndex: 'port', width: 80, className: 'tabular-nums' },
          { title: '路径', dataIndex: 'path', render: (value) => <EllipsisText value={value} maxWidth={140} code /> },
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <StatusTag value={value} /> },
          {
            ...ACTIONS_COLUMN,
            width: 168,
            render: (_, row) => canWrite ? (
              <TableRowActions>
                <Button type="link" icon={<EditOutlined />} onClick={() => { setEditing(row); setOpen(true) }}>编辑</Button>
                <RowMoreMenu items={[{ key: 'delete', label: '删除', danger: true, onClick: () => askDelete(row) }]} />
              </TableRowActions>
            ) : <Link to={`/services/${row.id}`}>查看</Link>,
          },
        ]}
      />
      </div>
      )}
      <FormModal
        title={editing ? '编辑服务' : '新建服务'}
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
          initialValues={editing || { protocol: 'http', port: 80, path: '/', environment, connect_timeout: 60000, write_timeout: 60000, read_timeout: 60000, retries: 5 }}
        >
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入服务名称' }]}><Input autoComplete="off" /></Form.Item>
          <FormGrid>
            <Form.Item name="environment" label="环境"><Select options={ENVIRONMENTS} /></Form.Item>
            <Form.Item name="protocol" label="协议"><Select options={[{ value: 'http' }, { value: 'https' }]} /></Form.Item>
          </FormGrid>
          <FormGrid>
            <Form.Item name="host" label="主机" rules={[{ required: true, message: '请输入上游主机' }]}><Input placeholder="backend.internal" autoComplete="off" /></Form.Item>
            <Form.Item name="port" label="端口"><InputNumber min={1} max={65535} style={{ width: '100%' }} /></Form.Item>
          </FormGrid>
          <Form.Item name="path" label="路径"><Input /></Form.Item>
          <Collapse
            className="advanced-settings"
            ghost
            defaultActiveKey={editing ? ['advanced'] : []}
            items={[{
              key: 'advanced',
              label: '高级设置',
              children: (
                <>
                  <FormGrid>
                    <Form.Item name="connect_timeout" label="连接超时（毫秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                    <Form.Item name="read_timeout" label="读取超时（毫秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                  </FormGrid>
                  <FormGrid>
                    <Form.Item name="write_timeout" label="写入超时（毫秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                    <Form.Item name="retries" label="重试次数"><InputNumber min={1} max={10} style={{ width: '100%' }} /></Form.Item>
                  </FormGrid>
                </>
              ),
            }]}
          />
        </Form>
      </FormModal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除服务"
        environment={pending?.environment}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description={pending ? `将级联删除 ${pending.impact?.route_count || 0} 条路由和 ${pending.impact?.plugin_count || 0} 个插件。${deleteHint(liveSync, '此操作会立即生效。', '此操作只更新期望配置，需发布后才会生效。')}` : ''}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
