/**
 * useBatchToggle —— 列表「批量启用 / 批量禁用」的统一实现。
 *
 * 适用前提（三个页面完全一致，不能套到别的页面）：
 *   · 后端没有批量启/禁用接口，逐条调用单条 update 接口（Promise.all）；
 *   · 成功提示「批量启用成功 / 批量禁用成功」，失败提示「批量启用失败 / 批量禁用失败」；
 *   · 完成后清空选择并重新加载列表。
 *
 * 不适用（行为不同，保持各页原实现）：
 *   · 走后端批量接口并统计部分成功（admin/users、abnormal-users、admin/orders）；
 *   · 需要逐条 allSettled 汇总成功/失败数量（admin/levels）；
 *   · 启用/禁用附带其他业务动作（admin/subscriptions 等）。
 */
import { useMessage } from 'naive-ui'
import type { BatchSelection } from './useBatchSelection'

interface BatchToggleOptions<T> {
  selection: BatchSelection<T>
  /** 启用/禁用单条记录；active=true 表示启用 */
  update: (row: T, active: boolean) => Promise<unknown>
  /** 批量完成后重新加载列表（与各页原有调用一致，不 await） */
  reload: () => void | Promise<void>
  /** 提示前缀，默认「批量」→「批量启用成功 / 批量启用失败」 */
  label?: string
}

export function useBatchToggle<T extends Record<string, any>>(options: BatchToggleOptions<T>) {
  const message = useMessage()
  const { selection, update, reload, label = '批量' } = options

  const run = async (active: boolean) => {
    const rows = selection.selectedRows.value
    if (!rows.length) return
    try {
      await Promise.all(rows.map(row => update(row, active)))
      message.success(active ? `${label}启用成功` : `${label}禁用成功`)
      selection.clear()
      reload()
    } catch {
      message.error(active ? `${label}启用失败` : `${label}禁用失败`)
    }
  }

  return {
    enable: () => run(true),
    disable: () => run(false),
  }
}

export default useBatchToggle
