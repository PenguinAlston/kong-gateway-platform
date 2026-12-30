import { useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { Alert, Form, Input, Button, Card, Typography } from 'antd'
import { auth } from '../api/client'
import { safeInternalPath } from '../utils/safePath'

const { Title, Paragraph } = Typography

export default function Login() {
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const nextPath = safeInternalPath(params.get('next') || '/')

  const onFinish = async (values) => {
    if (loading) return
    setLoading(true)
    setError('')
    try {
      const res = await auth.login({
        username: String(values.username || '').trim(),
        password: values.password,
      })
      localStorage.setItem('token', res.token)
      localStorage.setItem('user', JSON.stringify(res.user))
      if (res.user?.tenant_id) localStorage.setItem('tenant_id', res.user.tenant_id)
      else localStorage.removeItem('tenant_id')
      if (!localStorage.getItem('environment')) localStorage.setItem('environment', 'dev')
      navigate(nextPath, { replace: true })
    } catch (err) {
      setError(err?.response?.data?.error || '登录失败')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="login-shell">
      <Card className="login-card">
        <Title level={3} style={{ textAlign: 'center', marginBottom: 8 }}>网关管理平台</Title>
        <Paragraph type="secondary" style={{ textAlign: 'center' }}>使用平台账号登录控制台</Paragraph>
        {error ? <Alert type="error" showIcon message={error} style={{ marginBottom: 16 }} /> : null}
        <Form onFinish={onFinish} layout="vertical" validateTrigger="onBlur" requiredMark="optional">
          <Form.Item
            name="username"
            label="用户名"
            rules={[{ required: true, message: '请输入用户名' }]}
          >
            <Input placeholder="用户名" size="large" autoComplete="username" autoFocus />
          </Form.Item>
          <Form.Item
            name="password"
            label="密码"
            rules={[{ required: true, message: '请输入密码' }]}
          >
            <Input.Password placeholder="密码" size="large" autoComplete="current-password" />
          </Form.Item>
          <Form.Item>
            <Button type="primary" htmlType="submit" loading={loading} disabled={loading} block size="large">
              登录
            </Button>
          </Form.Item>
        </Form>
      </Card>
    </div>
  )
}
