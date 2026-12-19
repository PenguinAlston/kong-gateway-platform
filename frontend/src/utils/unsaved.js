import { Modal } from 'antd'

export function confirmDiscard(form, onDiscard) {
  if (!form?.isFieldsTouched?.()) {
    onDiscard()
    return
  }
  Modal.confirm({
    title: '放弃未保存的修改？',
    content: '当前表单有未保存内容，关闭后将丢失。',
    okText: '放弃修改',
    cancelText: '继续编辑',
    onOk: onDiscard,
  })
}
