import { Link } from 'react-router-dom'
import { Breadcrumb, Typography } from 'antd'

const { Title, Paragraph } = Typography

export default function PageHeader({ title, description, extra, breadcrumbs }) {
  const crumbs = Array.isArray(breadcrumbs) ? breadcrumbs.filter((item) => item?.label) : []

  return (
    <div className="page-header-wrap">
      {crumbs.length > 0 ? (
        <Breadcrumb
          className="page-breadcrumb"
          items={crumbs.map((item, index) => ({
            key: item.to || `${item.label}-${index}`,
            title: item.to ? <Link to={item.to}>{item.label}</Link> : <span>{item.label}</span>,
          }))}
        />
      ) : null}
      <div className="page-header">
        <div className="page-header-main">
          <Title level={4}>{title}</Title>
          {description ? (
            <Paragraph type="secondary" className="page-header-description">
              {description}
            </Paragraph>
          ) : null}
        </div>
        {extra}
      </div>
    </div>
  )
}
