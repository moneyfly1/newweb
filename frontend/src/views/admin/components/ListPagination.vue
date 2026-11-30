<template>
  <n-pagination
    class="list-pagination"
    :page="page"
    :page-size="pageSize"
    :item-count="itemCount"
    :page-count="pageCount"
    :page-sizes="pageSizes"
    :show-size-picker="showSizePicker"
    :size="size"
    @update:page="handlePage"
    @update:page-size="handlePageSize"
  />
</template>

<script setup lang="ts">
import { NPagination } from 'naive-ui'

/**
 * ListPagination —— 后台列表统一分页器（替代 26 处手写 <n-pagination>）。
 *
 * 设计原则：**属性和事件名与 naive n-pagination 完全对齐**，页面只需把标签名换成
 * <list-pagination> 并保持原有 attrs（v-model:page / v-model:page-size / :item-count /
 * :page-count / :page-sizes / show-size-picker / @update:page / @update:page-size /
 * class / style / v-if 等），行为与参数零变化：
 *  - 透传 page / pageSize / itemCount / pageCount / pageSizes / showSizePicker / size；
 *  - item-count 与 page-count 两种模式都支持（传哪个就用哪个，未传的为 undefined，
 *    naive 内部按「pageCount 优先、否则按 itemCount 计算」处理，与原生一致）；
 *  - update:page / update:page-size 原样转发（v-model 与显式 @update 监听器都可继续工作）；
 *  - 根节点固定带 .list-pagination 类：桌面右对齐、手机居中（全局 styles/admin-mobile.css），
 *    页面不再需要重复写 style="margin-top:16px; justify-content:flex-end"。
 *
 * 用法：
 * ```vue
 * <list-pagination
 *   v-model:page="pagination.page"
 *   v-model:page-size="pagination.pageSize"
 *   :item-count="pagination.itemCount"
 *   :page-sizes="pagination.pageSizes"
 *   show-size-picker
 *   @update:page="handlePageChange"
 *   @update:page-size="handlePageSizeChange"
 * />
 * ```
 */
withDefaults(
  defineProps<{
    /** 当前页（v-model:page） */
    page: number
    /** 每页条数（v-model:page-size / :page-size） */
    pageSize?: number
    /** item-count 模式的总条数 */
    itemCount?: number
    /** page-count 模式的总页数（传了它时 naive 优先用它） */
    pageCount?: number
    /** 可选的每页条数列表 */
    pageSizes?: number[]
    /** 是否显示每页条数选择器 */
    showSizePicker?: boolean
    /** 尺寸，默认 medium（与 naive 默认一致） */
    size?: 'small' | 'medium' | 'large'
  }>(),
  {
    pageSizes: () => [10, 20, 50, 100],
    showSizePicker: false,
    size: 'medium',
  },
)

const emit = defineEmits<{
  (e: 'update:page', page: number): void
  // 事件名用 kebab（与 naive 一致）：显式 @update:page-size 监听器与 v-model:page-size
  // 两种写法都能被 Vue 的事件查找（kebab→camel 回退）命中。
  (e: 'update:page-size', pageSize: number): void
}>()

function handlePage(page: number) {
  emit('update:page', page)
}

function handlePageSize(pageSize: number) {
  emit('update:page-size', pageSize)
}
</script>
