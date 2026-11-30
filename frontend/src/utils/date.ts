// 统一日期时间格式化工具（收敛 18 个视图的本地实现）
// 空值统一返回 '-'

export function formatDate(d?: string | number | Date | null): string {
  if (!d) return '-'
  const date = new Date(d)
  if (isNaN(date.getTime())) return '-'
  return date.toLocaleDateString('zh-CN')
}

export interface FormatDateTimeOptions {
  /** 是否显示秒（后台列表需要秒级时间，用户端默认到分钟） */
  seconds?: boolean
}

const dateTimeSecondsFormatter = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false,
})

/**
 * 统一日期时间格式化（全站唯一实现；utils/format.ts 的 formatDateTime 只是
 * 「带秒」的薄封装）。默认输出到分钟，eg. "2026/11/30 00:04"；seconds=true 输出
 * "2026/11/30 00:04:42"（与旧 utils/format.ts 的输出保持一致）。
 */
export function formatDateTime(d?: string | number | Date | null, options: FormatDateTimeOptions = {}): string {
  if (!d) return '-'
  const date = new Date(d)
  if (isNaN(date.getTime())) return '-'
  if (options.seconds) return dateTimeSecondsFormatter.format(date)
  return date.toLocaleDateString('zh-CN') + ' ' + date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
}

export function formatFullDateTime(d?: string | number | Date | null): string {
  if (!d) return '-'
  const date = new Date(d)
  if (isNaN(date.getTime())) return '-'
  return date.toLocaleString('zh-CN')
}

// 紧凑型（省略年份）：用于卡片、动态列表等窄栏位
export function formatCompactDateTime(d?: string | number | Date | null): string {
  if (!d) return '-'
  const date = new Date(d)
  if (isNaN(date.getTime())) return '-'
  return date.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}
