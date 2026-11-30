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
    <div class="pay-codepay-panel">
      <p class="pay-codepay-tip">请在新打开的页面中完成支付</p>
      <n-button type="primary" size="large" @click="openPayWindow">打开支付页面</n-button>
      <p class="pay-codepay-hint">
        如果页面被浏览器拦截，请允许弹出窗口，或点击上方按钮重新打开
      </p>
      <p class="pay-codepay-hint">{{ hint }}</p>
      <n-spin v-if="polling" size="small" class="pay-codepay-spinner" />
    </div>
  </common-drawer>
</template>

<script setup lang="ts">
import { computed, nextTick, watch } from 'vue'
import CommonDrawer from '@/components/CommonDrawer.vue'

/**
 * 码支付收银台抽屉（原 Shop / order/Index / subscription / recharge 各一份）：
 * 打开后自动在新窗口拉起收银台（被拦截时可点按钮重开），调用方只维护 show + payUrl。
 */
const props = withDefaults(
  defineProps<{
    show: boolean
    /** 收银台地址 */
    payUrl: string
    /** 是否正在轮询支付结果 */
    polling?: boolean
    title?: string
    hint?: string
    width?: number | string
    placement?: 'left' | 'right' | 'top' | 'bottom'
    height?: string
  }>(),
  {
    polling: false,
    title: '码支付',
    hint: '支付完成后系统会自动更新状态，若未更新请稍后刷新页面',
    width: 500,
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

/** 在用户点击「打开支付页面」或被打开时的新窗口打开收银台 */
function openPayWindow() {
  if (props.payUrl) {
    window.open(props.payUrl, '_blank', 'width=800,height=700,scrollbars=yes,resizable=yes')
  }
}

watch(
  () => props.show,
  async (show) => {
    if (!show) return
    // 打开抽屉时立即尝试拉起（仍处于用户点击的调用链里，弹窗拦截概率最低）
    await nextTick()
    openPayWindow()
  },
)

defineExpose({ openPayWindow })
</script>

<style scoped>
.pay-codepay-panel {
  text-align: center;
  padding: 24px 0;
}

.pay-codepay-tip {
  margin-bottom: 20px;
  color: var(--text-color-secondary, #666);
  font-size: 15px;
}

.pay-codepay-hint {
  margin-top: 16px;
  color: var(--text-color-secondary, #666);
  font-size: 13px;
}

.pay-codepay-hint + .pay-codepay-hint {
  margin-top: 6px;
}

.pay-codepay-spinner {
  margin-top: 12px;
}
</style>
