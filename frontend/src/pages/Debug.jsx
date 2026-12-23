import { Typography } from 'antd'
import DebugPanel from '../components/DebugPanel'
import PageHeader from '../components/PageHeader'

const { Paragraph } = Typography

export default function DebugPage() {
  return (
    <div>
      <PageHeader title="在线调试" description="高级入口。默认请在服务详情中调试。请求只会发到平台配置的 Kong 数据面代理，并沿用顶栏租户与环境。" />
      <Paragraph>服务详情与本页使用同一调试面板。响应布局包含状态码、耗时、响应头、响应体预览和匹配到的路由。未选择租户，或路径在当前租户与环境下匹配不到路由时，不能发送。</Paragraph>
      <DebugPanel />
    </div>
  )
}
