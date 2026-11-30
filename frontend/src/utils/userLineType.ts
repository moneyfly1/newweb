/**
 * 用户「线路类型」统一映射（admin/users 与 admin/subscriptions 共用）。
 *
 * 背景：两页此前各写了一份完全相同的
 *   getCustomNodeCount / isDedicatedUser / getEffectiveLineType / getLineTypeTag
 * 以及线路类型下拉选项；一处改了另一处容易漂移。这里收敛为纯函数 + 常量，
 * 文案（普通线路 / 仅专线 / 专线+普通）与 n-tag 颜色（default / warning / success）逐字保持不变。
 */
export type UserLineType = 'normal' | 'dedicated_only' | 'mixed'

export interface UserLineTypeOption {
  label: string
  key: UserLineType
}

/** 线路类型下拉选项（顺序与原实现一致） */
export const LINE_TYPE_OPTIONS: UserLineTypeOption[] = [
  { label: '普通线路', key: 'normal' },
  { label: '仅专线', key: 'dedicated_only' },
  { label: '专线+普通', key: 'mixed' },
]

const LINE_TYPE_VALUES: readonly string[] = ['normal', 'dedicated_only', 'mixed']

export interface UserLineTypeTag {
  text: string
  type: 'default' | 'warning' | 'success'
}

type LineTypeRow = Record<string, any> | null | undefined

/** 用户自建/专用节点数量（兼容后端历史字段名） */
export function getCustomNodeCount(row: LineTypeRow): number {
  return Number(row?.custom_node_count || row?.custom_nodes_count || row?.dedicated_node_count || 0)
}

/** 是否专线用户（显式标记或拥有自建节点） */
export function isDedicatedUser(row: LineTypeRow): boolean {
  return Boolean(row?.has_custom_nodes) || getCustomNodeCount(row) > 0
}

/**
 * 取「生效的线路类型」：
 * 1. line_type / special_node_subscription_type 是合法枚举时直接用；
 * 2. 兼容旧的 dedicated_only 布尔 / 自建节点用户 → dedicated_only / mixed；
 * 3. 其余按 normal。
 */
export function getEffectiveLineType(row: LineTypeRow): UserLineType {
  const lineType = row?.line_type
  if (LINE_TYPE_VALUES.includes(lineType)) return lineType as UserLineType
  const specialType = row?.special_node_subscription_type
  if (LINE_TYPE_VALUES.includes(specialType)) return specialType as UserLineType
  if (row?.dedicated_only) return 'dedicated_only'
  if (isDedicatedUser(row)) return 'mixed'
  return 'normal'
}

/** 线路类型展示标签：文案与 n-tag type 与原两页实现逐字一致 */
export function getLineTypeTag(row: LineTypeRow): UserLineTypeTag {
  const lineType = getEffectiveLineType(row)
  if (lineType === 'dedicated_only') return { text: '仅专线', type: 'warning' }
  if (lineType === 'mixed') return { text: '专线+普通', type: 'success' }
  return { text: '普通线路', type: 'default' }
}
