import { useState } from 'react'
import { Alert, Button, Form, Input, Select, Space, Table, Tag, Typography, Upload, message } from 'antd'
import FormDrawer from './FormDrawer'
import { ArrowLeftOutlined, FileTextOutlined, ImportOutlined, UploadOutlined } from '@ant-design/icons'
import { apis, errorMessage, routes } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { confirmDiscard } from '../utils/unsaved'

const maxDocumentBytes = 1 << 20

const statusTag = {
  create: <Tag color="processing">新建</Tag>,
  update: <Tag color="warning">更新</Tag>,
  unchanged: <Tag>无变化</Tag>,
}

const warningText = {
  path_ref: (item) => `路径 ${item.path} 是 $ref 引用，无法解析，已跳过`,
  no_operations: (item) => `路径 ${item.path} 没有可导入的 HTTP 操作，已跳过`,
  path_overlap: (item) => `路径 ${item.path} 与现有路由 ${item.route} 的路径重叠，实际转发按 Kong 的匹配规则决定`,
}

const methodColor = {
  GET: 'green', POST: 'geekblue', PUT: 'orange', PATCH: 'purple', DELETE: 'red', HEAD: 'cyan', OPTIONS: 'default',
}

export default function OpenAPIImportModal({ open, services, onClose, onImported, definitionId, defaultServiceId, catalogs }) {
  const [step, setStep] = useState('input')
  const [plan, setPlan] = useState(null)
  const [selected, setSelected] = useState([])
  const [fileName, setFileName] = useState('')
  const [previewing, setPreviewing] = useState(false)
  const [importing, setImporting] = useState(false)
  const [definitionOptions, setDefinitionOptions] = useState([])
  const [form] = Form.useForm()
  const { environment } = useConsole()
  const prod = environment === 'prod'
  const selectedCatalog = Form.useWatch('catalog_id', form)

  const serviceOptions = services
    .filter((item) => !environment || item.environment === environment)
    .map((item) => ({ value: item.id, label: `${item.name} (${item.environment})` }))

  const reset = () => {
    setStep('input')
    setPlan(null)
    setSelected([])
    setFileName('')
    setDefinitionOptions([])
    form.resetFields()
  }

  const close = () => {
    if (step === 'input') {
      confirmDiscard(form, onClose)
      return
    }
    onClose()
  }

  const onPreview = async (values) => {
    if (previewing) return
    setPreviewing(true)
    try {
      const next = await routes.importPreview({ environment, service_id: values.service_id, document: values.document })
      setPlan(next)
      setSelected((next.routes || []).filter((row) => row.status !== 'unchanged').map((row) => row.name))
      setStep('preview')
    } catch (err) {
      message.error(errorMessage(err, '解析失败，请确认是 Swagger 2.0 或 OpenAPI 3 文档'))
    } finally {
      setPreviewing(false)
    }
  }

  const onImport = async () => {
    if (importing || !plan || selected.length === 0) return
    setImporting(true)
    try {
      const values = form.getFieldsValue()
      const result = await routes.importOpenapi({
        environment: plan.environment || environment,
        service_id: plan.service_id,
        document: values.document,
        selected,
        definition_id: definitionId || values.definition_id || undefined,
      })
      message.success(`已导入：新建 ${result.creates ?? 0} 条，更新 ${result.updates ?? 0} 条`)
      reset()
      onClose()
      onImported?.()
    } catch (err) {
      message.error(errorMessage(err, '导入失败'))
    } finally {
      setImporting(false)
    }
  }

  const beforeUpload = (file) => {
    if (file.size > maxDocumentBytes) {
      message.error('文件超过 1MB 限制，请精简后再导入')
      return Upload.LIST_IGNORE
    }
    file.text()
      .then((text) => {
        form.setFieldsValue({ document: text })
        setFileName(file.name)
        message.success(`已读取 ${file.name}`)
      })
      .catch(() => message.error('读取文件失败'))
    return false
  }

  const importable = (plan?.routes || []).filter((row) => row.status !== 'unchanged')

  return (
    <FormDrawer
      title="导入 OpenAPI / Swagger 路由"
      open={open}
      onClose={close}
      size="table"
      autoFocus={step === 'input'}
      footer={step === 'input' ? [
        <Button key="cancel" onClick={() => confirmDiscard(form, onClose)}>取消</Button>,
        <Button key="preview" type="primary" loading={previewing} onClick={() => form.submit()}>解析并预览</Button>,
      ] : [
        <Button key="back" icon={<ArrowLeftOutlined />} onClick={() => setStep('input')}>上一步</Button>,
        <Button key="cancel" onClick={onClose}>取消</Button>,
        <Button
          key="import"
          type="primary"
          danger={prod}
          icon={<ImportOutlined />}
          loading={importing}
          disabled={selected.length === 0}
          onClick={onImport}
        >
          {prod ? `导入到 prod（${selected.length} 条）` : `导入选中的 ${selected.length} 条`}
        </Button>,
      ]}
    >
      {step === 'input' ? (
        <Form form={form} layout="vertical" onFinish={onPreview} initialValues={{ service_id: defaultServiceId || undefined }}>
          {!definitionId && (catalogs || []).length > 0 ? (
            <>
              <Form.Item name="catalog_id" label="挂到 API 定义" extra="可选。导入成功后会把文档存到该定义，并映射服务与路由。">
                <Select
                  allowClear
                  showSearch
                  optionFilterProp="label"
                  placeholder="不挂到目录，仅导入路由"
                  options={(catalogs || []).map((item) => ({ value: item.id, label: `${item.name} (${item.environment})` }))}
                  onChange={async (value) => {
                    form.setFieldsValue({ definition_id: undefined })
                    if (!value) {
                      setDefinitionOptions([])
                      return
                    }
                    try {
                      const detail = await apis.get(value)
                      const options = (detail.definitions || []).map((item) => ({ value: item.id, label: item.version }))
                      setDefinitionOptions(options)
                      if (options[0]) form.setFieldsValue({ definition_id: options[0].value })
                    } catch (err) {
                      setDefinitionOptions([])
                      message.error(errorMessage(err, '加载 API 定义失败'))
                    }
                  }}
                />
              </Form.Item>
              {selectedCatalog ? (
                <Form.Item name="definition_id" label="定义版本" rules={[{ required: true, message: '请选择定义版本' }]}>
                  <Select options={definitionOptions} placeholder="选择版本" />
                </Form.Item>
              ) : null}
            </>
          ) : null}
          <Form.Item name="service_id" label="所属服务" rules={[{ required: true, message: '请选择所属服务' }]}>
            <Select
              showSearch
              optionFilterProp="label"
              placeholder={serviceOptions.length ? '选择要挂载路由的服务' : '当前环境还没有服务'}
              options={serviceOptions}
              notFoundContent="当前环境还没有服务，请先到服务页创建"
            />
          </Form.Item>
          <Form.Item label="文档" tooltip="支持 Swagger 2.0 与 OpenAPI 3 的 JSON 或 YAML，最大 1MB">
            <Space align="center" style={{ marginBottom: 8 }}>
              <Upload accept=".json,.yaml,.yml,.txt" maxCount={1} showUploadList={false} beforeUpload={beforeUpload}>
                <Button icon={<UploadOutlined />}>选择文件</Button>
              </Upload>
              {fileName ? <Typography.Text type="secondary"><FileTextOutlined /> {fileName}</Typography.Text> : <Typography.Text type="secondary">或直接粘贴文档内容</Typography.Text>}
            </Space>
            <Form.Item
              name="document"
              noStyle
              rules={[{ required: true, message: '请粘贴文档或选择文件' }]}
            >
              <Input.TextArea rows={14} spellCheck={false} placeholder={'{\n  "openapi": "3.0.3",\n  "paths": { "/pets": { "get": { ... } } }\n}'} />
            </Form.Item>
          </Form.Item>
        </Form>
      ) : (
        <>
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 12 }}
            message={`${plan?.title || '未命名文档'} ${plan?.version ? `v${plan.version}` : ''}`}
            description={`${plan?.spec_type === 'swagger' ? 'Swagger 2.0' : 'OpenAPI 3'} · basePath ${plan?.base_path || '/'} · ${plan?.routes?.length || 0} 条路径：新建 ${plan?.creates || 0}，更新 ${plan?.updates || 0}，无变化 ${plan?.unchanged || 0}${plan?.upstream_hint ? ` · 文档地址 ${plan.upstream_hint}` : ''}`}
          />
          <Space wrap style={{ marginBottom: 12 }}>
            <Tag>{plan?.environment}</Tag>
            <Tag color={plan?.quota_exceeded ? 'red' : 'default'}>
              路由配额 {plan?.quota_limit > 0 ? `${plan?.quota_used} / ${plan?.quota_limit}` : `${plan?.quota_used} 已用（不限）`}
            </Tag>
          </Space>
          {plan?.quota_exceeded && (
            <Alert
              type="error"
              showIcon
              style={{ marginBottom: 12 }}
              message={`新建 ${plan.creates} 条将超出路由配额，请减少勾选或先提高租户配额`}
            />
          )}
          {(plan?.warnings || []).length > 0 && (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 12 }}
              message={<ul style={{ margin: 0, paddingLeft: 18 }}>{plan.warnings.map((item, index) => <li key={index}>{(warningText[item.code] || (() => item.code))(item)}</li>)}</ul>}
            />
          )}
          <Table
            rowKey="name"
            size="small"
            pagination={false}
            scroll={{ y: 320 }}
            dataSource={plan?.routes || []}
            rowSelection={{
              selectedRowKeys: selected,
              onChange: (keys) => setSelected(keys),
              getCheckboxProps: (row) => ({ disabled: row.status === 'unchanged' }),
            }}
            columns={[
              { title: '名称', dataIndex: 'name', width: 220, render: (value, row) => (
                <Space size={4}>{value}{row.regex && <Tag style={{ marginInlineEnd: 0 }}>regex</Tag>}</Space>
              ) },
              { title: '方法', dataIndex: 'methods', width: 170, render: (value) => (value || []).map((item) => <Tag key={item} color={methodColor[item] || 'default'}>{item}</Tag>) },
              { title: '文档路径', dataIndex: 'source_path', render: (value) => <Typography.Text code>{value}</Typography.Text> },
              { title: 'Kong 路径', dataIndex: 'paths', render: (value) => (value || []).map((item) => <Typography.Text key={item} code copyable={false}>{item}</Typography.Text>) },
              { title: '状态', dataIndex: 'status', width: 90, render: (value) => statusTag[value] || value },
              { title: '现有服务', dataIndex: 'existing_service', width: 110, render: (value) => value || '-' },
            ]}
          />
          <Typography.Paragraph type="secondary" style={{ marginTop: 12, marginBottom: 0 }}>
            带参数的路径会转成 Kong 精确正则（如 ~/users/[^/]+$），其余保持前缀匹配；导入的路由 strip_path 固定为否，路径原样转发。
          </Typography.Paragraph>
        </>
      )}
    </FormDrawer>
  )
}
