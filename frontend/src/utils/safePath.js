export function safeInternalPath(value, fallback = '/') {
  if (typeof value !== 'string') return fallback
  const path = value.trim()
  if (!path.startsWith('/') || path.startsWith('//')) return fallback
  if (path.includes('\\') || path.includes('://')) return fallback
  if (/[\r\n]/.test(path)) return fallback

  let decoded = path
  try {
    decoded = decodeURIComponent(path)
  } catch {
    return fallback
  }
  if (!decoded.startsWith('/') || decoded.startsWith('//')) return fallback
  if (decoded.includes('\\') || decoded.includes('://') || /[\r\n]/.test(decoded)) return fallback
  return path
}

export function currentInternalPath(location) {
  if (!location) return '/'
  return `${location.pathname || '/'}${location.search || ''}${location.hash || ''}`
}
