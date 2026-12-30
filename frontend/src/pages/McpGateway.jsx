import { useCallback, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Button, Form, Space, Table, Tag, message } from 'antd'
import FormDrawer from '../components/FormDrawer'
import { EditOutlined, PlusOutlined } from '@ant-design/icons'
import { errorMessage, mcp } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import CopyButton from '../components/CopyButton'
import DangerConfirm from '../components/DangerConfirm'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import ListFilterSummary from '../components/ListFilterSummary'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import TableRowActions, { ACTIONS_COLUMN } from '../components/TableRowActions'
import RowMoreMenu from '../components/RowMoreMenu'
import McpServerFormFields from '../components/McpServerFormFields'
import StatusTag, { EnvTag } from '../components/StatusTag'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { clampPage, useListQueryState, useSyncedSearchQuery } from '../hooks/useListQueryState'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'
import {
  allowedTransportOptions,
  modeLabel,
  transportLabel,
} from '../utils/mcp'
import { deleteHint } from '../utils/lifecycle'
import { isLoadFailedEmpty } from '../utils/listState'

const LIST_DEFAULTS = { q: '', page: 1 }
const PAGE_SIZE = 10

export default function McpGatewayPage() {
  const [list, setList] = useState([])
  const [capabilities, setCapabilities] = useState(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [saving, setSaving] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const { environment, canWrite, liveSync } = useConsole()
  const navigate = useNavigate()
  const [params, setParams] = useListQueryState(LIST_DEFAULTS)
  const commitQuery = useCallback((value) => setParams({ q: value }), [setParams])
  const [query, setQuery, debouncedQuery] = useSyncedSearchQuery(params.q, commitQuery)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      mcp.list(environment || undefined),
      mcp.capabilities(),
    ])
      .then(([rows, capabilityDoc]) => {
        if (isCancelled()) return
        setList(rows || [])
        setCapabilities(capabilityDoc || null)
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
    () => list.filter((row) => matchesQuery([
      row.name, row.slug, row.mode, row.transport, row.gateway_path, row.auth_type, row.status, row.id,
    ], debouncedQuery)),
    [list, debouncedQuery],
  )
  const hideTable = isLoadFailedEmpty(error, list)
  const hasFilters = Boolean(debouncedQuery)
  const currentPage = clampPage(params.page, filtered.length, PAGE_SIZE)

  const resetFilters = () => {
    setQuery('')
    setParams({ q: '', page: 1 })
  }

  const closeModal = () => {
    confirmDiscard(form, () => {
      setOpen(false)
      setEditing(null)
      form.resetFields()
    })
  }

  const openCreate = () => {
    navigate('/mcp/new')
  }

  const openEdit = (row) => {
    setEditing(row)
    const allowed = allowedTransportOptions(capabilities, row.mode).map((item) => item.value)
    form.setFieldsValue({
      ...row,
      env: row.env,
      transport: allowed.includes(row.transport) ? row.transport : 'streamable_http',
      rate_limit_rpm: row.rate_limit_rpm || undefined,
    })
    setOpen(true)
  }

  const onSave = async (values) => {
    if (saving || !editing) return
    setSaving(true)
    try {
      const body = {
        ...values,
        environment: values.env || environment,
        rate_limit_rpm: values.rate_limit_rpm > 0 ? values.rate_limit_rpm : null,
      }
      await mcp.update(editing.id, body)
      message.success('已更新')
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
      await mcp.remove(pending.id)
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
      <PageHeader
        title="MCP 网关"
        description="将外部 MCP Server 或平台 REST API 注册为带认证和限流的 Kong 入口。新建走接入向导：模式 → 连接 → 认证/限流，保存后打开详情页的客户端配置。"
        extra={canWrite ? (
          <div className="page-header-extra">
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新建 MCP Server</Button>
          </div>
        ) : null}
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        <ListSearch value={query} onChange={setQuery} placeholder="搜索名称、路径、模式或状态" />
      </div>
      <ListFilterSummary
        failed={Boolean(error) && list.length === 0}
        count={hideTable ? null : filtered.length}
        onReset={resetFilters}
        chips={[{ key: 'q', label: '搜索', value: debouncedQuery }]}
      />
      {hideTable ? null : (
      <div className="table-scroll">
      <Table
        rowKey="id"
        loading={loading}
        dataSource={filtered}
        size="middle"
        scroll={{ x: 1280 }}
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
              createLabel="新建 MCP Server"
              description={hasFilters ? undefined : '还没有 MCP Server。请从接入向导选择模式、连接和认证，保存后打开详情页复制客户端配置。'}
            />
          ),
        }}
        columns={[
          {
            title: '名称',
            dataIndex: 'name',
            render: (value, row) => <Link to={`/mcp/${row.id}`}><EllipsisText value={value} maxWidth={160} /></Link>,
          },
          { title: '环境', dataIndex: 'env', width: 88, render: (value) => <EnvTag value={value} muted={Boolean(environment)} /> },
          { title: '模式', dataIndex: 'mode', width: 130, render: (value) => <Tag color={value === 'rest_adapter' ? 'purple' : 'blue'}>{modeLabel(value)}</Tag> },
          {
            title: '传输',
            dataIndex: 'transport',
            width: 180,
            render: (value, row) => {
              const allowed = allowedTransportOptions(capabilities, row.mode).map((item) => item.value)
              if (value === 'sse' && !allowed.includes('sse')) {
                return <Tag color="orange">SSE（运行时未启用）</Tag>
              }
              return transportLabel(value)
            },
          },
          {
            title: '网关地址',
            dataIndex: 'gateway_url',
            render: (value, row) => (
              <Space wrap>
                <EllipsisText value={value || row.gateway_path} maxWidth={220} code />
                <CopyButton text={value || row.gateway_path} size="small">复制</CopyButton>
              </Space>
            ),
          },
          { title: '认证', dataIndex: 'auth_type', width: 100, render: (value) => <span className="mono-text">{value || '-'}</span> },
          { title: '限流', dataIndex: 'rate_limit_rpm', width: 90, className: 'tabular-nums', render: (value) => (value > 0 ? `${value}/min` : '-') },
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <StatusTag value={value} /> },
          {
            ...ACTIONS_COLUMN,
            width: 168,
            render: (_, row) => (
              <TableRowActions>
                {canWrite ? <Button type="link" icon={<EditOutlined />} onClick={() => openEdit(row)}>编辑</Button> : <Link to={`/mcp/${row.id}`}>查看</Link>}
                {canWrite ? <RowMoreMenu items={[{ key: 'delete', label: '删除', danger: true, onClick: () => setPending(row) }]} /> : null}
              </TableRowActions>
            ),
          },
        ]}
      />
      </div>
      )}

      <FormDrawer
        title="编辑 MCP Server"
        open={open}
        onClose={closeModal}
        onSubmit={() => form.submit()}
        confirmLoading={saving}
        maskClosable={!saving}
        width={560}
      >
        <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onSave}>
          <McpServerFormFields capabilities={capabilities} editing={editing} />
        </Form>
      </FormDrawer>

      <DangerConfirm
        open={Boolean(pending)}
        title="删除 MCP Server"
        environment={pending?.env}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description={pending ? `将删除 ${pending.name} 及其关联网关服务、路由和插件。${deleteHint(liveSync, '此操作会立即生效。', '此操作只更新期望配置，需发布后才会生效。')}` : ''}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
