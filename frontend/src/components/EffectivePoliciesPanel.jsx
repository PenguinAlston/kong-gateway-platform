import { Alert, Table, Tag } from 'antd'
import EmptyState from './EmptyState'
import EllipsisText from './EllipsisText'

function pluginName(row) {
  return (
    <span>
      <EllipsisText value={row.name || row.plugin_name} maxWidth={160} />
      {row.system_managed ? <Tag color="gold" style={{ marginInlineStart: 8 }}>系统托管</Tag> : null}
    </span>
  )
}

function PluginTable({ title, rows, empty }) {
  return (
    <div style={{ marginBottom: 16 }}>
      <div style={{ marginBottom: 8, fontWeight: 600 }}>{title}</div>
      <Table
        rowKey={(row) => row.id || `${row.plugin_name}-${row.scope}-${row.route_id || row.service_id}`}
        size="small"
        pagination={false}
        dataSource={rows || []}
        locale={{ emptyText: <EmptyState description={empty} /> }}
        columns={[
          { title: '名称', render: (_, row) => pluginName(row) },
          { title: '插件', dataIndex: 'plugin_name', render: (value) => <Tag>{value}</Tag> },
          { title: '作用域', dataIndex: 'scope', width: 90, render: (value) => ({ route: '路由', service: '服务', global: '全局', consumer: 'Consumer' }[value] || value || '-') },
          { title: '启用', dataIndex: 'enabled', width: 80, render: (value) => (value ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>) },
        ]}
      />
    </div>
  )
}

export default function EffectivePoliciesPanel({ view, loading, emptyDescription }) {
  if (!view?.mapped && emptyDescription) {
    return <EmptyState description={emptyDescription} />
  }
  const services = view?.services || []
  const conflicts = view?.conflicts || []
  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="只读生效策略"
        description="分别列出全局、服务、路由和 Consumer 插件，以及该路由最终启用的集合。系统托管插件带徽章。同一路由上重复的 rate-limiting 会标为冲突。"
      />
      {conflicts.length > 0 ? (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="发现策略冲突"
          description={conflicts.map((item) => `${item.route_name || item.route_id || '路由'}：${item.message}`).join('；')}
        />
      ) : null}
      {services.length === 0 ? (
        <EmptyState description={emptyDescription || '还没有可展示的插件'} />
      ) : services.map((service) => (
        <div key={service.service_id || service.service_name} style={{ marginBottom: 24 }}>
          <div style={{ marginBottom: 12, fontWeight: 600 }}>{service.service_name || service.service_id}</div>
          <PluginTable title="全局插件" rows={service.global_plugins} empty="没有全局插件" />
          <PluginTable title="Consumer 插件" rows={service.consumer_plugins} empty="没有 Consumer 插件" />
          <PluginTable title="服务插件" rows={service.service_plugins} empty="该服务没有服务级插件" />
          {(service.routes || []).map((route) => (
            <div key={route.route_id || route.route_name} style={{ marginBottom: 16 }}>
              <PluginTable title={`路由插件 · ${route.route_name || route.route_id || '-'}`} rows={route.route_plugins} empty="该路由没有路由级插件" />
              <PluginTable title="最终启用" rows={route.enabled} empty="该路由没有启用的插件" />
              {(route.conflicts || []).length > 0 ? (
                <Alert
                  type="warning"
                  showIcon
                  message="该路由存在冲突"
                  description={route.conflicts.map((item) => item.message).join('；')}
                />
              ) : null}
            </div>
          ))}
        </div>
      ))}
      {loading ? <div /> : null}
    </div>
  )
}
