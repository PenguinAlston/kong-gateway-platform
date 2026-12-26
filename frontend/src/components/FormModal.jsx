import { Modal } from 'antd'
import { focusFirstField } from '../utils/focusFields'

export default function FormModal({
  afterOpenChange,
  autoFocus = true,
  className,
  centered = true,
  styles,
  ...props
}) {
  return (
    <Modal
      centered={centered}
      className={['form-modal', className].filter(Boolean).join(' ')}
      styles={{
        ...styles,
        body: {
          maxHeight: 'min(68vh, 640px)',
          overflowY: 'auto',
          ...(styles?.body || {}),
        },
      }}
      afterOpenChange={(open) => {
        if (open && autoFocus) focusFirstField('.form-modal')
        afterOpenChange?.(open)
      }}
      {...props}
    />
  )
}
