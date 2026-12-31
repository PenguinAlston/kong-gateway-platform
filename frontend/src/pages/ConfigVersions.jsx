import { useEffect, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { Alert, Button, Form, Input, InputNumber, Select, Space, Table, Tabs, Tag, Typography, message } from 'antd'
import FormDrawer from '../components/FormDrawer'
import FormModal from '../components/FormModal'
import { configVersions, currentUser, deployments as deploymentApi, environments, errorMessage, releaseApprovals, releasePolicy, services as serviceApi } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import DiffView from '../components/DiffView'
import PageHeader from '../components/PageHeader'
import LoadError from '../components/LoadError'
import EmptyState from '../components/EmptyState'
import CopyButton from '../components/CopyButton'
import EllipsisText from '../components/EllipsisText'
import StatusTag, { EnvTag } from '../components/StatusTag'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { ENVIRONMENTS, formatTime } from '../utils/format'
import { confirmDiscard } from '../utils/unsaved'
import { isLoadFailedEmpty } from '../utils/listState'
import MotionSwitch from '../components/MotionSwitch'

const { Paragraph } = Typography

const HASH_TABS = {
  sync: 'sync',
  deck: 'deck',
  drift: 'drift',
}

const ACTION_LABELS = {
  publish: '发布',
  rollback: '回滚',
  reconcile: 'Reconcile',
  sync: '环境提升',
  promote: '环境提升',
}

const DRIFT_STATUS_LABELS = {
  missing: '缺失',
  extra: '多余',
  mismatched: '字段差异',
  foreign: '未标记',
}

function tabFromHash(hash) {
  const key = String(hash || '').replace('#', '')
  return HASH_TABS[key] || 'versions'
}

function actionLabel(value) {
  return ACTION_LABELS[value] || value || '-'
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
  const navigate = useNavigate()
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
  const [policy, setPolicy] = useState(null)
  const [approvals, setApprovals] = useState([])
  const [drift, setDrift] = useState(null)
  const [reconcileOpen, setReconcileOpen] = useState(false)
  const [form] = Form.useForm()
  const [syncForm] = Form.useForm()
  const { environment, canWrite, liveSync, fastApply, role } = useConsole()
  const userID = currentUser()?.id || ''
  const approvalRequired = environment === 'prod' && Boolean(policy?.require_prod_approval) && !fastApply
  const latestApproval = (approvals || [])[0]
  const succeededJobs = (jobs || []).filter((row) => row.status === 'succeeded' && row.revision_id)
  const versionByID = Object.fromEntries((list || []).map((row) => [row.id, row]))
  const rollbackVersion = rollback?.version
  const rollbackEnv = rollback?.job?.environment || rollbackVersion?.environment
  const hideSnapshots = isLoadFailedEmpty(error, list)
  const hideJobs = isLoadFailedEmpty(error, jobs)
  const activeTab = tabFromHash(location.hash)
  const deployBlocked = !canWrite || (approvalRequired && latestApproval?.status !== 'approved')
  const deployDisabledReason = !canWrite
    ? '当前账号只读，不能发布。'
    : approvalRequired && latestApproval?.status !== 'approved'
      ? (latestApproval?.status === 'pending'
        ? 'prod 发布需要另一位审批人批准，当前审批仍待处理。'
        : latestApproval?.status === 'rejected'
          ? '最近一次审批已被拒绝，请重新提交审批后再发布。'
          : 'prod 发布已开启审批，请先提交并由另一位审批人批准。')
      : ''

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    Promise.all([
      configVersions.list(environment),
      serviceApi.list(environment).catch(() => []),
      deploymentApi.list(environment).catch(() => []),
      releasePolicy.get().catch(() => null),
      releaseApprovals.list(environment).catch(() => []),
    ])
      .then(([rows, services, deployments, nextPolicy, nextApprovals]) => {
        if (isCancelled()) return
        setList(rows || [])
        setSvcList(services || [])
        setJobs(deployments || [])
        setPolicy(nextPolicy)
        setApprovals(nextApprovals || [])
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
    if (!hash) return undefined
    const timer = window.setTimeout(() => {
      const node = document.getElementById(hash)
      if (node) node.scrollIntoView({ block: 'start' })
    }, 0)
    return () => window.clearTimeout(timer)
  }, [location.hash, loading, activeTab])

  const onTabChange = (key) => {
    navigate({
      pathname: '/versions',
      search: location.search,
      hash: key === 'versions' ? '' : `#${key}`,
    }, { replace: true })
  }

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
      if (result?.verify && result.verify.ok === false) {
        message.error('Deploy 后校验未通过')
        load()
        return
      }
      message.success('已发布，并完成生效校验')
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

  const onPreviewRollback = async (job) => {
    setPreviewing(job.id)
    try {
      const diff = await configVersions.previewRollback({ deployment_id: job.id })
      setRollback({ job, version: versionByID[job.revision_id], diff })
    } catch (err) {
      message.error(errorMessage(err, '预览失败'))
    } finally {
      setPreviewing('')
    }
  }

  const onRollback = async () => {
    setBusy(true)
    try {
      await configVersions.rollback({ deployment_id: rollback.job.id })
      message.success('已回滚到所选成功 Deployment 的修订')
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

  const onTogglePolicy = async (checked, platform = false) => {
    setBusy(true)
    try {
      const next = await releasePolicy.update({ require_prod_approval: checked, platform })
      setPolicy(platform ? await releasePolicy.get() : next)
      message.success(checked ? '已开启 prod Deploy 审批' : '已关闭 prod Deploy 审批')
    } catch (err) {
      message.error(errorMessage(err, '更新审批策略失败'))
    } finally {
      setBusy(false)
    }
  }

  const onRequestApproval = async () => {
    setBusy(true)
    try {
      await releaseApprovals.request({ environment })
      message.success('已提交审批')
      load()
    } catch (err) {
      message.error(errorMessage(err, '提交审批失败'))
    } finally {
      setBusy(false)
    }
  }

  const onApprove = async () => {
    if (!latestApproval) return
    setBusy(true)
    try {
      await releaseApprovals.approve(latestApproval.id)
      message.success('已批准')
      load()
    } catch (err) {
      message.error(errorMessage(err, '批准失败'))
    } finally {
      setBusy(false)
    }
  }

  const onReject = async () => {
    if (!latestApproval) return
    setBusy(true)
    try {
      await releaseApprovals.reject(latestApproval.id, { reason: 'console reject' })
      message.success('已拒绝')
      load()
    } catch (err) {
      message.error(errorMessage(err, '拒绝失败'))
    } finally {
      setBusy(false)
    }
  }

  const onDetectDrift = async () => {
    setPreviewing('drift')
    try {
      const report = await configVersions.drift(environment)
      setDrift(report)
      if (report?.in_sync) message.success('默认集群与最近成功修订一致')
      else message.warning('发现漂移：请查看缺失、多余、字段差异和未标记对象')
    } catch (err) {
      message.error(errorMessage(err, '漂移检测失败'))
    } finally {
      setPreviewing('')
    }
  }

  const onReconcile = async () => {
    setBusy(true)
    try {
      const result = await configVersions.reconcile({ environment })
      if (result?.verify && result.verify.ok === false) {
        message.error('Reconcile 后读回校验未通过')
      } else {
        message.success('已按最近成功修订重新发布，并记录 Deployment 与审计')
      }
      setReconcileOpen(false)
      setDrift(result?.drift || null)
      load()
    } catch (err) {
      message.error(errorMessage(err, 'Reconcile 失败'))
    } finally {
      setBusy(false)
    }
  }

  const onRequestReconcileApproval = async () => {
    setBusy(true)
    try {
      await releaseApprovals.requestReconcile({ environment })
      message.success('已提交 Reconcile 审批')
      load()
    } catch (err) {
      message.error(errorMessage(err, '提交 Reconcile 审批失败'))
    } finally {
      setBusy(false)
    }
  }

  const onRetry = async (row) => {
    setBusy(true)
    try {
      await deploymentApi.retry(row.id)
      message.success('已重试 Deployment')
      load()
    } catch (err) {
      message.error(errorMessage(err, '重试失败'))
    } finally {
      setBusy(false)
    }
  }

  const onVerify = async (row) => {
    setPreviewing(`verify-${row.id}`)
    try {
      const result = await deploymentApi.verify(row.id)
      if (result?.ok) message.success('生效配置与期望配置一致')
      else message.error('生效配置与期望配置不一致')
      setJobDetail(await deploymentApi.get(row.id))
    } catch (err) {
      message.error(errorMessage(err, '校验失败'))
    } finally {
      setPreviewing('')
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
      const result = await environments.sync(syncBody)
      if (result?.status === 'pending_deploy') {
        message.success('已写入目标环境期望配置，并创建待发布 Deployment。prod 需审批后 Deploy。')
      } else {
        message.success('环境已提升，并完成目标修订与 Deployment')
      }
      setSyncDiff(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '同步失败'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <PageHeader
        title="配置版本与回滚"
        description="校验、发布、审批、回滚当前环境配置，并检查与默认集群是否一致。"
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      {environment === 'prod' ? (
        <Alert
          type={approvalRequired ? 'warning' : 'info'}
          showIcon
          style={{ marginBottom: 16 }}
          message={approvalRequired ? 'prod Deploy 已开启审批：编辑人提交后，须由另一位管理员批准才能 Deploy。' : 'prod Deploy 审批当前关闭。开启后，Deploy 需要与编辑人不同的审批人。'}
          action={canWrite ? (
            <Space>
              <MotionSwitch checked={Boolean(policy?.require_prod_approval)} loading={busy} onChange={(checked) => onTogglePolicy(checked, false)} checkedChildren="租户审批开" unCheckedChildren="租户审批关" />
              {role === 'platform_admin' ? <MotionSwitch checked={policy?.source === 'platform' && Boolean(policy?.require_prod_approval)} loading={busy} onChange={(checked) => onTogglePolicy(checked, true)} checkedChildren="平台默认开" unCheckedChildren="平台默认关" /> : null}
            </Space>
          ) : null}
        />
      ) : null}
      {fastApply ? <Alert type="info" showIcon style={{ marginBottom: 16 }} message="dev 保存后立即生效，并跳过审批。" /> : null}
      <div className="release-status-bar">
        <div className="release-status-meta">
          <EnvTag value={environment} />
          {approvalRequired ? (
            latestApproval?.status ? <StatusTag value={latestApproval.status} /> : <Tag>未提交</Tag>
          ) : (
            <Tag>审批未开启</Tag>
          )}
        </div>
        <div className="release-status-actions">
          {approvalRequired && canWrite ? <Button loading={busy} onClick={onRequestApproval}>提交审批</Button> : null}
          {canWrite && latestApproval?.status === 'pending' && latestApproval?.requested_by !== userID ? (
            <>
              <Button type="primary" loading={busy} onClick={onApprove}>批准</Button>
              <Button danger loading={busy} onClick={onReject}>拒绝</Button>
            </>
          ) : null}
          <Button
            type="primary"
            loading={previewing === 'deploy'}
            onClick={onPreviewDeploy}
            disabled={deployBlocked}
          >
            Deploy
          </Button>
        </div>
        {deployDisabledReason ? <Paragraph type="secondary" className="release-status-reason">{deployDisabledReason}</Paragraph> : null}
      </div>
      {approvalRequired && latestApproval?.requested_by === userID && latestApproval?.status === 'pending' ? (
        <Alert type="info" showIcon style={{ marginBottom: 16 }} message="你已提交审批。须由另一位管理员批准后才能 Deploy。" />
      ) : null}
      <Tabs
        className="release-tabs"
        activeKey={activeTab}
        onChange={onTabChange}
        items={[
          {
            key: 'versions',
            label: '版本与发布',
            children: (
              <div>
                <Paragraph type="secondary">
                  {liveSync
                    ? '保存快照只创建修订，用于 Diff。发布会先校验再生效，校验通过后才记为成功。'
                    : '当前环境保存的是期望配置。保存快照不会发布；发布会先校验再生效。'}
                </Paragraph>
                <Space style={{ marginBottom: 16 }} wrap>
                  {canWrite ? <Button loading={previewing === 'publish'} onClick={onPreviewPublish}>保存版本快照</Button> : null}
                  <Button loading={previewing === 'validate'} onClick={() => onValidate()}>校验</Button>
                </Space>
                {hideSnapshots ? null : (
                <div className="table-scroll">
                <Table
                  rowKey="id"
                  loading={loading}
                  dataSource={list}
                  size="middle"
                  scroll={{ x: 1080 }}
                  locale={{ emptyText: <EmptyState description="还没有版本快照" /> }}
                  columns={[
                    { title: '版本', dataIndex: 'version_number', width: 80, className: 'tabular-nums' },
                    { title: '环境', dataIndex: 'environment', width: 100, render: (value) => <EnvTag value={value} muted={Boolean(environment)} /> },
                    { title: '集群', dataIndex: 'cluster_id', width: 140, render: (value) => <EllipsisText value={value || '-'} maxWidth={120} code /> },
                    { title: '资源种类', dataIndex: 'resource_kinds', render: (value) => (value || []).map((kind) => <Tag key={kind}>{kind}</Tag>) },
                    { title: '状态', dataIndex: 'status', width: 160, render: (value) => <Tag color={value === 'published' ? 'green' : 'default'}>{value === 'published' ? '快照已保存' : value}</Tag> },
                    { title: '说明', dataIndex: 'change_summary', render: (value) => <EllipsisText value={value} maxWidth={240} /> },
                    { title: '时间', dataIndex: 'created_at', className: 'timestamp-cell', render: formatTime },
                    { title: '操作', width: 220, render: (_, row) => (
                      <Space size={0}>
                        <Button type="link" loading={previewing === `validate-${row.id}`} onClick={() => onValidate(row.id)}>校验</Button>
                        <Button type="link" loading={previewing === `diff-${row.id}`} onClick={() => onDiffRevision(row)}>Diff</Button>
                      </Space>
                    ) },
                  ]}
                />
                </div>
                )}
                <Typography.Title level={5} style={{ marginTop: 24 }}>成功 Deployment</Typography.Title>
                <Paragraph type="secondary">回滚只能指向成功 Deployment 记录的修订。prod 回滚需要输入修订名确认。</Paragraph>
                {hideJobs ? null : (
                <div className="table-scroll">
                <Table
                  rowKey="id"
                  loading={loading}
                  dataSource={succeededJobs}
                  size="middle"
                  scroll={{ x: 860 }}
                  locale={{ emptyText: <EmptyState description="还没有成功的 Deployment" /> }}
                  columns={[
                    { title: '动作', dataIndex: 'action', width: 120, render: actionLabel },
                    { title: '环境', dataIndex: 'environment', width: 100, render: (value) => <EnvTag value={value} muted={Boolean(environment)} /> },
                    { title: '修订', dataIndex: 'revision_id', render: (value) => <EllipsisText value={value || '-'} maxWidth={180} code /> },
                    { title: '版本', width: 80, className: 'tabular-nums', render: (_, row) => versionByID[row.revision_id]?.version_number || '-' },
                    { title: '时间', dataIndex: 'created_at', className: 'timestamp-cell', render: formatTime },
                    { title: '操作', width: 120, render: (_, row) => (
                      canWrite ? <Button type="link" loading={previewing === row.id} onClick={() => onPreviewRollback(row)}>回滚</Button> : null
                    ) },
                  ]}
                />
                </div>
                )}
                <Typography.Title level={5} style={{ marginTop: 24 }}>Deployment 任务</Typography.Title>
                <Paragraph type="secondary">发布、环境提升和回滚会生成带状态、日志和失败原因的任务。失败任务可重试。</Paragraph>
                {hideJobs ? null : (
                <div className="table-scroll">
                <Table
                  rowKey="id"
                  loading={loading}
                  dataSource={jobs}
                  size="middle"
                  scroll={{ x: 960 }}
                  locale={{ emptyText: <EmptyState description="还没有 Deployment 任务" /> }}
                  columns={[
                    { title: '动作', dataIndex: 'action', width: 120, render: actionLabel },
                    { title: '环境', dataIndex: 'environment', width: 100, render: (value) => <EnvTag value={value} muted={Boolean(environment)} /> },
                    { title: '状态', dataIndex: 'status', width: 120, render: (value) => <StatusTag value={value} /> },
                    { title: '失败原因', dataIndex: 'failure_reason', render: (value) => <EllipsisText value={value || '-'} maxWidth={240} /> },
                    { title: '时间', dataIndex: 'created_at', className: 'timestamp-cell', render: formatTime },
                    { title: '操作', width: 220, render: (_, row) => (
                      <Space size={0}>
                        <Button type="link" onClick={async () => {
                          try {
                            setJobDetail(await deploymentApi.get(row.id))
                          } catch (err) {
                            message.error(errorMessage(err, '加载任务失败'))
                          }
                        }}>日志</Button>
                        <Button type="link" loading={previewing === `verify-${row.id}`} onClick={() => onVerify(row)}>校验</Button>
                        {canWrite && row.status === 'failed' && (row.action === 'publish' || row.action === 'reconcile') ? <Button type="link" loading={busy} onClick={() => onRetry(row)}>重试</Button> : null}
                      </Space>
                    ) },
                  ]}
                />
                </div>
                )}
              </div>
            ),
          },
          {
            key: 'drift',
            label: '漂移检测与 Reconcile',
            children: (
              <div id="drift">
                <Paragraph type="secondary">只读对比最近成功修订与默认集群。未打平台标签的外来对象只报告、不自动删除。</Paragraph>
                <Space style={{ marginBottom: 16 }} wrap>
                  <Button loading={previewing === 'drift'} onClick={onDetectDrift}>检测漂移</Button>
                  {canWrite ? <Button loading={busy} onClick={() => setReconcileOpen(true)}>Reconcile</Button> : null}
                </Space>
                {drift ? (
                  <div>
                    <Alert
                      type={drift.in_sync ? 'success' : 'warning'}
                      showIcon
                      style={{ marginBottom: 12 }}
                      message={drift.in_sync ? `修订 ${drift.revision_id || '当前期望配置'} 与已生效配置一致` : `发现漂移：缺失 ${drift.missing?.length || 0}，多余 ${drift.extra?.length || 0}，字段差异 ${drift.mismatched?.length || 0}，未标记外来对象 ${drift.foreign?.length || 0}`}
                    />
                    <div className="table-scroll">
                    <Table
                      size="small"
                      pagination={false}
                      scroll={{ x: 900 }}
                      rowKey={(row, index) => `${row.status}-${row.kind}-${row.kong_id || row.id}-${row.field}-${index}`}
                      dataSource={[...(drift.missing || []), ...(drift.extra || []), ...(drift.mismatched || []), ...(drift.foreign || [])]}
                      locale={{ emptyText: <EmptyState description="没有漂移项" /> }}
                      columns={[
                        { title: '状态', dataIndex: 'status', width: 110, render: (value) => <Tag color={value === 'foreign' ? 'gold' : value === 'missing' ? 'red' : 'orange'}>{DRIFT_STATUS_LABELS[value] || value}</Tag> },
                        { title: '类型', dataIndex: 'kind', width: 120 },
                        { title: '名称', dataIndex: 'name', width: 160, render: (value) => <EllipsisText value={value || '-'} maxWidth={140} /> },
                        { title: 'Kong ID', dataIndex: 'kong_id', render: (value) => <EllipsisText value={value || '-'} maxWidth={160} code /> },
                        { title: '字段', dataIndex: 'field', width: 120 },
                        { title: '说明', dataIndex: 'message', render: (value) => <EllipsisText value={value} maxWidth={280} /> },
                      ]}
                    />
                    </div>
                  </div>
                ) : (
                  <EmptyState description="尚未检测漂移。点击「检测漂移」查看默认集群与最近成功修订的差异。" />
                )}
              </div>
            ),
          },
          {
            key: 'sync',
            label: '环境同步',
            children: (
              <div id="sync">
                <Paragraph type="secondary">预览后把源环境配置提升到目标环境。可覆盖目标上游 Host/Port，避免把开发地址原样带入 prod。</Paragraph>
                {canWrite ? (
                  <Form
                    form={syncForm}
                    layout="vertical"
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
                            <div key={field.key} className="form-list-row">
                              <Form.Item name={[field.name, 'service']} label="服务">
                                <Select style={{ width: 180 }} options={svcList.map((item) => ({ value: item.name, label: item.name }))} />
                              </Form.Item>
                              <Form.Item name={[field.name, 'host']} label="目标 Host"><Input placeholder="prod.internal" /></Form.Item>
                              <Form.Item name={[field.name, 'port']} label="目标端口"><InputNumber min={1} max={65535} /></Form.Item>
                              <Button type="link" className="form-list-row-remove" onClick={() => remove(field.name)}>移除</Button>
                            </div>
                          ))}
                          <Button onClick={() => add({ service: svcList[0]?.name })} style={{ marginRight: 8 }}>添加上游覆盖</Button>
                        </div>
                      )}
                    </Form.List>
                    <Button htmlType="submit" style={{ marginTop: 12 }} loading={previewing === 'sync'}>预览环境提升</Button>
                  </Form>
                ) : (
                  <Alert type="info" showIcon message="当前账号只读，不能执行环境提升。" />
                )}
              </div>
            ),
          },
          {
            key: 'deck',
            label: 'decK 导入导出',
            children: (
              <div id="deck">
                <Paragraph type="secondary">导出当前环境的 decK YAML，或先预检再导入。导入会写入平台配置，prod 仍按现有发布规则生效。</Paragraph>
                <Space wrap>
                  <Button loading={previewing === 'export'} onClick={onExport}>导出 decK YAML</Button>
                  {canWrite ? <Button onClick={() => setImportOpen(true)}>导入 decK YAML</Button> : null}
                </Space>
              </div>
            ),
          },
        ]}
      />
      <FormDrawer
        title="decK YAML"
        open={open}
        onClose={() => setOpen(false)}
        width={640}
        autoFocus={false}
        footer={[
          <CopyButton key="copy" text={yaml}>复制 YAML</CopyButton>,
          <Button key="close" type="primary" onClick={() => setOpen(false)}>关闭</Button>,
        ]}
      >
        <Input.TextArea rows={20} value={yaml} readOnly />
      </FormDrawer>
      <FormDrawer
        title="导入 decK YAML"
        open={importOpen}
        onClose={() => confirmDiscard(form, () => setImportOpen(false))}
        onSubmit={() => form.submit()}
        confirmLoading={previewing === 'import'}
        okText="预检"
        width={640}
      >
        <Form form={form} layout="vertical" onFinish={onImport}>
          <Form.Item name="yaml" label="YAML" rules={[{ required: true, message: '请粘贴 YAML' }]}><Input.TextArea rows={16} spellCheck={false} /></Form.Item>
        </Form>
      </FormDrawer>
      <FormModal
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
          message={importPlan?.plan?.valid ? '预检通过，尚未写入配置' : '存在冲突，不能导入'}
        />
        <Table size="small" pagination={false} rowKey={(row, index) => `c-${index}`} dataSource={importPlan?.plan?.creates || []} columns={[{ title: '创建', dataIndex: 'kind' }, { title: '名称', dataIndex: 'name' }]} />
        <Table size="small" pagination={false} rowKey={(row, index) => `u-${index}`} dataSource={importPlan?.plan?.updates || []} columns={[{ title: '更新', dataIndex: 'kind' }, { title: '名称', dataIndex: 'name' }]} />
        <Table size="small" pagination={false} rowKey={(row, index) => `x-${index}`} dataSource={importPlan?.plan?.conflicts || []} columns={[{ title: '冲突', dataIndex: 'kind' }, { title: '名称', dataIndex: 'name' }, { title: '原因', dataIndex: 'reason' }]} />
      </FormModal>
      <FormModal title={`保存 ${environment} 版本快照`} open={Boolean(publishDiff)} onCancel={() => { setPublishDiff(null); setPublishCheck(null) }} onOk={onPublish} confirmLoading={busy} width={860} okText="确认保存">
        <ValidateErrors result={publishCheck} />
        <DiffView diff={publishDiff} />
      </FormModal>
      <FormModal
        title={`Deploy ${environment} 期望配置`}
        open={Boolean(deployDiff)}
        onCancel={() => { setDeployDiff(null); setDeployCheck(null) }}
        onOk={onDeploy}
        confirmLoading={busy}
        width={860}
        okText="确认 Deploy"
        okButtonProps={{ disabled: (deployCheck ? !deployCheck.valid : false) || (approvalRequired && latestApproval?.status !== 'approved'), danger: environment === 'prod' }}
      >
        <Alert
          type={environment === 'prod' ? 'warning' : 'info'}
          showIcon
          style={{ marginBottom: 12 }}
          message={environment === 'prod' ? (approvalRequired ? '发布会在审批通过后让当前期望配置生效，校验通过后才记为成功。' : '发布会让当前期望配置生效，校验通过后记录修订与 Deployment。') : '发布会校验当前配置并使其生效，校验通过后记录修订与 Deployment。'}
        />
        <ValidateErrors result={deployCheck} />
        <DiffView diff={deployDiff} />
      </FormModal>
      <FormModal
        title={validateResult?.version_id ? '修订校验' : `校验 ${environment} 当前配置`}
        open={Boolean(validateResult)}
        onCancel={() => setValidateResult(null)}
        onOk={() => setValidateResult(null)}
        width={860}
        footer={[<Button key="close" type="primary" onClick={() => setValidateResult(null)}>关闭</Button>]}
      >
        <ValidateErrors result={validateResult} />
      </FormModal>
      <FormModal
        title={revisionDiff ? `对照 v${revisionDiff.row.version_number} 的 Diff` : '修订 Diff'}
        open={Boolean(revisionDiff)}
        onCancel={() => setRevisionDiff(null)}
        onOk={() => setRevisionDiff(null)}
        width={860}
        footer={[<Button key="close" type="primary" onClick={() => setRevisionDiff(null)}>关闭</Button>]}
      >
        <DiffView diff={revisionDiff?.diff} />
      </FormModal>
      <DangerConfirm
        open={Boolean(rollback)}
        title="回滚到成功 Deployment"
        environment={rollbackEnv}
        confirmName={rollbackVersion ? `v${rollbackVersion.version_number}` : (rollback?.job?.id || '')}
        confirmLoading={busy}
        okText="确认回滚"
        description="回滚会把该环境的服务、路由、插件和 MCP 恢复到所选成功 Deployment 的修订，并创建新的 Deployment。若修订没有 MCP 段，当前 MCP 资源保持不变。"
        onCancel={() => setRollback(null)}
        onConfirm={onRollback}
      >
        <DiffView diff={rollback?.diff} />
      </DangerConfirm>
      <FormModal
        title="环境提升预览"
        open={Boolean(syncDiff)}
        onCancel={() => setSyncDiff(null)}
        onOk={onSync}
        confirmLoading={busy}
        width={860}
        okText="执行提升"
        okButtonProps={{ danger: syncBody?.to === 'prod' }}
      >
        {syncBody?.to === 'prod' ? (
          <Alert type="warning" showIcon style={{ marginBottom: 12 }} message={policy?.require_prod_approval ? '提升到 prod 会写入期望配置并创建待发布 Deployment。审批通过后发布，校验通过才生效。上游 Host/Port 覆盖仍生效。' : '提升到 prod 会写入期望配置，并走发布校验与生效确认。上游 Host/Port 覆盖仍生效。'} />
        ) : (
          <Alert type="info" showIcon style={{ marginBottom: 12 }} message="提升会写入目标环境，并创建目标修订与 Deployment。上游 Host/Port 覆盖仍生效。" />
        )}
        <DiffView diff={syncDiff} />
      </FormModal>
      <FormModal
        title={`Reconcile ${environment} 到最近成功修订`}
        open={reconcileOpen}
        onCancel={() => setReconcileOpen(false)}
        onOk={onReconcile}
        confirmLoading={busy}
        okText="确认 Reconcile"
        okButtonProps={{ danger: environment === 'prod', disabled: approvalRequired && latestApproval?.status !== 'approved' }}
      >
        <Alert
          type={environment === 'prod' ? 'warning' : 'info'}
          showIcon
          style={{ marginBottom: 12 }}
          message={environment === 'prod' ? 'Reconcile 会显式创建 Deployment，把最近一次成功修订重新发布到默认集群，并写审计。它不会把当前 prod 草稿静默发布，也不会删除未标记的外来对象。若开启审批，需要与编辑人不同的审批人批准。' : 'Reconcile 会显式创建 Deployment，按最近成功修订修复默认集群漂移，并写审计。未标记外来对象不会被删除。'}
        />
        {approvalRequired ? (
          <Space wrap>
            <StatusTag value={latestApproval?.status || 'pending'} />
            {canWrite ? <Button loading={busy} onClick={onRequestReconcileApproval}>提交 Reconcile 审批</Button> : null}
          </Space>
        ) : null}
        {approvalRequired && latestApproval?.status !== 'approved' ? (
          <Paragraph type="secondary" style={{ marginTop: 12 }}>Reconcile 当前不可执行：需要另一位审批人批准。</Paragraph>
        ) : null}
      </FormModal>
      <FormDrawer
        title="Deployment 日志"
        open={Boolean(jobDetail)}
        onClose={() => setJobDetail(null)}
        width={640}
        autoFocus={false}
        footer={[<Button key="close" type="primary" onClick={() => setJobDetail(null)}>关闭</Button>]}
      >
        <p>状态：<StatusTag value={jobDetail?.status} /></p>
        {jobDetail?.failure_reason ? <Alert type="error" showIcon style={{ marginBottom: 12 }} message={jobDetail.failure_reason} /> : null}
        {jobDetail?.verify_result ? <Input.TextArea rows={6} value={jobDetail.verify_result} readOnly style={{ marginBottom: 12 }} /> : null}
        <Input.TextArea rows={16} value={jobDetail?.logs || ''} readOnly />
      </FormDrawer>
    </div>
  )
}
