import { Input } from 'antd'
import { SearchOutlined } from '@ant-design/icons'
import { isImeComposing } from '../utils/ime'

export default function ListSearch({ value, onChange, placeholder = '搜索名称、路径或 ID', onPressEnter }) {
  return (
    <Input
      allowClear
      value={value}
      prefix={<SearchOutlined />}
      placeholder={placeholder}
      aria-label={placeholder}
      onChange={(event) => onChange(event.target.value)}
      onPressEnter={(event) => {
        if (isImeComposing(event)) return
        onPressEnter?.(event)
      }}
    />
  )
}
