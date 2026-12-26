import { useEffect, useState } from 'react'
import { Alert, Button, Form, Input, InputNumber, Select, Table, Tag, message } from 'antd'
import FormGrid from './FormGrid'
import FormModal from './FormModal'
import { PlusOutlined } from '@ant-design/icons'
import { Link } from 'react-router-dom'
import { errorMessage, gatewayUpstreams, services } from '../api/client'
import DangerConfirm from './DangerConfirm'
import EmptyState from './EmptyState'
import LoadError from './LoadError'
import EllipsisText from './EllipsisText'
import TableRowActions from './TableRowActions'
import { deleteHint, saveHint } from '../utils/lifecycle'

export default function ServiceUpstreamPanel({ service, canWrite, liveSync, onChanged }) {
  const [upstream, setUpstream] = useState(null)
  const [targets, setTargets] = useState([])
  const [health, setHealth] = useState(null)
  const [options, setOptions] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const [open, setOpen] = useState(false)
  const [pending, setPending] = useState(null)
  const [confirming, setConfirming] = useState(false)
  const [form] = Form.useForm()
  const [attachForm] = Form.useForm()

  const load = () => {
    if (!service) return
    setLoading(true)
    setError('')
    const upstreamID = service.upstream_id
    Promise.all([
      gatewayUpstreams.list(service.environment),
      upstreamID ? gatewayUpstreams.get(upstreamID) : Promise.resolve(null),
      upstreamID ? gatewayUpstreams.listTargets(upstreamID) : Promise.resolve([]),
      upstreamID ? gatewayUpstreams.health(upstreamID).catch(() => null) : Promise.resolve(null),
    ])
      .then(([rows, current, targetRows, healthRow]) => {
        setOptions(rows || [])
        setUpstream(current)
        setTargets(targetRows || [])
        setHealth(healthRow)
      })
      .catch((err) => setError(errorMessage(err, '加载负载均衡失败')))
      .finally(() => setLoading(false))
  }

  useEffect(() => {
    load()
  }, [service?.id, service?.upstream_id, service?.environment])

  const refresh = () => {
    load()
    onChanged?.()
  }

  const onEnable = async () => {
    if (saving) return
    setSaving(true)
    try {
      await services.enableLoadBalance(service.id)
      message.success(liveSync === false ? '已保存负载均衡草稿' : '已启用负载均衡，并同步到 Kong')
      refresh()
    } catch (err) {
      message.error(errorMessage(err, '启用负载均衡失败'))
    } finally {
      setSaving(false)
    }
  }

  const onAttach = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      await services.attachUpstream(service.id, values)
      message.success(liveSync === false ? '已保存 Upstream 绑定' : '已绑定 Upstream，并同步到 Kong')
      refresh()
    } catch (err) {
      message.error(errorMessage(err, '绑定 Upstream 失败'))
    } finally {
      setSaving(false)
    }
  }

  const onDetach = async () => {
    if (saving) return
    setSaving(true)
    try {
      await services.detachUpstream(service.id)
      message.success(liveSync === false ? '已取消绑定，需 Deploy 后生效' : '已取消绑定，服务重新使用主机地址')
      refresh()
    } catch (err) {
      message.error(errorMessage(err, '取消绑定失败'))
    } finally {
      setSaving(false)
    }
  }

  const onSaveTarget = async (values) => {
    if (saving || !upstream) return
    setSaving(true)
    try {
      await gatewayUpstreams.createTarget(upstream.id, values)
      message.success(liveSync === false ? '已保存 Target 草稿' : 'Target 已同步到 Kong')
      setOpen(false)
      form.resetFields()
      refresh()
    } catch (err) {
      message.error(errorMessage(err, '保存 Target 失败'))
    } finally {
      setSaving(false)
    }
  }

  const onDeleteTarget = async () => {
    if (!pending || !upstream) return
    setConfirming(true)
    try {
      await gatewayUpstreams.removeTarget(upstream.id, pending.id)
      message.success('已删除')
      setPending(null)
      refresh()
    } catch (err) {
      message.error(errorMessage(err, '删除 Target 失败'))
    } finally {
      setConfirming(false)
    }
  }

  if (!service) return null

  return (
    <div>
      {error ? <LoadError message={error} onRetry={load} /> : null}
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="可选：用 Kong Upstream / Target 做后端负载均衡"
        description={`未绑定时，Service 继续使用主机和端口。绑定后 Kong Service.host 指向 Upstream 名称，流量按 Target 分发。${saveHint(service.environment, liveSync)}`}
      />
      {!service.upstream_id ? (
        <>
          <EmptyState description="该服务仍使用单一主机地址，尚未启用负载均衡" />
          {canWrite && (
            <div style={{ marginTop: 16, display: 'flex', gap: 12, flexWrap: 'wrap' }}>
              <Button type="primary" loading={saving} onClick={onEnable}>用当前主机启用负载均衡</Button>
              <Form form={attachForm} layout="inline" onFinish={onAttach}>
                <Form.Item name="upstream_id" rules={[{ required: true, message: '请选择 Upstream' }]}>
                  <Select
                    placeholder="绑定已有 Upstream"
                    style={{ minWidth: 220 }}
                    options={options.map((item) => ({ value: item.id, label: item.name }))}
                    onDropdownVisibleChange={(visible) => { if (visible) load() }}
                  />
                </Form.Item>
                <Button htmlType="submit" loading={saving}>绑定</Button>
              </Form>
            </div>
          )}
        </>
      ) : (
        <>
          <p>
            Upstream <Tag>{upstream?.name || service.upstream_id}</Tag>
            算法 <Tag>{upstream?.algorithm || 'round-robin'}</Tag>
            {upstream?.id ? <Link to={`/upstreams/${upstream.id}`}>打开 Upstream 详情</Link> : null}
          </p>
          {canWrite && (
            <div style={{ marginBottom: 16, display: 'flex', gap: 12 }}>
              <Button type="primary" icon={<PlusOutlined />} onClick={() => { form.resetFields(); setOpen(true) }}>添加 Target</Button>
              <Button loading={saving} onClick={onDetach}>取消绑定，恢复主机地址</Button>
            </div>
          )}
          <Table
            rowKey="id"
            size="small"
            loading={loading}
            dataSource={targets}
            pagination={false}
            locale={{ emptyText: <EmptyState description="还没有 Target" /> }}
            columns={[
              { title: '地址', dataIndex: 'target', render: (value) => <EllipsisText value={value} maxWidth={240} /> },
              { title: '权重', dataIndex: 'weight', width: 80, className: 'tabular-nums' },
              { title: '管理状态', dataIndex: 'status', width: 100, render: (value) => <Tag>{value || 'enabled'}</Tag> },
              {
                title: '健康状态',
                width: 110,
                render: (_, row) => {
                  const item = (health?.targets || []).find((entry) => entry.target_id === row.id)
                  return <Tag>{item?.health_status || row.last_health_status || 'unknown'}</Tag>
                },
              },
              {
                title: '操作',
                width: 100,
                render: (_, row) => canWrite ? (
                  <TableRowActions>
                    <Button type="link" danger className="danger-action" onClick={() => setPending(row)}>删除</Button>
                  </TableRowActions>
                ) : null,
              },
            ]}
          />
        </>
      )}
      <FormModal
        title="添加 Target"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={() => form.submit()}
        confirmLoading={saving}
        destroyOnClose
      >
        <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onSaveTarget} initialValues={{ weight: 100 }}>
          <FormGrid>
            <Form.Item name="target" label="地址" rules={[{ required: true, message: '请输入 host:port' }]}>
              <Input placeholder="backend.internal:8080" autoComplete="off" />
            </Form.Item>
            <Form.Item name="weight" label="权重"><InputNumber min={0} max={65535} style={{ width: '100%' }} /></Form.Item>
          </FormGrid>
        </Form>
      </FormModal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除 Target"
        environment={service.environment}
        confirmName={pending?.target}
        confirmLoading={confirming}
        description={deleteHint(liveSync, '删除后 Kong 上的 Target 会立即移除。', '删除只更新期望配置，需 Deploy 后才会从 Kong 移除。')}
        onCancel={() => setPending(null)}
        onConfirm={onDeleteTarget}
      />
    </div>
  )
}
