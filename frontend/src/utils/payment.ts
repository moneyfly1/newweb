/**
 * 支付相关公共工具函数
 * 统一 isQrCodeUrl / isCodepayPayType / isCodepayPageUrl，消除 4 个页面的重复定义。
 */

/**
 * 判断支付 URL 是否应作为二维码展示（**兜底启发式**，只在后端没有返回
 * `payment_mode` 时才会影响分流结果）。
 *
 * 分流优先级见 resolvePaymentAction：
 *  - 显式 `payment_mode === 'qrcode'` → 二维码（不依赖本函数）；
 *  - 显式 `payment_mode === 'page'` / 码支付收银台地址 → 收银台；
 *  - 显式 `payment_mode === 'redirect'` → 跳转；
 *  - 都没有时，才用本函数判断「这个 URL 像二维码还是像跳转页」。
 *
 * 因此这里保留较宽的「任意 http(s) 且长度 <100 视为二维码」规则：
 * 部分码支付/易支付聚合网关在没有 payment_mode 时只返回一条短链二维码地址，
 * 收紧会把这些短链误判成跳转页。如需收紧，必须先确认后端所有支付渠道都会返回
 * payment_mode（复核矩阵见 review/25-fixes-table-migration.md）。
 */
export function isQrCodeUrl(url: string): boolean {
  if (!url) return false
  // 支付宝二维码
  if (url.includes('qr.alipay.com')) return true
  // 通用二维码链接（短链接）
  if (url.startsWith('https://qr.') && url.length < 200) return true
  // 码支付二维码（通常是短链接或包含特定关键词）
  if (url.includes('qrcode') || url.includes('qr_code')) return true
  // 微信支付二维码
  if (url.includes('wxpay') && url.startsWith('weixin://')) return true
  // 其他常见二维码模式：短链接（长度小于100）且以 http 开头
  if ((url.startsWith('http://') || url.startsWith('https://')) && url.length < 100) return true
  return false
}

/** 判断 pay_type 是否为码支付网关 */
export function isCodepayPayType(payType?: string): boolean {
  return !!payType && (payType === 'codepay' || payType.startsWith('codepay_'))
}

/** 判断支付 URL 是否为码支付的网页收银台页面 */
export function isCodepayPageUrl(url: string): boolean {
  if (!url) return false
  return url.includes('/submit.php') || url.includes('/xpay/epay/submit.php')
}

/**
 * 扫码支付提示文案：按实际支付方式给出对应的扫码 App。
 * 码支付-支付宝/支付宝直连 → 支付宝；码支付-微信/微信支付 → 微信；
 * 未知方式（如聚合码）→ 支付宝或微信。
 */
export function getScanPayTip(payType?: string): string {
  const t = (payType || '').toLowerCase()
  if (t.includes('wx') || t.includes('wechat') || t.includes('weixin')) {
    return '请使用微信扫描下方二维码完成支付'
  }
  if (t.includes('alipay')) {
    return '请使用支付宝扫描下方二维码完成支付'
  }
  return '请使用支付宝或微信扫描下方二维码完成支付'
}

/** 扫码支付方式名称（二维码弹窗里图标旁的文字） */
export function getScanPayLabel(payType?: string): string {
  const t = (payType || '').toLowerCase()
  if (t.includes('wx') || t.includes('wechat') || t.includes('weixin')) return '微信支付'
  if (t.includes('alipay')) return '支付宝'
  return '扫码支付'
}

/**
 * 手机端跳转支付：当前窗口直接打开支付地址。
 * 手机端不适合展示二维码，且 window.open 新窗口容易被浏览器/WebView 拦截，
 * 因此统一用当前窗口跳转（支付宝 H5/扫码页会自动拉起对应 App）。
 */
export function jumpToPay(url: string): void {
  if (!url) return
  window.location.href = url
}

/* ============================================================================
 * 支付方式元数据 / 文案（原 Shop、order/Index、recharge、subscription 各一份）
 * ==========================================================================*/

export interface PayMethodMeta {
  /** 后端 pay_type（balance 为前端虚拟项） */
  payType: string
  label: string
  /** 品牌色（CSS 色值或 CSS 变量） */
  brand: string
  /** CSS 绘制图标用的字符 */
  icon: string
  desc: string
}

/** 支付方式展示元数据：品牌色 + CSS 绘制图标字母 + 主文案（纯展示层） */
export const PAY_METHOD_META: PayMethodMeta[] = [
  { payType: 'balance', label: '余额支付', brand: 'var(--primary-color)', icon: '余', desc: '账户余额直接抵扣' },
  { payType: 'epay', label: '在线支付', brand: 'var(--primary-color)', icon: '付', desc: '在线支付' },
  { payType: 'alipay', label: '支付宝', brand: '#1677ff', icon: '支', desc: '扫码或跳转支付' },
  { payType: 'wxpay', label: '微信支付', brand: '#07c160', icon: '微', desc: '扫码或跳转支付' },
  { payType: 'qqpay', label: 'QQ 支付', brand: '#12b7f5', icon: 'Q', desc: '扫码或跳转支付' },
  { payType: 'stripe', label: 'Stripe', brand: '#635bff', icon: 'S', desc: '国际信用卡支付' },
  { payType: 'crypto', label: '加密货币 (USDT)', brand: '#f7931a', icon: '₮', desc: '链上转账' },
  { payType: 'codepay', label: '码支付', brand: '#7c3aed', icon: '码', desc: '扫码或跳转支付' },
  { payType: 'codepay_alipay', label: '码支付-支付宝', brand: '#7c3aed', icon: '码', desc: '扫码或跳转支付' },
  { payType: 'codepay_wxpay', label: '码支付-微信', brand: '#7c3aed', icon: '码', desc: '扫码或跳转支付' },
]

/** 取支付方式展示元数据；未知 pay_type 兜底成「原样文案 + 首字母图标」 */
export function getPayMethodMeta(payType: string): PayMethodMeta {
  const type = payType || ''
  return (
    PAY_METHOD_META.find(m => m.payType === type) || {
      payType: type,
      label: type || '在线支付',
      brand: 'var(--primary-color)',
      icon: (type[0] || '?').toUpperCase(),
      desc: '在线支付',
    }
  )
}

/* ============================================================================
 * 支付跳转分发：把「二维码 / 码支付收银台 / 页面跳转」的判定链收敛成纯函数
 * ==========================================================================*/

export type PaymentMode = 'qrcode' | 'page' | 'redirect'
export type PaymentAction = 'qrcode' | 'codepay' | 'redirect'

export interface ResolvePaymentActionInput {
  /** 后端返回的支付地址 */
  paymentUrl?: string
  /** 后端返回的跳转模式（显式字段优先） */
  paymentMode?: PaymentMode | string
  /** 后端返回的支付方式（保留字段，便于后续按渠道细分） */
  payType?: string
  /** 当前选中的支付方式是否码支付网关（码支付需要弹收银台/二维码） */
  forceCodepayPopup?: boolean
}

/**
 * 统一 4 个支付页的分流判定（纯函数，便于单测）：
 *  1) 码支付 + 二维码 → 展示二维码；
 *  2) 码支付 / page 模式 / 码支付收银台地址 → 弹收银台；
 *  3) 显式 redirect → 当前/新窗口跳转；
 *  4) qrcode 模式或地址像二维码 → 展示二维码；
 *  5) 其余 → 跳转。
 *
 * 注意顺序：显式 `payment_mode` 优先于 URL 启发式（旧 Shop 实现把 qrcode 判断放在
 * redirect 之前，同一份数据在 Shop 与订单页会走不同分支，这里统一为显式字段优先）。
 */
export function resolvePaymentAction(input: ResolvePaymentActionInput): PaymentAction {
  const { paymentUrl = '', paymentMode, forceCodepayPopup = false } = input
  if (forceCodepayPopup && (paymentMode === 'qrcode' || isQrCodeUrl(paymentUrl))) return 'qrcode'
  if (forceCodepayPopup || paymentMode === 'page' || isCodepayPageUrl(paymentUrl)) return 'codepay'
  if (paymentMode === 'redirect') return 'redirect'
  if (paymentMode === 'qrcode' || isQrCodeUrl(paymentUrl)) return 'qrcode'
  return 'redirect'
}
