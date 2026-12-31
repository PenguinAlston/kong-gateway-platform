import { useState } from 'react'
import { useParams } from 'react-router-dom'
import {
  Alert,
  Button,
  Descriptions,
  Form,
  Input,
  InputNumber,
  Select,
  Table,
  Tabs,
  Tag,
  message,
} from 'antd'
import FormGrid from '../components/FormGrid'
import FormModal from '../components/FormModal'
import { PlusOutlined } from '@ant-design/icons'
import { errorMessage, gatewayUpstreams } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import EllipsisText from '../components/EllipsisText'
import TableRowActions from '../components/TableRowActions'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import useDetailTab from '../hooks/useDetailTab'
import { deleteHint, saveHint } from '../utils/lifecycle'
import MotionSwitch from '../components/MotionSwitch'

function healthColor(status) {
  if (status === 'healthy') return 'green'
  if (status === 'unhealthy') return 'red'
  return 'default'
}

export default function UpstreamDetailPage() {
  const { id } = useParams()
  const { canWrite, liveSync } = useConsole()
  const [activeTab, setActiveTab] = useDetailTab(
    ['overview', 'targets', 'lb', 'health', 'failover', 'metrics'],
    'overview',
  )
  const [upstream, setUpstream] = useState(null)
  const [targets, setTargets] = useState([])
  const [health, setHealth] = useState(null)
  const [metrics, setMetrics] = useState(null)
  const [capabilities, setCapabilities] = useState(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [open, setOpen] = useState(false)
  const [pending, setPending] = useState(null)
  const [confirming, setConfirming] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const [healthForm] = Form.useForm()
  const [lbForm] = Form.useForm()
  const [failoverForm] = Form.useForm()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      gatewayUpstreams.get(id),
      gatewayUpstreams.listTargets(id),
      gatewayUpstreams.health(id),
      gatewayUpstreams.metrics(id),
      gatewayUpstreams.capabilities(),
    ])
      .then(([row, targetRows, healthRow, metricRow, caps]) => {
        if (isCancelled()) return
        setUpstream(row)
        setTargets(targetRows || [])
        setHealth(healthRow)
        setMetrics(metricRow)
        setCapabilities(caps)
        healthForm.setFieldsValue(row.health_check || {})
        lbForm.setFieldsValue(row)
        failoverForm.setFieldsValue(row)
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载 Upstream 失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [id, reloadKey])

  const healthByTarget = Object.fromEntries((health?.targets || []).map((item) => [item.target_id, item]))

  const onSaveTarget = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      await gatewayUpstreams.createTarget(id, values)
      message.success(liveSync === false ? '已保存 Target 草稿' : 'Target 已保存')
      setOpen(false)
      form.resetFields()
      setReloadKey((value) => value + 1)
    } catch (err) {
      message.error(errorMessage(err, '保存 Target 失败'))
    } finally {
      setSaving(false)
    }
  }

  const onToggleTarget = async (row, enabled) => {
    try {
      await gatewayUpstreams.updateTarget(id, row.id, { enabled, weight: row.weight, target: row.target, name: row.name })
      message.success(enabled ? '已启用节点' : '已禁用节点，流量权重将变为 0')
      setReloadKey((value) => value + 1)
    } catch (err) {
      message.error(errorMessage(err, '更新节点失败'))
    }
  }

  const onDeleteTarget = async () => {
    if (!pending) return
    setConfirming(true)
    try {
      await gatewayUpstreams.removeTarget(id, pending.id)
      message.success('已删除')
      setPending(null)
      setReloadKey((value) => value + 1)
    } catch (err) {
      message.error(errorMessage(err, '删除 Target 失败'))
    } finally {
      setConfirming(false)
    }
  }

  const saveSection = async (action, success) => {
    if (saving) return
    setSaving(true)
    try {
      await action()
      message.success(success)
      setReloadKey((value) => value + 1)
    } catch (err) {
      message.error(errorMessage(err, '保存失败'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div>
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <PageHeader
        breadcrumbs={[
          { label: 'Upstream 列表', to: '/upstreams' },
          { label: upstream?.display_name || upstream?.name || 'Upstream 详情' },
        ]}
        title={upstream?.display_name || upstream?.name || 'Upstream 详情'}
        description={`管理状态和健康状态分开显示。未发布的配置不会显示为已生效。${saveHint(upstream?.environment, liveSync)}`}
      />
      <Tabs
        activeKey={activeTab}
        onChange={setActiveTab}
        items={[
          {
            key: 'overview',
            label: 'Overview',
            children: (
              <Descriptions bordered size="small" column={2}>
                <Descriptions.Item label="名称">{upstream?.name || '-'}</Descriptions.Item>
                <Descriptions.Item label="算法">{upstream?.algorithm || '-'}</Descriptions.Item>
                <Descriptions.Item label="关联 Service">{(upstream?.services || []).join(', ') || '-'}</Descriptions.Item>
                <Descriptions.Item label="同步状态">{upstream?.sync_state || '-'}</Descriptions.Item>
                <Descriptions.Item label="Targets">{upstream?.target_count ?? targets.length}</Descriptions.Item>
                <Descriptions.Item label="健康 / 不健康">
                  {upstream?.health_observed ? `${upstream.healthy_count} / ${upstream.unhealthy_count}` : '尚未观测'}
                </Descriptions.Item>
                <Descriptions.Item label="描述" span={2}>{upstream?.description || '-'}</Descriptions.Item>
              </Descriptions>
            ),
          },
          {
            key: 'targets',
            label: 'Targets',
            children: (
              <>
                {canWrite ? <Button type="primary" icon={<PlusOutlined />} style={{ marginBottom: 16 }} onClick={() => { form.resetFields(); setOpen(true) }}>添加 Target</Button> : null}
                <Table
                  rowKey="id"
                  loading={loading}
                  dataSource={targets}
                  pagination={false}
                  locale={{ emptyText: <EmptyState description="还没有 Target" /> }}
                  columns={[
                    { title: '节点', render: (_, row) => <EllipsisText value={row.name || row.target} maxWidth={180} /> },
                    { title: '地址', dataIndex: 'target' },
                    { title: '权重', dataIndex: 'weight', width: 80, className: 'tabular-nums' },
                    { title: '管理状态', dataIndex: 'status', width: 110, render: (value) => <Tag>{value}</Tag> },
                    {
                      title: '健康状态',
                      render: (_, row) => {
                        const item = healthByTarget[row.id]
                        return (
                          <>
                            <Tag color={healthColor(item?.health_status)}>{item?.health_status || 'unknown'}</Tag>
                            {item?.reason ? <div>{item.reason}</div> : null}
                          </>
                        )
                      },
                    },
                    {
                      title: '操作',
                      width: 180,
                      render: (_, row) => canWrite ? (
                        <TableRowActions>
                          <Button type="link" onClick={() => onToggleTarget(row, row.status === 'disabled')}>{row.status === 'disabled' ? '启用' : '禁用'}</Button>
                          <Button type="link" danger className="danger-action" onClick={() => setPending(row)}>删除</Button>
                        </TableRowActions>
                      ) : null,
                    },
                  ]}
                />
              </>
            ),
          },
          {
            key: 'lb',
            label: 'Load Balancing',
            children: (
              <Form form={lbForm} layout="vertical" onFinish={(values) => saveSection(() => gatewayUpstreams.update(id, values), liveSync === false ? '已保存负载均衡草稿' : '负载均衡已保存')}>
                <Form.Item name="algorithm" label="算法">
                  <Select options={(capabilities?.algorithms || []).filter((item) => item.supported).map((item) => ({ value: item.id, label: item.id }))} />
                </Form.Item>
                <Form.Item name="hash_on" label="Hash 来源"><Select options={['none', 'consumer', 'ip', 'header', 'cookie'].map((value) => ({ value }))} /></Form.Item>
                <Form.Item name="hash_on_header" label="Hash Header"><Input /></Form.Item>
                <Form.Item name="slots" label="Slots"><InputNumber min={10} max={65536} style={{ width: '100%' }} /></Form.Item>
                {canWrite ? <Button type="primary" htmlType="submit" loading={saving}>保存</Button> : null}
              </Form>
            ),
          },
          {
            key: 'health',
            label: 'Health Checks',
            children: (
              <>
                <Alert
                  style={{ marginBottom: 16 }}
                  type={health?.observed ? 'success' : 'warning'}
                  showIcon
                  message={health?.observed ? '健康状态已读取' : (health?.reason || '健康状态尚未观测')}
                />
                <Form form={healthForm} layout="vertical" onFinish={(values) => saveSection(() => gatewayUpstreams.updateHealthCheck(id, values), liveSync === false ? '已保存健康检查草稿' : '健康检查已保存')}>
                  <Form.Item name="active_enabled" label="主动健康检查" valuePropName="checked"><MotionSwitch /></Form.Item>
                  <Form.Item name="active_type" label="协议"><Select options={['http', 'https', 'tcp'].map((value) => ({ value }))} /></Form.Item>
                  <Form.Item name="active_http_path" label="路径"><Input /></Form.Item>
                  <Form.Item name="healthy_interval" label="健康节点检查间隔"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                  <Form.Item name="unhealthy_interval" label="不健康节点检查间隔"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                  <Form.Item name="active_timeout" label="检查超时"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                  <Form.Item name="healthy_successes" label="恢复所需成功次数"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                  <Form.Item name="unhealthy_http_failures" label="HTTP 失败阈值"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                  <Form.Item name="passive_enabled" label="被动健康检查" valuePropName="checked"><MotionSwitch /></Form.Item>
                  {canWrite ? <Button type="primary" htmlType="submit" loading={saving}>保存</Button> : null}
                </Form>
              </>
            ),
          },
          {
            key: 'failover',
            label: 'Failover',
            children: (
              <>
                <Alert
                  style={{ marginBottom: 16 }}
                  type="info"
                  showIcon
                  message="超时和重试写到关联 Service"
                  description="Kong Service.retries 会在代理失败时重试。它不按 GET/POST 区分，也不保证下一次选到不同节点。非幂等请求重试不会显示为已由 Kong 执行。"
                />
                <Form form={failoverForm} layout="vertical" onFinish={(values) => saveSection(() => gatewayUpstreams.updateFailover(id, values), liveSync === false ? '已保存故障转移草稿' : '超时和重试已保存')}>
                  <Form.Item name="retries" label="最大重试次数"><InputNumber min={1} max={10} style={{ width: '100%' }} /></Form.Item>
                  <Form.Item name="connect_timeout" label="连接超时（毫秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                  <Form.Item name="read_timeout" label="读取超时（毫秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                  <Form.Item name="write_timeout" label="写入超时（毫秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                  {canWrite ? <Button type="primary" htmlType="submit" loading={saving}>保存</Button> : null}
                </Form>
              </>
            ),
          },
          {
            key: 'metrics',
            label: 'Metrics',
            children: (
              <Alert
                type="warning"
                showIcon
                message="当前没有节点级流量指标来源"
                description={metrics?.reason || 'Kong Admin API 不提供每个 Target 的请求量、错误率和延迟。'}
              />
            ),
          },
        ]}
      />
      <FormModal title="添加 Target" open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} confirmLoading={saving} destroyOnClose>
        <Form form={form} layout="vertical" onFinish={onSaveTarget} initialValues={{ weight: 100, enabled: true }}>
          <FormGrid>
            <Form.Item name="name" label="节点名称"><Input /></Form.Item>
            <Form.Item name="target" label="地址" rules={[{ required: true, message: '请输入 host:port' }]}><Input placeholder="10.0.0.11:8080" /></Form.Item>
          </FormGrid>
          <FormGrid>
            <Form.Item name="weight" label="权重"><InputNumber min={1} max={65535} style={{ width: '100%' }} /></Form.Item>
            <Form.Item name="enabled" label="启用" valuePropName="checked"><MotionSwitch /></Form.Item>
          </FormGrid>
        </Form>
      </FormModal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除 Target"
        environment={upstream?.environment}
        confirmName={pending?.target}
        confirmLoading={confirming}
        description={deleteHint(liveSync, '删除后立即生效。', '删除只更新期望配置，需发布后才会生效。')}
        onCancel={() => setPending(null)}
        onConfirm={onDeleteTarget}
      />
    </div>
  )
}
