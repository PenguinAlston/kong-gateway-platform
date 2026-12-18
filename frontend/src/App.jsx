import { Navigate, Route, Routes } from 'react-router-dom'
import { ConfigProvider } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import Login from './pages/Login'
import Dashboard from './pages/Dashboard'
import Services from './pages/Services'
import RoutesPage from './pages/Routes'
import Plugins from './pages/Plugins'
import Tenants from './pages/Tenants'
import Credentials from './pages/Credentials'
import Quotas from './pages/Quotas'
import ConfigVersions from './pages/ConfigVersions'
import AuditLogs from './pages/AuditLogs'
import Alerts from './pages/Alerts'
import Layout from './components/Layout'
import { isAuthenticated } from './api/client'

function PrivateRoute({ children }) {
  return isAuthenticated() ? children : <Navigate to="/login" replace />
}

export default function App() {
  return (
    <ConfigProvider locale={zhCN} theme={{ token: { colorPrimary: '#1677ff', borderRadius: 6 } }}>
      <Routes>
        <Route path="/login" element={isAuthenticated() ? <Navigate to="/" replace /> : <Login />} />
        <Route path="/" element={<PrivateRoute><Layout /></PrivateRoute>}>
          <Route index element={<Dashboard />} />
          <Route path="services" element={<Services />} />
          <Route path="routes" element={<RoutesPage />} />
          <Route path="plugins" element={<Plugins />} />
          <Route path="credentials" element={<Credentials />} />
          <Route path="quotas" element={<Quotas />} />
          <Route path="versions" element={<ConfigVersions />} />
          <Route path="audit" element={<AuditLogs />} />
          <Route path="alerts" element={<Alerts />} />
          <Route path="tenants" element={<Tenants />} />
        </Route>
      </Routes>
    </ConfigProvider>
  )
}
