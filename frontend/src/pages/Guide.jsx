import { Typography } from 'antd'

const { Title, Paragraph } = Typography

export default function GuidePage() {
  return (
    <div>
      <Title level={4}>接入向导</Title>
      <Paragraph>按服务、路由、认证与限流、验证四个步骤接入业务系统。完整向导将在本页打开。</Paragraph>
    </div>
  )
}
