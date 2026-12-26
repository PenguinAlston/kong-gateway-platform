export function saveHint(environment, liveSync) {
  if (liveSync === false) {
    return '保存只写入期望配置，需到发布中心发布后才会生效。'
  }
  if (environment === 'dev') {
    return '保存后立即生效。'
  }
  return '保存后立即生效。'
}

export function deleteHint(liveSync, liveText, draftText) {
  if (liveSync === false) {
    return draftText || '删除只更新期望配置，需发布后才会生效。'
  }
  return liveText
}
