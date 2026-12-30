export function isLoadFailedEmpty(error, rows) {
  if (!error) return false
  if (Array.isArray(rows)) return rows.length === 0
  return !rows
}
