export default function TableRowActions({ children }) {
  return <div className="table-row-actions">{children}</div>
}

export const ACTIONS_COLUMN = {
  title: '操作',
  key: 'actions',
  fixed: 'right',
}
