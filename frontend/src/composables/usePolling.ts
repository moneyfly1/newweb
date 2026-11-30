import { onUnmounted, ref } from 'vue'

/**
 * usePolling —— 支付结果轮询的唯一实现（原 4 个支付页 + 支付结果页各写一份）。
 *
 * 统一保证的行为：
 *  · 递归 setTimeout（上一次请求结束后再等 interval），慢请求不会叠发；
 *  · 目标 id 由调用方在 start 前固化进 fetcher 闭包，轮询中换单不会查错对象；
 *  · 每次 start 生成新 runId，旧的迟到响应/定时器一律丢弃（请求序号守卫）；
 *  · 网络异常连续 N 次才停（onError），中间态超时只走 onTimeout，不误判支付失败；
 *  · onUnmounted 自动清理，避免页面卸载后还在打接口。
 *
 * 典型用法（支付页）：
 *   const { polling, start, stop } = usePolling({
 *     fetcher: async () => (await getOrderStatus(orderNo)).data?.status === 'paid',
 *     onSuccess: () => router.push('/orders'),
 *     onTimeout: () => message.warning('支付结果确认超时，请到订单页查看'),
 *   })
 */
export interface UsePollingOptions {
  /** 每次轮询的查询函数；返回 true 表示到达终态（如支付成功），轮询停止并触发 onSuccess */
  fetcher: () => Promise<boolean>
  /** 轮询间隔（ms），默认 3000 */
  interval?: number
  /** 最多轮询次数（含首次），默认 20 次 ≈ 60s（间隔 3s 时） */
  maxAttempts?: number
  /** 最长轮询时长（ms）：>0 时到点即停，用于「微信/支付宝回调慢」等场景兜底 */
  maxDurationMs?: number
  /** 连续异常容错次数（网络抖动继续重试），默认 3 次 */
  maxConsecutiveErrors?: number
  /** 成功回调（fetcher 返回 true，轮询已停止后调用一次） */
  onSuccess?: () => void | Promise<void>
  /** 超时回调（次数/时长用尽仍未成功） */
  onTimeout?: () => void
  /** 连续异常达到容错上限后的回调（此时尚未确认支付结果，不要判失败） */
  onError?: (error: unknown) => void
}

export interface StartPollingOptions {
  /** 是否在发起时立刻查一次（默认 false：先等一个 interval 再查） */
  immediate?: boolean
}

export function usePolling(options: UsePollingOptions) {
  const interval = options.interval ?? 3000
  const maxAttempts = options.maxAttempts ?? 20
  const maxDurationMs = options.maxDurationMs ?? 0
  const maxConsecutiveErrors = options.maxConsecutiveErrors ?? 3

  /** 是否正在轮询（模板可直接用来显示 loading/转圈） */
  const polling = ref(false)
  /** 已发起的查询次数 */
  const attempts = ref(0)

  let timer: ReturnType<typeof setTimeout> | null = null
  /** 每次 start 自增：旧 run 的迟到响应与定时器全部丢弃 */
  let runId = 0
  let startedAt = 0
  let consecutiveErrors = 0
  let disposed = false

  const clearTimer = () => {
    if (timer) {
      clearTimeout(timer)
      timer = null
    }
  }

  const stop = () => {
    polling.value = false
    runId++
    clearTimer()
  }

  const schedule = (id: number) => {
    if (disposed || !polling.value || id !== runId) return
    timer = setTimeout(() => {
      void pollOnce(id)
    }, interval)
  }

  const pollOnce = async (id: number) => {
    if (disposed || !polling.value || id !== runId) return
    attempts.value++
    try {
      const done = await options.fetcher()
      if (disposed || id !== runId) return
      if (done) {
        stop()
        await options.onSuccess?.()
        return
      }
      consecutiveErrors = 0
    } catch (error) {
      if (disposed || id !== runId) return
      consecutiveErrors++
      if (consecutiveErrors >= maxConsecutiveErrors) {
        stop()
        options.onError?.(error)
        return
      }
    }
    if (disposed || id !== runId || !polling.value) return
    const timedOut =
      attempts.value >= maxAttempts ||
      (maxDurationMs > 0 && startedAt > 0 && Date.now() - startedAt >= maxDurationMs)
    if (timedOut) {
      stop()
      options.onTimeout?.()
      return
    }
    schedule(id)
  }

  /** 开始轮询（重复调用会先停掉上一次） */
  const start = (run: StartPollingOptions = {}) => {
    clearTimer()
    polling.value = true
    attempts.value = 0
    consecutiveErrors = 0
    startedAt = Date.now()
    const id = ++runId
    if (run.immediate) {
      void pollOnce(id)
    } else {
      schedule(id)
    }
  }

  onUnmounted(() => {
    disposed = true
    stop()
  })

  return { polling, attempts, start, stop }
}
