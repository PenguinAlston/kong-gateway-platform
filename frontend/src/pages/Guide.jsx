import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Alert, Button, Form, Input, InputNumber, Select, Space, Steps, Switch, Typography, message } from 'antd'
import { credentials, errorMessage, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import PageHeader from '../components/PageHeader'
import CopyButton from '../components/CopyButton'

const { Paragraph, Text } = Typography

const bishengPreset = {
  service_name: 'bisheng',
  protocol: 'http',
  host: 'bisheng.internal',
  port: 7860,
  path: '/',
  route_name: 'bisheng-api',
  route_path: '/api/v1',
  methods: ['GET', 'POST', 'PUT', 'DELETE'],
  strip_path: false,
  auth: 'api_key',
  rate_second: 20,
}

export default function GuidePage() {
  const [form] = Form.useForm()
  const [step, setStep] = useState(0)
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState(null)
  const { environment, canWrite } = useConsole()

  const next = async () => {
    const fields = [
      ['service_name', 'host', 'port'],
      ['route_name', 'route_path'],
      ['auth'],
    ]
    try {
      await form.validateFields(fields[step])
      setStep(step + 1)
    } catch (err) {
      if (!err?.errorFields) message.error(errorMessage(err, '请完善当前步骤'))
    }
  }

  const onFinish = async (values) => {
    if (busy) return
    setBusy(true)
    try {
      const service = await services.create({
        name: values.service_name,
        protocol: values.protocol,
        host: values.host,
        port: values.port,
        path: values.path || '/',
        environment,
      })
      const route = await routes.create({
        name: values.route_name,
        service_id: service.id,
        environment,
        paths: [values.route_path],
        methods: values.methods || [],
        strip_path: Boolean(values.strip_path),
      })
      if (values.rate_second) {
        await routes.setRateLimit(route.id, { second: values.rate_second, minute: 0 })
      }
      let credential = null
      if (values.auth === 'api_key' || values.auth === 'jwt') {
        credential = await credentials.create({
          name: `${values.service_name}-default`,
          type: values.auth === 'jwt' ? 'jwt' : 'api_key',
        })
      }
      setResult({ service, route, credential, path: values.route_path })
      setStep(4)
      message.success('接入完成')
    } catch (err) {
      message.error(errorMessage(err, '接入失败，已创建的资源请到列表中检查'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <PageHeader title="业务系统接入向导" description="按服务、路由、认证与限流、验证四步把一个业务系统接到当前环境。保存后会立即写入 Kong。" />
      {!canWrite && <Alert type="warning" showIcon message="当前账号不能创建资源。请使用租户管理员，或先在顶栏选择租户。" />}
      <Steps
        style={{ margin: '24px 0' }}
        current={Math.min(step, 3)}
        items={[{ title: '服务' }, { title: '路由' }, { title: '认证与限流' }, { title: '验证' }]}
      />
      <Form
        form={form}
        layout="vertical"
        validateTrigger="onBlur"
        onFinish={onFinish}
        initialValues={{ ...bishengPreset, environment }}
        style={{ maxWidth: 640 }}
        disabled={!canWrite || Boolean(result)}
      >
        <div style={{ display: step === 0 ? 'block' : 'none' }}>
          <Button style={{ marginBottom: 16 }} onClick={() => form.setFieldsValue(bishengPreset)}>使用毕昇 (BISHENG) 预设</Button>
          <Form.Item name="service_name" label="服务名称" rules={[{ required: true, message: '请输入服务名称' }]}><Input /></Form.Item>
          <Form.Item name="protocol" label="协议"><Select options={[{ value: 'http' }, { value: 'https' }]} /></Form.Item>
          <Form.Item name="host" label="上游主机" rules={[{ required: true, message: '请输入上游主机' }]}><Input /></Form.Item>
          <Form.Item name="port" label="端口" rules={[{ required: true, message: '请输入端口' }]}><InputNumber min={1} max={65535} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="path" label="上游路径"><Input /></Form.Item>
        </div>
        <div style={{ display: step === 1 ? 'block' : 'none' }}>
          <Form.Item name="route_name" label="路由名称" rules={[{ required: true, message: '请输入路由名称' }]}><Input /></Form.Item>
          <Form.Item name="route_path" label="对外路径" rules={[{ required: true, message: '请输入对外路径' }]}><Input /></Form.Item>
          <Form.Item name="methods" label="方法">
            <Select mode="multiple" options={['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((item) => ({ value: item, label: item }))} />
          </Form.Item>
          <Form.Item name="strip_path" label="strip_path" valuePropName="checked"><Switch /></Form.Item>
        </div>
        <div style={{ display: step === 2 ? 'block' : 'none' }}>
          <Form.Item name="auth" label="认证" rules={[{ required: true, message: '请选择认证方式' }]}>
            <Select options={[{ value: 'api_key', label: 'API Key' }, { value: 'jwt', label: 'JWT' }, { value: 'none', label: '暂不启用' }]} />
          </Form.Item>
          <Form.Item name="rate_second" label="每秒限流"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
        </div>
        {step === 3 && (
          <Alert
            type="info"
            showIcon
            message={`将在 ${environment} 创建服务 ${form.getFieldValue('service_name')} 和路由 ${form.getFieldValue('route_path')}`}
            description="确认后会立刻同步到 Kong。若选择了认证，凭证明文只在下一步展示一次。"
          />
        )}
        {step === 4 && result && (
          <Alert
            type="success"
            showIcon
            message="接入完成"
            description={
              <div>
                <div>服务 <Link to={`/services/${result.service.id}`}>{result.service.name}</Link>，路由 {result.route.name}</div>
                {result.credential?.secret && (
                  <div style={{ marginTop: 8 }}>
                    <Paragraph copyable>密钥：{result.credential.secret}</Paragraph>
                    <CopyButton text={result.credential.secret}>复制密钥</CopyButton>
                  </div>
                )}
                <div style={{ marginTop: 8 }}><Link to="/debug">去在线调试 {result.path}</Link></div>
              </div>
            }
          />
        )}
        <Space style={{ marginTop: 24 }}>
          {step > 0 && step < 4 && <Button onClick={() => setStep(step - 1)}>上一步</Button>}
          {step < 3 && <Button type="primary" onClick={next} disabled={!canWrite}>下一步</Button>}
          {step === 3 && <Button type="primary" onClick={() => form.submit()} loading={busy} disabled={!canWrite || busy}>创建并验证</Button>}
        </Space>
        <Text type="secondary" style={{ display: 'block', marginTop: 12 }}>当前环境：{environment}</Text>
      </Form>
    </div>
  )
}
