import type { RiskLevel } from './types'

const LEVEL_ORDER: Record<RiskLevel, number> = { low: 0, medium: 1, high: 2 }

/** Mức rủi ro có nằm trong khẩu vị rủi ro của người dùng không (thấp chỉ nhận thấp, cao nhận mọi mức). */
export function fitsRiskAppetite(level: RiskLevel, appetite: RiskLevel) {
  return LEVEL_ORDER[level] <= LEVEL_ORDER[appetite]
}
