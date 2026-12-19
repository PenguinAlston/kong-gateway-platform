import { useState } from 'react'
import { Button, message } from 'antd'
import { CheckOutlined, CopyOutlined } from '@ant-design/icons'

export default function CopyButton({ text, children = '复制', ...props }) {
  const [copied, setCopied] = useState(false)

  const onCopy = async () => {
    try {
      await navigator.clipboard.writeText(text || '')
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1600)
    } catch {
      message.error('复制失败')
    }
  }

  return (
    <Button
      icon={copied ? <CheckOutlined /> : <CopyOutlined />}
      onClick={onCopy}
      aria-label={copied ? '已复制' : '复制到剪贴板'}
      {...props}
    >
      {copied ? '已复制' : children}
    </Button>
  )
}
