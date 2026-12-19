import { Typography } from 'antd'
import DebugPanel from '../components/DebugPanel'
import PageHeader from '../components/PageHeader'

const { Paragraph } = Typography

export default function DebugPage() {
  return (
    <div>
      <PageHeader title="在线调试" description="请求只会发到平台配置的 Kong 数据面代理，不能指定任意主机。" />
      <Paragraph>响应里包含状态码、耗时、响应头、响应体预览和匹配到的路由。发送期间按钮会进入加载态，避免重复提交。</Paragraph>
      <DebugPanel />
    </div>
  )
}
