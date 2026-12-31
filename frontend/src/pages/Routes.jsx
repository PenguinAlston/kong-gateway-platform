import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Button, Form, Input, Select, Table, Tag, message } from 'antd'
import FormGrid from '../components/FormGrid'
import FormModal from '../components/FormModal'
import { EditOutlined, ImportOutlined, PlusOutlined } from '@ant-design/icons'
import { apis, errorMessage, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import OpenAPIImportModal from '../components/OpenAPIImportModal'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import TableRowActions, { ACTIONS_COLUMN } from '../components/TableRowActions'
import RowMoreMenu from '../components/RowMoreMenu'
import StatusTag, { EnvTag } from '../components/StatusTag'
import ListFilterSummary from '../components/ListFilterSummary'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import { ENVIRONMENTS, parseList, serviceName } from '../utils/format'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'
import { deleteHint, saveHint } from '../utils/lifecycle'
import { isLoadFailedEmpty } from '../utils/listState'
import MotionSwitch from '../components/MotionSwitch'

const methods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS']

export default function RoutesPage() {
  const [list, setList] = useState([])
  const [svcList, setSvcList] = useState([])
  const [apiList, setApiList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [pending, setPending] = useState(null)
  const [saving, setSaving] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [importOpen, setImportOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const { environment, canWrite, liveSync } = useConsole()
  const debouncedQuery = useDebouncedValue(query)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      routes.list(environment || undefined),
      services.list(environment || undefined),
      apis.list(environment || undefined).catch(() => []),
    ])
      .then(([routeRows, serviceRows, catalogRows]) => {
        if (isCancelled()) return
        setList(routeRows || [])
        setSvcList(serviceRows || [])
        setApiList(catalogRows || [])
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
      row.name,
      serviceName(svcList, row.service_id),
      parseList(row.paths).join(' '),
      parseList(row.methods).join(' '),
      row.id,
    ], debouncedQuery)),
    [list, svcList, debouncedQuery],
  )
  const hideTable = isLoadFailedEmpty(error, list)

  const payload = (values) => ({
    ...values,
    paths: String(values.paths || '').split('\n').map((item) => item.trim()).filter(Boolean),
    methods: values.methods || [],
    strip_path: Boolean(values.strip_path),
  })

  const onSave = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      const body = payload(values)
      if (editing) await routes.update(editing.id, body)
      else await routes.create(body)
      message.success(editing ? '已更新' : '已创建')
      setOpen(false)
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
      await routes.remove(pending.id)
      message.success('已删除')
      setPending(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    } finally {
      setConfirming(false)
    }
  }

  const formValues = editing ? {
    ...editing,
    paths: parseList(editing.paths).join('\n'),
    methods: parseList(editing.methods),
  } : { environment, strip_path: true }

  const openCreate = () => {
    setEditing(null)
    setOpen(true)
  }

  return (
    <div>
      <PageHeader
        title="全部路由"
        description={`高级入口：按路径和方法把流量转到对应服务。接入一个 API 时，请先创建服务与路由映射，再测试。${saveHint(environment, liveSync)}`}
        extra={canWrite ? (
          <div className="page-header-extra">
            <Button icon={<ImportOutlined />} onClick={() => setImportOpen(true)}>导入 OpenAPI</Button>
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新建路由</Button>
          </div>
        ) : null}
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        <ListSearch value={query} onChange={setQuery} placeholder="搜索路由、服务或路径" />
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
        scroll={{ x: 1080 }}
        locale={{
          emptyText: (
            <EmptyState
              filtered={Boolean(debouncedQuery)}
              onReset={() => setQuery('')}
              onCreate={canWrite ? openCreate : undefined}
              createLabel="新建路由"
              description={debouncedQuery ? undefined : <>还没有路由。先创建 API（服务与路由映射），再测试调用。也可以走 <Link to="/guide">API 接入向导</Link>。</>}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
          { title: '环境', dataIndex: 'environment', width: 100, render: (value) => <EnvTag value={value} muted={Boolean(environment)} /> },
          { title: '服务', dataIndex: 'service_id', render: (value) => <EllipsisText value={serviceName(svcList, value)} maxWidth={160} /> },
          { title: '路径', dataIndex: 'paths', render: (value) => parseList(value).map((item) => <Tag key={item}><EllipsisText value={item} maxWidth={160} code /></Tag>) },
          { title: '方法', dataIndex: 'methods', render: (value) => {
            const items = parseList(value)
            return items.length ? items.map((item) => <Tag key={item} color="geekblue">{item}</Tag>) : <Tag>全部</Tag>
          } },
          { title: '去掉前缀', dataIndex: 'strip_path', width: 110, render: (value) => (value ? '是' : '否') },
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <StatusTag value={value} /> },
          {
            ...ACTIONS_COLUMN,
            width: 168,
            render: (_, row) => canWrite ? (
            <TableRowActions>
              <Button type="link" icon={<EditOutlined />} onClick={() => { setEditing(row); setOpen(true) }}>编辑</Button>
              <RowMoreMenu items={[{ key: 'delete', label: '删除', danger: true, onClick: () => setPending(row) }]} />
            </TableRowActions>
          ) : null },
        ]}
      />
      </div>
      )}
      <FormModal
        title={editing ? '编辑路由' : '新建路由'}
        open={open}
        onCancel={() => confirmDiscard(form, () => setOpen(false))}
        onOk={() => form.submit()}
        confirmLoading={saving}
        destroyOnClose
        width={680}
      >
        <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onSave} initialValues={formValues}>
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入路由名称' }]}><Input /></Form.Item>
          <FormGrid>
            <Form.Item name="environment" label="环境"><Select options={ENVIRONMENTS} /></Form.Item>
            <Form.Item name="service_id" label="所属服务" rules={[{ required: true, message: '请选择所属服务' }]}>
              <Select
                showSearch
                optionFilterProp="label"
                options={svcList.filter((item) => !environment || item.environment === environment).map((item) => ({
                  value: item.id, label: `${item.name} (${item.environment})`,
                }))}
              />
            </Form.Item>
          </FormGrid>
          <Form.Item name="paths" label="路径（每行一个）" rules={[{ required: true, message: '请输入至少一条路径' }]}>
            <Input.TextArea rows={3} placeholder="/api/users" />
          </Form.Item>
          <FormGrid>
            <Form.Item name="methods" label="方法">
              <Select mode="multiple" options={methods.map((method) => ({ value: method, label: method }))} />
            </Form.Item>
            <Form.Item name="strip_path" label="strip_path" valuePropName="checked"><MotionSwitch /></Form.Item>
          </FormGrid>
        </Form>
      </FormModal>
      <OpenAPIImportModal
        open={importOpen}
        services={svcList}
        catalogs={apiList}
        onClose={() => setImportOpen(false)}
        onImported={load}
      />
      <DangerConfirm
        open={Boolean(pending)}
        title="删除路由"
        environment={pending?.environment}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description={deleteHint(liveSync, '删除后立即生效。', '删除只更新期望配置，需发布后才会生效。')}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
