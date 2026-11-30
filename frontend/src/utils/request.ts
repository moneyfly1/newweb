import axios from 'axios'
import type { AxiosRequestConfig } from 'axios'
import { useUserStore } from '@/stores/user'
import router from '@/router'
import {
  exitImpersonationToAdmin,
  getEffectiveRefreshToken,
  getEffectiveToken,
  isImpersonating,
  updateImpersonationTokens,
} from '@/utils/impersonation'

interface ApiResponse<T = any> {
  code: number
  message: string
  data: T
  total?: number
}

const instance = axios.create({
  baseURL: '/api/v1',
  timeout: 15000,
})

// 重试配置
const MAX_RETRIES = 2
const RETRY_DELAY = 1000

instance.interceptors.request.use((config: any) => {
  config.retryCount = config.retryCount || 0
  return config
})

const requestCache = new Map<string, { data: any; timestamp: number }>()
/**
 * GET 响应短缓存：既压掉「列表 + 计数」这类重复请求尖峰，又保证后台改配置后用户侧
 * 不会长时间看到旧数据。上限 30s（旧值 20s 与注释 10s 不一致，已统一）。
 */
const CACHE_DURATION = 15 * 1000
/** 站点公共配置的 localStorage 缓存键（api/common.ts#getPublicConfig 写入，这里在写操作后同步失效） */
const PUBLIC_CONFIG_CACHE_KEY = 'public_config_cache' 

// 只缓存这些列表接口（精确路径匹配，避免 /packages 误配 /admin/packages、/settings 误配 /notification-settings 等）
// 需要缓存的接口前缀（列表/配置类）。管理后台的列表页来回切换非常频繁，
// 每次都重新走一趟「浏览器 → Cloudflare → 源站」（单程约 120ms）太浪费。
const CACHEABLE_PREFIXES = [
  '/admin/users', '/admin/orders', '/admin/subscriptions', '/admin/email-queue',
  '/admin/logs', '/admin/knowledge', '/admin/packages', '/admin/coupons',
  '/admin/user-levels', '/admin/announcements', '/admin/promotions', '/admin/redeem',
  '/admin/mystery-box', '/admin/nodes', '/admin/custom-nodes', '/admin/invites',
  '/admin/dashboard', '/admin/monitoring', '/admin/checkin', '/admin/stats',
  '/config', '/packages', '/announcements', '/nodes', '/settings', '/users/me',
]

function shouldCache(url: string): boolean {
  const path = url.split('?')[0]
  return CACHEABLE_PREFIXES.some(p => path === p || path.startsWith(p + '/'))
}

function getCacheKey(url: string, params?: any): string {
  return `${url}?${JSON.stringify(params || {})}`
}

function getCache(key: string) {
  const cached = requestCache.get(key)
  if (cached && Date.now() - cached.timestamp < CACHE_DURATION) {
    return cached.data
  }
  requestCache.delete(key)
  return null
}

function setCache(key: string, data: any) {
  requestCache.set(key, { data, timestamp: Date.now() })
  if (requestCache.size > 100) {
    const firstKey = requestCache.keys().next().value
    if (firstKey) requestCache.delete(firstKey)
  }
}

function clearResponseCache() {
  requestCache.clear()
  // 后台保存站点设置/支付方式后，公共配置的 localStorage 缓存（getPublicConfig）也要失效，
  // 否则用户侧最长要等 TTL 才能看到新配置。写操作统一走这里，无需改后台页面。
  try {
    localStorage.removeItem(PUBLIC_CONFIG_CACHE_KEY)
  } catch {
    /* 隐私模式下 localStorage 不可用时忽略 */
  }
}

/** 主动失效接口缓存（供需要的调用方使用，例如设置页保存成功后）。 */
export function invalidateApiCache() {
  clearResponseCache()
}

let isRefreshing = false
let csrfTokenCache = ''
let csrfTokenPromise: Promise<string> | null = null
let pendingRequests: Array<{
  resolve: (newToken: string) => void
  reject: (error: any) => void
}> = []

// 刷新完成后统一放行挂起的请求（成功传新 token，失败传 error）
// 边界兜底：error 与 newToken 都为空时视为失败，避免队列永久挂起
function processQueue(error: any, newToken: string | null) {
  const finalError = error || new Error('登录已过期，请重新登录')
  pendingRequests.forEach(({ resolve, reject }) => {
    if (newToken) {
      resolve(newToken)
    } else {
      reject(finalError)
    }
  })
  pendingRequests = []
}

export function clearRequestSessionCache() {
  csrfTokenCache = ''
  csrfTokenPromise = null
  clearResponseCache()
}

// 预取 CSRF token，登录后调用以消除首次 mutation 请求的阻塞
export function prefetchCSRFToken() {
  ensureCSRFToken()
}

async function ensureCSRFToken(): Promise<string> {
  // 旁观态用 impersonation token（per-tab），普通登录仍用 store token
  if (!getEffectiveToken()) {
    return ''
  }
  if (csrfTokenCache) {
    return csrfTokenCache
  }
  if (csrfTokenPromise) {
    return csrfTokenPromise
  }

  csrfTokenPromise = instance.get('/csrf-token')
    .then((res: any) => {
      const token = res?.data?.csrf_token || ''
      csrfTokenCache = token
      return token
    })
    .catch(() => '')
    .finally(() => {
      csrfTokenPromise = null
    })

  return csrfTokenPromise
}


instance.interceptors.request.use(async (config) => {
  // token 优先级：管理员旁观会话（sessionStorage，per-tab） > 普通登录（localStorage）
  const effectiveToken = getEffectiveToken()
  if (effectiveToken) {
    config.headers.Authorization = `Bearer ${effectiveToken}`
  }

  const method = (config.method || 'get').toUpperCase()
  const url = config.url || ''
  const isAuthEndpoint = url.startsWith('/auth/')
  const needsCSRF = ['POST', 'PUT', 'PATCH', 'DELETE'].includes(method)
  if (needsCSRF && effectiveToken && !isAuthEndpoint) {
    const csrfToken = await ensureCSRFToken()
    if (csrfToken) {
      config.headers = config.headers || {}
      ;(config.headers as any)['X-CSRF-Token'] = csrfToken
    }
  }

  return config
})

instance.interceptors.response.use(
  (response) => {
    if (response.config.responseType === 'blob') {
      return response
    }
    const data = response.data
    if (data.code !== 0) {
      return Promise.reject(new Error(data.message || '请求失败'))
    }
    // 写操作成功后后端已轮换 CSRF token（单次使用设计）：
    // 立即后台刷新缓存，避免下一次写操作用旧 token 触发 403+重取 的额外往返（造成卡顿）
    const method = (response.config.method || 'get').toUpperCase()
    const reqUrl = response.config.url || ''
    if (['POST', 'PUT', 'PATCH', 'DELETE'].includes(method) && !reqUrl.endsWith('/csrf-token')) {
      csrfTokenCache = ''
      csrfTokenPromise = null
      // 延迟到微任务后预取，避免与当前响应竞态；失败静默（下次请求再取）
      queueMicrotask(() => { ensureCSRFToken().catch(() => {}) })
    }
    return data
  },
  async (error) => {
    const originalRequest = error.config
    const url = originalRequest?.url || ''
    const isAuthEndpoint = url.startsWith('/auth/')

    // Attempt token refresh on 401 (skip for auth endpoints and retried requests)
    if (error.response?.status === 401 && !isAuthEndpoint && !originalRequest._retry) {
      const userStore = useUserStore()
      /** 本标签页是否处于「管理员以用户身份查看」的旁观态 */
      const impersonating = isImpersonating()

      // 跨标签页竞态修复：refresh token 为一次性轮换（后端用后即拉黑），
      // 同一浏览器多个标签页同时 401 时只有一个能刷新成功，其余会因旧 refresh token
      // 已失效而失败并被登出（清空 localStorage + 跳登录页），用户表现为“频繁要重新登录”。
      // 因此刷新前后都先认领其他标签页已写入 localStorage 的新令牌。
      // 旁观标签页例外：它的 token 在 sessionStorage，不能去认领 localStorage 里管理员标签页的
      // token（否则会把旁观身份串成管理员），所以直接跳过。
      const claimFreshToken = (): string | null => {
        if (impersonating) return null
        const latestToken = localStorage.getItem('token') || ''
        const latestRefresh = localStorage.getItem('refresh_token') || ''
        if (latestRefresh && latestRefresh !== userStore.refreshTokenVal) {
          userStore.refreshTokenVal = latestRefresh
        }
        if (latestToken && latestToken !== userStore.token) {
          userStore.token = latestToken
          return latestToken
        }
        return null
      }
      const retryWithToken = (newToken: string) => {
        originalRequest._retry = true
        originalRequest.headers = originalRequest.headers || {}
        originalRequest.headers.Authorization = `Bearer ${newToken}`
        return instance(originalRequest)
      }

      // 其他标签页可能刚刷新成功，直接复用其结果，避免重复消费 refresh token
      const claimedToken = claimFreshToken()
      if (claimedToken) return retryWithToken(claimedToken)

      // 旁观态优先用 sessionStorage 的看用户 refresh_token；普通登录用 store/localStorage
      const storedRefresh = impersonating ? getEffectiveRefreshToken() : userStore.refreshTokenVal

      if (storedRefresh) {
        // 已有刷新在进行中：挂入队列，刷新完成后用新 token 统一重放，
        // 避免并发 401 直接走登出（误登出 bug）
        if (isRefreshing) {
          return new Promise<string>((resolve, reject) => {
            pendingRequests.push({ resolve, reject })
          }).then((newToken) => {
            originalRequest.headers = originalRequest.headers || {}
            originalRequest.headers.Authorization = `Bearer ${newToken}`
            return instance(originalRequest)
          }).catch((e) => Promise.reject(e))
        }

        isRefreshing = true
        originalRequest._retry = true

        try {
          // 裸 axios 加 10s 超时，防止刷新请求挂起导致 isRefreshing 永久为 true、全部请求卡死
          const res = await axios.post('/api/v1/auth/refresh', { refresh_token: storedRefresh }, { timeout: 10000 })
          const newToken = res.data?.data?.access_token
          const newRefresh = res.data?.data?.refresh_token
          if (newToken) {
            if (impersonating) {
              // 旁观会话：只回写本标签页 sessionStorage，绝不覆盖 localStorage 的管理员会话
              updateImpersonationTokens(newToken, newRefresh)
            } else {
              localStorage.setItem('token', newToken)
              if (newRefresh) localStorage.setItem('refresh_token', newRefresh)
            }
            userStore.token = newToken
            if (newRefresh) userStore.refreshTokenVal = newRefresh
            csrfTokenCache = ''
            processQueue(null, newToken)
            isRefreshing = false
            originalRequest.headers.Authorization = `Bearer ${newToken}`
            return instance(originalRequest)
          }
          processQueue(new Error('刷新失败'), null)
          isRefreshing = false
        } catch (refreshError) {
          processQueue(refreshError, null)
          isRefreshing = false
        }

        // 刷新失败可能只是输掉了跨标签页竞态：其他标签页此刻可能已刷新成功
        // （旁观态跳过：不能认领管理员标签页的 token）
        const claimedAfterFail = claimFreshToken()
        if (claimedAfterFail) return retryWithToken(claimedAfterFail)
      }

      csrfTokenCache = ''
      if (impersonating) {
        // 旁观会话彻底失效：清掉本标签页的旁观会话，回到管理员后台（有快照）；无快照则回登录页。
        // 注意：localStorage 里的管理员会话本来就是完整的，这里只是恢复/确认它。
        const restored = exitImpersonationToAdmin()
        if (restored) {
          window.location.assign('/admin')
          return Promise.reject(new Error('旁观会话已过期，正在返回管理后台'))
        }
        userStore.logout(true)
        router.push('/login')
        return Promise.reject(new Error('登录已过期，请重新登录'))
      }

      // 刷新失败或没有 refresh token — 登出
      userStore.logout(true)
      router.push('/login')
      return Promise.reject(new Error('登录已过期，请重新登录'))
    }

    // CSRF token may be expired; refresh once and retry.
    if (error.response?.status === 403 && originalRequest && !originalRequest._csrfRetry) {
      originalRequest._csrfRetry = true
      csrfTokenCache = ''
      const csrfToken = await ensureCSRFToken()
      if (csrfToken) {
        originalRequest.headers = originalRequest.headers || {}
        originalRequest.headers['X-CSRF-Token'] = csrfToken
        return instance(originalRequest)
      }
    }

    // For blob responses, try to parse the error body as JSON
    if (error.response?.data instanceof Blob) {
      return error.response.data.text().then((text: string) => {
        try {
          const json = JSON.parse(text)
          return Promise.reject(new Error(json.message || '请求失败'))
        } catch {
          return Promise.reject(new Error('请求失败'))
        }
      })
    }
    const serverMsg = error.response?.data?.message
    if (serverMsg) {
      // 保留 response 引用（status/data），供调用方用 e?.response?.status 判断业务分支（如 404 空态）
      const err: any = new Error(serverMsg)
      err.response = error.response
      err.status = error.response?.status
      return Promise.reject(err)
    }
    // 网络错误重试：仅对幂等的 GET/HEAD 自动重试。
    // 写请求（POST/PUT/DELETE）不重试，防止超时/断网后自动重发导致重复下单/重复扣款。
    const retryMethod = (originalRequest?.method || 'get').toUpperCase()
    if (!error.response && originalRequest && ['GET', 'HEAD'].includes(retryMethod) && originalRequest.retryCount < MAX_RETRIES) {
      originalRequest.retryCount++
      await new Promise(resolve => setTimeout(resolve, RETRY_DELAY))
      return instance(originalRequest)
    }

    if (!error.response) {
      return Promise.reject(new Error('网络连接失败，请检查网络'))
    }
    return Promise.reject(error)
  }
)

// 同一 GET 在途请求去重：页面组件与布局常同时请求同一接口（如列表 + 计数），
// 以前会并发发两次，每次都要一趟 CF→源站往返；这里复用同一个 Promise。
const inflightGets = new Map<string, Promise<any>>()

const request = {
  get<T = any>(url: string, config?: AxiosRequestConfig): Promise<ApiResponse<T>> {
    const key = getCacheKey(url, config?.params)

    // 1) 命中缓存直接返回（列表页来回切换不再走网络）
    if (shouldCache(url)) {
      const cached = getCache(key)
      if (cached) return Promise.resolve(cached)
    }

    // 2) 在途请求复用，避免同一接口被并发请求两次
    const inflight = inflightGets.get(key)
    if (inflight) return inflight as any

    const p = instance.get(url, config).then((res: any) => {
      if (shouldCache(url)) setCache(key, res)
      return res
    }).finally(() => {
      inflightGets.delete(key)
    })
    inflightGets.set(key, p)
    return p as any
  },
  post<T = any>(url: string, data?: any, config?: AxiosRequestConfig): Promise<ApiResponse<T>> {
    return instance.post(url, data, config).then((res: any) => {
      clearResponseCache()
      return res
    }) as any
  },
  put<T = any>(url: string, data?: any, config?: AxiosRequestConfig): Promise<ApiResponse<T>> {
    return instance.put(url, data, config).then((res: any) => {
      clearResponseCache()
      return res
    }) as any
  },
  delete<T = any>(url: string, config?: AxiosRequestConfig): Promise<ApiResponse<T>> {
    return instance.delete(url, config).then((res: any) => {
      clearResponseCache()
      return res
    }) as any
  },
}

export default request
