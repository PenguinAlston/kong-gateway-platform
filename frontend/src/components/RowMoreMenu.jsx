import { Button, Dropdown } from 'antd'
import { MoreOutlined } from '@ant-design/icons'

export default function RowMoreMenu({ items = [], label = '更多' }) {
  const visible = items.filter(Boolean)
  if (!visible.length) return null

  return (
    <Dropdown
      trigger={['click']}
      menu={{
        items: visible.map((item) => ({
          key: item.key,
          label: item.label,
          danger: Boolean(item.danger),
          disabled: Boolean(item.disabled),
          onClick: item.onClick,
        })),
      }}
    >
      <Button type="link" icon={<MoreOutlined />} aria-label={label}>
        {label}
      </Button>
    </Dropdown>
  )
}
