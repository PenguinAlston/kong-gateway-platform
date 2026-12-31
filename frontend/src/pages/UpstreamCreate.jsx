import { useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Alert, Button, Form, Input, InputNumber, Select, Space, Steps, Table, Typography, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { errorMessage, gatewayUpstreams, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { saveHint } from '../utils/lifecycle'
import MotionSwitch from '../components/MotionSwitch'

const { Paragraph, Text } = Typography

const hostPort = /^[A-Za-z0-9._-]+:\d{1,5}$/

export default function UpstreamCreatePage() {
  const navigate = useNavigate()
  const { environment, canWrite, liveSync } = useConsole()
  const [form] = Form.useForm()
  const [step, setStep] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [capabilities, setCapabilities] = useState(null)
  const [serviceOptions, setServiceOptions] = useState([])
  const algorithm = Form.useWatch('algorithm', form) || 'round-robin'
  const targets = Form.useWatch('targets', form) || []

  useConsoleLoad((isCancelled) => {
    setError('')
    Promise.all([
      gatewayUpstreams.capabilities(),
      services.list(environment || undefined),
    ])
      .then(([caps, rows]) => {
        if (isCancelled()) return
        setCapabilities(caps)
        setServiceOptions(rows || [])
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载创建选项失败'))
      })
  }, [])

  const algorithmOptions = useMemo(
    () => (capabilities?.algorithms || []).filter((item) => item.supported).map((item) => ({
      value: item.id,
      label: item.reason ? `${item.id}（${item.reason}）` : item.id,
    })),
    [capabilities],
  )

  const next = async () => {
    const fields = step === 0
      ? ['name', 'algorithm']
      : step === 1
        ? ['targets']
        : []
    try {
      await form.validateFields(fields)
      if (step === 1) {
        const rows = form.getFieldValue('targets') || []
        if (!rows.length) {
          message.error('至少添加一个后端节点')
          return
        }
        const addresses = rows.map((item) => item.target)
        if (new Set(addresses).size !== addresses.length) {
          message.error('不能重复添加同一地址')
          return
        }
      }
      setStep((value) => value + 1)
    } catch {
      // Form already shows field errors.
    }
  }

  const onCreate = async () => {
    if (busy || !canWrite) return
    setBusy(true)
    try {
      const values = await form.validateFields()
      const created = await gatewayUpstreams.create({
        name: values.name,
        display_name: values.display_name,
        description: values.description,
        algorithm: values.algorithm,
        hash_on: values.hash_on,
        hash_on_header: values.hash_on_header,
        environment,
        health_check: {
          active_enabled: Boolean(values.active_enabled),
          active_type: values.active_type || 'http',
          active_http_path: values.active_http_path || '/health',
          active_timeout: values.active_timeout || 2,
          healthy_interval: values.healthy_interval || 5,
          unhealthy_interval: values.unhealthy_interval || 5,
          healthy_successes: values.healthy_successes || 2,
          unhealthy_http_failures: values.unhealthy_http_failures || 3,
          unhealthy_tcp_failures: values.unhealthy_tcp_failures || 3,
          unhealthy_timeouts: values.unhealthy_timeouts || 3,
        },
        connect_timeout: values.connect_timeout || 60000,
        write_timeout: values.write_timeout || 60000,
        read_timeout: values.read_timeout || 60000,
        retries: values.retries ?? 5,
      })
      for (const target of values.targets || []) {
        await gatewayUpstreams.createTarget(created.id, target)
      }
      if (values.service_id) {
        await services.attachUpstream(values.service_id, { upstream_id: created.id })
      }
      message.success(liveSync === false ? '已保存 Upstream 草稿' : 'Upstream 已保存')
      navigate(`/upstreams/${created.id}`)
    } catch (err) {
      if (err?.errorFields) return
      message.error(errorMessage(err, '创建 Upstream 失败'))
    } finally {
      setBusy(false)
    }
  }

  if (!canWrite) {
    return <Alert type="warning" showIcon message="当前角色不能创建 Upstream" />
  }

  return (
    <div>
      <div style={{ marginBottom: 16 }}>
        <Link to="/upstreams">返回 Upstream 列表</Link>
      </div>
      <PageHeader title="新建 Upstream" description={`按基本信息、后端节点、健康检查与超时三步创建。${saveHint(environment, liveSync)}`} />
      {error ? <LoadError message={error} /> : null}
      <Steps
        current={step}
        style={{ marginBottom: 24 }}
        items={[{ title: '基本信息' }, { title: '后端节点' }, { title: '健康检查与故障转移' }, { title: '预览' }]}
      />
      <Form
        form={form}
        layout="vertical"
        initialValues={{
          algorithm: 'round-robin',
          hash_on: 'none',
          targets: [{ name: 'Node A', target: '', weight: 100, enabled: true }],
          active_enabled: true,
          active_type: 'http',
          active_http_path: '/health',
          active_timeout: 2,
          healthy_interval: 5,
          unhealthy_interval: 5,
          healthy_successes: 2,
          unhealthy_http_failures: 3,
          connect_timeout: 60000,
          write_timeout: 60000,
          read_timeout: 60000,
          retries: 5,
        }}
      >
        <div style={{ display: step === 0 ? 'block' : 'none' }}>
          <Form.Item name="name" label="Upstream 名称" rules={[{ required: true, message: '请输入名称' }]}>
            <Input autoComplete="off" />
          </Form.Item>
          <Form.Item name="display_name" label="展示名称"><Input autoComplete="off" /></Form.Item>
          <Form.Item name="description" label="描述"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="algorithm" label="负载均衡策略" rules={[{ required: true }]}>
            <Select options={algorithmOptions} />
          </Form.Item>
          {algorithm === 'consistent-hashing' ? (
            <>
              <Form.Item name="hash_on" label="Hash 来源"><Select options={['consumer', 'ip', 'header', 'cookie'].map((value) => ({ value }))} /></Form.Item>
              <Form.Item name="hash_on_header" label="Hash Header"><Input placeholder="X-User-Id" /></Form.Item>
            </>
          ) : null}
          <Form.Item name="service_id" label="关联 Service（可选）">
            <Select allowClear options={serviceOptions.map((item) => ({ value: item.id, label: item.name }))} />
          </Form.Item>
        </div>
        <div style={{ display: step === 1 ? 'block' : 'none' }}>
          <Form.List name="targets">
            {(fields, { add, remove }) => (
              <>
                <Table
                  className="form-list-table"
                  rowKey="key"
                  pagination={false}
                  dataSource={fields}
                  columns={[
                    { title: '节点名称', render: (_, field) => <Form.Item name={[field.name, 'name']} style={{ margin: 0 }}><Input /></Form.Item> },
                    {
                      title: '地址',
                      render: (_, field) => (
                        <Form.Item
                          name={[field.name, 'target']}
                          style={{ margin: 0 }}
                          rules={[{ required: true, message: '请输入 host:port' }, { pattern: hostPort, message: '地址必须是 host:port' }]}
                        >
                          <Input placeholder="10.0.0.11:8080" />
                        </Form.Item>
                      ),
                    },
                    { title: '权重', width: 120, render: (_, field) => <Form.Item name={[field.name, 'weight']} style={{ margin: 0 }} rules={[{ required: true }]}><InputNumber min={1} max={65535} /></Form.Item> },
                    { title: '启用', width: 80, render: (_, field) => <Form.Item name={[field.name, 'enabled']} valuePropName="checked" style={{ margin: 0 }}><MotionSwitch /></Form.Item> },
                    { title: '操作', width: 80, render: (_, field) => <Button type="link" danger onClick={() => remove(field.name)}>删除</Button> },
                  ]}
                />
                <Button style={{ marginTop: 12 }} icon={<PlusOutlined />} onClick={() => add({ weight: 100, enabled: true })}>添加节点</Button>
              </>
            )}
          </Form.List>
        </div>
        <div style={{ display: step === 2 ? 'block' : 'none' }}>
          <Form.Item name="active_enabled" label="开启主动健康检查" valuePropName="checked"><MotionSwitch /></Form.Item>
          <Form.Item name="active_type" label="检查协议"><Select options={['http', 'https', 'tcp'].map((value) => ({ value }))} /></Form.Item>
          <Form.Item name="active_http_path" label="检查路径"><Input /></Form.Item>
          <Form.Item name="healthy_interval" label="检查间隔（秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="active_timeout" label="检查超时（秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="unhealthy_http_failures" label="连续失败阈值"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="healthy_successes" label="连续成功阈值"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="retries" label="最大重试次数"><InputNumber min={1} max={10} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="connect_timeout" label="连接超时（毫秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="read_timeout" label="读取超时（毫秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item name="write_timeout" label="写入超时（毫秒）"><InputNumber min={1} style={{ width: '100%' }} /></Form.Item>
          <Alert
            type="info"
            showIcon
            message="重试由 Kong Service.retries 执行"
            description="Kong 3.9.5 不会按 HTTP 方法区分重试。平台默认不把非幂等重试显示为已生效。重试也不保证下一次一定选到不同节点。"
          />
        </div>
        {step === 3 ? (
          <div>
            <Paragraph>即将保存的配置：</Paragraph>
            <pre style={{ whiteSpace: 'pre-wrap' }}>{JSON.stringify({
              upstream: {
                name: form.getFieldValue('name'),
                algorithm: form.getFieldValue('algorithm'),
                health_check: { active_enabled: form.getFieldValue('active_enabled'), path: form.getFieldValue('active_http_path') },
                retries: form.getFieldValue('retries'),
              },
              targets,
              kong: {
                upstream: 'POST /upstreams',
                targets: 'POST /upstreams/{name}/targets',
                healthchecks: '写入 Upstream.healthchecks',
                timeouts: '绑定 Service 后写入 connect/write/read timeout 与 retries',
              },
            }, null, 2)}</pre>
            <Text type="secondary">健康状态要等配置发布并生效后，才会显示观测结果。</Text>
          </div>
        ) : null}
      </Form>
      <Space style={{ marginTop: 24 }}>
        {step > 0 ? <Button onClick={() => setStep((value) => value - 1)}>上一步</Button> : null}
        {step < 3 ? <Button type="primary" onClick={next}>下一步</Button> : <Button type="primary" loading={busy} onClick={onCreate}>创建</Button>}
      </Space>
    </div>
  )
}
