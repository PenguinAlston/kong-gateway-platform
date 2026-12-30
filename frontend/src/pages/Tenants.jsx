import { useMemo, useState } from 'react'
import { Button, Form, Input, InputNumber, Select, Table, Tag, message } from 'antd'
import FormGrid from '../components/FormGrid'
import FormModal from '../components/FormModal'
import { PlusOutlined } from '@ant-design/icons'
import { currentUser, errorMessage, tenants, users } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'
import { isLoadFailedEmpty } from '../utils/listState'

export default function TenantsPage() {
  const [list, setList] = useState([])
  const [userList, setUserList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [userOpen, setUserOpen] = useState(false)
  const [saving, setSaving] = useState(false)
  const [query, setQuery] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const [userForm] = Form.useForm()
  const isAdmin = currentUser()?.role === 'platform_admin'
  const { canWrite } = useConsole()
  const debouncedQuery = useDebouncedValue(query)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([tenants.list(), users.list()])
      .then(([tenantRows, userRows]) => {
        if (isCancelled()) return
        setList(tenantRows || [])
        setUserList(userRows || [])
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [reloadKey])

  const filteredTenants = useMemo(
    () => list.filter((row) => matchesQuery([row.name, row.code, row.plan, row.status, row.id], debouncedQuery)),
    [list, debouncedQuery],
  )
  const filteredUsers = useMemo(
    () => userList.filter((row) => matchesQuery([row.username, row.role, row.tenant_id, row.status, row.id], debouncedQuery)),
    [userList, debouncedQuery],
  )
  const hideTables = isLoadFailedEmpty(error, list) && userList.length === 0

  const tenantName = (id) => list.find((item) => item.id === id)?.name || id

  const onCreate = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      await tenants.create(values)
      message.success('创建成功')
      setOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '创建失败'))
    } finally {
      setSaving(false)
    }
  }

  const onUser = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      await users.create(values)
      message.success('用户已创建')
      setUserOpen(false)
      userForm.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '创建用户失败'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div>
      <PageHeader title="租户与用户" description="平台管理员可创建租户；租户管理员可为本租户添加用户。" />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        {isAdmin && <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建租户</Button>}
        {canWrite && <Button onClick={() => setUserOpen(true)}>新建用户</Button>}
        <ListSearch value={query} onChange={setQuery} placeholder="搜索租户、编码、用户或 ID" />
      </div>
      {hideTables ? null : (
      <>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={filteredTenants}
        size="middle"
        scroll={{ x: 960 }}
        locale={{
          emptyText: (
            <EmptyState
              filtered={Boolean(debouncedQuery)}
              onReset={() => setQuery('')}
              onCreate={isAdmin ? () => setOpen(true) : undefined}
              createLabel="新建租户"
              description={debouncedQuery ? undefined : '还没有租户'}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
          { title: '编码', dataIndex: 'code' },
          { title: '套餐', dataIndex: 'plan' },
          { title: '路由配额', dataIndex: 'quota_routes', className: 'tabular-nums' },
          { title: 'QPS 配额', dataIndex: 'quota_qps', className: 'tabular-nums' },
          { title: '状态', dataIndex: 'status', width: 90, render: (v) => <Tag color={v === 'active' ? 'green' : 'default'}>{v}</Tag> },
          { title: '租户 ID', dataIndex: 'id', render: (value) => <EllipsisText value={value} maxWidth={180} code /> },
        ]}
      />
      <Table
        style={{ marginTop: 24 }}
        rowKey="id"
        loading={loading}
        dataSource={filteredUsers}
        size="small"
        pagination={false}
        locale={{ emptyText: <EmptyState filtered={Boolean(debouncedQuery)} onReset={() => setQuery('')} description={debouncedQuery ? undefined : '还没有用户'} /> }}
        columns={[
          { title: '用户', dataIndex: 'username' },
          { title: '角色', dataIndex: 'role' },
          { title: '租户', dataIndex: 'tenant_id', render: (value) => <EllipsisText value={tenantName(value)} maxWidth={180} /> },
          { title: '状态', dataIndex: 'status', render: (value) => <Tag color={value === 'active' ? 'green' : 'default'}>{value}</Tag> },
        ]}
      />
      </>
      )}
      <FormModal title="新建租户" open={open} onCancel={() => confirmDiscard(form, () => setOpen(false))} onOk={() => form.submit()} confirmLoading={saving} destroyOnClose>
        <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onCreate} initialValues={{ plan: 'free', quota_routes: 50, quota_qps: 100 }}>
          <FormGrid>
            <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入租户名称' }]}><Input /></Form.Item>
            <Form.Item name="code" label="编码" rules={[{ required: true, message: '请输入租户编码' }]}><Input autoComplete="off" /></Form.Item>
          </FormGrid>
          <Form.Item name="plan" label="套餐">
            <Select options={[{ value: 'free', label: '免费版' }, { value: 'pro', label: '专业版' }, { value: 'enterprise', label: '企业版' }]} />
          </Form.Item>
          <FormGrid>
            <Form.Item name="quota_routes" label="路由配额"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
            <Form.Item name="quota_qps" label="QPS 配额"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
          </FormGrid>
          <FormGrid>
            <Form.Item name="admin_username" label="租户管理员用户名"><Input autoComplete="off" /></Form.Item>
            <Form.Item name="admin_password" label="租户管理员密码"><Input.Password autoComplete="new-password" /></Form.Item>
          </FormGrid>
        </Form>
      </FormModal>
      <FormModal title="新建用户" open={userOpen} onCancel={() => confirmDiscard(userForm, () => setUserOpen(false))} onOk={() => userForm.submit()} confirmLoading={saving} destroyOnClose>
        <Form form={userForm} layout="vertical" validateTrigger="onBlur" onFinish={onUser} initialValues={{ role: 'tenant_user' }}>
          {isAdmin && (
            <Form.Item name="tenant_id" label="所属租户" rules={[{ required: true, message: '请选择租户' }]}>
              <Select
                showSearch
                optionFilterProp="label"
                options={list.map((item) => ({ value: item.id, label: `${item.name} (${item.code})` }))}
              />
            </Form.Item>
          )}
          <FormGrid>
            <Form.Item name="username" label="用户名" rules={[{ required: true, message: '请输入用户名' }]}><Input autoComplete="off" /></Form.Item>
            <Form.Item name="password" label="密码" rules={[{ required: true, min: 8, message: '密码至少 8 位' }]}><Input.Password autoComplete="new-password" /></Form.Item>
          </FormGrid>
          <Form.Item name="role" label="角色">
            <Select options={[{ value: 'tenant_admin', label: '租户管理员' }, { value: 'tenant_user', label: '租户用户' }]} />
          </Form.Item>
        </Form>
      </FormModal>
    </div>
  )
}
