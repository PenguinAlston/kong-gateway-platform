import { Button, Tag } from 'antd'

export default function ListFilterSummary({
  chips = [],
  count,
  countLabel = '条',
  failed = false,
  onReset,
}) {
  const active = chips.filter((chip) => chip && chip.value)
  const showCount = failed ? '—' : (count == null ? null : count)

  if (!active.length && showCount == null) return null

  return (
    <div className="list-filter-summary">
      <div className="list-filter-chips">
        {active.map((chip) => (
          <Tag key={chip.key} className="list-filter-chip">
            {chip.label}：{chip.value}
          </Tag>
        ))}
        {active.length > 0 && onReset ? (
          <Button type="link" className="list-filter-reset" onClick={onReset}>
            清除筛选
          </Button>
        ) : null}
      </div>
      {showCount != null ? (
        <span className="list-result-count tabular-nums muted-text">
          {failed ? '结果暂不可用' : `共 ${showCount} ${countLabel}`}
        </span>
      ) : null}
    </div>
  )
}
