import { useEffect, useMemo, useState } from 'react'
import { Input, Modal } from 'antd'
import { SearchOutlined } from '@ant-design/icons'
import { matchesQuery } from '../utils/search'

export default function CommandPalette({ open, items, onClose, onSelect }) {
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)

  const filtered = useMemo(
    () => items.filter((item) => matchesQuery([item.label, item.hint, item.path], query)),
    [items, query],
  )

  useEffect(() => {
    if (!open) {
      setQuery('')
      setActive(0)
    }
  }, [open])

  useEffect(() => {
    setActive(0)
  }, [query])

  const choose = (item) => {
    if (!item) return
    onSelect(item)
    onClose()
  }

  return (
    <Modal
      className="command-palette"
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
        placeholder="搜索页面，例如 API、MCP、审计、告警"
        aria-label="搜索页面"
        value={query}
        onChange={(event) => setQuery(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === 'ArrowDown') {
            event.preventDefault()
            setActive((value) => Math.min(value + 1, Math.max(filtered.length - 1, 0)))
          } else if (event.key === 'ArrowUp') {
            event.preventDefault()
            setActive((value) => Math.max(value - 1, 0))
          } else if (event.key === 'Enter') {
            event.preventDefault()
            choose(filtered[active])
          }
        }}
      />
      <div className="command-palette-list" role="listbox" aria-label="页面列表">
        {filtered.length === 0 ? (
          <div className="muted-text" style={{ padding: 12 }}>没有匹配的页面，试试其他关键词。</div>
        ) : filtered.map((item, index) => (
          <button
            key={item.path}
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
        ))}
      </div>
    </Modal>
  )
}
