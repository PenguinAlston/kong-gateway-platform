import { useEffect, useMemo, useRef, useState } from 'react'
import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { Alert, Avatar, Badge, Button, Drawer, Dropdown, Layout as AntLayout, Menu, Select, Space } from 'antd'
import {
  AlertOutlined,
  ApiOutlined,
  CloudSyncOutlined,
  CommentOutlined,
  DashboardOutlined,
  LogoutOutlined,
  MenuOutlined,
  RocketOutlined,
  SafetyOutlined,
  SearchOutlined,
  TeamOutlined,
  ToolOutlined,
  UserOutlined,
} from '@ant-design/icons'
import { auth, clearSession } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import useMediaQuery from '../hooks/useMediaQuery'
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
    { key: '/', icon: <DashboardOutlined />, label: '工作台' },
    {
      key: 'api',
      icon: <ApiOutlined />,
      label: 'API 管理',
      children: [
        { key: '/apis', label: 'API 列表' },
        { key: '/portal', label: '开发者门户' },
        { key: '/guide', label: 'API 接入向导' },
        { key: '/services', label: '服务（高级）' },
        { key: '/upstreams', label: 'Upstreams' },
        { key: '/routes', label: '全部路由（高级）' },
        { key: '/debug', label: '在线调试（高级）' },
      ],
    },
    {
      key: 'mcp',
      icon: <ToolOutlined />,
      label: 'MCP 管理',
      children: [
        { key: '/mcp', label: 'MCP 网关' },
        { key: '/mcp/new', label: 'MCP 接入向导' },
        { key: '/mcp/consumers', label: 'MCP Consumer' },
      ],
    },
    {
      key: 'traffic',
      icon: <SafetyOutlined />,
      label: '流量治理',
      children: [
        { key: '/apps', label: '应用' },
        { key: '/credentials', label: '凭证管理' },
        { key: '/quotas', label: '配额与限流' },
        { key: '/plugins', label: '插件中心' },
      ],
    },
    {
      key: 'release',
      icon: <CloudSyncOutlined />,
      label: '发布中心',
      children: [
        { key: '/versions', label: '配置版本与回滚' },
        { key: '/versions#sync', label: '环境同步' },
        { key: '/versions#deck', label: 'decK 导入导出' },
      ],
    },
    {
      key: 'observe',
      icon: <AlertOutlined />,
      label: '可观测性',
      children: [
        { key: '/alerts', label: '告警与历史' },
        { key: '/request-logs', label: '请求日志' },
        { key: '/audit', label: '审计日志' },
      ],
    },
    {
      key: 'platform',
      icon: <TeamOutlined />,
      label: '平台管理',
      children: [
        { key: '/tenants', label: '租户与用户' },
        ...(role === 'platform_admin' ? [{ key: '/clusters', label: '网关集群' }] : []),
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

function navGroupKey(pathname) {
  if (pathname === '/') return null
  if (
    pathname.startsWith('/apis')
    || pathname.startsWith('/portal')
    || pathname === '/guide'
    || pathname.startsWith('/services')
    || pathname.startsWith('/upstreams')
    || pathname.startsWith('/routes')
    || pathname === '/debug'
  ) return 'api'
  if (pathname.startsWith('/mcp')) return 'mcp'
  if (
    pathname.startsWith('/apps')
    || pathname.startsWith('/credentials')
    || pathname.startsWith('/quotas')
    || pathname.startsWith('/plugins')
  ) return 'traffic'
  if (pathname.startsWith('/versions')) return 'release'
  if (
    pathname.startsWith('/alerts')
    || pathname.startsWith('/request-logs')
    || pathname.startsWith('/audit')
  ) return 'observe'
  if (pathname.startsWith('/tenants') || pathname.startsWith('/clusters')) return 'platform'
  return null
}

function SidebarNav({ role, collapsed, selectedKey, openKeys, onOpenChange, onNavigate }) {
  return (
    <>
      <div className="console-brand">{collapsed ? 'KG' : '网关管理平台'}</div>
      <Menu
        theme="dark"
        mode="inline"
        inlineCollapsed={collapsed}
        selectedKeys={[selectedKey]}
        {...(collapsed ? {} : { openKeys, onOpenChange })}
        items={menuFor(role)}
        onClick={({ key }) => onNavigate(key)}
      />
    </>
  )
}

export default function Layout() {
  const navigate = useNavigate()
  const location = useLocation()
  const narrow = useMediaQuery('(max-width: 767px)')
  const menuButtonRef = useRef(null)
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem('sider_collapsed') === '1')
  const [navOpen, setNavOpen] = useState(false)
  const [openKeys, setOpenKeys] = useState(() => {
    const group = navGroupKey(window.location.pathname)
    return group ? [group] : []
  })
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

  useEffect(() => {
    const group = navGroupKey(location.pathname)
    setOpenKeys(group ? [group] : [])
  }, [location.pathname])

  useEffect(() => {
    if (!narrow) setNavOpen(false)
  }, [narrow])

  const onLogout = async () => {
    try {
      await auth.logout()
    } catch {
      // Local session is cleared even if revocation fails.
    }
    clearSession()
    navigate('/login')
  }

  const onMenu = (key) => {
    navigate(key)
    if (narrow) setNavOpen(false)
  }

  const onCollapse = (value) => {
    setCollapsed(value)
    localStorage.setItem('sider_collapsed', value ? '1' : '0')
  }

  const selectedKey = selectedMenuKey(location.pathname, location.hash)
  const sidebar = (
    <SidebarNav
      role={role}
      collapsed={!narrow && collapsed}
      selectedKey={selectedKey}
      openKeys={openKeys}
      onOpenChange={setOpenKeys}
      onNavigate={onMenu}
    />
  )

  return (
    <AntLayout className="console-shell" style={{ minHeight: '100vh' }}>
      <a className="skip-link" href="#main-content">跳到主要内容</a>
      {narrow ? (
        <Drawer
          className="console-drawer nav-drawer"
          placement="left"
          width={232}
          open={navOpen}
          onClose={() => setNavOpen(false)}
          closable={false}
          styles={{ body: { padding: 0, background: '#001529' } }}
          afterOpenChange={(open) => {
            if (!open) menuButtonRef.current?.focus()
          }}
        >
          {sidebar}
        </Drawer>
      ) : (
        <Sider
          className="console-sider"
          collapsible
          collapsed={collapsed}
          onCollapse={onCollapse}
          theme="dark"
          width={232}
        >
          {sidebar}
        </Sider>
      )}
      <AntLayout className="console-main">
        <Header className="console-header">
          <div className="header-cluster">
            {narrow ? (
              <Button
                ref={menuButtonRef}
                className="nav-drawer-trigger"
                icon={<MenuOutlined />}
                aria-label="打开导航菜单"
                aria-expanded={navOpen}
                onClick={() => setNavOpen(true)}
              />
            ) : null}
            {role === 'platform_admin' ? (
              <Select
                className="header-tenant-select"
                showSearch
                allowClear
                placeholder="选择租户"
                aria-label="选择租户"
                value={tenantID || undefined}
                optionFilterProp="label"
                options={tenantOptions.map((item) => ({ value: item.id, label: `${item.name} (${item.code})` }))}
                onChange={(value) => selectTenant(value || '')}
              />
            ) : (
              <span className="muted-text">{roleLabels[role] || role}</span>
            )}
            <Select
              className="header-env-select"
              aria-label="选择环境"
              value={environment}
              options={environments}
              onChange={selectEnvironment}
              status={environment === 'prod' ? 'error' : undefined}
            />
            {environment === 'prod' && <Badge status="error" text="PROD 生产环境" />}
          </div>
          <div className="header-cluster header-actions">
            <Button icon={<SearchOutlined />} onClick={() => setPaletteOpen(true)} aria-label="打开快速跳转，快捷键 Ctrl+K">
              <span className="header-action-label">快速跳转</span>
            </Button>
            <Button icon={<CommentOutlined />} onClick={() => setAssistantOpen(true)} aria-label="打开配置助手">
              <span className="header-action-label">助手</span>
            </Button>
            <Button icon={<RocketOutlined />} onClick={() => navigate('/guide')} aria-label="打开接入向导">
              <span className="header-action-label">接入向导</span>
            </Button>
            <Badge count={alertCount} size="small">
              <Button icon={<AlertOutlined />} onClick={() => navigate('/alerts')} aria-label={`告警，当前 ${alertCount} 条`}>
                <span className="header-action-label">告警</span>
              </Button>
            </Badge>
            <Dropdown menu={{ items: [
              { key: 'role', label: roleLabels[role] || role, disabled: true },
              { key: 'logout', icon: <LogoutOutlined />, label: '退出登录', onClick: onLogout },
            ] }}>
              <Button type="text" aria-label="打开用户菜单">
                <Space>
                  <Avatar icon={<UserOutlined />} />
                  <span className="header-username">{user?.username || '用户'}</span>
                </Space>
              </Button>
            </Dropdown>
          </div>
        </Header>
        {role === 'platform_admin' && !tenantID && (
          <Alert
            className="readonly-banner"
            type="info"
            showIcon
            banner
            message="全部租户：未选择租户，列表为跨租户只读视图。选择租户后才能创建、修改、发布或删除。"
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
