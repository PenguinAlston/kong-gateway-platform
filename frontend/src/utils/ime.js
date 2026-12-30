export function isImeComposing(event) {
  if (!event) return false
  return Boolean(
    event.isComposing
    || event.nativeEvent?.isComposing
    || event.keyCode === 229
    || event.nativeEvent?.keyCode === 229
    || event.which === 229,
  )
}
