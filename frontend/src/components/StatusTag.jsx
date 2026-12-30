import { Tag, Tooltip } from 'antd'

const STATUS_MAP = {
  active: { label: '启用', tone: 'success' },
  enabled: { label: '启用', tone: 'success' },
  inactive: { label: '停用', tone: 'neutral' },
  disabled: { label: '停用', tone: 'neutral' },
  firing: { label: '告警中', tone: 'danger' },
  resolved: { label: '已恢复', tone: 'success' },
  pending: { label: '待处理', tone: 'attention' },
  running: { label: '进行中', tone: 'progress' },
  succeeded: { label: '成功', tone: 'success' },
  published: { label: '已发布', tone: 'success' },
  failed: { label: '失败', tone: 'danger' },
  approved: { label: '已批准', tone: 'success' },
  rejected: { label: '已拒绝', tone: 'danger' },
  draft: { label: '草稿', tone: 'neutral' },
  deprecated: { label: '已弃用', tone: 'attention' },
  synced: { label: '已同步', tone: 'progress' },
  pending_sync: { label: '待同步', tone: 'attention' },
  drifted: { label: '有漂移', tone: 'attention' },
  healthy: { label: '健康', tone: 'success' },
  unhealthy: { label: '不健康', tone: 'danger' },
  unknown: { label: '未知', tone: 'neutral' },
  HEALTHY: { label: '健康', tone: 'success' },
  UNHEALTHY: { label: '不健康', tone: 'danger' },
  HEALTHCHECKS_OFF: { label: '未开启检查', tone: 'neutral' },
  revoked: { label: '已吊销', tone: 'neutral' },
  expired: { label: '已过期', tone: 'attention' },
}

const HEALTH_MAP = {
  healthy: { label: '健康', tone: 'success' },
  unhealthy: { label: '不健康', tone: 'danger' },
  unknown: { label: '未知', tone: 'neutral' },
  HEALTHY: { label: '健康', tone: 'success' },
  UNHEALTHY: { label: '不健康', tone: 'danger' },
  HEALTHCHECKS_OFF: { label: '未开启检查', tone: 'neutral' },
}

const MANAGEMENT_MAP = {
  enabled: { label: '启用', tone: 'success' },
  disabled: { label: '停用', tone: 'neutral' },
  active: { label: '启用', tone: 'success' },
  inactive: { label: '停用', tone: 'neutral' },
}

function normalizeValue(value) {
  if (value === true) return 'enabled'
  if (value === false) return 'disabled'
  if (value == null || value === '') return ''
  return String(value)
}

function lookup(kind, raw) {
  if (kind === 'health') return HEALTH_MAP[raw] || STATUS_MAP[raw]
  if (kind === 'management') return MANAGEMENT_MAP[raw] || STATUS_MAP[raw]
  return STATUS_MAP[raw]
}

export function statusLabel(value, kind = 'status') {
  const raw = normalizeValue(value)
  if (!raw) return '-'
  return lookup(kind, raw)?.label || raw
}

export function EnvTag({ value, fallback = '-', muted = false }) {
  if (value == null || value === '') return fallback
  const raw = String(value)
  const prod = raw === 'prod'
  if (muted && !prod) {
    return <span className="env-muted">{raw}</span>
  }
  return (
    <Tooltip title={raw}>
      <Tag className={`status-tag ${prod ? 'status-tag-prod' : 'status-tag-env'}`}>{raw}</Tag>
    </Tooltip>
  )
}

export default function StatusTag({ value, kind = 'status', fallback = '-' }) {
  const raw = normalizeValue(value)
  if (!raw) return fallback
  const mapped = lookup(kind, raw)
  const label = mapped?.label || raw
  const tone = mapped?.tone || (raw === 'prod' ? 'danger' : 'neutral')
  return (
    <Tooltip title={raw}>
      <Tag className={`status-tag status-tag-${tone}`}>{label}</Tag>
    </Tooltip>
  )
}
