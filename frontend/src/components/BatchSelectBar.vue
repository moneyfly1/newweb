<!--
  BatchSelectBar —— 全站统一的「全选 + 批量操作」栏（公共组件，别在页面里另写一套）

  桌面端：渲染成列表上方的一条工具栏（全选复选框 + 已选数量 + 清空 + 操作按钮）
  手机端：同一份 DOM 通过 CSS 变成**固定在底部**的操作栏（贴着底部标签栏，
          带毛玻璃与安全区处理），符合 App 里「选中内容 → 底部浮出操作条」的习惯。

  两种用法：
  A) 简写（推荐，新页面）——直接传 useBatchSelection() 的返回值，其余绑定全免：
    const selection = useBatchSelection(() => tableData.value)
    <BatchSelectBar :selection="selection" label="个节点">
      <n-button :disabled="!selection.count.value" @click="batchDelete">批量删除</n-button>
    </BatchSelectBar>

  B) 原写法（向后兼容）——手动绑 4 个状态 + 2 个事件：
    <BatchSelectBar
      :total="selection.total.value"
      :selected-count="selection.count.value"
      :all-selected="selection.allSelected.value"
      :indeterminate="selection.indeterminate.value"
      label="个节点"
      @toggle-all="selection.toggleAll"
      @clear="selection.clear"
    >...</BatchSelectBar>

  说明：
  · total 为 0 时整条隐藏，避免空列表上挂一条没用的栏
  · 未选中时操作按钮由页面自己 disabled；组件只负责展示与「全选」交互
  · 手机端默认「始终显示」，这样用户不点任何东西也能看到有全选（用户反馈的核心问题）
-->
<template>
  <div v-if="effectiveTotal > 0" class="batch-select-bar" :class="{ 'batch-select-bar--empty': effectiveSelectedCount === 0 }">
    <n-checkbox
      :checked="effectiveAllSelected"
      :indeterminate="effectiveIndeterminate"
      :disabled="disabled"
      @update:checked="handleToggleAll"
    >
      <span class="batch-select-bar__all">全选</span>
    </n-checkbox>

    <span class="batch-select-bar__info">
      <template v-if="effectiveSelectedCount > 0">已选 {{ effectiveSelectedCount }}/{{ effectiveTotal }}{{ label }}</template>
      <template v-else>共 {{ effectiveTotal }}{{ label }}</template>
    </span>

    <n-button v-if="effectiveSelectedCount > 0" size="tiny" quaternary @click="handleClear">清空</n-button>

    <div class="batch-select-bar__actions">
      <slot :selected-count="effectiveSelectedCount" :all-selected="effectiveAllSelected" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, watch } from 'vue'
import { NButton, NCheckbox } from 'naive-ui'
import type { BatchSelection } from '@/composables/useBatchSelection'

const props = withDefaults(
  defineProps<{
    /** 可被选中的行数（使用 selection 简写时可不传） */
    total?: number
    /** 已选数量（使用 selection 简写时可不传） */
    selectedCount?: number
    /** 是否全部选中（使用 selection 简写时可不传） */
    allSelected?: boolean
    /** 是否半选（使用 selection 简写时可不传） */
    indeterminate?: boolean
    /** 数量单位，例如「个节点」「条订单」 */
    label?: string
    /** 整条禁用（例如加载中） */
    disabled?: boolean
    /**
     * 简写：直接传 useBatchSelection() 的返回值。
     * 传了以后 total/selected-count/all-selected/indeterminate 与 @toggle-all/@clear 都不用再绑，
     * 组件内部直接读 selection 的响应式状态并调用其 toggleAll()/clear()。
     */
    selection?: BatchSelection<any> | null
  }>(),
  {
    total: 0,
    selectedCount: 0,
    allSelected: false,
    indeterminate: false,
    label: '',
    disabled: false,
    selection: null,
  },
)

const emit = defineEmits<{
  (e: 'toggle-all'): void
  (e: 'clear'): void
}>()

const effectiveTotal = computed(() => (props.selection ? props.selection.total.value : props.total))
const effectiveSelectedCount = computed(() =>
  props.selection ? props.selection.count.value : props.selectedCount,
)
const effectiveAllSelected = computed(() =>
  props.selection ? props.selection.allSelected.value : props.allSelected,
)
const effectiveIndeterminate = computed(() =>
  props.selection ? props.selection.indeterminate.value : props.indeterminate,
)

function handleToggleAll() {
  if (props.selection) props.selection.toggleAll()
  else emit('toggle-all')
}

function handleClear() {
  if (props.selection) props.selection.clear()
  else emit('clear')
}

// 手机端这条栏是 fixed 贴在底部的，会盖住列表最后一条。
// 挂载时给 body 加个标记，全局样式据此把内容区底部内边距加大。
function syncBodyFlag() {
  if (typeof document === 'undefined') return
  document.body.classList.toggle('has-batch-bar', effectiveTotal.value > 0)
}

onMounted(syncBodyFlag)
watch(effectiveTotal, syncBodyFlag)
onBeforeUnmount(() => document.body.classList.remove('has-batch-bar'))
</script>

<style scoped>
.batch-select-bar__all {
  font-size: 14px;
  font-weight: 500;
}
</style>
