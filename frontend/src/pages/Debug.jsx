import { Typography } from 'antd'
import DebugPanel from '../components/DebugPanel'

const { Title, Paragraph } = Typography

export default function DebugPage() {
  return (
    <div>
      <Title level={4}>在线调试</Title>
      <Paragraph>测试请求只会发到平台配置的 Kong 数据面代理，不能指定任意主机。响应里包含状态码、耗时、响应头、响应体预览和匹配到的路由。</Paragraph>
      <DebugPanel />
    </div>
  )
}
