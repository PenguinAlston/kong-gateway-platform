import { useState } from 'react'
import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { Avatar, Dropdown, Input, Layout as AntLayout, Menu, Space } from 'antd'
import {
  AlertOutlined,
  ApiOutlined,
  AuditOutlined,
  DashboardOutlined,
  HistoryOutlined,
  KeyOutlined,
  LogoutOutlined,
  NodeIndexOutlined,
  TeamOutlined,
  ThunderboltOutlined,
  UserOutlined,
  AppstoreOutlined,
} from '@ant-design/icons'
import { currentUser } from '../api/client'

const { Header, Sider, Content } = AntLayout

const menuItems = [
  { key: '/', icon: <DashboardOutlined />, label: '仪表盘' },
  { key: '/services', icon: <ApiOutlined />, label: '服务' },
  { key: '/routes', icon: <NodeIndexOutlined />, label: '路由' },
  { key: '/plugins', icon: <AppstoreOutlined />, label: '插件' },
  { key: '/credentials', icon: <KeyOutlined />, label: '凭证' },
  { key: '/quotas', icon: <ThunderboltOutlined />, label: '配额限流' },
  { key: '/versions', icon: <HistoryOutlined />, label: '配置版本' },
  { key: '/audit', icon: <AuditOutlined />, label: '审计日志' },
  { key: '/alerts', icon: <AlertOutlined />, label: '告警' },
  { key: '/tenants', icon: <TeamOutlined />, label: '租户' },
]

export default function Layout() {
  const navigate = useNavigate()
  const location = useLocation()
  const [collapsed, setCollapsed] = useState(false)
  const [tenantID, setTenantID] = useState(localStorage.getItem('tenant_id') || '')
  const user = currentUser()

  const onLogout = () => {
    localStorage.removeItem('token')
    localStorage.removeItem('user')
    localStorage.removeItem('tenant_id')
    navigate('/login')
  }

  const onTenant = (value) => {
    const next = value.trim()
    setTenantID(next)
    if (next) localStorage.setItem('tenant_id', next)
    else localStorage.removeItem('tenant_id')
  }

  return (
    <AntLayout style={{ minHeight: '100vh' }}>
      <Sider collapsible collapsed={collapsed} onCollapse={setCollapsed} theme="dark">
        <div style={{ height: 48, display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#fff', fontWeight: 700 }}>
          {collapsed ? 'KG' : '网关管理平台'}
        </div>
        <Menu theme="dark" mode="inline" selectedKeys={[location.pathname]} items={menuItems} onClick={({ key }) => navigate(key)} />
      </Sider>
      <AntLayout>
        <Header style={{ background: '#fff', display: 'flex', justifyContent: 'flex-end', alignItems: 'center', gap: 16, padding: '0 24px' }}>
          {user?.role === 'platform_admin' && (
            <Input
              style={{ width: 280 }}
              placeholder="平台管理员：输入租户 ID 后回车"
              value={tenantID}
              onChange={(e) => setTenantID(e.target.value)}
              onPressEnter={() => onTenant(tenantID)}
              onBlur={() => onTenant(tenantID)}
            />
          )}
          <Dropdown menu={{ items: [{ key: 'logout', icon: <LogoutOutlined />, label: '退出登录', onClick: onLogout }] }}>
            <Space style={{ cursor: 'pointer' }}>
              <Avatar icon={<UserOutlined />} />
              <span>{user?.username || '管理员'}</span>
            </Space>
          </Dropdown>
        </Header>
        <Content style={{ margin: 24, background: '#fff', padding: 24, borderRadius: 8 }}>
          <Outlet />
        </Content>
      </AntLayout>
    </AntLayout>
  )
}
