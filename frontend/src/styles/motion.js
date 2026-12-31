// Unified motion tokens (150-220ms ease-out, per docs/frontend-ui-guidelines.md §6).
export const MOTION_DURATION_MS = 180
export const MOTION_EASE = [0.16, 1, 0.3, 1]
export const MOTION_EASE_CSS = 'cubic-bezier(0.16, 1, 0.3, 1)'
export const motionTransition = { duration: MOTION_DURATION_MS / 1000, ease: MOTION_EASE }
