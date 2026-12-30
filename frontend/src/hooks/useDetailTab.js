import { useSearchParams } from 'react-router-dom'

// Keeps the active detail tab in `?tab=` and replaces history on each switch.
export default function useDetailTab(keys, defaultKey) {
  const [searchParams, setSearchParams] = useSearchParams()
  const requested = searchParams.get('tab')
  const fallback = defaultKey || keys[0]
  const activeTab = keys.includes(requested) ? requested : fallback

  const setTab = (key) => {
    const next = new URLSearchParams(searchParams)
    next.set('tab', key)
    setSearchParams(next, { replace: true })
  }

  return [activeTab, setTab]
}
