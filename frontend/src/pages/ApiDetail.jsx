import { useMemo, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import {
  Alert,
  Button,
  Descriptions,
  Form,
  Input,
  Select,
  Skeleton,
  Space,
  Table,
  Tabs,
  Upload,
  message,
} from 'antd'
import FormDrawer from '../components/FormDrawer'
import FormModal from '../components/FormModal'
import { DownloadOutlined, EditOutlined, ImportOutlined, PlusOutlined, UploadOutlined } from '@ant-design/icons'
import {
  apis, apps, configVersions, dashboard, deployments as deploymentApi, errorMessage, routes, services, subscriptions,
} from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import OpenAPIImportModal from '../components/OpenAPIImportModal'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import EffectivePoliciesPanel from '../components/EffectivePoliciesPanel'
import EllipsisText from '../components/EllipsisText'
import TableRowActions from '../components/TableRowActions'
import StatusTag, { EnvTag } from '../components/StatusTag'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import useDetailTab from '../hooks/useDetailTab'
import { formatTime } from '../utils/format'
import { confirmDiscard } from '../utils/unsaved'

function accessPolicyLabel(value) {
  if (value === 'subscription_required') return '需要订阅'
  if (value === 'deny_all') return '全部拒绝'
  return '租户开放'
}

function downloadText(filename, text) {
  const blob = new Blob([text], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  URL.revokeObjectURL(url)
}

export default function ApiDetailPage() {
  const { id } = useParams()
  const { environment, canWrite } = useConsole()
  const [api, setApi] = useState(null)
  const [serviceList, setServiceList] = useState([])
  const [routeList, setRouteList] = useState([])
  const [history, setHistory] = useState(null)
  const [traffic, setTraffic] = useState(null)
  const [policyView, setPolicyView] = useState(null)
  const [appList, setAppList] = useState([])
  const [subscriptionList, setSubscriptionList] = useState([])
  const [enforcement, setEnforcement] = useState(null)
  const [subscriptionOpen, setSubscriptionOpen] = useState(false)
  const [pendingSubscription, setPendingSubscription] = useState(null)
  const [subscriptionForm] = Form.useForm()
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [saving, setSaving] = useState(false)
  const [versionOpen, setVersionOpen] = useState(false)
  const [editingVersion, setEditingVersion] = useState(null)
  const [mappingOpen, setMappingOpen] = useState(false)
  const [openapiOpen, setOpenapiOpen] = useState(false)
  const [openapiTarget, setOpenapiTarget] = useState(null)
  const [importOpen, setImportOpen] = useState(false)
  const [pendingMapping, setPendingMapping] = useState(null)
  const [pendingVersion, setPendingVersion] = useState(null)
  const [confirming, setConfirming] = useState(false)
  const [versionForm] = Form.useForm()
  const [mappingForm] = Form.useForm()
  const [openapiForm] = Form.useForm()
  const mappingService = Form.useWatch('service_id', mappingForm)
  const [activeTab, setActiveTab] = useDetailTab(
    ['definition', 'versions', 'mapping', 'policies', 'subscriptions', 'publish', 'traffic'],
    'definition',
  )

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      apis.get(id),
      services.list(environment || undefined),
      routes.list(environment || undefined),
      apis.publishHistory(id).catch(() => null),
      apis.traffic(id).catch(() => null),
      apis.effectivePolicies(id).catch(() => null),
      apps.list().catch(() => []),
      subscriptions.listByApi(id).catch(() => []),
      subscriptions.enforcement().catch(() => null),
      dashboard.get().catch(() => null),
      configVersions.list(environment || undefined).catch(() => []),
      deploymentApi.list(environment || undefined).catch(() => []),
    ])
      .then(([row, serviceRows, routeRows, historyRow, trafficRow, policyRow, appRows, subscriptionRows, enforcementRow, dash, revisions, jobs]) => {
        if (isCancelled()) return
        setApi(row)
        setServiceList(serviceRows || [])
        setRouteList(routeRows || [])
        setPolicyView(policyRow)
        setAppList(appRows || [])
        setSubscriptionList(subscriptionRows || [])
        setEnforcement(enforcementRow)
        const mapped = (row?.mappings || []).length > 0
        if (!mapped) {
          setHistory({ mapped: false, revisions: [], deployments: [] })
          setTraffic({ mapped: false, route_usage: [], service_usage: [], request_count: 0, error_count: 0 })
          return
        }
        const mappedRouteIDs = new Set((row.mappings || []).map((item) => item.route_id).filter(Boolean))
        const mappedServiceIDs = new Set((row.mappings || []).map((item) => item.service_id).filter(Boolean))
        const routeUsage = (dash?.route_usage || []).filter((item) => mappedRouteIDs.has(item.route_id))
        const serviceUsage = (dash?.service_usage || []).filter((item) => mappedServiceIDs.has(item.service_id))
        setHistory(historyRow || {
          mapped: true,
          revisions: revisions || [],
          deployments: jobs || [],
        })
        setTraffic(trafficRow || {
          mapped: true,
          route_usage: routeUsage,
          service_usage: serviceUsage,
          request_count: routeUsage.reduce((sum, item) => sum + Number(item.request_count || 0), 0),
          error_count: routeUsage.reduce((sum, item) => sum + Number(item.error_count || 0), 0),
        })
      })
      .catch((err) => {
        if (isCancelled()) return
        setApi(null)
        setPolicyView(null)
        setError(errorMessage(err, '加载 API 详情失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [id, reloadKey])

  const envServices = useMemo(
    () => serviceList.filter((item) => !api?.environment || item.environment === api.environment),
    [serviceList, api],
  )
  const envRoutes = useMemo(
    () => routeList.filter((item) => {
      if (api?.environment && item.environment !== api.environment) return false
      if (mappingService && item.service_id !== mappingService) return false
      return true
    }),
    [routeList, api, mappingService],
  )
  const mappedRouteOptions = useMemo(() => {
    const mappings = api?.mappings || []
    const ids = new Set()
    mappings.forEach((item) => {
      if (item.route_id) ids.add(item.route_id)
      else if (item.service_id) {
        routeList.filter((route) => route.service_id === item.service_id).forEach((route) => ids.add(route.id))
      }
    })
    return routeList.filter((item) => ids.has(item.id)).map((item) => ({ value: item.id, label: item.name }))
  }, [api, routeList])
  const mappedServiceID = (api?.mappings || []).find((item) => item.service_id)?.service_id
  const currentDefinition = (api?.definitions || [])[0]

  const onSaveVersion = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      if (editingVersion) await apis.updateDefinition(id, editingVersion.id, values)
      else await apis.createDefinition(id, values)
      message.success(editingVersion ? '已更新版本' : '已创建版本')
      setVersionOpen(false)
      setEditingVersion(null)
      versionForm.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存版本失败'))
    } finally {
      setSaving(false)
    }
  }

  const onSaveSubscription = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      await subscriptions.createForApi(id, {
        app_id: values.app_id,
        route_ids: values.route_ids || [],
      })
      message.success('已添加订阅')
      setSubscriptionOpen(false)
      subscriptionForm.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存订阅失败'))
    } finally {
      setSaving(false)
    }
  }

  const onDeleteSubscription = async () => {
    setConfirming(true)
    try {
      await subscriptions.remove(pendingSubscription.id)
      message.success('已取消订阅')
      setPendingSubscription(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '取消订阅失败'))
    } finally {
      setConfirming(false)
    }
  }

  const onSaveMapping = async (values) => {
    if (saving) return
    setSaving(true)
    try {
      await apis.createMapping(id, {
        service_id: values.service_id,
        route_id: values.route_id || undefined,
        definition_id: values.definition_id || currentDefinition?.id,
      })
      message.success('已添加映射')
      setMappingOpen(false)
      mappingForm.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存映射失败'))
    } finally {
      setSaving(false)
    }
  }

  const onSaveOpenAPI = async (values) => {
    if (saving || !openapiTarget) return
    setSaving(true)
    try {
      await apis.putOpenapi(id, openapiTarget.id, { document: values.document })
      message.success('已保存 OpenAPI')
      setOpenapiOpen(false)
      setOpenapiTarget(null)
      openapiForm.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存 OpenAPI 失败'))
    } finally {
      setSaving(false)
    }
  }

  const onDownload = async (definition) => {
    try {
      const payload = await apis.getOpenapi(id, definition.id)
      downloadText(`${api?.slug || 'api'}-${definition.version}.json`, payload.document || '')
    } catch (err) {
      message.error(errorMessage(err, '下载 OpenAPI 失败'))
    }
  }

  const onDeleteMapping = async () => {
    setConfirming(true)
    try {
      await apis.removeMapping(id, pendingMapping.id)
      message.success('已移除映射')
      setPendingMapping(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '移除映射失败'))
    } finally {
      setConfirming(false)
    }
  }

  const onDeleteVersion = async () => {
    setConfirming(true)
    try {
      await apis.removeDefinition(id, pendingVersion.id)
      message.success('已删除版本')
      setPendingVersion(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除版本失败'))
    } finally {
      setConfirming(false)
    }
  }

  const beforeUpload = (file) => {
    file.text()
      .then((text) => {
        openapiForm.setFieldsValue({ document: text })
        message.success(`已读取 ${file.name}`)
      })
      .catch(() => message.error('读取文件失败'))
    return false
  }

  const mapped = (api?.mappings || []).length > 0

  return (
    <div>
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <PageHeader
        breadcrumbs={[
          { label: 'API 列表', to: '/apis' },
          { label: api?.name || 'API 详情' },
        ]}
        title={api?.name || 'API 详情'}
        description="在此维护定义、版本、OpenAPI、网关映射、发布历史和流量。服务与路由仍可从高级入口管理。"
      />
      {loading && !api ? <Skeleton active paragraph={{ rows: 6 }} /> : (
        <>
          <Descriptions className="detail-meta" size="small" column={3}>
            <Descriptions.Item label="标识">{api?.slug ? <EllipsisText value={api.slug} maxWidth={220} code /> : '-'}</Descriptions.Item>
            <Descriptions.Item label="环境"><EnvTag value={api?.environment} /></Descriptions.Item>
            <Descriptions.Item label="状态">{api?.status ? <StatusTag value={api.status} /> : '-'}</Descriptions.Item>
            <Descriptions.Item label="当前版本">{api?.current_version || '-'}</Descriptions.Item>
            <Descriptions.Item label="映射"><span className="tabular-nums">{api?.mapping_count ?? (api?.mappings || []).length}</span></Descriptions.Item>
            <Descriptions.Item label="描述">{api?.description || '-'}</Descriptions.Item>
            <Descriptions.Item label="访问策略">{accessPolicyLabel(api?.access_policy)}</Descriptions.Item>
          </Descriptions>
          <Tabs
            activeKey={activeTab}
            onChange={setActiveTab}
            items={[
              {
                key: 'definition',
                label: '定义',
                children: (
                  <Table
                    rowKey="id"
                    size="small"
                    pagination={false}
                    dataSource={api?.definitions || []}
                    locale={{ emptyText: <EmptyState description="还没有定义" /> }}
                    columns={[
                      { title: '版本', dataIndex: 'version' },
                      { title: '标题', dataIndex: 'title', render: (value) => <EllipsisText value={value} maxWidth={180} /> },
                      { title: '状态', dataIndex: 'status', render: (value) => <StatusTag value={value} /> },
                      { title: '说明', dataIndex: 'description', render: (value) => <EllipsisText value={value || '-'} maxWidth={240} /> },
                    ]}
                  />
                ),
              },
              {
                key: 'versions',
                label: '版本',
                children: (
                  <>
                    {canWrite && (
                      <Space className="tab-toolbar">
                        <Button type="primary" icon={<PlusOutlined />} onClick={() => { setEditingVersion(null); versionForm.resetFields(); setVersionOpen(true) }}>
                          新建版本
                        </Button>
                        <Button icon={<ImportOutlined />} onClick={() => setImportOpen(true)}>导入 OpenAPI 并挂到定义</Button>
                      </Space>
                    )}
                    <Table
                      rowKey="id"
                      size="small"
                      pagination={false}
                      dataSource={api?.definitions || []}
                      locale={{ emptyText: <EmptyState description="还没有版本" /> }}
                      columns={[
                        { title: '版本', dataIndex: 'version' },
                        { title: '标题', dataIndex: 'title', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
                        { title: '状态', dataIndex: 'status', render: (value) => <StatusTag value={value} /> },
                        { title: 'OpenAPI', dataIndex: 'has_openapi', render: (value, row) => value ? `${row.openapi_title || '已上传'} ${row.openapi_version || ''}`.trim() : '未上传' },
                        {
                          title: '操作',
                          width: 280,
                          render: (_, row) => (
                            <TableRowActions>
                              {row.has_openapi ? (
                                <Button type="link" icon={<DownloadOutlined />} onClick={() => onDownload(row)}>下载</Button>
                              ) : null}
                              {canWrite ? (
                                <>
                                  <Button type="link" icon={<UploadOutlined />} onClick={() => { setOpenapiTarget(row); openapiForm.resetFields(); setOpenapiOpen(true) }}>上传</Button>
                                  <Button type="link" icon={<EditOutlined />} onClick={() => { setEditingVersion(row); versionForm.setFieldsValue(row); setVersionOpen(true) }}>编辑</Button>
                                  <Button type="link" danger className="danger-action" onClick={() => setPendingVersion(row)}>删除</Button>
                                </>
                              ) : null}
                            </TableRowActions>
                          ),
                        },
                      ]}
                    />
                  </>
                ),
              },
              {
                key: 'mapping',
                label: '映射',
                children: (
                  <>
                    {canWrite && (
                      <Button type="primary" icon={<PlusOutlined />} className="tab-toolbar" onClick={() => { mappingForm.resetFields(); setMappingOpen(true) }}>
                        映射服务或路由
                      </Button>
                    )}
                    <Table
                      rowKey="id"
                      size="small"
                      pagination={false}
                      dataSource={api?.mappings || []}
                      locale={{ emptyText: <EmptyState description="还没有映射。请指向已有服务或路由。" /> }}
                      columns={[
                        { title: '服务', dataIndex: 'service_name', render: (value, row) => row.service_id ? <Link to={`/services/${row.service_id}`}><EllipsisText value={value || row.service_id} maxWidth={160} /></Link> : '-' },
                        { title: '路由', dataIndex: 'route_name', render: (value, row) => row.route_id ? <EllipsisText value={value || row.route_id} maxWidth={160} /> : '整个服务' },
                        { title: '环境', dataIndex: 'environment', render: (value) => <EnvTag value={value || api?.environment} /> },
                        {
                          title: '操作',
                          width: 120,
                          render: (_, row) => canWrite ? (
                            <Button type="link" danger className="danger-action" onClick={() => setPendingMapping(row)}>移除</Button>
                          ) : null,
                        },
                      ]}
                    />
                    <div className="section-follow">
                      <Link to="/services">打开服务（高级）</Link>
                    </div>
                  </>
                ),
              },
              {
                key: 'policies',
                label: '生效策略',
                children: (
                  <EffectivePoliciesPanel
                    view={policyView}
                    loading={loading}
                    emptyDescription="还没有映射。映射服务或路由后，这里会显示服务插件、路由插件和最终启用集合。"
                  />
                ),
              },
              {
                key: 'subscriptions',
                label: '订阅',
                children: (
                  <>
                    <Alert
                      type="info"
                      showIcon
                      className="mb-md"
                      message="订阅授权与当前鉴权范围"
                      description={enforcement?.summary || '访问范围由 API 的 access_policy 决定。创建订阅不会自动改变策略。tenant_open 保持租户级 key-auth；subscription_required 只允许已订阅应用；deny_all 拒绝全部调用。'}
                    />
                    {canWrite && (
                      <Space className="tab-toolbar" wrap>
                        <Select
                          className="select-min-240"
                          value={api?.access_policy || 'tenant_open'}
                          options={[
                            { value: 'tenant_open', label: '租户开放：任一租户凭证可调用' },
                            { value: 'subscription_required', label: '需要订阅：仅已订阅应用可调用' },
                            { value: 'deny_all', label: '全部拒绝' },
                          ]}
                          onChange={async (value) => {
                            try {
                              await apis.update(id, { ...api, access_policy: value })
                              message.success('已更新访问策略')
                              load()
                            } catch (err) {
                              message.error(errorMessage(err, '更新访问策略失败'))
                            }
                          }}
                        />
                        <Button type="primary" icon={<PlusOutlined />} onClick={() => { subscriptionForm.resetFields(); setSubscriptionOpen(true) }}>
                          授权应用
                        </Button>
                      </Space>
                    )}
                    <Table
                      rowKey="id"
                      size="small"
                      pagination={false}
                      dataSource={subscriptionList}
                      locale={{ emptyText: <EmptyState description="还没有订阅。是否放行取决于上方访问策略，创建订阅本身不会改变策略。" /> }}
                      columns={[
                        { title: '应用', dataIndex: 'app_name', render: (value, row) => <EllipsisText value={value || row.app_id} maxWidth={160} /> },
                        { title: '路由', dataIndex: 'route_ids', render: (value) => (value && value.length ? value.join(', ') : '全部映射路由') },
                        { title: '状态', dataIndex: 'status', render: (value) => <StatusTag value={value} /> },
                        {
                          title: '操作',
                          width: 120,
                          render: (_, row) => canWrite ? (
                            <Button type="link" danger className="danger-action" onClick={() => setPendingSubscription(row)}>取消</Button>
                          ) : null,
                        },
                      ]}
                    />
                  </>
                ),
              },
              {
                key: 'publish',
                label: '发布历史',
                children: !mapped ? (
                  <EmptyState description="还没有映射。映射服务或路由后，这里会显示该环境的 Revision 与 Deployment。" />
                ) : (
                  <>
                    <Alert type="info" showIcon className="mb-md" message="发布历史读取当前环境的 Revision 与 Deployment 列表。" />
                    <Table
                      rowKey="id"
                      size="small"
                      pagination={false}
                      className="section-block"
                      dataSource={history?.revisions || []}
                      locale={{ emptyText: <EmptyState description="当前环境还没有 Revision" /> }}
                      columns={[
                        { title: '版本号', dataIndex: 'version_number', className: 'tabular-nums' },
                        { title: '状态', dataIndex: 'status', render: (value) => <StatusTag value={value} /> },
                        { title: '摘要', dataIndex: 'change_summary', render: (value) => <EllipsisText value={value || '-'} maxWidth={240} /> },
                        { title: '时间', dataIndex: 'created_at', className: 'timestamp-cell', render: formatTime },
                      ]}
                    />
                    <Table
                      rowKey="id"
                      size="small"
                      pagination={false}
                      dataSource={history?.deployments || []}
                      locale={{ emptyText: <EmptyState description="当前环境还没有 Deployment" /> }}
                      columns={[
                        { title: '动作', dataIndex: 'action' },
                        { title: '状态', dataIndex: 'status', render: (value) => <StatusTag value={value} /> },
                        { title: '失败原因', dataIndex: 'failure_reason', render: (value) => <EllipsisText value={value || '-'} maxWidth={220} /> },
                        { title: '时间', dataIndex: 'created_at', className: 'timestamp-cell', render: formatTime },
                      ]}
                    />
                    <div className="section-follow">
                      <Link to="/versions">打开发布中心</Link>
                    </div>
                  </>
                ),
              },
              {
                key: 'traffic',
                label: '流量',
                children: !mapped ? (
                  <EmptyState description="还没有映射。映射服务或路由后，这里会显示对应路由的近 7 日用量。" />
                ) : (
                  <>
                    <Alert
                      type="info"
                      showIcon
                      className="mb-md"
                      message={`近 7 日调用 ${traffic?.request_count || 0}，错误 ${traffic?.error_count || 0}。数据来自仪表盘按路由 / 按服务用量。`}
                    />
                    <Table
                      rowKey={(row) => row.route_id || row.route_name}
                      size="small"
                      pagination={false}
                      className="section-block"
                      dataSource={traffic?.route_usage || []}
                      locale={{ emptyText: <EmptyState description="映射路由近 7 日还没有调用" /> }}
                      columns={[
                        { title: '路由', dataIndex: 'route_name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
                        { title: '服务', dataIndex: 'service_name', render: (value) => <EllipsisText value={value} maxWidth={160} /> },
                        { title: '调用', dataIndex: 'request_count', className: 'tabular-nums' },
                        { title: '错误', dataIndex: 'error_count', className: 'tabular-nums' },
                      ]}
                    />
                    <Table
                      rowKey={(row) => row.service_id || row.service_name}
                      size="small"
                      pagination={false}
                      dataSource={traffic?.service_usage || []}
                      locale={{ emptyText: <EmptyState description="映射服务近 7 日还没有调用" /> }}
                      columns={[
                        { title: '服务', dataIndex: 'service_name', render: (value, row) => row.service_id ? <Link to={`/services/${row.service_id}`}><EllipsisText value={value || row.service_id} maxWidth={160} /></Link> : (value || '-') },
                        { title: '调用', dataIndex: 'request_count', className: 'tabular-nums' },
                        { title: '错误', dataIndex: 'error_count', className: 'tabular-nums' },
                        { title: '延迟 ms', dataIndex: 'avg_latency_ms', className: 'tabular-nums' },
                      ]}
                    />
                  </>
                ),
              },
            ]}
          />
        </>
      )}
      <FormModal
        title={editingVersion ? '编辑版本' : '新建版本'}
        open={versionOpen}
        onCancel={() => confirmDiscard(versionForm, () => { setVersionOpen(false); setEditingVersion(null) })}
        onOk={() => versionForm.submit()}
        confirmLoading={saving}
        destroyOnClose
      >
        <Form form={versionForm} layout="vertical" validateTrigger="onBlur" onFinish={onSaveVersion} initialValues={{ status: 'draft' }}>
          <Form.Item name="version" label="版本" rules={[{ required: true, message: '请输入版本' }]}><Input placeholder="v2" autoComplete="off" /></Form.Item>
          <Form.Item name="title" label="标题"><Input autoComplete="off" /></Form.Item>
          <Form.Item name="description" label="说明"><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="status" label="状态">
            <Select options={[{ value: 'draft', label: '草稿' }, { value: 'published', label: '已发布' }, { value: 'deprecated', label: '已弃用' }]} />
          </Form.Item>
        </Form>
      </FormModal>
      <FormModal
        title="授权应用访问该 API"
        open={subscriptionOpen}
        onCancel={() => confirmDiscard(subscriptionForm, () => setSubscriptionOpen(false))}
        onOk={() => subscriptionForm.submit()}
        confirmLoading={saving}
        destroyOnClose
      >
        <Form form={subscriptionForm} layout="vertical" validateTrigger="onBlur" onFinish={onSaveSubscription}>
          <Form.Item name="app_id" label="应用" rules={[{ required: true, message: '请选择应用' }]}>
            <Select
              options={appList.filter((item) => item.status === 'active').map((item) => ({
                value: item.id,
                label: item.is_default ? `${item.name}（默认）` : item.name,
              }))}
            />
          </Form.Item>
          <Form.Item name="route_ids" label="路由" extra="留空则授权全部映射路由">
            <Select mode="multiple" allowClear options={mappedRouteOptions} />
          </Form.Item>
        </Form>
      </FormModal>
      <FormModal
        title="映射服务或路由"
        open={mappingOpen}
        onCancel={() => confirmDiscard(mappingForm, () => setMappingOpen(false))}
        onOk={() => mappingForm.submit()}
        confirmLoading={saving}
        destroyOnClose
      >
        <Form form={mappingForm} layout="vertical" validateTrigger="onBlur" onFinish={onSaveMapping}>
          <Form.Item name="service_id" label="服务" rules={[{ required: true, message: '请选择已有服务' }]}>
            <Select
              showSearch
              optionFilterProp="label"
              options={envServices.map((item) => ({ value: item.id, label: `${item.name} (${item.environment})` }))}
            />
          </Form.Item>
          <Form.Item name="route_id" label="路由" extra="留空则映射整个服务">
            <Select
              allowClear
              showSearch
              optionFilterProp="label"
              options={envRoutes.map((item) => ({ value: item.id, label: item.name }))}
            />
          </Form.Item>
          <Form.Item name="definition_id" label="定义版本">
            <Select
              allowClear
              options={(api?.definitions || []).map((item) => ({ value: item.id, label: item.version }))}
            />
          </Form.Item>
        </Form>
      </FormModal>
      <FormDrawer
        title={openapiTarget ? `上传 OpenAPI · ${openapiTarget.version}` : '上传 OpenAPI'}
        open={openapiOpen}
        onClose={() => confirmDiscard(openapiForm, () => { setOpenapiOpen(false); setOpenapiTarget(null) })}
        onSubmit={() => openapiForm.submit()}
        confirmLoading={saving}
        maskClosable={!saving}
        width={640}
      >
        <Form form={openapiForm} layout="vertical" onFinish={onSaveOpenAPI}>
          <Upload accept=".json,.yaml,.yml,.txt" maxCount={1} showUploadList={false} beforeUpload={beforeUpload}>
            <Button icon={<UploadOutlined />} className="mb-sm">选择文件</Button>
          </Upload>
          <Form.Item name="document" label="文档" rules={[{ required: true, message: '请粘贴或上传 Swagger / OpenAPI 文档' }]}>
            <Input.TextArea rows={16} spellCheck={false} className="mono-text" />
          </Form.Item>
        </Form>
      </FormDrawer>
      <OpenAPIImportModal
        open={importOpen}
        services={envServices}
        definitionId={currentDefinition?.id}
        defaultServiceId={mappedServiceID}
        onClose={() => setImportOpen(false)}
        onImported={load}
      />
      <DangerConfirm
        open={Boolean(pendingSubscription)}
        title="取消订阅"
        confirmLoading={confirming}
        description="取消后该应用不再属于此 API 的 ACL 允许组。访问策略保持不变；若策略是需要订阅且没有剩余订阅，映射路由会拒绝调用。"
        onCancel={() => setPendingSubscription(null)}
        onConfirm={onDeleteSubscription}
      />
      <DangerConfirm
        open={Boolean(pendingMapping)}
        title="移除映射"
        confirmLoading={confirming}
        description="只会解除目录映射，不会删除底层服务或路由。"
        onCancel={() => setPendingMapping(null)}
        onConfirm={onDeleteMapping}
      />
      <DangerConfirm
        open={Boolean(pendingVersion)}
        title="删除版本"
        confirmName={pendingVersion?.version}
        confirmLoading={confirming}
        description="删除后该版本的 OpenAPI 也会一并移除。目录至少保留一个版本。"
        onCancel={() => setPendingVersion(null)}
        onConfirm={onDeleteVersion}
      />
    </div>
  )
}
