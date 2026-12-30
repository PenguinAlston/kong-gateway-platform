import { Card, Collapse, Descriptions, Space, Typography } from 'antd'
import CopyButton from './CopyButton'
import StatusTag from './StatusTag'

const { Paragraph } = Typography

function sectionText(section) {
  if (section.copyText != null) return String(section.copyText)
  if (typeof section.content === 'string') return section.content
  return ''
}

export default function DebugResultCard({
  title = '响应',
  extra,
  items = [],
  sections = [],
  status,
  latencyMs,
  endpoint,
}) {
  const summaryName = endpoint || title
  const latency = latencyMs == null || latencyMs === '' ? null : latencyMs

  return (
    <Card className="debug-result-card" style={{ marginTop: 16 }}>
      <div className="debug-result-summary">
        <Space wrap size={8}>
          <TextStrong>{summaryName}</TextStrong>
          {status ? <StatusTag value={status} /> : null}
          {latency != null ? <span className="tabular-nums debug-result-latency">{latency} ms</span> : null}
        </Space>
        {extra}
      </div>
      {items.length > 0 && (
        <Descriptions size="small" column={2}>
          {items.map((item) => (
            <Descriptions.Item key={item.label} label={item.label}>{item.value}</Descriptions.Item>
          ))}
        </Descriptions>
      )}
      {sections.length > 0 ? (
        <Collapse
          className="debug-result-sections"
          items={sections.map((section) => {
            const copyText = sectionText(section)
            return {
              key: section.title,
              label: section.title,
              extra: copyText ? (
                <span onClick={(event) => event.stopPropagation()}>
                  <CopyButton text={copyText} size="small">复制</CopyButton>
                </span>
              ) : null,
              children: section.content,
            }
          })}
        />
      ) : null}
    </Card>
  )
}

function TextStrong({ children }) {
  return <Paragraph strong style={{ marginBottom: 0 }}>{children}</Paragraph>
}
