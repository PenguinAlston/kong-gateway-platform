import { useMemo, useState } from 'react'
import { Button, Form, Input, InputNumber, Select, Table, Tabs, Tag, message } from 'antd'
import FormGrid from '../components/FormGrid'
import FormModal from '../components/FormModal'
import { PlusOutlined } from '@ant-design/icons'
import { alertEvents, alertRules, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import DangerConfirm from '../components/DangerConfirm'
import { matchesQuery } from '../utils/search'
import { confirmDiscard } from '../utils/unsaved'
import { formatTime } from '../utils/format'
import { isLoadFailedEmpty } from '../utils/listState'

export default function AlertsPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [historyLoading, setHistoryLoading] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  const [pending, setPending] = useState(null)
  const [saving, setSaving] = useState(false)
  const [query, setQuery] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [history, setHistory] = useState({ items: [], total: 0 })
  const [form] = Form.useForm()
  const { canWrite, environment } = useConsole()
  const debouncedQuery = useDebouncedValue(query)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setHistoryLoading(true)
    setError('')
    alertRules.list()
      .then((rows) => {
        if (!isCancelled()) setList(rows || [])
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
    alertEvents.list({ limit: 50, offset: 0 })
      .then((page) => {
        if (!isCancelled()) setHistory(page || { items: [], total: 0 })
      })
      .catch((err) => {
        if (!isCancelled()) {
          setError((current) => current || errorMessage(err, '加载告警历史失败'))
        }
      })
      .finally(() => {
        if (!isCancelled()) setHistoryLoading(false)
      })
  }
  useConsoleLoad(load, [reloadKey])

  const filteredRules = useMemo(
    () => list.filter((row) => matchesQuery([row.name, row.metric, row.webhook_url, row.id], debouncedQuery)),
    [list, debouncedQuery],
  )
  const filteredHistory = useMemo(
    () => (history.items || []).filter((row) => matchesQuery([row.rule_name, row.metric, row.status, row.message], debouncedQuery)),
    [history.items, debouncedQuery],
  )
  const hideRules = isLoadFailedEmpty(error, list)
  const hideHistory = isLoadFailedEmpty(error, history.items)

  const onCreate = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      await alertRules.create(values)
      message.success('规则已创建')
      setOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '创建失败'))
    } finally {
      setSaving(false)
    }
  }

  const onDelete = async () => {
    setSaving(true)
    try {
      await alertRules.remove(pending.id)
      message.success('已删除')
      setPending(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div>
      <PageHeader title="告警与历史" description="配置错误率和延迟阈值，并查看最近触发记录。" />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        {canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建告警</Button>}
        <ListSearch value={query} onChange={setQuery} placeholder="搜索规则、指标或 Webhook" />
      </div>
      <Tabs items={[
        { key: 'rules', label: '规则', children: hideRules ? null : (
          <Table
            rowKey="id"
            loading={loading}
            dataSource={filteredRules}
            size="middle"
            scroll={{ x: 960 }}
            locale={{
              emptyText: (
                <EmptyState
                  filtered={Boolean(debouncedQuery)}
                  onReset={() => setQuery('')}
                  onCreate={canWrite ? () => setOpen(true) : undefined}
                  createLabel="新建告警"
                  description={debouncedQuery ? undefined : '还没有告警规则'}
                />
              ),
            }}
            columns={[
              { title: '名称', dataIndex: 'name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
              { title: '指标', dataIndex: 'metric' },
              { title: '阈值', dataIndex: 'threshold', className: 'tabular-nums' },
              { title: '窗口(分钟)', dataIndex: 'window_minutes', className: 'tabular-nums' },
              { title: 'Webhook', dataIndex: 'webhook_url', render: (value) => <EllipsisText value={value} maxWidth={220} /> },
              { title: '启用', dataIndex: 'enabled', render: (v) => <Tag color={v ? 'green' : 'default'}>{v ? '是' : '否'}</Tag> },
              { title: '操作', width: 100, render: (_, row) => canWrite ? (
                <Button type="link" danger onClick={() => setPending(row)}>删除</Button>
              ) : null },
            ]}
          />
        ) },
        { key: 'history', label: '历史', children: hideHistory ? null : (
          <Table
            rowKey="id"
            loading={historyLoading}
            dataSource={filteredHistory}
            size="middle"
            pagination={false}
            locale={{ emptyText: <EmptyState filtered={Boolean(debouncedQuery)} onReset={() => setQuery('')} description={debouncedQuery ? undefined : '还没有告警历史'} /> }}
            columns={[
              { title: '时间', dataIndex: 'fired_at', className: 'timestamp-cell', render: formatTime },
              { title: '规则', dataIndex: 'rule_name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
              { title: '指标', dataIndex: 'metric' },
              { title: '阈值', dataIndex: 'threshold', className: 'tabular-nums' },
              { title: '当前值', dataIndex: 'value', className: 'tabular-nums' },
              { title: '状态', dataIndex: 'status', render: (value) => <Tag color={value === 'firing' ? 'red' : 'default'}>{value}</Tag> },
              { title: '说明', dataIndex: 'message', render: (value) => <EllipsisText value={value} maxWidth={240} /> },
            ]}
          />
        ) },
      ]} />
      <FormModal title="新建告警" open={open} onCancel={() => confirmDiscard(form, () => setOpen(false))} onOk={() => form.submit()} confirmLoading={saving} destroyOnClose>
        <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onCreate} initialValues={{ metric: 'error_rate', threshold: 5, window_minutes: 5 }}>
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入规则名称' }]}><Input /></Form.Item>
          <FormGrid>
            <Form.Item name="metric" label="指标">
              <Select options={[{ value: 'error_rate', label: '错误率 %' }, { value: 'latency_ms', label: '平均延迟 ms' }]} />
            </Form.Item>
            <Form.Item name="threshold" label="阈值" rules={[{ required: true, message: '请输入阈值' }]}><InputNumber style={{ width: '100%' }} /></Form.Item>
          </FormGrid>
          <Form.Item name="window_minutes" label="冷却窗口（分钟）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item
            name="webhook_url"
            label="Webhook URL"
            rules={[
              { required: true, message: '请输入 Webhook URL' },
              { type: 'url', message: '请输入合法的 URL' },
            ]}
          >
            <Input placeholder="https://hooks.example.com/alerts" />
          </Form.Item>
        </Form>
      </FormModal>
      <DangerConfirm
        open={Boolean(pending)}
        title="删除告警规则"
        environment={environment}
        confirmName={pending?.name}
        confirmLoading={saving}
        description="删除后该规则不再评估，历史记录仍会保留。"
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
