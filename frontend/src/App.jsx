import React from 'react'
import { Routes, Route, Navigate } from 'react-router-dom'
import { ConfigProvider } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import Login from './pages/Login'
import Dashboard from './pages/Dashboard'
import Services from './pages/Services'
import RoutesPage from './pages/Routes'
import Tenants from './pages/Tenants'
import Credentials from './pages/Credentials'
import Layout from './components/Layout'
import { isAuthenticated } from './api/client'

function PrivateRoute({ children }) {
  return isAuthenticated() ? children : <Navigate to="/login" replace />
}

export default function App() {
  return (
    <ConfigProvider locale={zhCN} theme={{
      token: { colorPrimary: '#1677ff', borderRadius: 6 },
    }}>
      <Routes>
        <Route path="/login" element={isAuthenticated() ? <Navigate to="/" replace /> : <Login />}
        />
        <Route path="/" element={
          <PrivateRoute>
            <Layout />
          </PrivateRoute>
        }>
          <Route index element={<Dashboard />} />
          <Route path="services" element={<Services />} />
          <Route path="routes" element={<RoutesPage />} />
          <Route path="tenants" element={<Tenants />} />
          <Route path="credentials" element={<Credentials />} />
        </Route>
      </Routes>
    </ConfigProvider>
  )
}
