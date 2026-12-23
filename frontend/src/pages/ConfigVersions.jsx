import { useEffect, useState } from 'react'
import { useLocation } from 'react-router-dom'
import { Alert, Button, Form, Input, InputNumber, Modal, Select, Space, Table, Tag, message } from 'antd'
import { configVersions, deployments as deploymentApi, environments, errorMessage, services as serviceApi } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import DiffView from '../components/DiffView'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import CopyButton from '../components/CopyButton'
import EllipsisText from '../components/EllipsisText'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { ENVIRONMENTS } from '../utils/format'
import { confirmDiscard } from '../utils/unsaved'

function formatTime(value) {
  if (!value) return '-'
  return String(value).replace('T', ' ').replace('Z', '')
}

function ValidateErrors({ result }) {
  if (!result) return null
  return (
    <div style={{ marginBottom: 16 }}>
      <Alert
        type={result.valid ? 'success' : 'error'}
        showIcon
        style={{ marginBottom: 12 }}
        message={result.valid ? '校验通过：引用、路由冲突、插件目标和 MCP 协议能力均可用' : '校验未通过，请先处理字段错误'}
      />
      {(result.errors || []).length > 0 ? (
        <Table
          size="small"
          pagination={false}
          rowKey={(row, index) => `${row.kind}-${row.name}-${row.field}-${index}`}
          dataSource={result.errors}
          columns={[
            { title: '类型', dataIndex: 'kind', width: 120 },
            { title: '名称', dataIndex: 'name', width: 160 },
            { title: '字段', dataIndex: 'field', width: 140 },
            { title: '错误', dataIndex: 'message' },
          ]}
        />
      ) : null}
    </div>
  )
}

export default function ConfigVersionsPage() {
  const location = useLocation()
  const [list, setList] = useState([])
  const [jobs, setJobs] = useState([])
  const [jobDetail, setJobDetail] = useState(null)
  const [svcList, setSvcList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [yaml, setYaml] = useState('')
  const [open, setOpen] = useState(false)
  const [importOpen, setImportOpen] = useState(false)
  const [importPlan, setImportPlan] = useState(null)
  const [publishDiff, setPublishDiff] = useState(null)
  const [publishCheck, setPublishCheck] = useState(null)
  const [deployDiff, setDeployDiff] = useState(null)
  const [deployCheck, setDeployCheck] = useState(null)
  const [validateResult, setValidateResult] = useState(null)
  const [revisionDiff, setRevisionDiff] = useState(null)
  const [rollback, setRollback] = useState(null)
  const [syncDiff, setSyncDiff] = useState(null)
  const [syncBody, setSyncBody] = useState(null)
  const [busy, setBusy] = useState(false)
  const [previewing, setPreviewing] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [form] = Form.useForm()
  const [syncForm] = Form.useForm()
  const { environment, canWrite, liveSync } = useConsole()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      configVersions.list(environment),
      serviceApi.list(environment).catch(() => []),
      deploymentApi.list(environment).catch(() => []),
    ])
      .then(([rows, services, deployments]) => {
        if (isCancelled()) return
        setList(rows || [])
        setSvcList(services || [])
        setJobs(deployments || [])
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [reloadKey])

  useEffect(() => {
    const hash = location.hash.replace('#', '')
    if (!hash) return
    const node = document.getElementById(hash)
    if (node) node.scrollIntoView({ block: 'start' })
  }, [location.hash, loading])

  const onPreviewPublish = async () => {
    setPreviewing('publish')
    try {
      const [check, diff] = await Promise.all([
        configVersions.validate({ environment }),
        configVersions.previewPublish({ environment }),
      ])
      setPublishCheck(check)
      setPublishDiff(diff)
    } catch (err) {
      message.error(errorMessage(err, '预览失败'))
    } finally {
      setPreviewing('')
    }
  }

  const onValidate = async (versionID) => {
    setPreviewing(versionID ? `validate-${versionID}` : 'validate')
    try {
      const result = await configVersions.validate(versionID ? { version_id: versionID } : { environment })
      setValidateResult(result)
    } catch (err) {
      message.error(errorMessage(err, '校验失败'))
    } finally {
      setPreviewing('')
    }
  }

  const onDiffRevision = async (row) => {
    setPreviewing(`diff-${row.id}`)
    try {
      const diff = await configVersions.diff({ version_id: row.id })
      setRevisionDiff({ row, diff })
    } catch (err) {
      message.error(errorMessage(err, 'Diff 失败'))
    } finally {
      setPreviewing('')
    }
  }

  const onPreviewDeploy = async () => {
    setPreviewing('deploy')
    try {
      const [check, diff] = await Promise.all([
        configVersions.validate({ environment }),
        configVersions.diff({ environment }),
      ])
      setDeployCheck(check)
      setDeployDiff(diff)
    } catch (err) {
      message.error(errorMessage(err, 'Deploy 预览失败'))
    } finally {
      setPreviewing('')
    }
  }

  const onDeploy = async () => {
    setBusy(true)
    try {
      const result = await configVersions.deploy({ environment, summary: 'console deploy' })
      if (result?.validate && result.validate.valid === false) {
        setDeployCheck(result.validate)
        message.error('校验未通过，未执行 Deploy')
        return
      }
      message.success('已 Deploy 到 Kong')
      setDeployDiff(null)
      setDeployCheck(null)
      load()
    } catch (err) {
      const payload = err?.response?.data
      if (payload?.validate) setDeployCheck(payload.validate)
      message.error(errorMessage(err, 'Deploy 失败'))
    } finally {
      setBusy(false)
    }
  }

  const onPublish = async () => {
    setBusy(true)
    try {
      await configVersions.publish({ environment, summary: 'console snapshot' })
      message.success('已保存版本快照')
      setPublishDiff(null)
      setPublishCheck(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存快照失败'))
    } finally {
      setBusy(false)
    }
  }

  const onPreviewRollback = async (row) => {
    setPreviewing(row.id)
    try {
      const diff = await configVersions.previewRollback(row.id)
      setRollback({ row, diff })
    } catch (err) {
      message.error(errorMessage(err, '预览失败'))
    } finally {
      setPreviewing('')
    }
  }

  const onRollback = async () => {
    setBusy(true)
    try {
      await configVersions.rollback(rollback.row.id)
      message.success('已回滚')
      setRollback(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '回滚失败'))
    } finally {
      setBusy(false)
    }
  }

  const onExport = async () => {
    setPreviewing('export')
    try {
      const res = await configVersions.exportYaml(environment)
      setYaml(res.yaml || '')
      setOpen(true)
    } catch (err) {
      message.error(errorMessage(err, '导出失败'))
    } finally {
      setPreviewing('')
    }
  }

  const onImport = async (values) => {
    setPreviewing('import')
    try {
      const plan = await configVersions.importYaml({ environment, yaml: values.yaml }, true)
      setImportPlan({ yaml: values.yaml, plan })
    } catch (err) {
      message.error(errorMessage(err, '预检失败'))
    } finally {
      setPreviewing('')
    }
  }

  const onApplyImport = async () => {
    setBusy(true)
    try {
      await configVersions.importYaml({ environment, yaml: importPlan.yaml })
      message.success('已导入')
      setImportPlan(null)
      setImportOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '导入失败'))
    } finally {
      setBusy(false)
    }
  }

  const onPreviewSync = async (values) => {
    if (values.from === values.to) {
      message.error('源环境和目标环境不能相同')
      return
    }
    const body = {
      from: values.from,
      to: values.to,
      upstream_overrides: (values.overrides || []).filter((item) => item?.service),
    }
    setPreviewing('sync')
    try {
      const diff = await environments.preview(body)
      setSyncBody(body)
      setSyncDiff(diff)
    } catch (err) {
      message.error(errorMessage(err, '预览失败'))
    } finally {
      setPreviewing('')
    }
  }

  const onSync = async () => {
    setBusy(true)
    try {
      await environments.sync(syncBody)
      message.success('环境已同步')
      setSyncDiff(null)
    } catch (err) {
      message.error(errorMessage(err, '同步失败'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <PageHeader title="配置版本与回滚" description={liveSync ? '快照记录当前已生效的服务、路由、插件和 MCP，用于 Diff 和回滚。保存快照只创建修订。Deploy 会先校验，再把期望配置推到 Kong，并记录修订与 Deployment。回滚会创建 Deployment。旧快照若没有 MCP 段，回滚时不改动当前 MCP 资源。' : '当前环境保存的是期望配置。Deploy 会先校验，再推送到 Kong，成功后记录修订与 Deployment。保存快照只记录当前期望配置，不会推 Kong。回滚会创建 Deployment。旧快照若没有 MCP 段，回滚时不改动当前 MCP 资源。'} />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <Space id="deck" style={{ marginBottom: 16 }} wrap>
        <Tag color={environment === 'prod' ? 'red' : 'blue'}>{environment}</Tag>
        {canWrite && <Button type="primary" loading={previewing === 'deploy'} onClick={onPreviewDeploy}>Deploy</Button>}
        {canWrite && <Button loading={previewing === 'publish'} onClick={onPreviewPublish}>保存版本快照</Button>}
        <Button loading={previewing === 'validate'} onClick={() => onValidate()}>校验</Button>
        <Button loading={previewing === 'export'} onClick={onExport}>导出 decK YAML</Button>
        {canWrite && <Button onClick={() => setImportOpen(true)}>导入 decK YAML</Button>}
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        locale={{ emptyText: <EmptyState description="还没有版本快照" /> }}
        columns={[
          { title: '版本', dataIndex: 'version_number', width: 80, className: 'tabular-nums' },
          { title: '环境', dataIndex: 'environment', width: 100 },
          { title: '集群', dataIndex: 'cluster_id', width: 140, render: (value) => <EllipsisText value={value || '-'} maxWidth={120} code /> },
          { title: '资源种类', dataIndex: 'resource_kinds', render: (value) => (value || []).map((kind) => <Tag key={kind}>{kind}</Tag>) },
          { title: '状态', dataIndex: 'status', width: 160, render: (value) => <Tag color={value === 'published' ? 'green' : 'default'}>{value === 'published' ? '快照已保存' : value}</Tag> },
          { title: '说明', dataIndex: 'change_summary', render: (value) => <EllipsisText value={value} maxWidth={240} /> },
          { title: '时间', dataIndex: 'created_at', className: 'timestamp-cell', render: formatTime },
          { title: '操作', width: 220, render: (_, row) => (
            <Space size={0}>
              <Button type="link" loading={previewing === `validate-${row.id}`} onClick={() => onValidate(row.id)}>校验</Button>
              <Button type="link" loading={previewing === `diff-${row.id}`} onClick={() => onDiffRevision(row)}>Diff</Button>
              {canWrite ? <Button type="link" loading={previewing === row.id} onClick={() => onPreviewRollback(row)}>回滚</Button> : null}
            </Space>
          ) },
        ]}
      />
      <PageHeader title="Deployment 任务" description="Deploy 和回滚会生成带状态、日志和失败原因的任务。保存版本快照只创建修订。" />
      <Table
        rowKey="id"
        loading={loading}
        dataSource={jobs}
        size="middle"
        locale={{ emptyText: <EmptyState description="还没有 Deployment 任务" /> }}
        columns={[
          { title: '动作', dataIndex: 'action', width: 100 },
          { title: '环境', dataIndex: 'environment', width: 100 },
          { title: '状态', dataIndex: 'status', width: 120, render: (value) => <Tag color={value === 'succeeded' ? 'green' : value === 'failed' ? 'red' : 'blue'}>{value}</Tag> },
          { title: '失败原因', dataIndex: 'failure_reason', render: (value) => <EllipsisText value={value || '-'} maxWidth={240} /> },
          { title: '时间', dataIndex: 'created_at', className: 'timestamp-cell', render: formatTime },
          { title: '操作', width: 100, render: (_, row) => (
            <Button type="link" onClick={async () => {
              try {
                setJobDetail(await deploymentApi.get(row.id))
              } catch (err) {
                message.error(errorMessage(err, '加载任务失败'))
              }
            }}>日志</Button>
          ) },
        ]}
      />
      {canWrite && (
        <Form
          id="sync"
          form={syncForm}
          layout="vertical"
          style={{ marginTop: 24 }}
          onFinish={onPreviewSync}
          initialValues={{ from: environment === 'prod' ? 'staging' : environment, to: environment === 'prod' ? 'prod' : 'staging' }}
        >
          <Space align="start" wrap>
            <Form.Item name="from" label="从"><Select options={ENVIRONMENTS} style={{ width: 140 }} /></Form.Item>
            <Form.Item name="to" label="到"><Select options={ENVIRONMENTS} style={{ width: 140 }} /></Form.Item>
          </Space>
          <Form.List name="overrides">
            {(fields, { add, remove }) => (
              <div>
                {fields.map((field) => (
                  <Space key={field.key} align="baseline">
                    <Form.Item name={[field.name, 'service']} label="服务">
                      <Select style={{ width: 180 }} options={svcList.map((item) => ({ value: item.name, label: item.name }))} />
                    </Form.Item>
                    <Form.Item name={[field.name, 'host']} label="目标 Host"><Input placeholder="prod.internal" /></Form.Item>
                    <Form.Item name={[field.name, 'port']} label="目标端口"><InputNumber min={1} max={65535} /></Form.Item>
                    <Button type="link" onClick={() => remove(field.name)}>移除</Button>
                  </Space>
                ))}
                <Button onClick={() => add({ service: svcList[0]?.name })} style={{ marginRight: 8 }}>添加上游覆盖</Button>
              </div>
            )}
          </Form.List>
          <Button htmlType="submit" style={{ marginTop: 12 }} loading={previewing === 'sync'}>预览环境同步</Button>
        </Form>
      )}
      <Modal
        title="decK YAML"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={() => setOpen(false)}
        width={720}
        footer={[
          <CopyButton key="copy" text={yaml}>复制 YAML</CopyButton>,
          <Button key="close" type="primary" onClick={() => setOpen(false)}>关闭</Button>,
        ]}
      >
        <Input.TextArea rows={16} value={yaml} readOnly />
      </Modal>
      <Modal
        title="导入 decK YAML"
        open={importOpen}
        onCancel={() => confirmDiscard(form, () => setImportOpen(false))}
        onOk={() => form.submit()}
        confirmLoading={previewing === 'import'}
        okText="预检"
        destroyOnClose
      >
        <Form form={form} layout="vertical" onFinish={onImport}>
          <Form.Item name="yaml" label="YAML" rules={[{ required: true, message: '请粘贴 YAML' }]}><Input.TextArea rows={12} spellCheck={false} /></Form.Item>
        </Form>
      </Modal>
      <Modal
        title="decK 导入预检"
        open={Boolean(importPlan)}
        onCancel={() => setImportPlan(null)}
        onOk={onApplyImport}
        confirmLoading={busy}
        okText="应用导入"
        okButtonProps={{ disabled: importPlan ? !importPlan.plan?.valid : true }}
        width={720}
      >
        <Alert
          type={importPlan?.plan?.valid ? 'success' : 'error'}
          showIcon
          style={{ marginBottom: 12 }}
          message={importPlan?.plan?.valid ? '预检通过，尚未写入数据库或 Kong' : '存在冲突，不能导入'}
        />
        <Table size="small" pagination={false} rowKey={(row, index) => `c-${index}`} dataSource={importPlan?.plan?.creates || []} columns={[{ title: '创建', dataIndex: 'kind' }, { title: '名称', dataIndex: 'name' }]} />
        <Table size="small" pagination={false} rowKey={(row, index) => `u-${index}`} dataSource={importPlan?.plan?.updates || []} columns={[{ title: '更新', dataIndex: 'kind' }, { title: '名称', dataIndex: 'name' }]} />
        <Table size="small" pagination={false} rowKey={(row, index) => `x-${index}`} dataSource={importPlan?.plan?.conflicts || []} columns={[{ title: '冲突', dataIndex: 'kind' }, { title: '名称', dataIndex: 'name' }, { title: '原因', dataIndex: 'reason' }]} />
      </Modal>
      <Modal title={`保存 ${environment} 版本快照`} open={Boolean(publishDiff)} onCancel={() => { setPublishDiff(null); setPublishCheck(null) }} onOk={onPublish} confirmLoading={busy} width={860} okText="确认保存">
        <ValidateErrors result={publishCheck} />
        <DiffView diff={publishDiff} />
      </Modal>
      <Modal
        title={`Deploy ${environment} 期望配置`}
        open={Boolean(deployDiff)}
        onCancel={() => { setDeployDiff(null); setDeployCheck(null) }}
        onOk={onDeploy}
        confirmLoading={busy}
        width={860}
        okText="确认 Deploy"
        okButtonProps={{ disabled: deployCheck ? !deployCheck.valid : false, danger: environment === 'prod' }}
      >
        <Alert
          type={environment === 'prod' ? 'warning' : 'info'}
          showIcon
          style={{ marginBottom: 12 }}
          message={environment === 'prod' ? 'Deploy 会把当前期望配置推到生产 Kong，并记录修订与 Deployment。' : 'Deploy 会校验当前配置并推送到 Kong，同时记录修订与 Deployment。'}
        />
        <ValidateErrors result={deployCheck} />
        <DiffView diff={deployDiff} />
      </Modal>
      <Modal
        title={validateResult?.version_id ? '修订校验' : `校验 ${environment} 当前配置`}
        open={Boolean(validateResult)}
        onCancel={() => setValidateResult(null)}
        onOk={() => setValidateResult(null)}
        width={860}
        footer={[<Button key="close" type="primary" onClick={() => setValidateResult(null)}>关闭</Button>]}
      >
        <ValidateErrors result={validateResult} />
      </Modal>
      <Modal
        title={revisionDiff ? `对照 v${revisionDiff.row.version_number} 的 Diff` : '修订 Diff'}
        open={Boolean(revisionDiff)}
        onCancel={() => setRevisionDiff(null)}
        onOk={() => setRevisionDiff(null)}
        width={860}
        footer={[<Button key="close" type="primary" onClick={() => setRevisionDiff(null)}>关闭</Button>]}
      >
        <DiffView diff={revisionDiff?.diff} />
      </Modal>
      <DangerConfirm
        open={Boolean(rollback)}
        title="回滚版本"
        environment={rollback?.row?.environment}
        confirmName={rollback ? `v${rollback.row.version_number}` : ''}
        confirmLoading={busy}
        okText="确认回滚"
        description="回滚会把该环境的服务、路由、插件和 MCP 恢复到所选快照，并立即同步到 Kong。若快照没有 MCP 段，当前 MCP 资源保持不变。"
        onCancel={() => setRollback(null)}
        onConfirm={onRollback}
      >
        <DiffView diff={rollback?.diff} />
      </DangerConfirm>
      <Modal
        title="环境同步预览"
        open={Boolean(syncDiff)}
        onCancel={() => setSyncDiff(null)}
        onOk={onSync}
        confirmLoading={busy}
        width={860}
        okText="执行同步"
        okButtonProps={{ danger: syncBody?.to === 'prod' }}
      >
        {syncBody?.to === 'prod' ? (
          <Alert type="warning" showIcon style={{ marginBottom: 12 }} message="目标环境是 prod，同步只写入期望配置，需要再执行 Deploy 才会作用到生产 Kong。" />
        ) : null}
        <DiffView diff={syncDiff} />
      </Modal>
      <Modal
        title="Deployment 日志"
        open={Boolean(jobDetail)}
        onCancel={() => setJobDetail(null)}
        onOk={() => setJobDetail(null)}
        width={720}
        footer={[<Button key="close" type="primary" onClick={() => setJobDetail(null)}>关闭</Button>]}
      >
        <p>状态：{jobDetail?.status || '-'}</p>
        {jobDetail?.failure_reason ? <Alert type="error" showIcon style={{ marginBottom: 12 }} message={jobDetail.failure_reason} /> : null}
        <Input.TextArea rows={12} value={jobDetail?.logs || ''} readOnly />
      </Modal>
    </div>
  )
}
