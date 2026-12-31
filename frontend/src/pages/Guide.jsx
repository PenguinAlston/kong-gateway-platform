import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Alert, Button, Form, Input, InputNumber, Select, Space, Steps, Typography, message } from 'antd'
import { apis, credentials, errorMessage, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import PageHeader from '../components/PageHeader'
import CopyButton from '../components/CopyButton'
import { saveHint } from '../utils/lifecycle'
import MotionSwitch from '../components/MotionSwitch'

const { Paragraph, Text } = Typography

const STEP_FIELDS = [
  ['service_name'],
  ['protocol', 'host', 'port'],
  ['route_name', 'route_path'],
  ['auth'],
]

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
  const { environment, canWrite, liveSync } = useConsole()

  const next = async () => {
    try {
      await form.validateFields(STEP_FIELDS[step])
      if (step === 0 && !form.getFieldValue('route_name')) {
        form.setFieldsValue({ route_name: `${form.getFieldValue('service_name')}-api` })
      }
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
      let catalog = null
      try {
        catalog = await apis.create({
          name: values.service_name,
          environment,
          description: `对外路径 ${values.route_path}`,
        })
        await apis.createMapping(catalog.id, {
          service_id: service.id,
          route_id: route.id,
          definition_id: catalog.definitions?.[0]?.id,
        })
      } catch (err) {
        catalog = null
        message.warning(errorMessage(err, 'API 已接入，但目录条目创建失败'))
      }
      setResult({ service, route, credential, catalog, path: values.route_path })
      setStep(5)
      message.success('API 接入完成')
    } catch (err) {
      message.error(errorMessage(err, '接入失败，已创建的资源请到列表中检查'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <PageHeader
        title="API 接入向导"
        description={`按业务任务接入一个 API：先确定名称、后端、对外路径和认证，创建后再测试。底层会创建对应的 Service 与 Route 映射。${saveHint(environment, liveSync)}`}
      />
      {!canWrite && <Alert type="warning" showIcon message="当前账号不能创建资源。请使用租户管理员，或先在顶栏选择租户。" />}
      <Steps
        style={{ margin: '24px 0' }}
        current={Math.min(step, 4)}
        items={[
          { title: 'API 名称' },
          { title: '后端' },
          { title: '对外路径' },
          { title: '认证' },
          { title: '测试' },
        ]}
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
          <Form.Item
            name="service_name"
            label="API 名称"
            extra="这个名称会同时作为底层 Service 名称。"
            rules={[{ required: true, message: '请输入 API 名称' }]}
          >
            <Input autoComplete="off" />
          </Form.Item>
        </div>
        <div style={{ display: step === 1 ? 'block' : 'none' }}>
          <Form.Item name="protocol" label="协议"><Select options={[{ value: 'http' }, { value: 'https' }]} /></Form.Item>
          <Form.Item name="host" label="后端主机" rules={[{ required: true, message: '请输入后端主机' }]}><Input placeholder="backend.internal" autoComplete="off" /></Form.Item>
          <Form.Item name="port" label="端口" rules={[{ required: true, message: '请输入端口' }]}><InputNumber min={1} max={65535} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="path" label="后端路径"><Input /></Form.Item>
        </div>
        <div style={{ display: step === 2 ? 'block' : 'none' }}>
          <Form.Item
            name="route_name"
            label="路径映射名称"
            extra="底层会创建一条 Route，把对外路径转到上面的后端。"
            rules={[{ required: true, message: '请输入路径映射名称' }]}
          >
            <Input autoComplete="off" />
          </Form.Item>
          <Form.Item name="route_path" label="对外路径" rules={[{ required: true, message: '请输入对外路径' }]}><Input placeholder="/api/v1" autoComplete="off" /></Form.Item>
          <Form.Item name="methods" label="方法">
            <Select mode="multiple" options={['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((item) => ({ value: item, label: item }))} />
          </Form.Item>
          <Form.Item name="strip_path" label="去掉路径前缀" valuePropName="checked"><MotionSwitch /></Form.Item>
        </div>
        <div style={{ display: step === 3 ? 'block' : 'none' }}>
          <Form.Item name="auth" label="认证" rules={[{ required: true, message: '请选择认证方式' }]}>
            <Select options={[{ value: 'api_key', label: 'API Key' }, { value: 'jwt', label: 'JWT' }, { value: 'none', label: '暂不启用' }]} />
          </Form.Item>
          <Form.Item name="rate_second" label="每秒限流"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
        </div>
        {step === 4 && (
          <Alert
            type="info"
            showIcon
            message={`将在 ${environment} 创建 API ${form.getFieldValue('service_name')}，对外路径 ${form.getFieldValue('route_path')}`}
            description={`${saveHint(environment, liveSync)}底层创建 Service 与 Route。若选择了认证，凭证明文只在下一步展示一次。创建完成后请到服务详情或在线调试做测试。`}
          />
        )}
        {step === 5 && result && (
          <Alert
            type="success"
            showIcon
            message="API 接入完成"
            description={
              <div>
                <div>
                  API {result.service.name} 已映射到服务{' '}
                  <Link to={`/services/${result.service.id}`}>{result.service.name}</Link>
                  ，路由 {result.route.name}，对外路径 {result.path}。
                </div>
                {result.credential?.secret && (
                  <div style={{ marginTop: 8 }}>
                    <Paragraph copyable>密钥：{result.credential.secret}</Paragraph>
                    <CopyButton text={result.credential.secret}>复制密钥</CopyButton>
                  </div>
                )}
                <div style={{ marginTop: 8 }}>
                  <Space wrap>
                    {result.catalog?.id ? <Link to={`/apis/${result.catalog.id}`}>打开 API 详情</Link> : <Link to="/apis">打开 API 列表</Link>}
                    <Link to={`/services/${result.service.id}`}>打开服务详情并测试</Link>
                    <Link to="/debug">去在线调试 {result.path}</Link>
                  </Space>
                </div>
              </div>
            }
          />
        )}
        <Space style={{ marginTop: 24 }}>
          {step > 0 && step < 5 && <Button onClick={() => setStep(step - 1)}>上一步</Button>}
          {step < 4 && <Button type="primary" onClick={next} disabled={!canWrite}>下一步</Button>}
          {step === 4 && <Button type="primary" onClick={() => form.submit()} loading={busy} disabled={!canWrite || busy}>创建并去测试</Button>}
        </Space>
        <Text type="secondary" style={{ display: 'block', marginTop: 12 }}>当前环境：{environment}</Text>
      </Form>
    </div>
  )
}
