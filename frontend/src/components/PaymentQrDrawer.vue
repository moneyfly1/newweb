<template>
  <common-drawer
    v-model:show="visible"
    :title="title"
    :width="width"
    :placement="placement"
    :height="height"
    :mask-closable="false"
    show-footer
    :show-confirm="false"
    cancel-text="取消支付"
    @after-leave="emit('after-leave')"
  >
    <div class="pay-qr-panel">
      <div class="pay-qr-head">
        <PayMethodIcon :pay-type="payType" :size="32" />
        <span>{{ getScanPayLabel(payType) }}</span>
      </div>
      <p class="pay-qr-tip">{{ getScanPayTip(payType) }}</p>
      <canvas ref="qrCanvas" class="pay-qr-canvas"></canvas>
      <p class="pay-qr-hint">{{ hint }}</p>
      <n-spin v-if="polling" size="small" class="pay-qr-spinner" />
    </div>
  </common-drawer>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import QRCode from 'qrcode'
import CommonDrawer from '@/components/CommonDrawer.vue'
import PayMethodIcon from '@/components/PayMethodIcon.vue'
import { getScanPayLabel, getScanPayTip } from '@/utils/payment'

/**
 * 扫码支付抽屉（原 Shop / order/Index / subscription / recharge 各一份）。
 * 二维码在组件内部按 payUrl 渲染，调用方只需要维护 show + payUrl + payType。
 */
const props = withDefaults(
  defineProps<{
    show: boolean
    /** 二维码内容（支付链接） */
    payUrl: string
    /** 支付方式 pay_type（决定扫码 App 文案） */
    payType?: string
    /** 是否正在轮询支付结果（显示 loading 小圈） */
    polling?: boolean
    title?: string
    hint?: string
    width?: number | string
    placement?: 'left' | 'right' | 'top' | 'bottom'
    height?: string
  }>(),
  {
    payType: '',
    polling: false,
    title: '扫码支付',
    hint: '支付成功后系统会自动确认，若未更新请前往订单页手动刷新',
    width: 400,
    placement: 'right',
    height: undefined,
  },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  'after-leave': []
}>()

const visible = computed({
  get: () => props.show,
  set: (val: boolean) => emit('update:show', val),
})

const qrCanvas = ref<HTMLCanvasElement | null>(null)

async function renderQr() {
  if (!props.payUrl) return
  await nextTick()
  if (qrCanvas.value) {
    QRCode.toCanvas(qrCanvas.value, props.payUrl, { width: 240, margin: 2 })
  }
}

watch(
  () => [props.show, props.payUrl] as const,
  ([show]) => {
    if (show) void renderQr()
  },
  { immediate: true },
)
</script>

<style scoped>
.pay-qr-panel {
  text-align: center;
}

.pay-qr-head {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  margin-bottom: 12px;
  font-size: 16px;
  font-weight: 600;
}

.pay-qr-tip {
  margin-bottom: 16px;
  color: var(--text-color-secondary, #666);
}

.pay-qr-canvas {
  display: block;
  margin: 0 auto;
}

.pay-qr-hint {
  margin-top: 16px;
  color: var(--text-color-secondary, #666);
  font-size: 13px;
}

.pay-qr-spinner {
  margin-top: 8px;
}

@media (max-width: 767px) {
  .pay-qr-tip,
  .pay-qr-hint {
    font-size: 13px;
  }
}
</style>
