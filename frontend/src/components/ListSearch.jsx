import { Input } from 'antd'
import { SearchOutlined } from '@ant-design/icons'

export default function ListSearch({ value, onChange, placeholder = '搜索名称、路径或 ID' }) {
  return (
    <Input
      allowClear
      value={value}
      prefix={<SearchOutlined />}
      placeholder={placeholder}
      aria-label={placeholder}
      onChange={(event) => onChange(event.target.value)}
    />
  )
}
