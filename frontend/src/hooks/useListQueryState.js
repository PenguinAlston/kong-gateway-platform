import { useCallback, useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useDebouncedValue } from './useDebouncedValue'

function parsePage(value) {
  const page = Number.parseInt(String(value || ''), 10)
  return Number.isFinite(page) && page > 0 ? page : 1
}

export function useListQueryState(defaults) {
  const [searchParams, setSearchParams] = useSearchParams()
  const keys = useMemo(() => Object.keys(defaults), [defaults])

  const values = useMemo(() => {
    const next = { ...defaults }
    keys.forEach((key) => {
      const raw = searchParams.get(key)
      if (raw == null || raw === '') return
      next[key] = key === 'page' ? parsePage(raw) : raw
    })
    if (defaults.page != null) next.page = parsePage(next.page)
    return next
  }, [defaults, keys, searchParams])

  const setValues = useCallback((patch, options = {}) => {
    const resetPage = options.resetPage !== false && defaults.page != null && !Object.prototype.hasOwnProperty.call(patch, 'page')
    const merged = { ...values, ...patch }
    if (resetPage) merged.page = 1

    const next = new URLSearchParams()
    keys.forEach((key) => {
      const value = merged[key]
      const fallback = defaults[key]
      if (value == null || value === '' || value === fallback) return
      if (key === 'page' && Number(value) === 1) return
      next.set(key, String(value))
    })
    setSearchParams(next, { replace: true })
  }, [defaults, keys, setSearchParams, values])

  return [values, setValues]
}

export function clampPage(page, total, pageSize) {
  const size = pageSize > 0 ? pageSize : 10
  const pages = Math.max(1, Math.ceil((total || 0) / size) || 1)
  const current = parsePage(page)
  return Math.min(current, pages)
}

export function useSyncedSearchQuery(urlQuery, commitQuery) {
  const [query, setQuery] = useState(urlQuery || '')
  const debouncedQuery = useDebouncedValue(query)

  useEffect(() => {
    setQuery(urlQuery || '')
  }, [urlQuery])

  useEffect(() => {
    if ((debouncedQuery || '') !== (urlQuery || '')) commitQuery(debouncedQuery || '')
  }, [commitQuery, debouncedQuery, urlQuery])

  return [query, setQuery, debouncedQuery]
}
