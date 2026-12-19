import { useState } from 'react'
import { Button, Card, Form, InputNumber, Select, Skeleton, Space, Statistic, message } from 'antd'
import { currentUser, errorMessage, quotas, routes, tenants } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import LiveSyncNotice from '../components/LiveSyncNotice'

export default function QuotasPage() {
  const [quota, setQuota] = useState(null)
  const [routeList, setRouteList] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [savingQuota, setSavingQuota] = useState(false)
  const [savingRate, setSavingRate] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const [quotaForm] = Form.useForm()
  const isAdmin = currentUser()?.role === 'platform_admin'
  const { environment, canWrite } = useConsole()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    quotas.get()
      .then((data) => {
        if (isCancelled()) return
        setQuota(data)
        quotaForm.setFieldsValue({ quota_routes: data.quota_routes, quota_qps: data.quota_qps })
      })
      .catch((err) => {
        if (!isCancelled()) {
          setQuota(null)
          setError(errorMessage(err, '请先在顶部选择租户'))
        }
      })
    routes.list(environment || undefined)
      .then((rows) => {
        if (!isCancelled()) setRouteList(rows || [])
      })
      .catch((err) => {
        if (!isCancelled()) {
          setRouteList([])
          setError((current) => current || errorMessage(err, '加载路由失败'))
        }
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [quotaForm, reloadKey])

  const onRate = async (values) => {
    if (savingRate) return
    setSavingRate(true)
    try {
      await routes.setRateLimit(values.route_id, { second: values.second, minute: values.minute || 0 })
      message.success('限流已同步到 Kong')
    } catch (err) {
      message.error(errorMessage(err, '更新失败'))
    } finally {
      setSavingRate(false)
    }
  }

  const onQuota = async (values) => {
    if (savingQuota) return
    setSavingQuota(true)
    try {
      await tenants.updateQuota(quota.tenant_id, values)
      message.success('配额已更新')
      load()
    } catch (err) {
      message.error(errorMessage(err, '更新配额失败'))
    } finally {
      setSavingQuota(false)
    }
  }

  return (
    <Space direction="vertical" size="large" style={{ width: '100%' }}>
      <PageHeader title="配额与限流" description="查看租户路由/QPS 配额，并把路由限流同步到 Kong。" />
      <LiveSyncNotice resource="配额和路由限流" />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <Card title="租户配额">
        {loading ? <Skeleton active /> : (
          <Space size="large">
            <Statistic title="路由用量" value={quota ? `${quota.route_count} / ${quota.quota_routes}` : '-'} />
            <Statistic title="QPS 上限" value={quota?.quota_qps ?? '-'} />
          </Space>
        )}
        {isAdmin && canWrite && quota && (
          <Form form={quotaForm} layout="inline" style={{ marginTop: 16 }} onFinish={onQuota}>
            <Form.Item name="quota_routes" label="路由配额"><InputNumber min={0} /></Form.Item>
            <Form.Item name="quota_qps" label="QPS"><InputNumber min={0} /></Form.Item>
            <Button type="primary" htmlType="submit" loading={savingQuota}>保存</Button>
          </Form>
        )}
      </Card>
      <Card title="路由限流">
        <Form form={form} layout="vertical" validateTrigger="onBlur" onFinish={onRate} style={{ maxWidth: 480 }}>
          <Form.Item name="route_id" label="路由" rules={[{ required: true, message: '请选择路由' }]}>
            <Select
              showSearch
              optionFilterProp="label"
              options={routeList.map((item) => ({ value: item.id, label: `${item.name} (${item.environment})` }))}
            />
          </Form.Item>
          <Form.Item name="second" label="每秒请求数" rules={[{ required: true, message: '请输入每秒请求数' }]}><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="minute" label="每分钟请求数"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
          {canWrite && <Button type="primary" htmlType="submit" loading={savingRate}>同步到 Kong</Button>}
        </Form>
      </Card>
    </Space>
  )
}
