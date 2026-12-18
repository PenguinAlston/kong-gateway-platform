import { useState } from 'react'
import { Button, Form, Input, InputNumber, Modal, Select, Space, Table, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { currentUser, errorMessage, tenants, users } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useConsoleLoad } from '../hooks/useConsoleLoad'

export default function TenantsPage() {
  const [list, setList] = useState([])
  const [userList, setUserList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [userOpen, setUserOpen] = useState(false)
  const [form] = Form.useForm()
  const [userForm] = Form.useForm()
  const isAdmin = currentUser()?.role === 'platform_admin'
  const { canWrite } = useConsole()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    Promise.all([tenants.list(), users.list().catch(() => [])])
      .then(([tenantRows, userRows]) => {
        if (isCancelled()) return
        setList(tenantRows || [])
        setUserList(userRows || [])
      })
      .catch((err) => {
        if (!isCancelled()) message.error(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load)

  const onCreate = async (values) => {
    try {
      await tenants.create(values)
      message.success('创建成功')
      setOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '创建失败'))
    }
  }

  const onUser = async (values) => {
    try {
      await users.create(values)
      message.success('用户已创建')
      setUserOpen(false)
      userForm.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '创建用户失败'))
    }
  }

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        {isAdmin && <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建租户</Button>}
        {canWrite && <Button onClick={() => setUserOpen(true)}>新建用户</Button>}
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '编码', dataIndex: 'code' },
          { title: '套餐', dataIndex: 'plan' },
          { title: '路由配额', dataIndex: 'quota_routes' },
          { title: 'QPS 配额', dataIndex: 'quota_qps' },
          { title: '状态', dataIndex: 'status', width: 90, render: (v) => <Tag color={v === 'active' ? 'green' : 'default'}>{v}</Tag> },
          { title: '租户 ID', dataIndex: 'id' },
        ]}
      />
      <Table
        style={{ marginTop: 24 }}
        rowKey="id"
        dataSource={userList}
        size="small"
        pagination={false}
        columns={[
          { title: '用户', dataIndex: 'username' },
          { title: '角色', dataIndex: 'role' },
          { title: '租户', dataIndex: 'tenant_id' },
          { title: '状态', dataIndex: 'status' },
        ]}
      />
      <Modal title="新建租户" open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} destroyOnClose>
        <Form form={form} layout="vertical" onFinish={onCreate} initialValues={{ plan: 'free', quota_routes: 50, quota_qps: 100 }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="code" label="编码" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="plan" label="套餐">
            <Select options={[{ value: 'free', label: '免费版' }, { value: 'pro', label: '专业版' }, { value: 'enterprise', label: '企业版' }]} />
          </Form.Item>
          <Form.Item name="quota_routes" label="路由配额"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="quota_qps" label="QPS 配额"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="admin_username" label="租户管理员用户名"><Input /></Form.Item>
          <Form.Item name="admin_password" label="租户管理员密码"><Input.Password /></Form.Item>
        </Form>
      </Modal>
      <Modal title="新建用户" open={userOpen} onCancel={() => setUserOpen(false)} onOk={() => userForm.submit()} destroyOnClose>
        <Form form={userForm} layout="vertical" onFinish={onUser} initialValues={{ role: 'tenant_user' }}>
          {isAdmin && <Form.Item name="tenant_id" label="租户 ID" rules={[{ required: true }]}><Input /></Form.Item>}
          <Form.Item name="username" label="用户名" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="password" label="密码" rules={[{ required: true, min: 8 }]}><Input.Password /></Form.Item>
          <Form.Item name="role" label="角色">
            <Select options={[{ value: 'tenant_admin', label: '租户管理员' }, { value: 'tenant_user', label: '租户用户' }]} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
