/**
 * 订阅地址工具（原 dashboard 与 subscription 两个页面各写一份，行为已略有分叉）。
 *
 * 统一后的口径：
 *  · maskSubscriptionUrl：隐藏态只暴露首 20 / 尾 6 字符；
 *  · buildTypedSubscriptionUrl：给订阅地址补 `type=xxx`（shadowrocket/v2ray/hiddify 直接原样）；
 *  · applyExcludedProtocols：给订阅地址补/删 `exclude=vmess,vless,...`，并兼容后端
 *    已带 `exclude` 参数或 URL 非法（catch 分支）的情况；
 *  · buildSubscriptionUrl：先取后端字段（如 token_clash_url），缺省回退
 *    `type` 参数拼 URL，再叠加协议排除——dashboard 与订阅页共用的组合逻辑。
 */

/** 隐藏态展示：保留首 20 字符与尾 6 字符（太短的地址整体打码） */
export function maskSubscriptionUrl(url: string): string {
  if (!url || url.length < 20) return '••••••••'
  return url.substring(0, 20) + '••••••••' + url.substring(url.length - 6)
}

/** 给订阅地址补 `type` 参数；shadowrocket / v2ray / hiddify 使用通用地址，不拼参数 */
export function buildTypedSubscriptionUrl(base: string, type: string): string {
  if (!base || !type) return base || ''
  if (['shadowrocket', 'v2ray', 'hiddify'].includes(type)) return base
  try {
    const url = new URL(base, window.location.origin)
    url.searchParams.set('type', type)
    return url.toString()
  } catch {
    const separator = base.includes('?') ? '&' : '?'
    return `${base}${separator}type=${encodeURIComponent(type)}`
  }
}

/**
 * 叠加「协议排除」参数。
 * 正常 URL 用 URL API 增删参数；非法 URL 走字符串拼接，并在无排除项时用正则清掉
 * 残留的 `exclude=` 片段（这是 subscription 页原来比 dashboard 更健壮的分支，统一保留）。
 */
export function applyExcludedProtocols(rawUrl: string, excluded: string[]): string {
  if (!rawUrl) return ''
  const exclude = (excluded || []).join(',')
  try {
    const url = new URL(rawUrl, window.location.origin)
    if (exclude) url.searchParams.set('exclude', exclude)
    else url.searchParams.delete('exclude')
    return url.toString()
  } catch {
    if (!exclude) return rawUrl.replace(/([?&])exclude=[^&]*&?/, '$1').replace(/[?&]$/, '')
    const separator = rawUrl.includes('?') ? '&' : '?'
    return `${rawUrl}${separator}exclude=${encodeURIComponent(exclude)}`
  }
}

/**
 * 组合：优先取订阅对象上的字段（如 token_clash_url），没有则用 token_url/token_clash_url
 * + type 拼一个，再叠加协议排除。dashboard 的 getSubscriptionUrl 与订阅页的
 * getFormatUrl/通用/Clash 地址都走这一个实现。
 */
export function buildSubscriptionUrl(
  subscription: Record<string, any> | null | undefined,
  key: string,
  type: string,
  excluded: string[],
): string {
  const s = subscription || {}
  const raw = s[key] || buildTypedSubscriptionUrl(s.token_url || s.token_clash_url || '', type)
  return applyExcludedProtocols(raw, excluded)
}
