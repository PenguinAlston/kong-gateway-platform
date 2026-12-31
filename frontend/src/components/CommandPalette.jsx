import { useEffect, useMemo, useRef, useState } from 'react'
import { Input, Modal } from 'antd'
import { SearchOutlined } from '@ant-design/icons'
import { apis, mcp, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import { isImeComposing } from '../utils/ime'
import { matchesQuery } from '../utils/search'

function resourceItems(kind, rows, pathFor, hintFor) {
  return (rows || []).map((row) => ({
    key: `${kind}-${row.id}`,
    path: pathFor(row),
    label: row.name || row.slug || row.id,
    hint: hintFor(row),
    group: kind,
  }))
}

export default function CommandPalette({ open, items, onClose, onSelect }) {
  const { tenantID, environment, scopeKey } = useConsole()
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const [resources, setResources] = useState([])
  const [searching, setSearching] = useState(false)
  const [searchError, setSearchError] = useState('')
  const requestRef = useRef(0)
  const composingRef = useRef(false)
  const ignoreEnterUntilRef = useRef(0)
  const debouncedQuery = useDebouncedValue(query, 220)

  const pageItems = useMemo(
    () => items
      .filter((item) => matchesQuery([item.label, item.hint, item.path], query))
      .map((item) => ({ ...item, key: item.path, group: '页面' })),
    [items, query],
  )

  const resourceMatches = useMemo(
    () => resources.filter((item) => matchesQuery([item.label, item.hint, item.path], debouncedQuery)),
    [resources, debouncedQuery],
  )

  const filtered = useMemo(() => {
    if (!debouncedQuery.trim()) return pageItems
    return [...pageItems, ...resourceMatches]
  }, [debouncedQuery, pageItems, resourceMatches])

  useEffect(() => {
    if (!open) {
      setQuery('')
      setActive(0)
      setResources([])
      setSearching(false)
      setSearchError('')
      requestRef.current += 1
    }
  }, [open])

  useEffect(() => {
    setActive(0)
  }, [query, tenantID, environment])

  useEffect(() => {
    const needle = debouncedQuery.trim()
    if (!open || !needle) {
      setResources([])
      setSearching(false)
      setSearchError('')
      return undefined
    }

    const requestId = requestRef.current + 1
    requestRef.current = requestId
    setSearching(true)
    setSearchError('')

    Promise.all([
      apis.list(environment || undefined),
      services.list(environment || undefined),
      mcp.list(environment || undefined),
    ])
      .then(([apiRows, serviceRows, mcpRows]) => {
        if (requestRef.current !== requestId) return
        setResources([
          ...resourceItems('API', apiRows, (row) => `/apis/${row.id}`, (row) => `API · ${row.slug || row.id}`),
          ...resourceItems('服务', serviceRows, (row) => `/services/${row.id}`, (row) => `服务 · ${row.host || row.id}`),
          ...resourceItems('MCP Server', mcpRows, (row) => `/mcp/${row.id}`, (row) => `MCP · ${row.gateway_path || row.slug || row.id}`),
        ])
      })
      .catch(() => {
        if (requestRef.current !== requestId) return
        setResources([])
        setSearchError('资源搜索暂时不可用，仍可跳转页面。')
      })
      .finally(() => {
        if (requestRef.current === requestId) setSearching(false)
      })

    return () => {
      if (requestRef.current === requestId) requestRef.current += 1
    }
  }, [open, debouncedQuery, tenantID, environment, scopeKey])

  const choose = (item) => {
    if (!item) return
    onSelect(item)
    onClose()
  }

  let lastGroup = ''

  return (
    <Modal
      className="console-modal command-palette"
      title="快速跳转"
      open={open}
      onCancel={onClose}
      footer={null}
      destroyOnClose
    >
      <Input
        autoFocus
        allowClear
        prefix={<SearchOutlined />}
        placeholder="搜索页面、API、服务或 MCP Server"
        aria-label="搜索页面或资源"
        value={query}
        onChange={(event) => setQuery(event.target.value)}
        onCompositionStart={() => { composingRef.current = true }}
        onCompositionEnd={() => {
          composingRef.current = false
          ignoreEnterUntilRef.current = Date.now() + 80
        }}
        onKeyDown={(event) => {
          if (composingRef.current || isImeComposing(event)) return
          if (event.key === 'ArrowDown') {
            event.preventDefault()
            setActive((value) => Math.min(value + 1, Math.max(filtered.length - 1, 0)))
          } else if (event.key === 'ArrowUp') {
            event.preventDefault()
            setActive((value) => Math.max(value - 1, 0))
          } else if (event.key === 'Enter') {
            event.preventDefault()
            if (Date.now() < ignoreEnterUntilRef.current) return
            choose(filtered[active])
          }
        }}
      />
      <div className="command-palette-list" role="listbox" aria-label="页面和资源列表">
        {searching ? <div className="muted-text command-palette-status">正在搜索当前租户与环境中的资源…</div> : null}
        {searchError ? <div className="muted-text command-palette-status">{searchError}</div> : null}
        {filtered.length === 0 && !searching ? (
          <div className="muted-text" style={{ padding: 12 }}>没有匹配的页面或资源，试试其他关键词。</div>
        ) : filtered.map((item, index) => {
          const showGroup = item.group && item.group !== lastGroup
          lastGroup = item.group
          return (
            <div key={item.key || item.path}>
              {showGroup ? <div className="command-palette-group">{item.group}</div> : null}
              <button
                type="button"
                role="option"
                aria-selected={index === active}
                className="command-palette-item"
                onMouseEnter={() => setActive(index)}
                onClick={() => choose(item)}
              >
                <div>{item.label}</div>
                <div className="muted-text" style={{ fontSize: 12 }}>{item.hint}</div>
              </button>
            </div>
          )
        })}
      </div>
    </Modal>
  )
}
