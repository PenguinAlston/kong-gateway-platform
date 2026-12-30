import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Table, Tag } from 'antd'
import { portal, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import { matchesQuery } from '../utils/search'
import { isLoadFailedEmpty } from '../utils/listState'

export default function PortalPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [query, setQuery] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const { environment } = useConsole()
  const debouncedQuery = useDebouncedValue(query)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    portal.list(environment || undefined)
      .then((rows) => {
        if (!isCancelled()) setList(rows || [])
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [reloadKey])

  const filtered = useMemo(
    () => list.filter((row) => matchesQuery([row.name, row.slug, row.description, row.version], debouncedQuery)),
    [list, debouncedQuery],
  )
  const hideTable = isLoadFailedEmpty(error, list)

  return (
    <div>
      <PageHeader title="开发者门户" description="已登录的租户用户可查看 API 文档、网关入口和凭证用法。本页只读，不提供匿名公开门户。" />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        <ListSearch value={query} onChange={setQuery} placeholder="搜索 API 名称或标识" />
      </div>
      {hideTable ? null : (
      <Table
        rowKey="id"
        loading={loading}
        dataSource={filtered}
        size="middle"
        locale={{
          emptyText: (
            <EmptyState
              filtered={Boolean(debouncedQuery)}
              onReset={() => setQuery('')}
              description={debouncedQuery ? undefined : '还没有可浏览的 API。请先在 API 列表创建目录。'}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value, row) => <Link to={`/portal/${row.id}`}><EllipsisText value={value} maxWidth={200} /></Link> },
          { title: '标识', dataIndex: 'slug', render: (value) => <EllipsisText value={value} maxWidth={140} /> },
          { title: '版本', dataIndex: 'version', width: 100, render: (value) => value || '-' },
          { title: '文档', dataIndex: 'docs_source', width: 120, render: (value) => <Tag>{value === 'openapi' ? 'OpenAPI' : '路由列表'}</Tag> },
          { title: '环境', dataIndex: 'environment', width: 100 },
        ]}
      />
      )}
    </div>
  )
}
