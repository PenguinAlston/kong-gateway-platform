import { Tooltip, Typography } from 'antd'

export default function EllipsisText({ value, maxWidth = 220, code = false, fallback = '-' }) {
  const text = value == null || value === '' ? fallback : String(value)
  if (text === fallback) return fallback

  const body = code ? <Typography.Text code className="mono-text">{text}</Typography.Text> : text

  return (
    <Tooltip title={text}>
      <span className="ellipsis-text" style={{ maxWidth }}>
        {body}
      </span>
    </Tooltip>
  )
}
