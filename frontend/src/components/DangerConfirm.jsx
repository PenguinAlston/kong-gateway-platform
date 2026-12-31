import { useEffect, useState } from 'react'
import { Input, Modal, Typography } from 'antd'

const { Paragraph } = Typography

export default function DangerConfirm({
  open,
  title,
  description,
  environment,
  confirmName,
  okText,
  confirmLoading,
  onCancel,
  onConfirm,
  children,
}) {
  const [typed, setTyped] = useState('')
  const prod = environment === 'prod'
  useEffect(() => {
    if (!open) setTyped('')
  }, [open])

  return (
    <Modal
      className="console-modal danger-confirm"
      centered
      open={open}
      title={title}
      okText={okText || '确认'}
      okButtonProps={{ danger: true, disabled: prod && typed !== confirmName }}
      confirmLoading={confirmLoading}
      onOk={onConfirm}
      onCancel={onCancel}
      destroyOnClose
    >
      <Paragraph>{description}</Paragraph>
      {children}
      {prod && (
        <div style={{ marginTop: 12 }}>
          <div style={{ marginBottom: 8 }}>生产环境操作需要输入 <Typography.Text code>{confirmName}</Typography.Text></div>
          <Input
            value={typed}
            onChange={(event) => setTyped(event.target.value)}
            placeholder={confirmName}
            aria-label={`输入 ${confirmName} 以确认生产环境操作`}
            autoComplete="off"
          />
        </div>
      )}
    </Modal>
  )
}
