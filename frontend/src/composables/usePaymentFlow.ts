import { computed, ref } from 'vue'
import { useMessage } from 'naive-ui'
import { useAppStore } from '@/stores/app'
import { jumpToPay, resolvePaymentAction, type PaymentMode } from '@/utils/payment'
import { safeRedirect } from '@/utils/security'

/**
 * usePaymentFlow —— 支付发起后的「展示/跳转」统一入口（原 4 个支付页各写一份）。
 *
 * 它只负责「支付方式展示层」：
 *  · 持有二维码 / 码支付收银台 / 加密货币三个抽屉的展示状态与内容；
 *  · dispatch 按 utils/payment.ts#resolvePaymentAction 的判定结果分流：
 *    手机端 → 直接当前窗口 jumpToPay；桌面端 → 二维码抽屉 / 收银台抽屉 / safeRedirect；
 *  · 打开抽屉/跳转前调用调用方传入的 startPolling（各页轮询目标不同，用闭包传入）。
 *
 * createPayment / createRechargePayment / createUpgradeOrder 等业务请求仍留在页面，
 * 页面拿到响应后把 payment_url / crypto_info 交给这里处理即可。
 */
export interface CryptoPayInfo {
  wallet_address: string
  network: string
  currency: string
  amount_usdt: string
}

export interface PaymentDispatchOptions {
  paymentMode?: PaymentMode | string
  /** 当前选中的支付方式是否码支付网关（决定是否弹收银台/二维码） */
  forceCodepayPopup?: boolean
  payType?: string
}

export function usePaymentFlow() {
  const appStore = useAppStore()
  const message = useMessage()
  const isMobile = computed(() => appStore.isMobile)

  const showQr = ref(false)
  const qrUrl = ref('')
  const qrPayType = ref('')
  const showCodepay = ref(false)
  const codepayUrl = ref('')
  const showCrypto = ref(false)
  const cryptoInfo = ref<CryptoPayInfo | null>(null)

  function openQr(payUrl: string, payType: string | undefined, startPolling: () => void) {
    if (payType) qrPayType.value = payType
    qrUrl.value = payUrl
    showQr.value = true
    startPolling()
  }

  function openCodepay(payUrl: string, startPolling: () => void) {
    codepayUrl.value = payUrl
    showCodepay.value = true
    startPolling()
  }

  function openCrypto(info: CryptoPayInfo | null | undefined, startPolling: () => void) {
    if (!info) return
    cryptoInfo.value = info
    showCrypto.value = true
    startPolling()
  }

  /**
   * 按后端返回的 payment_url / payment_mode / pay_type 分流。
   * @param redirectFallback 非白名单支付域名的新窗口打开兜底（默认实现会提示用户）
   */
  function dispatch(
    payUrl: string,
    options: PaymentDispatchOptions,
    startPolling: () => void,
    redirectFallback?: (url: string) => void,
  ): boolean {
    if (!payUrl) return false
    if (options.payType) qrPayType.value = options.payType
    const action = resolvePaymentAction({
      paymentUrl: payUrl,
      paymentMode: options.paymentMode,
      payType: options.payType,
      forceCodepayPopup: options.forceCodepayPopup,
    })
    // 手机端不展示二维码/收银台：先挂轮询再当前窗口跳转（从支付 App 切回时状态能自动刷新）
    if (isMobile.value) {
      startPolling()
      jumpToPay(payUrl)
      return true
    }
    if (action === 'qrcode') {
      openQr(payUrl, options.payType, startPolling)
      return true
    }
    if (action === 'codepay') {
      openCodepay(payUrl, startPolling)
      return true
    }
    safeRedirect(payUrl, redirectFallback
      ? () => redirectFallback(payUrl)
      : () => {
        window.open(payUrl, '_blank', 'noopener')
        message.info('正在新窗口打开支付页面，请完成支付')
      })
    return true
  }

  return {
    isMobile,
    showQr,
    qrUrl,
    qrPayType,
    showCodepay,
    codepayUrl,
    showCrypto,
    cryptoInfo,
    openQr,
    openCodepay,
    openCrypto,
    dispatch,
  }
}
