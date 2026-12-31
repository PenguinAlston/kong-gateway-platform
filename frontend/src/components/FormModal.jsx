import { Modal } from 'antd'
import { focusFirstField } from '../utils/focusFields'

const SIZE_WIDTHS = { default: 640, wide: 880, table: 960 }

export default function FormModal({
  afterOpenChange,
  autoFocus = true,
  className,
  centered = true,
  size = 'default',
  width,
  styles,
  ...props
}) {
  return (
    <Modal
      centered={centered}
      width={width ?? SIZE_WIDTHS[size] ?? SIZE_WIDTHS.default}
      className={['form-modal', `form-modal--${size}`, className].filter(Boolean).join(' ')}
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
