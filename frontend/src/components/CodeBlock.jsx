import CopyButton from './CopyButton'

export default function CodeBlock({ text, copyLabel = '复制', className = '' }) {
  const value = text == null ? '' : String(text)
  return (
    <div className={`code-block-wrap ${className}`.trim()}>
      <pre className="code-block">{value}</pre>
      {value ? <CopyButton text={value}>{copyLabel}</CopyButton> : null}
    </div>
  )
}
