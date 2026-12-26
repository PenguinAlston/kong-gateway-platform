import { useEffect, useMemo, useState } from 'react'
import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { Alert, Avatar, Badge, Button, Dropdown, Layout as AntLayout, Menu, Select, Space } from 'antd'
import {
  AlertOutlined,
  ApiOutlined,
  AuditOutlined,
  BugOutlined,
  CloudServerOutlined,
  CloudSyncOutlined,
  DashboardOutlined,
  FileSearchOutlined,
  HistoryOutlined,
  KeyOutlined,
  IdcardOutlined,
  LogoutOutlined,
  NodeIndexOutlined,
  RocketOutlined,
  SafetyOutlined,
  SearchOutlined,
  TeamOutlined,
  ThunderboltOutlined,
  ToolOutlined,
  UserOutlined,
  AppstoreOutlined,
  ClusterOutlined,
  BookOutlined,
  CommentOutlined,
} from '@ant-design/icons'
import { auth, clearSession } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import CommandPalette from './CommandPalette'
import AssistantDrawer from './AssistantDrawer'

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

const paletteItems = [
  { path: '/', label: '工作台', hint: '工作台 · 用量、告警与接入入口' },
  { path: '/apis', label: 'API 列表', hint: 'API 管理 · 目录、定义与网关映射' },
  { path: '/portal', label: '开发者门户', hint: 'API 管理 · 只读文档、入口与凭证用法' },
  { path: '/guide', label: 'API 接入向导', hint: 'API 管理 · 名称、后端、路径、认证与测试' },
  { path: '/services', label: '服务（高级）', hint: 'API 管理 · Kong Service' },
  { path: '/upstreams', label: 'Upstreams', hint: 'API 管理 · 后端节点、健康检查与故障转移' },
  { path: '/routes', label: '全部路由（高级）', hint: 'API 管理 · Kong Route' },
  { path: '/debug', label: '在线调试（高级）', hint: 'API 管理 · 独立调试入口' },
  { path: '/mcp', label: 'MCP 网关', hint: 'MCP 管理' },
  { path: '/mcp/new', label: 'MCP 接入向导', hint: 'MCP 管理 · 模式、连接、认证与客户端配置' },
  { path: '/mcp/consumers', label: 'MCP Consumer', hint: 'MCP 管理 · 客户端身份、凭证与 Tool 授权' },
  { path: '/apps', label: '应用', hint: '流量治理 · 调用方身份与 Consumer' },
  { path: '/credentials', label: '凭证管理', hint: '流量治理 · 按应用签发密钥' },
  { path: '/quotas', label: '配额与限流', hint: '流量治理' },
  { path: '/plugins', label: '插件中心', hint: '流量治理 · 发现与高级管理' },
  { path: '/versions', label: '配置版本与回滚', hint: '发布中心' },
  { path: '/versions#sync', label: '环境同步', hint: '发布中心' },
  { path: '/versions#deck', label: 'decK 导入导出', hint: '发布中心' },
  { path: '/versions#drift', label: '漂移检测与 Reconcile', hint: '发布中心 · 默认集群观测状态' },
  { path: '/alerts', label: '告警与历史', hint: '可观测性' },
  { path: '/request-logs', label: '请求日志', hint: '可观测性 · 按租户、路由和状态检索' },
  { path: '/audit', label: '审计日志', hint: '可观测性' },
  { path: '/tenants', label: '租户与用户', hint: '平台管理' },
  { path: '/clusters', label: '网关集群', hint: '平台管理 · 默认集群与健康状态' },
]

function menuFor(role) {
  const items = [
    {
      key: 'workbench',
      icon: <DashboardOutlined />,
      label: '工作台',
      children: [{ key: '/', icon: <DashboardOutlined />, label: '工作台' }],
    },
    {
      key: 'api',
      icon: <ApiOutlined />,
      label: 'API 管理',
      children: [
        { key: '/apis', icon: <ApiOutlined />, label: 'API 列表' },
        { key: '/portal', icon: <BookOutlined />, label: '开发者门户' },
        { key: '/guide', icon: <RocketOutlined />, label: 'API 接入向导' },
        { key: '/services', icon: <ApiOutlined />, label: '服务（高级）' },
        { key: '/upstreams', icon: <CloudServerOutlined />, label: 'Upstreams' },
        { key: '/routes', icon: <NodeIndexOutlined />, label: '全部路由（高级）' },
        { key: '/debug', icon: <BugOutlined />, label: '在线调试（高级）' },
      ],
    },
    {
      key: 'mcp',
      icon: <ToolOutlined />,
      label: 'MCP 管理',
      children: [
        { key: '/mcp', icon: <ToolOutlined />, label: 'MCP 网关' },
        { key: '/mcp/new', icon: <RocketOutlined />, label: 'MCP 接入向导' },
        { key: '/mcp/consumers', icon: <IdcardOutlined />, label: 'MCP Consumer' },
      ],
    },
    {
      key: 'traffic',
      icon: <SafetyOutlined />,
      label: '流量治理',
      children: [
        { key: '/apps', icon: <ClusterOutlined />, label: '应用' },
        { key: '/credentials', icon: <KeyOutlined />, label: '凭证管理' },
        { key: '/quotas', icon: <ThunderboltOutlined />, label: '配额与限流' },
        { key: '/plugins', icon: <AppstoreOutlined />, label: '插件中心' },
      ],
    },
    {
      key: 'release',
      icon: <CloudSyncOutlined />,
      label: '发布中心',
      children: [
        { key: '/versions', icon: <HistoryOutlined />, label: '配置版本与回滚' },
        { key: '/versions#sync', icon: <CloudSyncOutlined />, label: '环境同步' },
        { key: '/versions#deck', icon: <CloudSyncOutlined />, label: 'decK 导入导出' },
      ],
    },
    {
      key: 'observe',
      icon: <AlertOutlined />,
      label: '可观测性',
      children: [
        { key: '/alerts', icon: <AlertOutlined />, label: '告警与历史' },
        { key: '/request-logs', icon: <FileSearchOutlined />, label: '请求日志' },
        { key: '/audit', icon: <AuditOutlined />, label: '审计日志' },
      ],
    },
    {
      key: 'platform',
      icon: <TeamOutlined />,
      label: '平台管理',
      children: [
        { key: '/tenants', icon: <TeamOutlined />, label: '租户与用户' },
        ...(role === 'platform_admin' ? [{ key: '/clusters', icon: <CloudServerOutlined />, label: '网关集群' }] : []),
      ],
    },
  ]
  if (role === 'tenant_user') {
    return items.filter((item) => item.key !== 'platform')
  }
  return items
}

function selectedMenuKey(pathname, hash) {
  if (pathname === '/apis' || pathname.startsWith('/apis/')) return '/apis'
  if (pathname === '/portal' || pathname.startsWith('/portal/')) return '/portal'
  if (pathname === '/apps' || pathname.startsWith('/apps/')) return '/apps'
  if (pathname.startsWith('/services')) return '/services'
  if (pathname.startsWith('/upstreams')) return '/upstreams'
  if (pathname === '/mcp/new') return '/mcp/new'
  if (pathname === '/mcp/consumers') return '/mcp/consumers'
  if (pathname.startsWith('/mcp')) return '/mcp'
  if (pathname === '/versions' && hash) return `/versions${hash}`
  return pathname
}

export default function Layout() {
  const navigate = useNavigate()
  const location = useLocation()
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem('sider_collapsed') === '1')
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [assistantOpen, setAssistantOpen] = useState(false)
  const {
    user, role, tenantID, environment, tenantOptions, alertCount, canWrite, scopeKey, selectTenant, selectEnvironment,
  } = useConsole()

  const visiblePalette = useMemo(
    () => paletteItems.filter((item) => {
      if (item.path === '/clusters') return role === 'platform_admin'
      if (role === 'tenant_user' && item.path === '/tenants') return false
      return true
    }),
    [role],
  )

  useEffect(() => {
    const onKey = (event) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setPaletteOpen(true)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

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
    navigate(key)
  }

  const onCollapse = (value) => {
    setCollapsed(value)
    localStorage.setItem('sider_collapsed', value ? '1' : '0')
  }

  return (
    <AntLayout style={{ minHeight: '100vh' }}>
      <a className="skip-link" href="#main-content">跳到主要内容</a>
      <Sider collapsible collapsed={collapsed} onCollapse={onCollapse} theme="dark" width={232}>
        <div style={{ height: 48, display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#fff', fontWeight: 700 }}>
          {collapsed ? 'KG' : '网关管理平台'}
        </div>
        <Menu
          theme="dark"
          mode="inline"
          selectedKeys={[selectedMenuKey(location.pathname, location.hash)]}
          defaultOpenKeys={['workbench', 'api', 'mcp', 'traffic', 'release', 'observe', 'platform']}
          items={menuFor(role)}
          onClick={onMenu}
        />
      </Sider>
      <AntLayout>
        <Header className="console-header">
          <div className="header-cluster">
            {role === 'platform_admin' ? (
              <Select
                showSearch
                allowClear
                placeholder="选择租户"
                aria-label="选择租户"
                style={{ width: 260 }}
                value={tenantID || undefined}
                optionFilterProp="label"
                options={tenantOptions.map((item) => ({ value: item.id, label: `${item.name} (${item.code})` }))}
                onChange={(value) => selectTenant(value || '')}
              />
            ) : (
              <span className="muted-text">{roleLabels[role] || role}</span>
            )}
            <Select
              aria-label="选择环境"
              style={{ width: 140 }}
              value={environment}
              options={environments}
              onChange={selectEnvironment}
              status={environment === 'prod' ? 'error' : undefined}
            />
            {environment === 'prod' && <Badge status="error" text="PROD 生产环境" />}
          </div>
          <div className="header-cluster">
            <Button icon={<SearchOutlined />} onClick={() => setPaletteOpen(true)} aria-label="打开快速跳转，快捷键 Ctrl+K">
              快速跳转
            </Button>
            <Button icon={<CommentOutlined />} onClick={() => setAssistantOpen(true)} aria-label="打开配置助手">
              助手
            </Button>
            <Button icon={<RocketOutlined />} onClick={() => navigate('/guide')}>接入向导</Button>
            <Badge count={alertCount} size="small">
              <Button icon={<AlertOutlined />} onClick={() => navigate('/alerts')} aria-label={`告警，当前 ${alertCount} 条`}>
                告警
              </Button>
            </Badge>
            <Dropdown menu={{ items: [
              { key: 'role', label: roleLabels[role] || role, disabled: true },
              { key: 'logout', icon: <LogoutOutlined />, label: '退出登录', onClick: onLogout },
            ] }}>
              <Button type="text" aria-label="打开用户菜单">
                <Space>
                  <Avatar icon={<UserOutlined />} />
                  <span>{user?.username || '用户'}</span>
                </Space>
              </Button>
            </Dropdown>
          </div>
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
          <Alert
            className="prod-banner"
            type="warning"
            showIcon
            banner
            message="当前环境是 prod。保存只写入期望配置，需到发布中心发布后才会生效。删除和回滚仍需输入资源名称确认。凭证签发、轮换和吊销仍立即生效。"
          />
        )}
        {!canWrite && role === 'tenant_user' && (
          <Alert type="info" showIcon banner message="当前账号是只读用户，不能执行创建、修改、删除、发布、回滚、同步或吊销。" />
        )}
        <Content id="main-content" className="console-content" tabIndex={-1}>
          <Outlet key={scopeKey} />
        </Content>
      </AntLayout>
      <CommandPalette
        open={paletteOpen}
        items={visiblePalette}
        onClose={() => setPaletteOpen(false)}
        onSelect={(item) => navigate(item.path)}
      />
      <AssistantDrawer open={assistantOpen} onClose={() => setAssistantOpen(false)} />
    </AntLayout>
  )
}
