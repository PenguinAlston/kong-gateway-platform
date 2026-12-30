export function parseList(value) {
  if (Array.isArray(value)) return value
  if (!value) return []
  try {
    const parsed = JSON.parse(value)
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return String(value).split(',').map((item) => item.trim()).filter(Boolean)
  }
}

export function parseObject(value) {
  if (value && typeof value === 'object' && !Array.isArray(value)) return value
  if (!value) return {}
  try {
    const parsed = JSON.parse(value)
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) return parsed
    return {}
  } catch {
    return {}
  }
}

export function serviceName(list, id) {
  if (!id) return '-'
  return list.find((item) => item.id === id)?.name || id
}

export function routeName(list, id) {
  if (!id) return '-'
  return list.find((item) => item.id === id)?.name || id
}

export function isSystemPlugin(plugin) {
  return plugin?.source === 'system'
}

export const ENVIRONMENTS = [
  { value: 'dev', label: 'dev' },
  { value: 'staging', label: 'staging' },
  { value: 'prod', label: 'prod' },
]

export function linesOf(value) {
  return String(value || '').split('\n').map((item) => item.trim()).filter(Boolean)
}

const SHANGHAI_PARTS = new Intl.DateTimeFormat('en-US', {
  timeZone: 'Asia/Shanghai',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hourCycle: 'h23',
})

function pad(value) {
  return String(value).padStart(2, '0')
}

function formatShanghai(date) {
  const parts = SHANGHAI_PARTS.formatToParts(date)
  const read = (type) => parts.find((part) => part.type === type)?.value
  const hour = read('hour') === '24' ? '00' : pad(read('hour'))
  return `${read('year')}-${pad(read('month'))}-${pad(read('day'))} ${hour}:${pad(read('minute'))}:${pad(read('second'))} CST`
}

export function parseTimestamp(value) {
  if (value == null || value === '') return null
  if (value instanceof Date) {
    return Number.isNaN(value.getTime()) ? null : value
  }
  if (typeof value === 'number' && Number.isFinite(value)) {
    const millis = value < 1e12 ? value * 1000 : value
    const date = new Date(millis)
    return Number.isNaN(date.getTime()) ? null : date
  }

  const raw = String(value).trim()
  if (!raw) return null

  if (/^\d+$/.test(raw)) {
    return parseTimestamp(Number(raw))
  }

  let normalized = raw
  if (/^\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}(:\d{2}(\.\d+)?)?$/.test(raw)) {
    normalized = `${raw.replace(' ', 'T')}Z`
  } else if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2}(\.\d+)?)?$/.test(raw)) {
    normalized = `${raw}Z`
  }

  const date = new Date(normalized)
  return Number.isNaN(date.getTime()) ? null : date
}

export function formatTime(value, empty = '-') {
  if (value == null || value === '') return empty
  const date = parseTimestamp(value)
  if (!date) return String(value)
  return formatShanghai(date)
}
