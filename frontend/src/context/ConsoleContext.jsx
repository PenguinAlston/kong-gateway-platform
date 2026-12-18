import { createContext, useContext, useEffect, useMemo, useState } from 'react'
import { alertEvents, currentUser, tenants } from '../api/client'

const ConsoleContext = createContext(null)

export function ConsoleProvider({ children }) {
  const user = currentUser()
  const role = user?.role || ''
  const [tenantID, setTenantID] = useState(localStorage.getItem('tenant_id') || '')
  const [environment, setEnvironment] = useState(localStorage.getItem('environment') || 'dev')
  const [tenantOptions, setTenantOptions] = useState([])
  const [alertCount, setAlertCount] = useState(0)
  const [epoch, setEpoch] = useState(0)

  const canWrite = role === 'tenant_admin' || (role === 'platform_admin' && Boolean(tenantID))

  const selectTenant = (id) => {
    const next = id || ''
    setTenantID(next)
    if (next) localStorage.setItem('tenant_id', next)
    else localStorage.removeItem('tenant_id')
    setEpoch((value) => value + 1)
  }

  const selectEnvironment = (value) => {
    const next = value || 'dev'
    setEnvironment(next)
    localStorage.setItem('environment', next)
    setEpoch((current) => current + 1)
  }

  useEffect(() => {
    if (role === 'platform_admin') {
      tenants.list().then((rows) => setTenantOptions(rows || [])).catch(() => setTenantOptions([]))
      return
    }
    if (user?.tenant_id && user.tenant_id !== tenantID) {
      localStorage.setItem('tenant_id', user.tenant_id)
      setTenantID(user.tenant_id)
      setEpoch((value) => value + 1)
    }
  }, [role, user?.tenant_id, tenantID])

  useEffect(() => {
    let stopped = false
    const load = () => {
      alertEvents.summary()
        .then((data) => {
          if (!stopped) setAlertCount(data?.active_count || 0)
        })
        .catch(() => {
          if (!stopped) setAlertCount(0)
        })
    }
    load()
    const timer = setInterval(load, 60000)
    return () => {
      stopped = true
      clearInterval(timer)
    }
  }, [tenantID, epoch])

  const scopeKey = `${tenantID || 'all'}|${environment}|${epoch}`

  const value = useMemo(() => ({
    user,
    role,
    tenantID,
    environment,
    tenantOptions,
    alertCount,
    epoch,
    scopeKey,
    canWrite,
    selectTenant,
    selectEnvironment,
  }), [user, role, tenantID, environment, tenantOptions, alertCount, epoch, scopeKey, canWrite])

  return <ConsoleContext.Provider value={value}>{children}</ConsoleContext.Provider>
}

export function useConsole() {
  const value = useContext(ConsoleContext)
  if (!value) {
    throw new Error('useConsole must be used inside ConsoleProvider')
  }
  return value
}
