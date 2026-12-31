import { useEffect, useMemo, useState } from 'react'
import { Alert, Button, Collapse, Drawer, Empty, Input, List, Space, Tabs, Tag, Typography, message } from 'antd'
import { assistant, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import CopyButton from './CopyButton'
import { EnvTag } from './StatusTag'
import { assistantPreviewText, assistantTargetLabel, assistantToolLabel } from '../utils/assistantLabels'

const { Paragraph, Text } = Typography

export default function AssistantDrawer({ open, onClose }) {
  const { environment, canWrite, tenantID, tenantOptions, role } = useConsole()
  const [configured, setConfigured] = useState(true)
  const [conversationID, setConversationID] = useState('')
  const [messages, setMessages] = useState([])
  const [pending, setPending] = useState([])
  const [memories, setMemories] = useState([])
  const [draft, setDraft] = useState('')
  const [memoryDraft, setMemoryDraft] = useState('')
  const [busy, setBusy] = useState(false)
  const [secretOnce, setSecretOnce] = useState('')

  const visibleMessages = useMemo(
    () => (messages || []).filter((item) => item.role === 'user' || item.role === 'assistant'),
    [messages],
  )
  const tenantLabel = tenantOptions.find((item) => item.id === tenantID)?.name || tenantID || '未选择租户'

  const loadStatus = async () => {
    try {
      const data = await assistant.status()
      setConfigured(Boolean(data?.configured))
    } catch {
      setConfigured(false)
    }
  }

  const loadMemories = async () => {
    try {
      setMemories(await assistant.memories() || [])
    } catch {
      setMemories([])
    }
  }

  useEffect(() => {
    if (!open) return
    loadStatus()
    loadMemories()
  }, [open, tenantID, environment])

  const applyChat = (data) => {
    setConversationID(data?.conversation?.id || '')
    setMessages(data?.messages || [])
    setPending(data?.pending || [])
  }

  const send = async () => {
    const text = draft.trim()
    if (!text || busy) return
    setBusy(true)
    setSecretOnce('')
    try {
      const data = await assistant.chat({
        conversation_id: conversationID || undefined,
        message: text,
        environment,
        path: window.location.pathname,
      })
      applyChat(data)
      setDraft('')
      await loadMemories()
    } catch (err) {
      message.error(errorMessage(err, '助手请求失败'))
    } finally {
      setBusy(false)
    }
  }

  const confirmAction = async (id) => {
    setBusy(true)
    try {
      const data = await assistant.confirm(id, { environment })
      setPending(data?.pending || [])
      if (data?.message) setMessages((rows) => [...rows, data.message])
      if (data?.secret_once) setSecretOnce(data.secret_once)
      message.success('已执行确认的变更')
    } catch (err) {
      message.error(errorMessage(err, '执行失败'))
      if (conversationID) {
        try {
          const latest = await assistant.conversation(conversationID)
          setPending(latest?.pending || [])
          setMessages(latest?.messages || [])
        } catch {
          setPending((rows) => rows.filter((item) => item.id !== id))
        }
      }
    } finally {
      setBusy(false)
    }
  }

  const rejectAction = async (id) => {
    setBusy(true)
    try {
      const data = await assistant.reject(id)
      setPending(data?.pending || [])
      if (data?.message) setMessages((rows) => [...rows, data.message])
    } catch (err) {
      message.error(errorMessage(err, '取消失败'))
    } finally {
      setBusy(false)
    }
  }

  const saveMemory = async () => {
    const text = memoryDraft.trim()
    if (!text) return
    try {
      await assistant.remember({ content: text, kind: 'preference' })
      setMemoryDraft('')
      await loadMemories()
    } catch (err) {
      message.error(errorMessage(err, '保存记忆失败'))
    }
  }

  return (
    <Drawer
      title="配置助手"
      open={open}
      onClose={onClose}
      width={440}
      destroyOnClose={false}
      className="console-drawer assistant-drawer"
    >
      <Space direction="vertical" size={12} style={{ width: '100%' }}>
        <Text type="secondary">
          当前环境 {environment}
          {tenantID ? '' : ' · 请先选择租户'}
          {role === 'tenant_user' ? ' · 只读账号只能查询' : ''}
        </Text>
        {!configured && (
          <Alert
            type="warning"
            showIcon
            message="尚未配置模型"
            description="在后端设置 LLM_API_KEY、LLM_BASE_URL 和 LLM_MODEL 后即可对话。支持 OpenAI 兼容接口。"
          />
        )}
        {!tenantID && (
          <Alert type="info" showIcon message="请先在顶栏选择租户。助手只查询和修改当前租户的配置。" />
        )}
        {tenantID && !canWrite && (
          <Alert type="info" showIcon message="当前会话只能查询当前租户的配置。写操作需要租户管理员。" />
        )}
        {secretOnce && (
          <Alert
            type="success"
            showIcon
            message="密钥只显示一次"
            description={<Paragraph copyable style={{ marginBottom: 0 }}>{secretOnce}</Paragraph>}
          />
        )}
        <Tabs
          items={[
            {
              key: 'chat',
              label: '对话',
              children: (
                <div className="assistant-chat">
                  <div className="assistant-messages">
                    {visibleMessages.length === 0 ? (
                      <Empty description="可以问：现在有哪些 API？帮我接入一个 MCP 接口。" />
                    ) : visibleMessages.map((item) => (
                      <div key={item.id} className={`assistant-bubble assistant-bubble-${item.role}`}>
                        <Text strong>{item.role === 'user' ? '我' : '助手'}</Text>
                        <Paragraph style={{ marginBottom: 0, whiteSpace: 'pre-wrap' }}>{item.content}</Paragraph>
                      </div>
                    ))}
                  </div>
                  {pending.map((item) => {
                    const previewText = assistantPreviewText(item)
                    const target = assistantTargetLabel(item)
                    return (
                      <div key={item.id} className="assistant-approval-card">
                        <div className="assistant-approval-head">
                          <Text strong>{assistantToolLabel(item.tool_name)}</Text>
                          <Tag color="gold">待确认</Tag>
                        </div>
                        <div className="assistant-approval-meta">
                          <span>租户 {tenantLabel}</span>
                          <EnvTag value={item.environment || environment} />
                        </div>
                        {target ? <div className="assistant-approval-target">目标：<code>{target}</code></div> : null}
                        <Collapse
                          ghost
                          items={[{
                            key: 'raw',
                            label: '原始 JSON',
                            extra: (
                              <span onClick={(event) => event.stopPropagation()}>
                                <CopyButton text={previewText} size="small">复制</CopyButton>
                              </span>
                            ),
                            children: <pre className="assistant-preview">{previewText}</pre>,
                          }]}
                        />
                        <Space>
                          <Button type="primary" disabled={!canWrite || busy} onClick={() => confirmAction(item.id)}>确认执行</Button>
                          <Button disabled={busy} onClick={() => rejectAction(item.id)}>取消</Button>
                        </Space>
                      </div>
                    )
                  })}
                  <Input.TextArea
                    value={draft}
                    onChange={(event) => setDraft(event.target.value)}
                    placeholder="描述要查看或修改的配置"
                    autoSize={{ minRows: 3, maxRows: 6 }}
                    onPressEnter={(event) => {
                      if (!event.shiftKey) {
                        event.preventDefault()
                        send()
                      }
                    }}
                  />
                  <Button type="primary" block loading={busy} onClick={send} disabled={!configured}>
                    发送
                  </Button>
                </div>
              ),
            },
            {
              key: 'memory',
              label: '记忆',
              children: (
                <Space direction="vertical" style={{ width: '100%' }}>
                  <Text type="secondary">记忆按当前用户和租户保存，不能写入密钥。</Text>
                  <Input.TextArea
                    value={memoryDraft}
                    onChange={(event) => setMemoryDraft(event.target.value)}
                    placeholder="例如：对外路径统一用 /api/v1 前缀"
                    autoSize={{ minRows: 2, maxRows: 4 }}
                  />
                  <Button onClick={saveMemory}>保存记忆</Button>
                  <List
                    dataSource={memories}
                    locale={{ emptyText: '还没有记忆' }}
                    renderItem={(item) => (
                      <List.Item
                        actions={[
                          <Button key="forget" type="link" onClick={async () => {
                            await assistant.forget(item.id)
                            await loadMemories()
                          }}>删除</Button>,
                        ]}
                      >
                        <List.Item.Meta title={<Tag>{item.kind}</Tag>} description={item.content} />
                      </List.Item>
                    )}
                  />
                </Space>
              ),
            },
          ]}
        />
      </Space>
    </Drawer>
  )
}
