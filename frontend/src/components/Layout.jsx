import { useState } from 'react'
import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { Alert, Avatar, Badge, Button, Dropdown, Layout as AntLayout, Menu, Select, Space } from 'antd'
import {
  AlertOutlined,
  ApiOutlined,
  AuditOutlined,
  BugOutlined,
  CloudSyncOutlined,
  DashboardOutlined,
  HistoryOutlined,
  KeyOutlined,
  LogoutOutlined,
  NodeIndexOutlined,
  RocketOutlined,
  SafetyOutlined,
  TeamOutlined,
  ThunderboltOutlined,
  UserOutlined,
  AppstoreOutlined,
} from '@ant-design/icons'
import { auth, clearSession } from '../api/client'
import { useConsole } from '../context/ConsoleContext'

const { Header, Sider, Content } = AntLayout

const roleLabels = {
  platform_admin: '平台管理员',
  tenant_admin: '租户管理员',
  tenant_user: '只读用户',
}

const environments = [
  { value: 'dev', label: 'dev' },
  { value: 'staging', label: 'staging' },
  { value: 'prod', label: 'prod' },
]

function menuFor(role) {
  const items = [
    {
      key: 'overview',
      icon: <DashboardOutlined />,
      label: '概览',
      children: [{ key: '/', icon: <DashboardOutlined />, label: '仪表盘' }],
    },
    {
      key: 'ingress',
      icon: <ApiOutlined />,
      label: '接入管理',
      children: [
        { key: '/services', icon: <ApiOutlined />, label: '服务与路由' },
        { key: '/routes', icon: <NodeIndexOutlined />, label: '全部路由' },
        { key: '/plugins', icon: <AppstoreOutlined />, label: '插件' },
        { key: '/debug', icon: <BugOutlined />, label: '在线调试' },
      ],
    },
    {
      key: 'access',
      icon: <SafetyOutlined />,
      label: '访问控制',
      children: [
        { key: '/credentials', icon: <KeyOutlined />, label: '凭证管理' },
        { key: '/quotas', icon: <ThunderboltOutlined />, label: '配额与限流' },
      ],
    },
    {
      key: 'release',
      icon: <CloudSyncOutlined />,
      label: '发布与变更',
      children: [
        { key: '/versions', icon: <HistoryOutlined />, label: '配置版本与回滚' },
        { key: '/versions#sync', icon: <CloudSyncOutlined />, label: '环境同步' },
        { key: '/versions#deck', icon: <CloudSyncOutlined />, label: 'decK 导入导出' },
      ],
    },
    {
      key: 'observe',
      icon: <AlertOutlined />,
      label: '可观测与审计',
      children: [
        { key: '/alerts', icon: <AlertOutlined />, label: '告警与历史' },
        { key: '/audit', icon: <AuditOutlined />, label: '审计日志' },
      ],
    },
    {
      key: 'org',
      icon: <TeamOutlined />,
      label: '组织与权限',
      children: [{ key: '/tenants', icon: <TeamOutlined />, label: '租户与用户' }],
    },
  ]
  if (role === 'tenant_user') {
    return items.filter((item) => item.key !== 'org')
  }
  return items
}

function selectedMenuKey(pathname) {
  if (pathname.startsWith('/services')) return '/services'
  return pathname
}

export default function Layout() {
  const navigate = useNavigate()
  const location = useLocation()
  const [collapsed, setCollapsed] = useState(false)
  const {
    user, role, tenantID, environment, tenantOptions, alertCount, canWrite, scopeKey, selectTenant, selectEnvironment,
  } = useConsole()

  const onLogout = async () => {
    try {
      await auth.logout()
    } catch {
      // Local session is cleared even if revocation fails.
    }
    clearSession()
    navigate('/login')
  }

  const onMenu = ({ key }) => {
    if (key.startsWith('/versions#')) {
      navigate('/versions')
      return
    }
    navigate(key)
  }

  return (
    <AntLayout style={{ minHeight: '100vh' }}>
      <Sider collapsible collapsed={collapsed} onCollapse={setCollapsed} theme="dark" width={232}>
        <div style={{ height: 48, display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#fff', fontWeight: 700 }}>
          {collapsed ? 'KG' : '网关管理平台'}
        </div>
        <Menu
          theme="dark"
          mode="inline"
          selectedKeys={[selectedMenuKey(location.pathname)]}
          defaultOpenKeys={['overview', 'ingress', 'access', 'release', 'observe', 'org']}
          items={menuFor(role)}
          onClick={onMenu}
        />
      </Sider>
      <AntLayout>
        <Header style={{ background: '#fff', display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 16, padding: '0 24px' }}>
          <Space wrap>
            {role === 'platform_admin' ? (
              <Select
                showSearch
                allowClear
                placeholder="选择租户"
                style={{ width: 260 }}
                value={tenantID || undefined}
                optionFilterProp="label"
                options={tenantOptions.map((item) => ({ value: item.id, label: `${item.name} (${item.code})` }))}
                onChange={(value) => selectTenant(value || '')}
              />
            ) : (
              <span style={{ color: '#666' }}>{roleLabels[role] || role}</span>
            )}
            <Select
              style={{ width: 140 }}
              value={environment}
              options={environments}
              onChange={selectEnvironment}
              status={environment === 'prod' ? 'error' : undefined}
            />
            {environment === 'prod' && <Badge status="error" text="PROD" />}
          </Space>
          <Space size="middle">
            <Button icon={<RocketOutlined />} onClick={() => navigate('/guide')}>接入向导</Button>
            <Badge count={alertCount} size="small">
              <Button icon={<AlertOutlined />} onClick={() => navigate('/alerts')}>告警</Button>
            </Badge>
            <Dropdown menu={{ items: [
              { key: 'role', label: roleLabels[role] || role, disabled: true },
              { key: 'logout', icon: <LogoutOutlined />, label: '退出登录', onClick: onLogout },
            ] }}>
              <Space style={{ cursor: 'pointer' }}>
                <Avatar icon={<UserOutlined />} />
                <span>{user?.username || '用户'}</span>
              </Space>
            </Dropdown>
          </Space>
        </Header>
        {role === 'platform_admin' && !tenantID && (
          <Alert
            type="info"
            showIcon
            banner
            message="全部租户"
            description="未选择租户，列表为跨租户只读视图。选择租户后才能创建、修改、发布或删除。"
          />
        )}
        {environment === 'prod' && (
          <Alert type="warning" showIcon banner message="当前环境是 prod。服务、路由和插件的保存会立即作用到 Kong，删除和回滚需要输入资源名称确认。" />
        )}
        {!canWrite && role === 'tenant_user' && (
          <Alert type="info" showIcon banner message="当前账号是只读用户，不能执行创建、修改、删除、发布、回滚、同步或吊销。" />
        )}
        <Content style={{ margin: 24, background: '#fff', padding: 24, borderRadius: 8 }}>
          <Outlet key={scopeKey} />
        </Content>
      </AntLayout>
    </AntLayout>
  )
}
