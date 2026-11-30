<template>
  <common-drawer
    v-model:show="visible"
    :title="title"
    :width="width"
    :placement="placement"
    :height="height"
    :mask-closable="false"
    show-footer
    confirm-text="我已转账"
    @confirm="emit('confirm')"
    @after-leave="emit('after-leave')"
  >
    <div v-if="info" class="pay-crypto-panel">
      <p class="pay-crypto-tip">请转账以下金额到指定钱包地址</p>
      <n-descriptions :column="1" bordered size="small" class="pay-crypto-desc">
        <n-descriptions-item label="网络">{{ info.network }}</n-descriptions-item>
        <n-descriptions-item label="币种">{{ info.currency }}</n-descriptions-item>
        <n-descriptions-item label="转账金额">
          <span class="pay-crypto-amount">{{ info.amount_usdt }} {{ info.currency }}</span>
        </n-descriptions-item>
        <n-descriptions-item label="收款地址">
          <div class="pay-crypto-address">{{ info.wallet_address }}</div>
        </n-descriptions-item>
      </n-descriptions>
      <div class="pay-crypto-qr">
        <canvas ref="cryptoQrCanvas"></canvas>
      </div>
      <n-alert type="warning" :bordered="false" class="pay-crypto-alert" size="small">
        {{ hint }}
      </n-alert>
      <n-spin v-if="polling" size="small" class="pay-crypto-spinner" />
    </div>
  </common-drawer>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import QRCode from 'qrcode'
import CommonDrawer from '@/components/CommonDrawer.vue'

/**
 * 加密货币支付抽屉（原 Shop / order/Index / subscription / recharge 各一份）：
 * 展示收款网络/币种/金额/地址 + 地址二维码，确认按钮表示「我已转账」。
 * 二维码在组件内部按钱包地址渲染，调用方只维护 show + info + polling。
 */
export interface CryptoPayInfo {
  wallet_address: string
  network: string
  currency: string
  amount_usdt: string
}

const props = withDefaults(
  defineProps<{
    show: boolean
    info: CryptoPayInfo | null
    polling?: boolean
    title?: string
    hint?: string
    width?: number | string
    placement?: 'left' | 'right' | 'top' | 'bottom'
    height?: string
  }>(),
  {
    polling: false,
    title: '加密货币支付',
    hint: '请务必确认网络和币种正确，转账错误无法找回。转账完成后请点击「我已转账」，管理员确认到账后将为您开通服务。',
    width: 480,
    placement: 'right',
    height: undefined,
  },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  confirm: []
  'after-leave': []
}>()

const visible = computed({
  get: () => props.show,
  set: (val: boolean) => emit('update:show', val),
})

const cryptoQrCanvas = ref<HTMLCanvasElement | null>(null)

async function renderQr() {
  if (!props.info?.wallet_address) return
  await nextTick()
  if (cryptoQrCanvas.value) {
    QRCode.toCanvas(cryptoQrCanvas.value, props.info.wallet_address, { width: 200, margin: 2 })
  }
}

watch(
  () => [props.show, props.info?.wallet_address] as const,
  ([show]) => {
    if (show) void renderQr()
  },
  { immediate: true },
)
</script>

<style scoped>
.pay-crypto-panel {
  text-align: left;
}

.pay-crypto-tip {
  margin-bottom: 16px;
  color: var(--text-color-secondary, #666);
}

.pay-crypto-desc {
  text-align: left;
}

.pay-crypto-amount {
  color: var(--danger-color, #e03050);
  font-size: 18px;
  font-weight: bold;
}

.pay-crypto-address {
  word-break: break-all;
  font-family: monospace;
  font-size: 13px;
}

.pay-crypto-qr {
  margin-top: 16px;
  text-align: center;
}

.pay-crypto-alert {
  margin-top: 12px;
  text-align: left;
}

.pay-crypto-spinner {
  margin-top: 8px;
}

@media (max-width: 767px) {
  .pay-crypto-tip,
  .pay-crypto-alert {
    font-size: 13px;
  }
}
</style>
