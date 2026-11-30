import { onActivated, onMounted, onUnmounted } from 'vue'

export interface UsePageLoadOptions {
  /**
   * KeepAlive 再次激活时调用的刷新函数（默认与首次加载相同）。
   *
   * 用于「首屏需要额外副作用、激活时只需静默刷新数据」的页面，例如：
   *  - admin/users：首屏要按 URL 的 userId 自动打开详情，激活时只刷新列表；
   *  - admin/nodes：首屏要拉订阅来源并启动 60s 定时器，激活时只刷新节点；
   *  - admin/email-queue：首屏要额外拉一次全队列统计，激活时只刷新列表；
   *  - admin/config-update：首屏要 startPolling + nextTick 初始化拖拽排序。
   */
  refresh?: () => unknown
  /**
   * 是否跳过紧随首次挂载之后的第一次 onActivated（默认 true）。
   *
   * 根因：KeepAlive 组件首次挂载时 onMounted 与 onActivated 都会触发，
   * 页面若在两处各 fetch 一次，首次进入就会发两次列表请求
   * （后台 16 个列表页曾全部如此，task-13 统一修复）。
   */
  skipFirstActivate?: boolean
}

/**
 * usePageLoad —— 后台列表页统一的首屏加载 + KeepAlive 激活刷新。
 *
 * 行为：
 *  - onMounted：执行一次首屏加载（load 函数，可包含一次性副作用）；
 *  - onActivated：**跳过首次激活**（避免与 onMounted 双拉），之后每次切回页面
 *    执行 refresh（默认等于 load）——各页原有的「静默刷新（旧数据保留、不闪遮罩）」
 *    语义由传入的 load/refresh 内部逻辑保留，本 composable 不改加载态；
 *  - onUnmounted：标记已销毁，之后的生命周期回调不再触发加载。
 *
 * 非 KeepAlive 场景（组件不在 <keep-alive> 内）：onActivated 不会触发，
 * 只有 onMounted 的首次加载，行为与手写 onMounted 一致。
 *
 * 用法：
 * ```ts
 * // 首屏与激活刷新相同
 * usePageLoad(() => fetchData())
 *
 * // 首屏有额外副作用，激活只刷新
 * usePageLoad(
 *   async () => { await fetchUsers(); openDetailFromQuery() },
 *   { refresh: () => fetchUsers() },
 * )
 * ```
 */
export function usePageLoad(load: () => unknown, options: UsePageLoadOptions = {}) {
  const { refresh = load, skipFirstActivate = true } = options
  let firstActivate = true
  let disposed = false

  function run(fn: () => unknown) {
    if (disposed) return
    try {
      const ret = fn()
      // load 常为 async：吞掉未捕获的 rejection（页面内部一般已有错误提示），
      // 只记录到控制台，避免切成浏览器 Unhandled Rejection 噪音。
      if (ret && typeof (ret as Promise<unknown>).catch === 'function') {
        ;(ret as Promise<unknown>).catch((e: unknown) => {
          console.error('[usePageLoad] load failed:', e)
        })
      }
    } catch (e) {
      console.error('[usePageLoad] load failed:', e)
    }
  }

  onMounted(() => run(load))

  onActivated(() => {
    if (skipFirstActivate && firstActivate) {
      firstActivate = false
      return
    }
    firstActivate = false
    run(refresh)
  })

  onUnmounted(() => {
    disposed = true
  })
}
