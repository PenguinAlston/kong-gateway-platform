import { Button, Empty } from 'antd'

export default function EmptyState({
  filtered = false,
  description,
  onReset,
  onCreate,
  createLabel = '立即创建',
}) {
  if (filtered) {
    return (
      <Empty description={description || '没有符合当前筛选的结果'}>
        {onReset && <Button onClick={onReset}>清除筛选</Button>}
      </Empty>
    )
  }

  return (
    <Empty description={description || '暂无数据'}>
      {onCreate && (
        <Button type="primary" onClick={onCreate}>
          {createLabel}
        </Button>
      )}
    </Empty>
  )
}
