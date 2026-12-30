import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Button, Select, Table, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { errorMessage, gatewayUpstreams } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import PageHeader from '../components/PageHeader'
import ListSearch from '../components/ListSearch'
import EmptyState from '../components/EmptyState'
import LoadError from '../components/LoadError'
import EllipsisText from '../components/EllipsisText'
import TableRowActions from '../components/TableRowActions'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import { matchesQuery } from '../utils/search'
import { deleteHint, saveHint } from '../utils/lifecycle'
import { isLoadFailedEmpty } from '../utils/listState'

function healthLabel(row) {
  if (!row.health_observed) return '未观测'
  if (row.unhealthy_count > 0) return `${row.unhealthy_count} 不健康`
  if (row.healthy_count > 0) return `${row.healthy_count} 健康`
  return '未知'
}

export default function UpstreamsPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [query, setQuery] = useState('')
  const [healthFilter, setHealthFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [pending, setPending] = useState(null)
  const [confirming, setConfirming] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const { environment, canWrite, liveSync } = useConsole()
  const debouncedQuery = useDebouncedValue(query)

  const load = (isCancelled = () => false) => {
    setLoading(true)
    setError('')
    gatewayUpstreams.list(environment || undefined)
      .then((rows) => {
        if (!isCancelled()) setList(rows || [])
      })
      .catch((err) => {
        if (!isCancelled()) setError(errorMessage(err, '加载 Upstream 失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load, [reloadKey])

  const filtered = useMemo(() => list.filter((row) => {
    if (!matchesQuery([row.name, row.display_name, row.algorithm, row.status, ...(row.services || [])], debouncedQuery)) return false
    if (statusFilter && row.status !== statusFilter) return false
    if (healthFilter === 'unhealthy' && !(row.health_observed && row.unhealthy_count > 0)) return false
    if (healthFilter === 'healthy' && !(row.health_observed && row.unhealthy_count === 0 && row.healthy_count > 0)) return false
    if (healthFilter === 'unobserved' && row.health_observed) return false
    return true
  }), [list, debouncedQuery, healthFilter, statusFilter])
  const hideTable = isLoadFailedEmpty(error, list)

  const onDelete = async () => {
    if (!pending) return
    setConfirming(true)
    try {
      await gatewayUpstreams.remove(pending.id)
      message.success('已删除')
      setPending(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    } finally {
      setConfirming(false)
    }
  }

  return (
    <div>
      <PageHeader
        title="Upstreams"
        description={`管理后端节点、负载均衡、健康检查和超时重试。平台保存期望配置，Kong 负责转发和探测。${saveHint(environment, liveSync)}`}
      />
      {error ? <LoadError message={error} onRetry={() => setReloadKey((value) => value + 1)} /> : null}
      <div className="page-toolbar">
        {canWrite && (
          <Link to="/upstreams/new">
            <Button type="primary" icon={<PlusOutlined />}>新建 Upstream</Button>
          </Link>
        )}
        <ListSearch value={query} onChange={setQuery} placeholder="搜索名称、算法或关联服务" />
        <Select
          allowClear
          placeholder="健康状态"
          style={{ width: 140 }}
          value={healthFilter || undefined}
          onChange={(value) => setHealthFilter(value || '')}
          options={[
            { value: 'healthy', label: '健康' },
            { value: 'unhealthy', label: '不健康' },
            { value: 'unobserved', label: '未观测' },
          ]}
        />
        <Select
          allowClear
          placeholder="启用状态"
          style={{ width: 140 }}
          value={statusFilter || undefined}
          onChange={(value) => setStatusFilter(value || '')}
          options={[
            { value: 'enabled', label: 'Enabled' },
            { value: 'disabled', label: 'Disabled' },
          ]}
        />
      </div>
      {hideTable ? null : (
      <Table
        rowKey="id"
        loading={loading}
        dataSource={filtered}
        size="middle"
        scroll={{ x: 1100 }}
        locale={{
          emptyText: (
            <EmptyState
              filtered={Boolean(debouncedQuery || healthFilter || statusFilter)}
              onReset={() => { setQuery(''); setHealthFilter(''); setStatusFilter('') }}
              description="还没有 Upstream。创建后可以把多个后端节点交给 Kong 做负载均衡。"
            />
          ),
        }}
        columns={[
          { title: '名称', dataIndex: 'name', render: (value, row) => <Link to={`/upstreams/${row.id}`}><EllipsisText value={row.display_name || value} maxWidth={180} /></Link> },
          { title: '关联 Service', dataIndex: 'services', render: (value) => (value || []).length ? value.map((name) => <Tag key={name}>{name}</Tag>) : '-' },
          { title: '算法', dataIndex: 'algorithm', width: 160 },
          { title: 'Targets', dataIndex: 'target_count', width: 90, className: 'tabular-nums' },
          { title: '健康', width: 120, render: (_, row) => healthLabel(row) },
          { title: '状态', dataIndex: 'status', width: 100, render: (value) => <Tag color={value === 'enabled' ? 'green' : 'default'}>{value}</Tag> },
          { title: '同步', dataIndex: 'sync_state', width: 100, render: (value) => <Tag color={value === 'synced' ? 'blue' : 'gold'}>{value}</Tag> },
          {
            title: '操作',
            width: 160,
            render: (_, row) => (
              <TableRowActions>
                <Link to={`/upstreams/${row.id}`}>详情</Link>
                {canWrite ? <Button type="link" danger className="danger-action" onClick={() => setPending(row)}>删除</Button> : null}
              </TableRowActions>
            ),
          },
        ]}
      />
      )}
      <DangerConfirm
        open={Boolean(pending)}
        title="删除 Upstream"
        environment={pending?.environment}
        confirmName={pending?.name}
        confirmLoading={confirming}
        description={pending ? `仍被 Service 引用时删除会被拒绝。${deleteHint(liveSync, '删除后立即生效。', '删除只更新期望配置，需发布后才会生效。')}` : ''}
        onCancel={() => setPending(null)}
        onConfirm={onDelete}
      />
    </div>
  )
}
