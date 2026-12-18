import { useEffect } from 'react'
import { useConsole } from '../context/ConsoleContext'

// Reloads when the global tenant/environment scope changes and ignores stale responses.
export function useConsoleLoad(loader, deps = []) {
  const { scopeKey } = useConsole()
  useEffect(() => {
    let cancelled = false
    loader(() => cancelled)
    return () => {
      cancelled = true
    }
    // The loader closes over page state; scopeKey is the refresh trigger.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [scopeKey, ...deps])
}
