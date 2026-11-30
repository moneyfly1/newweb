<template>
  <div class="pm-grid">
    <!-- 余额支付（前端虚拟方式，仅当后端开启余额时展示） -->
    <div
      v-if="balanceEnabled"
      class="pm-card"
      :class="{ selected: modelValue === 'balance', disabled: balanceKnown && balance <= 0 }"
      :style="{ '--pm-brand': balanceMeta.brand }"
      role="radio"
      :aria-checked="modelValue === 'balance'"
      tabindex="0"
      @click="select('balance')"
      @keydown.enter="select('balance')"
    >
      <div class="pm-card-icon">{{ balanceMeta.icon }}</div>
      <div class="pm-card-body">
        <span class="pm-card-name">{{ balanceMeta.label }}</span>
        <span class="pm-card-desc">
          余额 {{ formatCurrency(balance) }}
          <span v-if="showInsufficient" class="pm-insufficient">· 余额不足</span>
        </span>
      </div>
      <span class="pm-check"></span>
    </div>

    <!-- 在线支付方式（后端 /payment/methods） -->
    <div
      v-for="pm in methods"
      :key="pm.id"
      class="pm-card"
      :class="{ selected: modelValue === 'pm_' + pm.id }"
      :style="{ '--pm-brand': pmMeta(pm.pay_type).brand }"
      role="radio"
      :aria-checked="modelValue === 'pm_' + pm.id"
      tabindex="0"
      @click="select('pm_' + pm.id)"
      @keydown.enter="select('pm_' + pm.id)"
    >
      <div class="pm-card-icon">{{ pmMeta(pm.pay_type).icon }}</div>
      <div class="pm-card-body">
        <span class="pm-card-name">{{ pmMeta(pm.pay_type).label }}</span>
        <span class="pm-card-desc">{{ pmMeta(pm.pay_type).desc }}</span>
      </div>
      <span class="pm-check"></span>
    </div>

    <!-- 余额抵扣勾选区（各页业务差异通过插槽传入） -->
    <div v-if="showDeduct" class="pm-deduct">
      <slot name="deduct" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, useSlots } from 'vue'
import { useMessage } from 'naive-ui'
import { formatCurrency } from '@/utils/amount'
import { getPayMethodMeta } from '@/utils/payment'

/**
 * 支付方式选择卡片（原 Shop / order/Index / subscription / recharge 各写一份）。
 *
 * - v-model 值约定：`'balance'` 或 `'pm_' + 支付方式 id`（与 createPayment 入参一致）；
 * - 余额不足（余额 ≤ 0）时点余额卡片给提示且不切换（与 Shop 原行为一致）；
 * - 余额抵扣勾选框由调用方通过 #deduct 插槽传入，组件只负责「何时显示」。
 */
const props = withDefaults(
  defineProps<{
    modelValue: string
    /** 后端 /payment/methods 返回的支付方式列表（{ id, pay_type }） */
    methods: any[]
    /** 是否展示余额支付选项 */
    balanceEnabled?: boolean
    /** 当前账户余额 */
    balance?: number
    /** 本次应付金额（用于判断「余额不足」提示） */
    amount?: number
    /**
     * 页面是否已知当前余额：
     * - true（默认）：余额 ≤0 时禁用/拦截余额支付（Shop、订阅页）；
     * - false：页面没有拉余额（如订单/继续支付抽屉），不置灰也不拦截，交给后端校验。
     */
    balanceKnown?: boolean
  }>(),
  {
    balanceEnabled: false,
    balance: 0,
    amount: 0,
    balanceKnown: true,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const message = useMessage()
const slots = useSlots()
const balanceMeta = getPayMethodMeta('balance')
const pmMeta = getPayMethodMeta

const showInsufficient = computed(
  () => props.balanceKnown && props.balance > 0 && props.balance < props.amount,
)
const showDeduct = computed(
  () =>
    !!slots.deduct &&
    props.balanceEnabled &&
    !(props.balanceKnown && props.balance <= 0) &&
    props.modelValue !== 'balance',
)

function select(value: string) {
  if (value === 'balance' && props.balanceKnown && props.balance <= 0) {
    message.warning('余额不足，请先充值')
    return
  }
  emit('update:modelValue', value)
}
</script>

<style scoped>
.pm-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.pm-card {
  --pm-brand: var(--primary-color);
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 14px;
  border: 2px solid var(--border-color, #e8e8e8);
  border-radius: 12px;
  background: var(--bg-color, #fff);
  cursor: pointer;
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
  min-width: 0;
  outline: none;
}

.pm-card:hover {
  border-color: color-mix(in srgb, var(--pm-brand) 50%, var(--border-color));
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
}
.pm-card:focus-visible {
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--pm-brand) 40%, transparent);
}
.pm-card.selected {
  border-color: var(--pm-brand);
  background: color-mix(in srgb, var(--pm-brand) 8%, var(--bg-color, #fff));
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--pm-brand) 25%, transparent);
}
.pm-card.disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
.pm-card.disabled:hover {
  border-color: var(--border-color);
  box-shadow: none;
}

.pm-card-icon {
  width: 40px;
  height: 40px;
  border-radius: 10px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--pm-brand);
  color: #fff;
  font-size: 18px;
  font-weight: 700;
}

.pm-card-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}
.pm-card-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-color, #333);
}
.pm-card-desc {
  font-size: 12px;
  color: var(--text-color-secondary, #666);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.pm-insufficient {
  color: var(--danger-color);
  font-weight: 600;
}

.pm-check {
  flex-shrink: 0;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  color: transparent;
  border: 2px solid var(--border-color, #ddd);
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
}
.pm-card.selected .pm-check {
  background: var(--pm-brand);
  border-color: var(--pm-brand);
  color: #fff;
}

.pm-deduct {
  grid-column: 1 / -1;
  margin-top: 2px;
}

@media (max-width: 767px) {
  .pm-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .pm-card {
    padding: 10px 12px;
    border-radius: 12px;
    min-height: 56px;
  }
  .pm-card-icon {
    width: 36px;
    height: 36px;
    font-size: 16px;
    border-radius: 9px;
  }
  .pm-card-desc {
    white-space: normal;
    line-height: 1.3;
  }
}

@media (max-width: 400px) {
  .pm-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
