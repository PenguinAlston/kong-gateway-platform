import { useCallback, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Table, Tag } from 'antd'
import { portal, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import ListFilterSummary from '../components/ListFilterSummary'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import { EnvTag } from '../components/StatusTag'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { clampPage, useListQueryState, useSyncedSearchQuery } from '../hooks/useListQueryState'
import { matchesQuery } from '../utils/search'
import { isLoadFailedEmpty } from '../utils/listState'

const LIST_DEFAULTS = { q: '', page: 1 }
const PAGE_SIZE = 10

export default function PortalPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const { environment } = useConsole()
  const [params, setParams] = useListQueryState(LIST_DEFAULTS)
  const commitQuery = useCallback((value) => setParams({ q: value }), [setParams])
  const [query, setQuery, debouncedQuery] = useSyncedSearchQuery(params.q, commitQuery)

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
  const hasFilters = Boolean(debouncedQuery)
  const currentPage = clampPage(params.page, filtered.length, PAGE_SIZE)

  const resetFilters = () => {
    setQuery('')
    setParams({ q: '', page: 1 })
  }

  return (
    <div>
      <PageHeader title="开发者门户" description="登录后可查看本租户 API 的说明、调用入口和凭证用法。这里只提供查阅，不会改配置，也不会对未登录访客开放。" />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        <ListSearch value={query} onChange={setQuery} placeholder="搜索 API 名称、标识或说明" />
      </div>
      <ListFilterSummary
        failed={Boolean(error) && list.length === 0}
        count={hideTable ? null : filtered.length}
        onReset={resetFilters}
        chips={[{ key: 'q', label: '搜索', value: debouncedQuery }]}
      />
      {hideTable ? null : (
      <div className="table-scroll">
      <Table
        rowKey="id"
        loading={loading}
        dataSource={filtered}
        size="middle"
        scroll={{ x: 920 }}
        pagination={{
          current: currentPage,
          pageSize: PAGE_SIZE,
          total: filtered.length,
          showSizeChanger: false,
          onChange: (page) => setParams({ page }, { resetPage: false }),
        }}
        locale={{
          emptyText: (
            <EmptyState
              filtered={hasFilters}
              onReset={resetFilters}
              description={hasFilters ? undefined : '还没有可浏览的 API。请先在 API 列表创建目录。'}
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value, row) => <Link to={`/portal/${row.id}`}><EllipsisText value={value} maxWidth={200} /></Link> },
          { title: '说明', dataIndex: 'description', render: (value) => <EllipsisText value={value || '-'} maxWidth={240} /> },
          { title: '标识', dataIndex: 'slug', render: (value) => <EllipsisText value={value} maxWidth={140} code /> },
          { title: '版本', dataIndex: 'version', width: 100, render: (value) => value || '-' },
          { title: '文档', dataIndex: 'docs_source', width: 120, render: (value) => <Tag>{value === 'openapi' ? 'OpenAPI' : '路由列表'}</Tag> },
          { title: '环境', dataIndex: 'environment', width: 100, render: (value) => <EnvTag value={value} muted={Boolean(environment)} /> },
        ]}
      />
      </div>
      )}
    </div>
  )
}
