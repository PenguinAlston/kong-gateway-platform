import MotionSwitch from './MotionSwitch'

/**
 * Adaptive form grid. Columns follow container width via CSS container
 * queries (narrow 1 / regular 2 / wide 3); `columns` pins an explicit
 * count. Wrap a field in <FormSpan> to make it take the full row.
 */
export default function FormGrid({ children, columns, className }) {
  const cols = columns ? ` form-grid--cols-${columns}` : ''
  return <div className={`form-grid${cols}${className ? ` ${className}` : ''}`}>{children}</div>
}

export function FormSpan({ children, className }) {
  return <div className={`form-span${className ? ` ${className}` : ''}`}>{children}</div>
}

export function FormSection({ title, description, children }) {
  return (
    <section className="form-section">
      <div className="form-section-head">
        <h5 className="form-section-title">{title}</h5>
        {description ? <p className="form-section-description">{description}</p> : null}
      </div>
      {children}
    </section>
  )
}

/**
 * Switch row: label/description on the left, switch on the right.
 * Clicking anywhere on the row toggles (unless disabled).
 */
export function SwitchRow({ label, description, checked, onChange, disabled, loading }) {
  return (
    <div
      className={`switch-row${disabled ? ' switch-row--disabled' : ''}`}
      onClick={(event) => {
        if (disabled || loading) return
        if (event.target.closest('.ant-switch')) return
        onChange?.(!checked)
      }}
    >
      <div className="switch-row-text">
        <span className="switch-row-label">{label}</span>
        {description ? <span className="switch-row-description">{description}</span> : null}
      </div>
      <MotionSwitch checked={checked} onChange={onChange} disabled={disabled} loading={loading} />
    </div>
  )
}
