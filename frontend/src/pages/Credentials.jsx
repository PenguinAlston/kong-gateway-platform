import { useMemo, useState } from 'react'
import { Alert, Button, DatePicker, Form, Input, Select, Table, Typography, message } from 'antd'
import FormGrid from '../components/FormGrid'
import FormModal from '../components/FormModal'
import { PlusOutlined } from '@ant-design/icons'
import { apps, credentials, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import TableRowActions, { ACTIONS_COLUMN } from '../components/TableRowActions'
import RowMoreMenu from '../components/RowMoreMenu'
import StatusTag from '../components/StatusTag'
import ListFilterSummary from '../components/ListFilterSummary'
import DangerConfirm from '../components/DangerConfirm'
import CopyButton from '../components/CopyButton'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'
import { formatTime } from '../utils/format'
import { isLoadFailedEmpty } from '../utils/listState'

const { Paragraph } = Typography

export default function CredentialsPage() {
  const [list, setList] = useState([])
  const [appList, setAppList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [issued, setIssued] = useState(null)
  const [rotateTarget, setRotateTarget] = useState(null)
  const [rotateStep, setRotateStep] = useState(1)
  const [typed, setTyped] = useState('')
  const [revokeTarget, setRevokeTarget] = useState(null)
  const [saving, setSaving] = useState(false)
  const [query, setQuery] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const { canWrite, environment } = useConsole()
  const debouncedQuery = useDebouncedValue(query)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([credentials.list(), apps.list()])
      .then(([rows, appRows]) => {
        if (!isCancelled()) {
          setList(rows || [])
          setAppList(appRows || [])
        }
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
    () => list.filter((row) => matchesQuery([row.name, row.app_name, row.type, row.key_prefix, row.status, row.id], debouncedQuery)),
    [list, debouncedQuery],
  )
  const hideTable = isLoadFailedEmpty(error, list)

  const onCreate = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      const res = await credentials.create({
        ...values,
        expires_at: values.expires_at ? values.expires_at.toISOString() : undefined,
      })
      setIssued(res)
      message.success('签发成功')
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '签发失败'))
    } finally {
      setSaving(false)
    }
  }

  const onRevoke = async () => {
    setSaving(true)
    try {
      await credentials.revoke(revokeTarget.id)
      message.success('已吊销')
      setRevokeTarget(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '吊销失败'))
    } finally {
      setSaving(false)
    }
  }

  const startRotate = (row) => {
    setRotateTarget(row)
    setRotateStep(1)
    setTyped('')
  }

  const confirmRotate = async () => {
    if (rotateStep === 1) {
      setRotateStep(2)
      return
    }
    setSaving(true)
    try {
      const res = await credentials.rotate(rotateTarget.id)
      setIssued(res)
      setOpen(true)
      setRotateTarget(null)
      message.success('已轮换，旧密钥立即失效')
      load()
    } catch (err) {
      message.error(errorMessage(err, '轮换失败'))
    } finally {
      setSaving(false)
    }
  }

  const openCreate = () => {
    setIssued(null)
    form.setFieldsValue({ type: 'api_key', app_id: appList.find((item) => item.is_default)?.id })
    setOpen(true)
  }

  return (
    <div>
      <PageHeader
        title="凭证管理"
        description="签发、轮换和吊销当前租户应用下的 API Key 或 JWT。"
        extra={canWrite ? (
          <div className="page-header-extra">
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>签发凭证</Button>
          </div>
        ) : null}
      />
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="凭证属于应用，并按租户隔离"
        description="签发时选择应用。未指定应用时写入默认应用。密钥不能跨租户使用。轮换后旧密钥会立即失效。凭证签发、轮换和吊销始终立即生效，不走草稿发布。"
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        <ListSearch value={query} onChange={setQuery} placeholder="搜索凭证名称、类型或前缀" />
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
              createLabel="签发凭证"
              description={debouncedQuery ? undefined : '还没有凭证'}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
          { title: '应用', dataIndex: 'app_name', render: (value) => <EllipsisText value={value || '-'} maxWidth={140} /> },
          { title: '类型', dataIndex: 'type', width: 100 },
          { title: '前缀', dataIndex: 'key_prefix', render: (value) => <EllipsisText value={value} maxWidth={140} code /> },
          { title: '状态', dataIndex: 'status', width: 90, render: (value) => <StatusTag value={value} /> },
          { title: '过期时间', dataIndex: 'expires_at', className: 'timestamp-cell', render: (value) => value ? formatTime(value) : '永不过期' },
          { title: '创建时间', dataIndex: 'created_at', className: 'timestamp-cell', render: formatTime },
          {
            ...ACTIONS_COLUMN,
            width: 168,
            render: (_, row) => canWrite && row.status === 'active' ? (
              <TableRowActions>
                <Button type="link" onClick={() => startRotate(row)}>轮换</Button>
                <RowMoreMenu items={[{ key: 'revoke', label: '吊销', danger: true, onClick: () => setRevokeTarget(row) }]} />
              </TableRowActions>
            ) : '-',
          },
        ]}
      />
      </div>
      )}
      <FormModal
        title={issued ? '请保存凭证' : '签发凭证'}
        open={open}
        destroyOnClose
        okText={issued ? '关闭' : '签发'}
        confirmLoading={saving}
        onCancel={() => {
          if (issued) {
            setOpen(false)
            return
          }
          confirmDiscard(form, () => setOpen(false))
        }}
        onOk={() => { if (issued) { setOpen(false); return } form.submit() }}
      >
        {issued ? (
          <div>
            {issued.key && <Paragraph copyable>Issuer: {issued.key}</Paragraph>}
            <Paragraph copyable strong>{issued.secret}</Paragraph>
            {issued.secret ? <CopyButton text={issued.secret}>复制密钥</CopyButton> : null}
            <p className="muted-text">关闭后无法再次查看完整密钥。</p>
          </div>
        ) : (
          <Form
            form={form}
            layout="vertical"
            validateTrigger="onBlur"
            onFinish={onCreate}
            initialValues={{ type: 'api_key', app_id: appList.find((item) => item.is_default)?.id }}
          >
            <Form.Item name="app_id" label="应用" rules={[{ required: true, message: '请选择应用' }]}>
              <Select
                options={appList.filter((item) => item.status === 'active').map((item) => ({
                  value: item.id,
                  label: item.is_default ? `${item.name}（默认）` : item.name,
                }))}
              />
            </Form.Item>
            <FormGrid>
              <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入凭证名称' }]}><Input /></Form.Item>
              <Form.Item name="type" label="类型">
                <Select options={[{ value: 'api_key', label: 'API Key' }, { value: 'jwt', label: 'JWT' }]} />
              </Form.Item>
            </FormGrid>
            <Form.Item name="expires_at" label="过期时间"><DatePicker showTime style={{ width: '100%' }} /></Form.Item>
          </Form>
        )}
      </FormModal>
      <FormModal
        title="轮换密钥"
        open={Boolean(rotateTarget)}
        okText={rotateStep === 1 ? '我已了解，继续' : '确认轮换'}
        confirmLoading={saving}
        okButtonProps={{ danger: true, disabled: rotateStep === 2 && typed !== rotateTarget?.name }}
        onCancel={() => setRotateTarget(null)}
        onOk={confirmRotate}
      >
        {rotateStep === 1 ? (
          <Alert type="warning" showIcon message="旧密钥会立即失效" description="正在使用该密钥的调用方会马上收到认证失败。确认后还需要再输入凭证名称。" />
        ) : (
          <div>
            <p>输入凭证名称 <Typography.Text code>{rotateTarget?.name}</Typography.Text> 以完成第二次确认。</p>
            <Input value={typed} onChange={(event) => setTyped(event.target.value)} placeholder={rotateTarget?.name} aria-label="输入凭证名称以确认轮换" autoComplete="off" />
          </div>
        )}
      </FormModal>
      <DangerConfirm
        open={Boolean(revokeTarget)}
        title="吊销凭证"
        environment={environment}
        confirmName={revokeTarget?.name}
        confirmLoading={saving}
        okText="确认吊销"
        description="吊销后该密钥立即失效，调用方会收到认证失败。此操作不可恢复。"
        onCancel={() => setRevokeTarget(null)}
        onConfirm={onRevoke}
      />
    </div>
  )
}
