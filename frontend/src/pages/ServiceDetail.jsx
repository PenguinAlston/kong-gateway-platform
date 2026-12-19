import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { Alert, Button, Card, Descriptions, Form, Input, InputNumber, Select, Skeleton, Table, Tabs, Tag, message } from 'antd'
import { ArrowLeftOutlined } from '@ant-design/icons'
import { errorMessage, plugins, quotas, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DebugPanel from '../components/DebugPanel'
import LiveSyncNotice from '../components/LiveSyncNotice'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import EllipsisText from '../components/EllipsisText'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { isSystemPlugin, parseList } from '../utils/format'

export default function ServiceDetailPage() {
  const { id } = useParams()
  const { environment, canWrite } = useConsole()
  const [service, setService] = useState(null)
  const [routeList, setRouteList] = useState([])
  const [pluginList, setPluginList] = useState([])
  const [quota, setQuota] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [savingRoute, setSavingRoute] = useState(false)
  const [savingRate, setSavingRate] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const [rateForm] = Form.useForm()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      services.get(id),
      routes.list(environment || undefined),
      plugins.list(environment || undefined),
      quotas.get().catch(() => null),
    ])
      .then(([row, routeRows, pluginRows, quotaRow]) => {
        if (isCancelled()) return
        setService(row)
        setRouteList((routeRows || []).filter((item) => item.service_id === id))
        setPluginList((pluginRows || []).filter((item) => item.service_id === id))
        setQuota(quotaRow)
      })
      .catch((err) => {
        if (isCancelled()) return
        setService(null)
        setRouteList([])
        setPluginList([])
        setError(errorMessage(err, '加载服务详情失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [id, reloadKey])

  const onRoute = async (values) => {
    if (savingRoute) return
    setSavingRoute(true)
    try {
      await routes.create({
        ...values,
        service_id: id,
        environment: service?.environment || environment,
        paths: String(values.paths || '').split('\n').map((item) => item.trim()).filter(Boolean),
        methods: values.methods || [],
      })
      message.success('路由已创建，并同步到 Kong')
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '创建路由失败'))
    } finally {
      setSavingRoute(false)
    }
  }

  const onRate = async (values) => {
    if (savingRate) return
    setSavingRate(true)
    try {
      await routes.setRateLimit(values.route_id, { second: values.second, minute: values.minute || 0 })
      message.success('限流已同步到 Kong')
    } catch (err) {
      message.error(errorMessage(err, '更新限流失败'))
    } finally {
      setSavingRate(false)
    }
  }

  const firstPath = parseList(routeList[0]?.paths)[0] || '/'

  return (
    <div>
      <div style={{ marginBottom: 16 }}>
        <Link to="/services"><ArrowLeftOutlined /> 返回服务列表</Link>
      </div>
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      {loading && !service ? <Skeleton active paragraph={{ rows: 6 }} /> : (
        <>
          <PageHeader title={service?.name || '服务详情'} description="查看该服务的路由、插件、限流，并做在线测试。" />
          <LiveSyncNotice resource="该服务的路由、插件和限流" />
          <Descriptions size="small" style={{ marginBottom: 16 }} column={3}>
            <Descriptions.Item label="环境">{service?.environment || '-'}</Descriptions.Item>
            <Descriptions.Item label="上游">
              <EllipsisText value={service ? `${service.protocol}://${service.host}:${service.port}${service.path}` : '-'} maxWidth={360} />
            </Descriptions.Item>
            <Descriptions.Item label="状态">{service?.status ? <Tag color={service.status === 'active' ? 'green' : 'default'}>{service.status}</Tag> : '-'}</Descriptions.Item>
          </Descriptions>
          <Tabs
            items={[
              {
                key: 'routes',
                label: '路由',
                children: (
                  <>
                    <Table
                      rowKey="id"
                      size="small"
                      loading={loading}
                      dataSource={routeList}
                      pagination={false}
                      locale={{ emptyText: <EmptyState description="该服务还没有路由" /> }}
                      columns={[
                        { title: '名称', dataIndex: 'name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
                        { title: '路径', dataIndex: 'paths', render: (value) => parseList(value).map((item) => <Tag key={item}><EllipsisText value={item} maxWidth={160} /></Tag>) },
                        { title: '方法', dataIndex: 'methods', render: (value) => parseList(value).map((item) => <Tag key={item}>{item}</Tag>) },
                        { title: 'strip_path', dataIndex: 'strip_path', render: (value) => value ? '是' : '否' },
                      ]}
                    />
                    {canWrite && (
                      <Form form={form} layout="vertical" validateTrigger="onBlur" style={{ marginTop: 16, maxWidth: 640 }} onFinish={onRoute}>
                        <Form.Item name="name" label="路由名称" rules={[{ required: true, message: '请输入路由名称' }]}><Input /></Form.Item>
                        <Form.Item name="paths" label="路径" rules={[{ required: true, message: '请输入路径' }]}><Input placeholder="/api/demo" /></Form.Item>
                        <Form.Item name="methods" label="方法"><Select mode="multiple" placeholder="方法" options={['GET', 'POST', 'PUT', 'DELETE'].map((item) => ({ value: item, label: item }))} /></Form.Item>
                        <Button type="primary" htmlType="submit" loading={savingRoute}>添加路由</Button>
                      </Form>
                    )}
                  </>
                ),
              },
              {
                key: 'plugins',
                label: '插件',
                children: (
                  <Table
                    rowKey="id"
                    size="small"
                    loading={loading}
                    dataSource={pluginList}
                    pagination={false}
                    locale={{ emptyText: <EmptyState description="该服务还没有插件" /> }}
                    columns={[
                      { title: '名称', dataIndex: 'name', render: (value, row) => <span><EllipsisText value={value} maxWidth={160} />{isSystemPlugin(row) && <Tag color="gold" style={{ marginInlineStart: 8 }}>系统托管</Tag>}</span> },
                      { title: '插件', dataIndex: 'plugin_name', render: (value) => <Tag>{value}</Tag> },
                      { title: '启用', dataIndex: 'enabled', render: (value) => value ? '是' : '否' },
                    ]}
                  />
                ),
              },
              {
                key: 'quota',
                label: '限流配额',
                children: (
                  <Card>
                    <Alert type="info" showIcon style={{ marginBottom: 16 }} message={`租户路由用量 ${quota ? `${quota.route_count} / ${quota.quota_routes}` : '-'}，QPS 上限 ${quota?.quota_qps ?? '-'}`} />
                    {canWrite && (
                      <Form form={rateForm} layout="vertical" validateTrigger="onBlur" onFinish={onRate} style={{ maxWidth: 420 }}>
                        <Form.Item name="route_id" label="路由" rules={[{ required: true, message: '请选择路由' }]}>
                          <Select options={routeList.map((item) => ({ value: item.id, label: item.name }))} />
                        </Form.Item>
                        <Form.Item name="second" label="每秒" rules={[{ required: true, message: '请输入每秒限流' }]}><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                        <Form.Item name="minute" label="每分钟"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
                        <Button type="primary" htmlType="submit" loading={savingRate}>同步到 Kong</Button>
                      </Form>
                    )}
                  </Card>
                ),
              },
              {
                key: 'test',
                label: '在线测试',
                children: <DebugPanel defaultPath={firstPath} />,
              },
            ]}
          />
        </>
      )}
    </div>
  )
}
