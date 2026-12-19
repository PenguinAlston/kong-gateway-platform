export function normalizeQuery(value) {
  return String(value || '').trim().toLowerCase()
}

export function matchesQuery(values, query) {
  const needle = normalizeQuery(query)
  if (!needle) return true
  return (values || []).some((value) => String(value ?? '').toLowerCase().includes(needle))
}
