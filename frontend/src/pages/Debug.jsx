import { Typography } from 'antd'

const { Title, Paragraph } = Typography

export default function DebugPage() {
  return (
    <div>
      <Title level={4}>在线调试</Title>
      <Paragraph>向当前租户的 Kong 数据面发送测试请求，并查看状态码、耗时和响应。</Paragraph>
    </div>
  )
}
