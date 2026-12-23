export function saveHint(environment, liveSync) {
  if (liveSync === false) {
    return '保存只写入期望配置，需到发布中心校验并 Deploy 后才会作用到 Kong。'
  }
  if (environment === 'dev') {
    return '开发环境快速应用：保存后立即同步到 Kong。'
  }
  return '保存后立即同步到 Kong。'
}

export function deleteHint(liveSync, liveText, draftText) {
  if (liveSync === false) {
    return draftText || '删除只更新期望配置，需 Deploy 后才会从 Kong 移除。'
  }
  return liveText
}
