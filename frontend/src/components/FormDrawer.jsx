import { Button, Drawer, Space } from 'antd'
import { focusFirstField } from '../utils/focusFields'

export default function FormDrawer({
  open,
  title,
  onClose,
  onSubmit,
  confirmLoading,
  okText = '保存',
  cancelText = '取消',
  width = 560,
  footer,
  extraFooter,
  children,
  autoFocus = true,
  maskClosable = true,
  destroyOnClose = true,
  className,
  ...rest
}) {
  return (
    <Drawer
      className={['form-drawer', className].filter(Boolean).join(' ')}
      title={title}
      open={open}
      onClose={onClose}
      width={width}
      destroyOnClose={destroyOnClose}
      maskClosable={maskClosable && !confirmLoading}
      afterOpenChange={(next) => {
        if (next && autoFocus) focusFirstField('.form-drawer')
      }}
      footer={footer === undefined ? (
        <div className="form-drawer-footer">
          <Space>
            {extraFooter}
            <Button onClick={onClose}>{cancelText}</Button>
            {onSubmit ? (
              <Button type="primary" loading={confirmLoading} onClick={onSubmit}>
                {okText}
              </Button>
            ) : null}
          </Space>
        </div>
      ) : footer}
      {...rest}
    >
      {children}
    </Drawer>
  )
}
