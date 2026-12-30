import { Typography } from 'antd'

const { Title, Paragraph } = Typography

export default function PageHeader({ title, description, extra }) {
  return (
    <div className="page-header">
      <div>
        <Title level={4}>{title}</Title>
        {description ? (
          <Paragraph type="secondary" className="page-header-description">
            {description}
          </Paragraph>
        ) : null}
      </div>
      {extra}
    </div>
  )
}
