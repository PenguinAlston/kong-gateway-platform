import { useState } from 'react'
import { Alert, Badge, Button, Descriptions, Form, Input, Select, Space, Table, Tag, message } from 'antd'
import FormModal from '../components/FormModal'
import { EditOutlined, ReloadOutlined } from '@ant-design/icons'
import { clusters, currentUser, errorMessage } from '../api/client'
import PageHeader from '../components/PageHeader'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { confirmDiscard } from '../utils/unsaved'
import { formatTime } from '../utils/format'
import { isLoadFailedEmpty } from '../utils/listState'

function healthTag(status) {
  if (status === 'healthy') return <Tag color="green">健康</Tag>
  if (status === 'unhealthy') return <Tag color="red">不健康</Tag>
  return <Tag>未知</Tag>
}

export default function ClustersPage() {
  const isAdmin = currentUser()?.role === 'platform_admin'
  const [list, setList] = useState([])
  const [health, setHealth] = useState(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [saving, setSaving] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()

  const load = (isCancelled = () => false) => {
    if (!isAdmin) return
    setLoading(true)
    setError('')
    Promise.all([
      clusters.list(),
      clusters.defaultHealth().catch(() => null),
    ])
      .then(([rows, healthRow]) => {
        if (isCancelled()) return
        setList(rows || [])
        setHealth(healthRow)
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [reloadKey, isAdmin])

  const openEdit = (row) => {
    setEditing(row)
    form.setFieldsValue({
      admin_url: row.admin_url,
      proxy_url: row.proxy_url,
      status: row.status,
      auth_type: row.auth_type || 'none',
      auth_username: row.auth_username,
      auth_api_key_header: row.auth_api_key_header || 'apikey',
      auth_token: '',
      auth_password: '',
      auth_api_key: '',
    })
    setOpen(true)
  }

  const onSave = async (values) => {
    if (saving || !editing) return
    setSaving(true)
    try {
      const payload = {
        admin_url: values.admin_url,
        proxy_url: values.proxy_url,
        status: values.status,
        auth_type: values.auth_type,
        auth_username: values.auth_username,
        auth_api_key_header: values.auth_api_key_header,
      }
      if (values.auth_token) payload.auth_token = values.auth_token
      if (values.auth_password) payload.auth_password = values.auth_password
      if (values.auth_api_key) payload.auth_api_key = values.auth_api_key
      await clusters.update(editing.id, payload)
      message.success('集群已更新')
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

  if (!isAdmin) {
    return (
      <div>
        <PageHeader title="网关集群" description="只有平台管理员可以查看和编辑默认 Gateway Cluster。" />
        <Alert type="warning" showIcon message="当前账号不能管理集群。" />
      </div>
    )
  }

  const defaultCluster = list.find((row) => row.name === 'default') || list[0]

  return (
    <div>
      <PageHeader
        title="网关集群"
        description="管理默认 Gateway Cluster 的 Admin URL、认证和状态。当前仍是单集群，不做跨集群调度。"
        extra={<Button icon={<ReloadOutlined />} onClick={() => setReloadKey((value) => value + 1)}>刷新健康状态</Button>}
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      {defaultCluster ? (
        <Descriptions
          bordered
          size="small"
          column={2}
          style={{ marginBottom: 16 }}
          title="默认集群健康"
        >
          <Descriptions.Item label="总体">{healthTag(health?.status)}</Descriptions.Item>
          <Descriptions.Item label="最近检查">{formatTime(health?.last_health_at || defaultCluster.last_health_at)}</Descriptions.Item>
          <Descriptions.Item label="Control Plane">
            <Space>
              {healthTag(health?.control_plane?.status)}
              <EllipsisText value={health?.control_plane?.endpoint || defaultCluster.admin_url} maxWidth={280} />
            </Space>
          </Descriptions.Item>
          <Descriptions.Item label="Data Plane">
            <Space>
              {healthTag(health?.data_plane?.status)}
              <EllipsisText value={health?.data_plane?.endpoint || defaultCluster.proxy_url} maxWidth={280} />
            </Space>
          </Descriptions.Item>
        </Descriptions>
      ) : null}
      {health?.control_plane?.error || health?.data_plane?.error ? (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 16 }}
          message="集群探测失败"
          description={[health?.control_plane?.error, health?.data_plane?.error].filter(Boolean).join('；')}
        />
      ) : null}
      {isLoadFailedEmpty(error, list) ? null : (
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        locale={{ emptyText: <EmptyState description="还没有网关集群" /> }}
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: 'Admin URL', dataIndex: 'admin_url', render: (value) => <EllipsisText value={value} maxWidth={240} /> },
          { title: '认证', dataIndex: 'auth_type', render: (value, row) => (
            <Space>
              <Tag>{value || 'none'}</Tag>
              {row.auth_configured ? <Badge status="success" text="已配置" /> : <Badge status="default" text="使用进程配置" />}
            </Space>
          ) },
          { title: '状态', dataIndex: 'status', width: 100, render: (value) => <Tag color={value === 'active' ? 'green' : 'default'}>{value}</Tag> },
          { title: '最近健康检查', dataIndex: 'last_health_at', render: formatTime },
          { title: '操作', width: 100, render: (_, row) => (
            <Button type="link" icon={<EditOutlined />} onClick={() => openEdit(row)}>编辑</Button>
          ) },
        ]}
      />
      )}
      <FormModal
        title="编辑默认集群"
        open={open}
        onCancel={() => confirmDiscard(form, () => { setOpen(false); setEditing(null) })}
        onOk={() => form.submit()}
        confirmLoading={saving}
        destroyOnClose
      >
        <Form form={form} layout="vertical" onFinish={onSave}>
          <Form.Item name="admin_url" label="Admin URL" rules={[{ required: true, message: '请输入 Admin URL' }]}>
            <Input placeholder="http://kong:8001" />
          </Form.Item>
          <Form.Item name="proxy_url" label="Proxy URL">
            <Input placeholder="http://kong:8000" />
          </Form.Item>
          <Form.Item name="status" label="状态" rules={[{ required: true, message: '请选择状态' }]}>
            <Select options={[{ value: 'active', label: 'active' }, { value: 'disabled', label: 'disabled' }]} />
          </Form.Item>
          <Form.Item name="auth_type" label="Admin 认证" rules={[{ required: true, message: '请选择认证方式' }]}>
            <Select options={[
              { value: 'none', label: '无（回退到进程配置）' },
              { value: 'token', label: 'Token' },
              { value: 'basic', label: 'Basic' },
              { value: 'api_key', label: 'API Key' },
            ]} />
          </Form.Item>
          <Form.Item noStyle shouldUpdate={(prev, next) => prev.auth_type !== next.auth_type}>
            {() => {
              const authType = form.getFieldValue('auth_type')
              if (authType === 'token') {
                return (
                  <Form.Item name="auth_token" label="Token" extra="留空则保留已保存的密钥，接口不会回显。">
                    <Input.Password autoComplete="new-password" />
                  </Form.Item>
                )
              }
              if (authType === 'basic') {
                return (
                  <>
                    <Form.Item name="auth_username" label="用户名"><Input autoComplete="off" /></Form.Item>
                    <Form.Item name="auth_password" label="密码" extra="留空则保留已保存的密钥，接口不会回显。">
                      <Input.Password autoComplete="new-password" />
                    </Form.Item>
                  </>
                )
              }
              if (authType === 'api_key') {
                return (
                  <>
                    <Form.Item name="auth_api_key_header" label="Header"><Input placeholder="apikey" /></Form.Item>
                    <Form.Item name="auth_api_key" label="API Key" extra="留空则保留已保存的密钥，接口不会回显。">
                      <Input.Password autoComplete="new-password" />
                    </Form.Item>
                  </>
                )
              }
              return null
            }}
          </Form.Item>
        </Form>
      </FormModal>
    </div>
  )
}
