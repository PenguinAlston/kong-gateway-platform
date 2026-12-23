import { Card, Descriptions, Typography } from 'antd'

const { Paragraph } = Typography

export default function DebugResultCard({ title = '响应', extra, items = [], sections = [] }) {
  return (
    <Card style={{ marginTop: 16 }} title={title} extra={extra}>
      {items.length > 0 && (
        <Descriptions size="small" column={2}>
          {items.map((item) => (
            <Descriptions.Item key={item.label} label={item.label}>{item.value}</Descriptions.Item>
          ))}
        </Descriptions>
      )}
      {sections.map((section) => (
        <div key={section.title}>
          <Paragraph style={{ marginTop: 12 }} strong>{section.title}</Paragraph>
          {section.content}
        </div>
      ))}
    </Card>
  )
}
