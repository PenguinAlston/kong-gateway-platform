import { useParams } from 'react-router-dom'
import { Typography } from 'antd'

const { Title, Paragraph } = Typography

export default function ServiceDetailPage() {
  const { id } = useParams()
  return (
    <div>
      <Title level={4}>服务详情</Title>
      <Paragraph>服务 {id} 的路由、插件、限流配额和在线测试会集中在这里。</Paragraph>
    </div>
  )
}