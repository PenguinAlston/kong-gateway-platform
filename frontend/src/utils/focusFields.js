export function focusFirstField(selector) {
  window.requestAnimationFrame(() => {
    const root = document.querySelector(`${selector} .ant-modal-body`)
      || document.querySelector(`${selector} .ant-drawer-body`)
      || document.querySelector(selector)
    if (!root) return
    const field = root.querySelector('input:not([type="hidden"]):not([disabled]), textarea:not([disabled])')
    if (field && typeof field.focus === 'function') field.focus()
  })
}
