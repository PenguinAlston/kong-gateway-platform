import { Navigate, Route, Routes, useLocation, useSearchParams } from 'react-router-dom'
import { ConfigProvider } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import Login from './pages/Login'
import Dashboard from './pages/Dashboard'
import Apis from './pages/Apis'
import ApiDetail from './pages/ApiDetail'
import Portal from './pages/Portal'
import PortalDetail from './pages/PortalDetail'
import Services from './pages/Services'
import RoutesPage from './pages/Routes'
import Plugins from './pages/Plugins'
import Tenants from './pages/Tenants'
import Clusters from './pages/Clusters'
import Credentials from './pages/Credentials'
import Apps from './pages/Apps'
import Quotas from './pages/Quotas'
import ConfigVersions from './pages/ConfigVersions'
import AuditLogs from './pages/AuditLogs'
import RequestLogs from './pages/RequestLogs'
import Alerts from './pages/Alerts'
import ServiceDetail from './pages/ServiceDetail'
import Upstreams from './pages/Upstreams'
import UpstreamCreate from './pages/UpstreamCreate'
import UpstreamDetail from './pages/UpstreamDetail'
import Debug from './pages/Debug'
import Guide from './pages/Guide'
import McpGateway from './pages/McpGateway'
import McpOnboard from './pages/McpOnboard'
import McpServerDetail from './pages/McpServerDetail'
import McpConsumers from './pages/McpConsumers'
import Layout from './components/Layout'
import { ConsoleProvider } from './context/ConsoleContext'
import { isAuthenticated } from './api/client'
import { consoleTheme } from './theme'
import { currentInternalPath, safeInternalPath } from './utils/safePath'

function PrivateRoute({ children }) {
  const location = useLocation()
  if (isAuthenticated()) return children
  const next = safeInternalPath(currentInternalPath(location))
  return <Navigate to={`/login?next=${encodeURIComponent(next)}`} replace />
}

function LoginRoute() {
  const [params] = useSearchParams()
  if (!isAuthenticated()) return <Login />
  return <Navigate to={safeInternalPath(params.get('next') || '/')} replace />
}

export default function App() {
  return (
    <ConfigProvider
      locale={zhCN}
      theme={consoleTheme}
      form={{ validateMessages: { required: '请填写${label}' } }}
      modal={{ centered: true }}
    >
      <Routes>
        <Route path="/login" element={<LoginRoute />} />
        <Route path="/" element={<PrivateRoute><ConsoleProvider><Layout /></ConsoleProvider></PrivateRoute>}>
          <Route index element={<Dashboard />} />
          <Route path="apis" element={<Apis />} />
          <Route path="apis/:id" element={<ApiDetail />} />
          <Route path="portal" element={<Portal />} />
          <Route path="portal/:id" element={<PortalDetail />} />
          <Route path="services" element={<Services />} />
          <Route path="services/:id" element={<ServiceDetail />} />
          <Route path="upstreams" element={<Upstreams />} />
          <Route path="upstreams/new" element={<UpstreamCreate />} />
          <Route path="upstreams/:id" element={<UpstreamDetail />} />
          <Route path="routes" element={<RoutesPage />} />
          <Route path="debug" element={<Debug />} />
          <Route path="mcp" element={<McpGateway />} />
          <Route path="mcp/new" element={<McpOnboard />} />
          <Route path="mcp/consumers" element={<McpConsumers />} />
          <Route path="mcp/:id" element={<McpServerDetail />} />
          <Route path="guide" element={<Guide />} />
          <Route path="plugins" element={<Plugins />} />
          <Route path="apps" element={<Apps />} />
          <Route path="credentials" element={<Credentials />} />
          <Route path="quotas" element={<Quotas />} />
          <Route path="versions" element={<ConfigVersions />} />
          <Route path="audit" element={<AuditLogs />} />
          <Route path="request-logs" element={<RequestLogs />} />
          <Route path="alerts" element={<Alerts />} />
          <Route path="tenants" element={<Tenants />} />
          <Route path="clusters" element={<Clusters />} />
        </Route>
      </Routes>
    </ConfigProvider>
  )
}
