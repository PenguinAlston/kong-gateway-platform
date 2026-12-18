import { Alert } from 'antd'

export default function LiveSyncNotice({ resource = '服务、路由和插件' }) {
  return (
    <Alert
      type="info"
      showIcon
      style={{ marginBottom: 16 }}
      message="保存即同步到 Kong"
      description={`${resource} 在点击保存后会立即写入平台并推送到 Kong。配置版本页的快照只记录当前状态，用于对比和回滚，不会再次发布一套新配置。`}
    />
  )
}
