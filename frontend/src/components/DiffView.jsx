import { Table, Tag, Tooltip, Typography } from 'antd'

const { Text } = Typography

const sections = [
  { key: 'added', title: '新增', color: 'green' },
  { key: 'updated', title: '更新', color: 'blue' },
  { key: 'deleted', title: '删除', color: 'red' },
  { key: 'skipped', title: '跳过', color: 'default' },
]

function showValue(value) {
  if (value == null) return ''
  if (typeof value === 'string') return value
  try {
    return JSON.stringify(value)
  } catch {
    return String(value)
  }
}

function DiffValue({ value, secondary = false }) {
  const text = showValue(value)
  if (!text) return <Text type="secondary">空</Text>
  return (
    <Tooltip title={text}>
      <Text type={secondary ? 'secondary' : undefined} className="diff-value">{text}</Text>
    </Tooltip>
  )
}

function rowsOf(diff, key) {
  return (diff?.[key] || []).map((item, index) => ({ ...item, key: `${key}-${index}` }))
}

export default function DiffView({ diff }) {
  if (!diff) return null
  const columns = [
    { title: '类型', dataIndex: 'kind', width: 110 },
    { title: '名称', dataIndex: 'name', render: (value) => <DiffValue value={value} /> },
    { title: '说明', dataIndex: 'reason', render: (value) => value || '-' },
    {
      title: '字段',
      dataIndex: 'fields',
      render: (fields) => (fields || []).map((field) => (
        <div key={field.field}>
          <Text code>{field.field}</Text>
          {' '}
          <DiffValue value={field.before} secondary />
          {' → '}
          <DiffValue value={field.after} />
        </div>
      )),
    },
  ]
  return (
    <div>
      {sections.map((section) => {
        const data = rowsOf(diff, section.key)
        if (!data.length) return null
        return (
          <div key={section.key} style={{ marginBottom: 16 }}>
            <Tag color={section.color}>{section.title} {data.length}</Tag>
            <Table size="small" pagination={false} columns={columns} dataSource={data} scroll={{ x: 720 }} />
          </div>
        )
      })}
      {(diff.upstream_overrides || []).length > 0 && (
        <div>
          <Tag color="orange">上游地址 {diff.upstream_overrides.length}</Tag>
          <Table
            size="small"
            pagination={false}
            rowKey={(row, index) => `up-${index}`}
            dataSource={diff.upstream_overrides}
            columns={[
              { title: '服务', dataIndex: 'name' },
              { title: '动作', dataIndex: 'action', width: 100 },
              { title: '说明', dataIndex: 'reason' },
              {
                title: 'host / port',
                dataIndex: 'fields',
                render: (fields) => (fields || []).map((field) => (
                  <div key={field.field}>{field.field}: {showValue(field.before)} → {showValue(field.after)}</div>
                )),
              },
            ]}
          />
        </div>
      )}
    </div>
  )
}
