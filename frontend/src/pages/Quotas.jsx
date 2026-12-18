import { useEffect, useState } from 'react'
import { Button, Card, Form, InputNumber, Select, Space, Statistic, message } from 'antd'
import { currentUser, errorMessage, quotas, routes, tenants } from '../api/client'
import { useConsole } from '../context/ConsoleContext'

export default function QuotasPage() {
  const [quota, setQuota] = useState(null)
  const [routeList, setRouteList] = useState([])
  const [form] = Form.useForm()
  const [quotaForm] = Form.useForm()
  const isAdmin = currentUser()?.role === 'platform_admin'
  const { environment, epoch, canWrite } = useConsole()

  const load = () => {
    quotas.get()
      .then((data) => {
        setQuota(data)
        quotaForm.setFieldsValue({ quota_routes: data.quota_routes, quota_qps: data.quota_qps })
      })
      .catch((err) => message.error(errorMessage(err, '请先在顶部选择租户')))
    routes.list(environment || undefined).then((rows) => setRouteList(rows || [])).catch(() => setRouteList([]))
  }
  useEffect(load, [quotaForm, environment, epoch])

  const onRate = async (values) => {
    try {
      await routes.setRateLimit(values.route_id, { second: values.second, minute: values.minute || 0 })
      message.success('限流已同步到 Kong')
    } catch (err) {
      message.error(errorMessage(err, '更新失败'))
    }
  }

  const onQuota = async (values) => {
    try {
      await tenants.updateQuota(quota.tenant_id, values)
      message.success('配额已更新')
      load()
    } catch (err) {
      message.error(errorMessage(err, '更新配额失败'))
    }
  }

  return (
    <Space direction="vertical" size="large" style={{ width: '100%' }}>
      <Card title="租户配额">
        <Space size="large">
          <Statistic title="路由用量" value={quota ? `${quota.route_count} / ${quota.quota_routes}` : '-'} />
          <Statistic title="QPS 上限" value={quota?.quota_qps ?? '-'} />
        </Space>
        {isAdmin && canWrite && quota && (
          <Form form={quotaForm} layout="inline" style={{ marginTop: 16 }} onFinish={onQuota}>
            <Form.Item name="quota_routes" label="路由配额"><InputNumber min={0} /></Form.Item>
            <Form.Item name="quota_qps" label="QPS"><InputNumber min={0} /></Form.Item>
            <Button type="primary" htmlType="submit">保存</Button>
          </Form>
        )}
      </Card>
      <Card title="路由限流">
        <Form form={form} layout="vertical" onFinish={onRate} style={{ maxWidth: 480 }}>
          <Form.Item name="route_id" label="路由" rules={[{ required: true }]}>
            <Select options={routeList.map((item) => ({ value: item.id, label: `${item.name} (${item.environment})` }))} />
          </Form.Item>
          <Form.Item name="second" label="每秒请求数" rules={[{ required: true }]}><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="minute" label="每分钟请求数"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
          {canWrite && <Button type="primary" htmlType="submit">同步到 Kong</Button>}
        </Form>
      </Card>
    </Space>
  )
}
