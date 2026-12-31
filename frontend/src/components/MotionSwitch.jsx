import { Switch } from 'antd'
import { motion, useReducedMotion } from 'motion/react'
import { motionTransition } from '../styles/motion'

/**
 * Shared switch with restrained micro-motion: pressed feedback on the
 * wrapper, handle/background transitions handled in console.css with the
 * unified 180ms ease-out token. All Ant Design Switch props pass through,
 * so Form.Item valuePropName="checked" keeps working unchanged.
 */
export default function MotionSwitch({ className, ...props }) {
  const reduceMotion = useReducedMotion()
  return (
    <motion.span
      className="motion-switch-wrap"
      whileTap={reduceMotion || props.disabled ? undefined : { scale: 0.96 }}
      transition={motionTransition}
    >
      <Switch className={['motion-switch', className].filter(Boolean).join(' ')} {...props} />
    </motion.span>
  )
}
