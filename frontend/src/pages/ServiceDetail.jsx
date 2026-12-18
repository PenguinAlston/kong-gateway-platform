import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { Alert, Button, Card, Descriptions, Form, Input, InputNumber, Select, Space, Table, Tabs, Tag, Typography, message } from 'antd'
import { errorMessage, plugins, quotas, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DebugPanel from '../components/DebugPanel'
import LiveSyncNotice from '../components/LiveSyncNotice'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { isSystemPlugin, parseList } from '../utils/format'

const { Title } = Typography

export default function ServiceDetailPage() {
  const { id } = useParams()
  const { environment, canWrite } = useConsole()
  const [service, setService] = useState(null)
  const [routeList, setRouteList] = useState([])
  const [pluginList, setPluginList] = useState([])
  const [quota, setQuota] = useState(null)
  const [form] = Form.useForm()
  const [rateForm] = Form.useForm()

  const load = (isCancelled = () => false) => {
    setService(null)
    setRouteList([])
    setPluginList([])
    services.get(id)
      .then((row) => {
        if (!isCancelled()) setService(row)
      })
      .catch((err) => {
        if (!isCancelled()) message.error(errorMessage(err, '服务不存在'))
      })
    routes.list(environment || undefined)
      .then((rows) => {
        if (!isCancelled()) setRouteList((rows || []).filter((item) => item.service_id === id))
      })
      .catch(() => {
        if (!isCancelled()) setRouteList([])
      })
    plugins.list(environment || undefined)
      .then((rows) => {
        if (!isCancelled()) setPluginList((rows || []).filter((item) => item.service_id === id))
      })
      .catch(() => {
        if (!isCancelled()) setPluginList([])
      })
    quotas.get()
      .then((row) => {
        if (!isCancelled()) setQuota(row)
      })
      .catch(() => {
        if (!isCancelled()) setQuota(null)
      })
  }
  useConsoleLoad(load, [id])

  const onRoute = async (values) => {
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
    }
  }

  const onRate = async (values) => {
    try {
      await routes.setRateLimit(values.route_id, { second: values.second, minute: values.minute || 0 })
      message.success('限流已同步到 Kong')
    } catch (err) {
      message.error(errorMessage(err, '更新限流失败'))
    }
  }

  const firstPath = parseList(routeList[0]?.paths)[0] || '/'

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        <Link to="/services">返回服务列表</Link>
      </Space>
      <Title level={4}>{service?.name || '服务详情'}</Title>
      <LiveSyncNotice resource="该服务的路由、插件和限流" />
      <Descriptions size="small" style={{ marginBottom: 16 }} column={3}>
        <Descriptions.Item label="环境">{service?.environment}</Descriptions.Item>
        <Descriptions.Item label="上游">{service ? `${service.protocol}://${service.host}:${service.port}${service.path}` : '-'}</Descriptions.Item>
        <Descriptions.Item label="状态">{service?.status}</Descriptions.Item>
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
                  dataSource={routeList}
                  pagination={false}
                  columns={[
                    { title: '名称', dataIndex: 'name' },
                    { title: '路径', dataIndex: 'paths', render: (value) => parseList(value).map((item) => <Tag key={item}>{item}</Tag>) },
                    { title: '方法', dataIndex: 'methods', render: (value) => parseList(value).map((item) => <Tag key={item}>{item}</Tag>) },
                    { title: 'strip_path', dataIndex: 'strip_path', render: (value) => value ? '是' : '否' },
                  ]}
                />
                {canWrite && (
                  <Form form={form} layout="inline" style={{ marginTop: 16 }} onFinish={onRoute}>
                    <Form.Item name="name" rules={[{ required: true }]}><Input placeholder="路由名称" /></Form.Item>
                    <Form.Item name="paths" rules={[{ required: true }]}><Input placeholder="/api/demo" /></Form.Item>
                    <Form.Item name="methods"><Select mode="multiple" style={{ width: 180 }} placeholder="方法" options={['GET', 'POST', 'PUT', 'DELETE'].map((item) => ({ value: item, label: item }))} /></Form.Item>
                    <Button type="primary" htmlType="submit">添加路由</Button>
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
                dataSource={pluginList}
                pagination={false}
                columns={[
                  { title: '名称', dataIndex: 'name', render: (value, row) => <Space>{value}{isSystemPlugin(row) && <Tag color="gold">系统托管</Tag>}</Space> },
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
                  <Form form={rateForm} layout="vertical" onFinish={onRate} style={{ maxWidth: 420 }}>
                    <Form.Item name="route_id" label="路由" rules={[{ required: true }]}>
                      <Select options={routeList.map((item) => ({ value: item.id, label: item.name }))} />
                    </Form.Item>
                    <Form.Item name="second" label="每秒" rules={[{ required: true }]}><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
                    <Form.Item name="minute" label="每分钟"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
                    <Button type="primary" htmlType="submit">同步到 Kong</Button>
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
    </div>
  )
}
