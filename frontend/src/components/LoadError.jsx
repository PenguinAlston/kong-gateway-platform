import { Alert, Button } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'

export default function LoadError({ message, onRetry }) {
  return (
    <Alert
      type="error"
      showIcon
      style={{ marginBottom: 16 }}
      message={message || '加载失败'}
      description="请检查网络或稍后重试。当前页面没有展示不完整的数据。"
      action={onRetry ? (
        <Button size="small" icon={<ReloadOutlined />} onClick={onRetry}>
          重试
        </Button>
      ) : null}
    />
  )
}
