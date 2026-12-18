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
