<template>
  <div class="shop-container">
    <!-- 手机端吸顶工具条：标题 + 余额常驻，不随套餐列表滚走（手机端为 fixed，桌面端是普通标题块） -->
    <div class="header app-sticky-toolbar">
      <h1 class="title">套餐商城</h1>
      <p class="subtitle">选择适合您的订阅套餐</p>
      <div v-if="userBalance !== null" class="balance-info">
        <span>账户余额：</span>
        <span class="balance-amount">{{ formatCurrency(userBalance) }}</span>
      </div>
    </div>

    <n-space vertical :size="24">
      <n-spin :show="loading">
        <div class="packages-grid">
          <div v-for="pkg in packages" :key="pkg.id">
            <div
              class="package-card"
              :class="{ featured: pkg.is_featured }"
              @click="handleBuy(pkg)"
            >
              <div v-if="pkg.is_featured" class="badge">推荐</div>

              <div class="pkg-head">
                <h3 class="pkg-name">{{ pkg.name }}</h3>
                <div class="pkg-price">
                  <span class="currency">¥</span>
                  <span class="price">{{ formatAmount(pkg.price) }}</span>
                </div>
              </div>

              <div class="pkg-body">
                <n-space vertical :size="12">
                  <div class="feature-item">
                    <n-icon :component="TimeOutline" :size="18" />
                    <span>有效期：{{ pkg.duration_days }} 天</span>
                  </div>
                  <div class="feature-item">
                    <n-icon :component="PhonePortraitOutline" :size="18" />
                    <span>设备数：{{ pkg.device_limit }} 台</span>
                  </div>
                  <div v-if="parseFeatures(pkg.features).length" class="features-list">
                    <div v-for="(f, i) in parseFeatures(pkg.features)" :key="i" class="feature-item feature-extra">
                      <n-icon :component="CheckmarkCircleOutline" :size="16" />
                      <span>{{ f }}</span>
                    </div>
                  </div>
                  <div v-if="pkg.description" class="description">{{ pkg.description }}</div>
                </n-space>
              </div>

              <div class="pkg-foot">
                <n-button type="primary" size="large" block strong>立即购买</n-button>
              </div>
            </div>
          </div>

          <!-- Custom Package as a grid item -->
          <div v-if="customEnabled" class="custom-package-card-wrap">
            <div class="package-card custom-card">
              <div class="pkg-head pkg-head--custom">
                <h3 class="pkg-name custom-name">自定义套餐</h3>
                <p class="custom-card-desc">自由选择设备数量和时长</p>
              </div>
              <div class="pkg-body">
                <div class="custom-inline-form">
                  <div class="custom-inline-row">
                    <span class="custom-inline-label">设备</span>
                    <n-input-number v-model:value="customDevices" :min="customMinDevices" :max="customMaxDevices" size="small" style="width: 100%" />
                  </div>
                  <div class="custom-inline-row">
                    <span class="custom-inline-label">时长</span>
                    <n-select v-model:value="customMonths" :options="customMonthOptions" size="small" style="width: 100%" />
                  </div>
                  <div v-if="customDiscountPercent > 0" class="custom-inline-discount">
                    省 {{ customDiscountPercent }}%
                  </div>
                </div>
                <div class="custom-inline-price">
                  <span class="currency">¥</span>
                  <span class="price">{{ formatAmount(customFinalPrice) }}</span>
                </div>
              </div>
              <div class="pkg-foot">
                <n-button type="primary" size="large" block strong @click.stop="handleCustomBuy">
                  立即购买
                </n-button>
              </div>
            </div>
          </div>
        </div>
      </n-spin>

      <!-- 购买须知：信任合规说明（一次性展示） -->
      <n-alert type="info" :bordered="false" class="trust-block">
        <div class="trust-title">购买须知</div>
        <div class="trust-text">支付即代表同意《服务条款》与《隐私政策》。</div>
        <div class="trust-text" v-if="supportContactText">{{ supportContactText }}</div>
        <n-space :size="12" wrap class="trust-links">
          <n-button text type="primary" size="small" @click="router.push('/terms')">《服务条款》</n-button>
          <n-button text type="primary" size="small" @click="router.push('/privacy')">《隐私政策》</n-button>
          <n-button text type="primary" size="small" @click="router.push('/help')">联系客服</n-button>
        </n-space>
      </n-alert>
    </n-space>

    <!-- Purchase Drawer -->
    <common-drawer
      v-model:show="showPaymentModal"
      title="确认购买"
      :width="520"
      :placement="drawerPlacement"
      :height="drawerHeight"
      show-footer
      :loading="paying"
      confirm-text="去支付"
      @confirm="handlePay"
      @cancel="closePaymentDrawer"
    >
      <n-space vertical :size="16" class="purchase-drawer-content">
        <n-descriptions :column="1" bordered>
          <n-descriptions-item label="套餐名称">{{ selectedPackage?.name }}</n-descriptions-item>
          <n-descriptions-item label="有效期">{{ selectedPackage?.duration_days }} 天</n-descriptions-item>
          <n-descriptions-item label="原价">¥{{ formatAmount(displayOriginalAmount) }}</n-descriptions-item>
          <n-descriptions-item v-if="couponInfo && orderInfo" label="优惠">
            <span style="color: var(--danger-color);">-{{ formatCurrency((orderInfo?.amount || 0) - (orderInfo?.final_amount || 0)) }}</span>
          </n-descriptions-item>
          <n-descriptions-item label="账户余额">
            <span :style="{ color: userBalance >= finalPayAmount ? 'var(--success-color)' : 'var(--danger-color)' }">
              {{ formatCurrency(userBalance) }}
            </span>
          </n-descriptions-item>
          <n-descriptions-item label="实付金额">
            <span style="color: var(--success-color); font-size: 20px; font-weight: bold;">¥{{ formatAmount(finalPayAmount) }}</span>
          </n-descriptions-item>
          <n-descriptions-item v-if="!orderInfo" label="说明">
            <span style="color: var(--text-color-secondary); font-size: 12px;">金额为预估，点击「去支付」后以服务端订单金额为准</span>
          </n-descriptions-item>
          <n-descriptions-item v-if="useBalanceDeduct && paymentMethod !== 'balance'" label="余额抵扣">
            <span style="color: var(--success-color);">-{{ formatCurrency(balanceDeductAmount) }}</span>
          </n-descriptions-item>
          <n-descriptions-item v-if="useBalanceDeduct && paymentMethod !== 'balance'" label="还需支付">
            <span style="color: var(--danger-color); font-size: 18px; font-weight: bold;">{{ formatCurrency(remainingAmount) }}</span>
          </n-descriptions-item>
        </n-descriptions>

        <!-- Coupon Input -->
        <div class="modal-coupon">
          <div class="coupon-group">
            <n-input v-model:value="couponCode" placeholder="输入优惠码（可选）" :disabled="verifying || selectedIsCustom" size="small" />
            <n-button class="coupon-verify-btn" type="primary" size="small" :loading="verifying" :disabled="selectedIsCustom" @click="handleVerifyCoupon" ghost>验证</n-button>
          </div>
          <n-alert v-if="couponInfo" type="success" :bordered="false" style="margin-top: 8px;" size="small">
            优惠码有效：{{ couponInfo.name || couponInfo.description || couponInfo.code }}
          </n-alert>
        </div>

        <!-- Payment Method -->
        <div class="payment-method">
          <div class="pm-label">支付方式</div>
          <PaymentMethodPicker
            v-model="paymentMethod"
            :methods="paymentMethods"
            :balance-enabled="balanceEnabled"
            :balance="userBalance"
            :amount="finalPayAmount"
          >
            <template #deduct>
              <n-checkbox v-model:checked="useBalanceDeduct">
                使用余额抵扣 {{ formatCurrency(Math.min(userBalance, finalPayAmount)) }}
              </n-checkbox>
              <div v-if="useBalanceDeduct" style="margin-top: 4px; font-size: 13px; color: var(--text-color-secondary);">
                余额抵扣：{{ formatCurrency(balanceDeductAmount) }}，还需支付：<span style="color: var(--danger-color); font-weight: 600;">{{ formatCurrency(remainingAmount) }}</span>
              </div>
            </template>
          </PaymentMethodPicker>
        </div>
      </n-space>
    </common-drawer>

    <!-- QR Code Payment Drawer -->
    <PaymentQrDrawer
      v-model:show="showQrModal"
      :pay-url="qrUrl"
      :pay-type="qrPayType"
      :polling="pollingStatus"
      :placement="drawerPlacement"
      :height="drawerHeight"
      hint="支付成功后系统会自动确认并跳转，若未更新请前往订单页手动刷新"
      @after-leave="stopPolling"
    />

    <!-- Crypto Payment Drawer -->
    <PaymentCryptoDrawer
      v-model:show="showCryptoModal"
      :info="cryptoInfo"
      :polling="pollingStatus"
      :placement="drawerPlacement"
      :height="drawerHeight"
      hint="请务必确认网络和币种正确，转账错误无法找回。转账完成后请点击「我已转账」，管理员确认到账后将为您开通服务。"
      @confirm="handleCryptoTransferred"
      @after-leave="stopPolling"
    />

    <!-- CodePay Page Payment Drawer -->
    <PaymentCodepayDrawer
      v-model:show="showCodepayModal"
      :pay-url="codepayUrl"
      :polling="pollingStatus"
      :placement="drawerPlacement"
      :height="drawerHeight"
      hint="支付完成后系统会自动确认并跳转，若未更新请前往订单页手动刷新"
      @after-leave="stopPolling"
    />

  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, onActivated, onDeactivated, watch, computed } from 'vue'
import { useRouter } from 'vue-router'
import { useMessage } from 'naive-ui'
import {
  TimeOutline, PhonePortraitOutline, CheckmarkCircleOutline
} from '@vicons/ionicons5'
import { listPackages, verifyCoupon, getPaymentMethods, getPublicConfig } from '@/api/common'
import { createOrder, payOrder, createPayment, getOrderStatus, createCustomOrder, cancelOrder } from '@/api/order'
import { getDashboardInfo } from '@/api/user'
import { isCodepayPayType, getPayMethodMeta } from '@/utils/payment'
import { formatAmount, formatCurrency } from '@/utils/amount'
import { getErrorMessage, silentCatch } from '@/utils/error'
import CommonDrawer from '@/components/CommonDrawer.vue'
import PaymentQrDrawer from '@/components/PaymentQrDrawer.vue'
import PaymentCodepayDrawer from '@/components/PaymentCodepayDrawer.vue'
import PaymentCryptoDrawer from '@/components/PaymentCryptoDrawer.vue'
import PaymentMethodPicker from '@/components/PaymentMethodPicker.vue'
import { useAppStore } from '@/stores/app'
import { usePolling } from '@/composables/usePolling'
import { usePaymentFlow } from '@/composables/usePaymentFlow'

const router = useRouter()
const message = useMessage()
const appStore = useAppStore()
// 手机端支付/确认类抽屉统一从底部弹出（App 的底部操作面板）
const drawerPlacement = computed(() => (appStore.isMobile ? 'bottom' : 'right'))
// 手机端底部抽屉用 85vh（naive 对 top/bottom 的默认高度只有 251px，内容要来回滚）；
// CommonDrawer 未声明 height，会透传给内部 n-drawer，桌面端（右侧抽屉）该值被忽略
const drawerHeight = computed(() => (appStore.isMobile ? '85vh' : undefined))

// 手机端吸顶工具条：直接用全局 .app-sticky-toolbar（position: sticky +
// top: var(--mobile-header-h)＝52px，天然贴在顶栏下沿、z-index 9 < 顶栏 90）。
// 原来这里用滚动监听把工具条切成 position: fixed / top: 0 —— 顶栏也开始吸顶之后，
// 它会被 52px 高的顶栏盖住（实测 elementFromPoint 命中的是 mobile-logo，
// 即吸顶条既看不见也点不到），已整体移除。

const loading = ref(false)
const packages = ref<any[]>([])
const publicConfig = ref<Record<string, string>>({})
const couponCode = ref('')
const verifying = ref(false)
const couponInfo = ref<any>(null)
const showPaymentModal = ref(false)
const selectedPackage = ref<any>(null)
const orderInfo = ref<any>(null)
const paying = ref(false)
const paymentMethod = ref('balance')
const paymentMethods = ref<any[]>([])
const balanceEnabled = ref(true)
const userBalance = ref<number>(0)
const useBalanceDeduct = ref(false)
/** 正在创建订单（防重复点击「去支付」产生重复订单） */
const creatingOrder = ref(false)
/** 本次确认流程是否已经发起过支付（用于关闭抽屉时决定要不要取消未支付订单） */
const paymentStarted = ref(false)
/** 当前选中的是「自定义套餐」（下单接口不同） */
const selectedIsCustom = ref(false)
const customOrderPayload = ref<{ devices: number; months: number } | null>(null)
/** 当前轮询的订单号（keep-alive 离开/回来时用于续传） */
const currentPollOrderNo = ref<string | null>(null)

// Custom package
const customEnabled = ref(false)
const customPricePerDeviceYear = ref(40)
const customMinDevices = ref(1)
const customMaxDevices = ref(20)
const customMinMonths = ref(6)
const customDiscountTiers = ref<{ months: number; discount: number }[]>([])
const customDevices = ref(5)
const customMonths = ref(12)

const customBasePrice = computed(() => {
  return Math.round(customPricePerDeviceYear.value * customDevices.value * (customMonths.value / 12) * 100) / 100
})
const customDiscountPercent = computed(() => {
  let best = 0
  for (const tier of customDiscountTiers.value) {
    if (customMonths.value >= tier.months && tier.discount > best) best = tier.discount
  }
  return best
})
const customFinalPrice = computed(() => {
  return Math.round(customBasePrice.value * (1 - customDiscountPercent.value / 100) * 100) / 100
})
const customMonthOptions = computed(() => {
  return customDiscountTiers.value.map(tier => ({
    label: tier.discount > 0 ? `${tier.months}个月 (省${tier.discount}%)` : `${tier.months}个月`,
    value: tier.months
  }))
})

// 未下单前展示预估金额（优惠码在提交订单时才由服务端结算），下单后以订单金额为准
const displayOriginalAmount = computed(() => {
  if (orderInfo.value?.amount != null) return orderInfo.value.amount
  if (selectedIsCustom.value) return customFinalPrice.value
  return selectedPackage.value?.price ?? 0
})
const finalPayAmount = computed(() => {
  if (orderInfo.value?.final_amount != null) return orderInfo.value.final_amount
  return displayOriginalAmount.value
})
const balanceDeductAmount = computed(() => {
  if (paymentMethod.value === 'balance') return finalPayAmount.value
  if (useBalanceDeduct.value) return Math.min(userBalance.value, finalPayAmount.value)
  return 0
})
const remainingAmount = computed(() => {
  return Math.max(0, finalPayAmount.value - balanceDeductAmount.value)
})

// 客服入口（来自公共配置，缺失时隐藏）
const supportContactText = computed(() => {
  const parts: string[] = []
  const email = (publicConfig.value.support_email || '').trim()
  const qq = (publicConfig.value.support_qq || '').trim()
  const telegram = (publicConfig.value.support_telegram || '').trim()
  if (email) parts.push(`邮箱 ${email}`)
  if (qq) parts.push(`QQ ${qq}`)
  if (telegram) parts.push(`Telegram @${telegram.replace(/^@/, '')}`)
  return parts.length ? `客服入口：${parts.join(' · ')}` : ''
})


let packagesSeq = 0

const loadPackages = async () => {
  const seq = ++packagesSeq
  loading.value = true
  try {
    const [pkgRes, pmRes, cfgRes] = await Promise.all([listPackages(), getPaymentMethods(), getPublicConfig()])
    if (seq !== packagesSeq) return
    packages.value = pkgRes.data || []
    const pmData = pmRes.data || {}
    paymentMethods.value = pmData.methods || []
    balanceEnabled.value = pmData.balance_enabled !== false
    // Auto-select first available method
    if (!balanceEnabled.value && paymentMethods.value.length > 0) {
      paymentMethod.value = 'pm_' + paymentMethods.value[0].id
    }
    // Custom package config
    const cfg = cfgRes.data || {}
    publicConfig.value = cfg
    customEnabled.value = cfg.custom_package_enabled === 'true' || cfg.custom_package_enabled === '1'
    if (cfg.custom_package_price_per_device_year) customPricePerDeviceYear.value = parseFloat(cfg.custom_package_price_per_device_year) || 40
    if (cfg.custom_package_min_devices) customMinDevices.value = parseInt(cfg.custom_package_min_devices) || 1
    if (cfg.custom_package_max_devices) customMaxDevices.value = parseInt(cfg.custom_package_max_devices) || 20
    if (cfg.custom_package_min_months) customMinMonths.value = parseInt(cfg.custom_package_min_months) || 6
    if (cfg.custom_package_duration_discounts) {
      try {
        customDiscountTiers.value = JSON.parse(cfg.custom_package_duration_discounts)
      } catch (e) {
        silentCatch(e, 'parse custom_package_duration_discounts')
      }
    }
    customDevices.value = Math.max(customMinDevices.value, Math.min(customDevices.value, customMaxDevices.value))
    customMonths.value = Math.max(customMinMonths.value, customMonths.value)
  } catch (e: any) {
    if (seq === packagesSeq) message.error(getErrorMessage(e, '加载套餐失败'))
  } finally {
    if (seq === packagesSeq) loading.value = false
  }
}

const fetchUserBalance = async () => {
  try {
    const res = await getDashboardInfo()
    userBalance.value = res.data?.balance || 0
  } catch (e) {
    silentCatch(e, 'fetchUserBalance')
  }
}

// 支付方式品牌元数据统一在 utils/payment.ts（Shop/订单页共用同一份）
const pmMeta = getPayMethodMeta

const isCodepayPaymentMethod = () => {
  if (!paymentMethod.value.startsWith('pm_')) return false
  const methodId = parseInt(paymentMethod.value.replace('pm_', ''))
  const method = paymentMethods.value.find(pm => pm.id === methodId)
  return isCodepayPayType(method?.pay_type)
}

const parseFeatures = (features: any): string[] => {
  if (!features) return []
  if (Array.isArray(features)) return features
  try { return JSON.parse(features) } catch { return [] }
}

const handleVerifyCoupon = async () => {
  if (!couponCode.value.trim()) { message.warning('请输入优惠码'); return }
  if (selectedIsCustom.value) { message.warning('自定义套餐暂不支持优惠码'); return }
  verifying.value = true
  try {
    const res = await verifyCoupon({ code: couponCode.value.trim(), package_id: selectedPackage.value?.id || 0 })
    couponInfo.value = res.data
    // 只做校验：旧的未支付订单作废（金额会随优惠码变化），不在这里创建新订单，
    // 订单统一在点「去支付」时创建（避免验证优惠码就多出一条 pending 订单）。
    const staleOrderNo = orderInfo.value?.order_no
    if (staleOrderNo && !paymentStarted.value) cancelOrder(staleOrderNo).catch(() => {})
    orderInfo.value = null
    message.success('优惠码验证成功，将随订单一起生效')
  } catch (e: any) {
    message.error(getErrorMessage(e, '优惠码无效'))
    couponInfo.value = null
  } finally { verifying.value = false }
}

const handleCustomBuy = () => {
  if (paying.value) return
  if (customDevices.value <= 0 || customMonths.value <= 0) {
    message.warning('设备数和月数必须大于0')
    return
  }
  selectedIsCustom.value = true
  customOrderPayload.value = { devices: customDevices.value, months: customMonths.value }
  // 1个月约30.44天，12个月约365天（仅用于展示有效期，真实到期时间由服务端计算）
  const durationDays = Math.round(customMonths.value * 30.44)
  selectedPackage.value = { name: `自定义套餐 (${customDevices.value}设备/${customMonths.value}月)`, duration_days: durationDays }
  orderInfo.value = null
  couponInfo.value = null
  paymentStarted.value = false
  showPaymentModal.value = true
}

/**
 * 点击套餐卡：只打开确认抽屉，不创建订单。
 * 旧实现点一下就 createOrder —— 用户浏览 5 个套餐就会留下 5 条 pending 订单；
 * 现在订单统一在点「去支付」时创建（见 ensureOrder）。
 */
const handleBuy = (pkg: any) => {
  if (paying.value) return
  selectedIsCustom.value = false
  customOrderPayload.value = null
  selectedPackage.value = pkg
  orderInfo.value = null
  couponInfo.value = null
  paymentStarted.value = false
  showPaymentModal.value = true
}

/** 真正下单：一次确认流程只创建一单（orderInfo 已有则复用，防重复下单） */
const ensureOrder = async () => {
  if (orderInfo.value?.order_no) return orderInfo.value
  if (creatingOrder.value) throw new Error('订单创建中，请稍候')
  creatingOrder.value = true
  try {
    let created: any
    if (selectedIsCustom.value) {
      const payload: any = {
        devices: customOrderPayload.value?.devices ?? customDevices.value,
        months: customOrderPayload.value?.months ?? customMonths.value,
      }
      if (couponCode.value.trim()) payload.coupon_code = couponCode.value.trim()
      const res = await createCustomOrder(payload)
      created = res.data
    } else {
      if (!selectedPackage.value?.id) throw new Error('请先选择套餐')
      const payload: any = { package_id: selectedPackage.value.id }
      if (couponCode.value.trim()) payload.coupon_code = couponCode.value.trim()
      const res = await createOrder(payload)
      created = res.data
    }
    orderInfo.value = created
    // 优惠码一次性使用：下单后清空，避免残留带入下一次购买
    couponCode.value = ''
    couponInfo.value = null
    return created
  } finally {
    creatingOrder.value = false
  }
}

/** 关闭确认抽屉时：还没发起支付的订单主动取消，避免留下 pending 订单 */
const cleanupUnpaidOrder = () => {
  if (paymentStarted.value) {
    paymentStarted.value = false
    orderInfo.value = null
    return
  }
  const orderNo = orderInfo.value?.order_no
  orderInfo.value = null
  couponInfo.value = null
  if (orderNo) cancelOrder(orderNo).catch(() => {})
}

const closePaymentDrawer = () => {
  showPaymentModal.value = false
}

// 抽屉无论从哪个入口关闭（X / 取消 / 支付完成），都做一次未支付订单清理
watch(showPaymentModal, (visible) => {
  if (!visible) cleanupUnpaidOrder()
})

const goToPurchaseSuccess = (orderNo: string) => {
  router.push({ name: 'PaymentReturn', query: { order_no: orderNo, source: 'purchase', redirect: 'dashboard' } })
}

// 轮询统一走 composables/usePolling（递归 setTimeout + 序号守卫 + 网络抖动容错）
const { polling: pollingStatus, start: startPoll, stop: stopPolling } = usePolling({
  interval: 3000,
  maxAttempts: 20,
  fetcher: async () => {
    const orderNo = currentPollOrderNo.value
    if (!orderNo) return false
    const res = await getOrderStatus(orderNo)
    return res.data?.status === 'paid'
  },
  onSuccess: async () => {
    const orderNo = currentPollOrderNo.value
    showQrModal.value = false
    showCodepayModal.value = false
    paymentStarted.value = true
    orderInfo.value = null
    await fetchUserBalance()
    if (orderNo) goToPurchaseSuccess(orderNo)
  },
  onTimeout: () => message.warning('支付结果确认超时，请前往订单页手动刷新查看'),
  onError: () => message.warning('支付结果确认超时，请前往订单页手动刷新查看'),
})

const startPolling = (orderNo: string) => {
  currentPollOrderNo.value = orderNo
  startPoll()
}

// keep-alive 缓存：离开页面时停掉支付轮询，回来若还该轮询再接着轮询。
// 否则用户在别的页面待着，这个页面仍每 3 秒打一次订单状态接口（白耗流量与电量）。
let resumeOrderNo: string | null = null
onDeactivated(() => {
  resumeOrderNo = pollingStatus.value ? currentPollOrderNo.value : null
  stopPolling()
})
onActivated(() => {
  if (resumeOrderNo) {
    const n = resumeOrderNo
    resumeOrderNo = null
    startPolling(n)
  }
})

// 支付展示状态（二维码 / 码支付收银台 / 加密货币）统一由 usePaymentFlow 持有
const {
  showQr: showQrModal,
  qrUrl,
  qrPayType,
  showCodepay: showCodepayModal,
  codepayUrl,
  showCrypto: showCryptoModal,
  cryptoInfo,
  openCrypto,
  dispatch: dispatchPayment,
} = usePaymentFlow()

const handlePay = async () => {
  if (paying.value || creatingOrder.value) return
  if (!selectedPackage.value) return
  if (paymentMethod.value === 'balance' && userBalance.value < finalPayAmount.value) {
    message.warning('账户余额不足，请先充值或选择在线支付')
    return
  }
  paying.value = true
  try {
    // 订单在这里创建（整个确认流程只创建一次；重试支付复用同一订单）
    const order = await ensureOrder()
    if (paymentMethod.value === 'balance') {
      await payOrder(order.order_no, { payment_method: 'balance' })
      paymentStarted.value = true
      orderInfo.value = null
      showPaymentModal.value = false
      await fetchUserBalance()
      goToPurchaseSuccess(order.order_no)
      return
    }
    if (paymentMethod.value.startsWith('pm_')) {
      const pmId = parseInt(paymentMethod.value.replace('pm_', ''))
      const paymentData: any = { order_id: order.id, payment_method_id: pmId, is_mobile: appStore.isMobile }
      if (useBalanceDeduct.value && balanceDeductAmount.value > 0) {
        // 仅作抵扣意向：最终抵扣金额由服务端按当前余额重算（避免用页面缓存余额超扣）
        paymentData.use_balance = true
        paymentData.balance_amount = balanceDeductAmount.value
      }
      const res = await createPayment(paymentData)
      const data = res.data
      paymentStarted.value = true

      // Crypto payment: show wallet info modal
      if (data?.pay_type === 'crypto' && data?.crypto_info) {
        showPaymentModal.value = false
        openCrypto(data.crypto_info, () => startPolling(order.order_no))
        return
      }

      if (data?.payment_url) {
        showPaymentModal.value = false
        dispatchPayment(
          data.payment_url,
          {
            paymentMode: data?.payment_mode,
            payType: data?.pay_type,
            forceCodepayPopup: isCodepayPaymentMethod() || isCodepayPayType(data?.pay_type),
          },
          () => startPolling(order.order_no),
        )
      } else {
        message.info('支付已创建，请等待处理')
        showPaymentModal.value = false
        router.push('/orders')
      }
      return
    }
    message.warning('请选择支付方式')
  } catch (e: any) {
    message.error(getErrorMessage(e, '支付失败'))
  } finally { paying.value = false }
}

const handleCryptoTransferred = () => {
  message.success('已记录，管理员确认到账后将为您开通服务')
  showCryptoModal.value = false
  stopPolling()
  router.push('/orders')
}

onUnmounted(() => { stopPolling() })

onMounted(() => {
  loadPackages()
  fetchUserBalance()
})
</script>

<style scoped>
.shop-container { padding: 24px; }
.header { text-align: center; margin-bottom: 16px; }
.title {
  font-size: 32px; font-weight: 600; margin: 0 0 8px 0;
  background: var(--brand-gradient);
  -webkit-background-clip: text; -webkit-text-fill-color: transparent; background-clip: text;
}
.subtitle { font-size: 16px; color: var(--text-color-secondary, #666); margin: 0; }

.balance-info {
  text-align: center; margin-top: 8px; font-size: 15px; color: var(--text-color-secondary, #666);
}
.balance-amount {
  color: var(--success-color); font-weight: 700; font-size: 18px;
}

.packages-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 20px;
}

.package-card {
  background: var(--bg-color, #fff); border-radius: 12px; padding: 24px;
  border: 2px solid var(--border-color, #e8e8e8); transition: border-color 0.3s ease, box-shadow 0.3s ease;
  cursor: pointer; position: relative; height: 100%;
  display: flex; flex-direction: column;
}
.package-card:hover { transform: translateY(-8px); box-shadow: 0 12px 24px rgba(0,0,0,0.1); border-color: var(--primary-color); }
.package-card.featured { border-color: var(--primary-color); border-width: 3px; background: linear-gradient(135deg, rgba(102,126,234,0.06) 0%, rgba(118,75,162,0.06) 100%); }
.badge {
  position: absolute; top: -12px; right: 24px;
  background: var(--brand-gradient);
  color: #fff; padding: 4px 16px; border-radius: 12px; font-size: 14px; font-weight: 600;
}
.pkg-head { text-align: center; margin-bottom: 24px; }
.pkg-name { font-size: 24px; font-weight: 600; margin: 0 0 16px 0; color: var(--text-color, #333); }
.pkg-price { display: flex; align-items: baseline; justify-content: center; }
.currency { font-size: 24px; color: var(--primary-color); font-weight: 600; }
.price { font-size: 48px; font-weight: 700; color: var(--primary-color); margin-left: 4px; }
.pkg-body { flex: 1; margin-bottom: 24px; }
.feature-item { display: flex; align-items: center; gap: 8px; color: var(--text-color-secondary, #666); font-size: 15px; }
.feature-item .n-icon { color: var(--primary-color); }
.feature-extra .n-icon { color: var(--success-color); }
.features-list { margin-top: 8px; padding-top: 8px; border-top: 1px dashed var(--border-color, #e8e8e8); }
.description {
  margin-top: 8px; padding: 12px; background: rgba(0,0,0,0.03);
  border-radius: 8px; color: var(--text-color-secondary, #666); font-size: 14px; line-height: 1.6;
}
.pkg-foot { margin-top: auto; }

/* Custom package card */
.custom-card { border-style: dashed; cursor: default; }
.custom-card:hover { transform: none; border-color: var(--primary-color); }
.custom-name { margin-bottom: 4px; }
.custom-card-desc { font-size: 13px; color: var(--text-color-secondary, #999); margin: 0; }
.custom-inline-form { display: flex; flex-direction: column; gap: 12px; }
.custom-inline-row { display: flex; align-items: center; gap: 8px; }
.custom-inline-label { font-size: 13px; color: var(--text-color-secondary, #666); min-width: 32px; flex-shrink: 0; }
.custom-inline-discount { text-align: center; font-size: 12px; color: var(--success-color); font-weight: 500; }
.custom-inline-price { display: flex; align-items: baseline; justify-content: center; margin-top: 12px; }

.modal-coupon { padding: 8px 0; }
.coupon-group { display: flex; gap: 8px; align-items: stretch; }
.coupon-group .n-input { flex: 1; min-width: 0; }
.coupon-verify-btn { flex-shrink: 0; }
.payment-method { padding: 4px 0; }
.pm-label { font-size: 14px; font-weight: 500; margin-bottom: 8px; color: var(--text-color, #333); }

/* 购买须知：信任合规说明 */
.trust-block { text-align: left; }
.trust-title { font-size: 14px; font-weight: 600; margin-bottom: 6px; color: var(--text-color, #333); }
.trust-text { font-size: 13px; line-height: 1.7; color: var(--text-color-secondary, #666); }
.trust-links { margin-top: 8px; }

/* Mobile Responsive：按 App 商品卡重排（整宽单列 / 16px 圆角 / 轻阴影 / 价格与整宽按钮同边对齐） */
@media (max-width: 767px) {
  /* 页面根容器不再自带任何内边距：左右由全局在滚动内容区统一给 10px，
     纵向由 user-mobile.css 的 .shop-container { padding: var(--user-mobile-gutter) } 置 0
     （--user-mobile-gutter: 0px）。卡片 16px 圆角 + 轻阴影、n-spin 容器零内边距同样由全局层保证，
     所以页面侧不再写 padding/radius 的补偿规则（实测卡片已 373px 宽、圆角 16px）。 */
  .shop-container { padding-left: 0; padding-right: 0; }

  /* 吸顶工具条：顶部一行「标题 + 余额」，真实吸顶交给全局 .app-sticky-toolbar
     （position: sticky + top: var(--mobile-header-h)＝52px，正好贴在顶栏下沿；
     z-index 9 低于顶栏 90，不会被盖住 —— 所以这里**不要**再写 position/top/z-index）。
     行程前提：它必须是页面容器的直接子级（sticky 只在父盒内移动），不要再套 wrapper。 */
  .header.app-sticky-toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    height: 44px;
    /* 全局默认 margin 是 -12px 负边距（给卡片内边距留位）：这里内容已贴齐 10px，收回 0 防横向溢出 */
    margin: 0 0 10px;
    padding: 8px 12px;
  }
  .title { font-size: 17px; line-height: 1.3; margin: 0; min-width: 0; text-align: left; }
  .subtitle { display: none; }
  .balance-info { flex-shrink: 0; margin: 0; font-size: 13px; text-align: right; white-space: nowrap; }
  .balance-amount { font-size: 14px; }

  /* 套餐卡：整宽单列 */
  .packages-grid { grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .package-card {
    min-height: 0; padding: 14px; border-radius: 16px; border-width: 1px;
    background: var(--bg-color, #fff);
    box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04), 0 6px 16px rgba(15, 23, 42, 0.03);
  }
  .package-card:hover {
    transform: none; border-color: var(--border-color, #e8e8e8);
    box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04), 0 6px 16px rgba(15, 23, 42, 0.03);
  }
  .package-card:active { transform: scale(0.99); }
  .package-card.featured {
    border-width: 1px; border-color: var(--primary-color); background: var(--bg-color, #fff);
    box-shadow: 0 0 0 1px color-mix(in srgb, var(--primary-color) 40%, transparent), 0 6px 16px rgba(15, 23, 42, 0.04);
  }
  /* 推荐标：卡片内的静态小标签，不再绝对定位压出卡片外 */
  .badge {
    position: static; align-self: flex-start; display: inline-flex; align-items: center;
    margin-bottom: 8px; padding: 2px 10px; border-radius: 999px; font-size: 12px; line-height: 1.7;
  }

  /* 名称在左、价格在右（价格右边缘与下方整宽按钮对齐） */
  .pkg-head { display: flex; align-items: baseline; justify-content: space-between; gap: 10px; text-align: left; margin-bottom: 10px; }
  .pkg-head--custom { flex-direction: column; align-items: flex-start; gap: 2px; }
  .pkg-name { font-size: 16px; line-height: 1.35; margin: 0; min-width: 0; word-break: break-word; }
  .pkg-price { justify-content: flex-end; flex-shrink: 0; }
  .price { font-size: 26px; }
  .currency { font-size: 15px; }
  .custom-inline-price { justify-content: flex-start; margin-top: 10px; }
  .pkg-body { margin-bottom: 12px; }
  .feature-item { align-items: flex-start; font-size: 13px; line-height: 1.5; gap: 6px; }
  .feature-item .n-icon { margin-top: 2px; flex-shrink: 0; }
  .description { padding: 10px; font-size: 13px; line-height: 1.6; }
  .pkg-foot { margin-top: auto; }
  /* 主操作：整宽 44px 高（不小于 40px 触控目标） */
  .pkg-foot :deep(.n-button) { width: 100%; min-height: 44px; max-height: none; font-size: 15px; border-radius: 12px; }

  .custom-card-desc { font-size: 13px; line-height: 1.5; }
  .custom-inline-row { display: grid; grid-template-columns: 34px minmax(0, 1fr); }
  .custom-inline-label { font-size: 13px; }

  /* 购买抽屉 */
  .purchase-drawer-content { gap: 12px !important; }
  .purchase-drawer-content :deep(.n-descriptions-table) { width: 100%; }
  .purchase-drawer-content :deep(.n-descriptions-table-content) { word-break: break-word; font-size: 13px; }
  .coupon-group { flex-direction: column; }
  .coupon-verify-btn { width: 100%; min-height: 40px; }
  .payment-method { padding: 0; }
  .pm-label { font-size: 14px; }

  /* 购买须知 */
  .trust-title { font-size: 15px; }
  .trust-text { font-size: 13px; line-height: 1.7; }
}

</style>
