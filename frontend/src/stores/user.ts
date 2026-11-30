import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { login as loginApi, telegramLogin as telegramLoginApi } from '@/api/auth'
import { getCurrentUser } from '@/api/user'
import request, { clearRequestSessionCache, prefetchCSRFToken } from '@/utils/request'
import {
  clearImpersonation,
  cleanupLegacyAdminKeys,
  getEffectiveRefreshToken,
  getEffectiveToken,
  getEffectiveUserInfo,
  isImpersonating,
  updateImpersonationUserInfo,
} from '@/utils/impersonation'

interface UserInfo {
  id: number
  username: string
  email: string
  is_admin: boolean
  balance: number
  level: number
  is_active: boolean
  nickname?: string
  telegram_username?: string
}

export const useUserStore = defineStore('user', () => {
  /**
   * 身份来源优先级：
   *  - 管理员「以用户身份查看」：本标签页 sessionStorage 的旁观会话（per-tab，不污染 localStorage）；
   *  - 普通用户/管理员：localStorage（行为与旧版完全一致）。
   * 所以初始化时统一走 utils/impersonation 的 effective 读取。
   */
  const token = ref(getEffectiveToken())
  const refreshTokenVal = ref(getEffectiveRefreshToken())
  // 用户信息落盘：刷新/换页时直接命中本地，避免每次导航都等一次 /users/me（约 120ms）
  const userInfo = ref<UserInfo | null>((getEffectiveUserInfo() as UserInfo | null) ?? null)

  const isLoggedIn = computed(() => !!token.value)
  const isAdmin = computed(() => userInfo.value?.is_admin ?? false)

  /**
   * 旁观开始/切换后同步 store（同一标签页从后台跳到前台用户页时调用）。
   * 返回是否处于旁观态。
   */
  function syncImpersonation(): boolean {
    if (!isImpersonating()) return false
    token.value = getEffectiveToken()
    refreshTokenVal.value = getEffectiveRefreshToken()
    userInfo.value = (getEffectiveUserInfo() as UserInfo | null) ?? null
    return true
  }

  async function login(email: string, password: string) {
    const res: any = await loginApi({ email, password })
    clearRequestSessionCache()
    // 若本标签页还处于旁观态，先结束旁观（普通登录后以新登录身份为准）
    clearImpersonation()
    token.value = res.data.access_token
    refreshTokenVal.value = res.data.refresh_token || ''
    localStorage.setItem('token', token.value)
    localStorage.setItem('refresh_token', refreshTokenVal.value)
    prefetchCSRFToken()
    // Login response includes user info, use it directly
    if (res.data.user) {
      userInfo.value = res.data.user
      try { localStorage.setItem('user_info', JSON.stringify(res.data.user)) } catch {}
    } else {
      await fetchUser()
    }
  }

  let fetchingUser: Promise<void> | null = null

  async function fetchUser() {
    // Deduplicate concurrent fetchUser calls
    if (fetchingUser) return fetchingUser
    fetchingUser = (async () => {
      const res: any = await getCurrentUser()
      userInfo.value = res.data
      // 旁观态：只更新 per-tab 会话，不写 localStorage.user_info（避免污染其它标签页/管理员身份）
      if (isImpersonating()) {
        updateImpersonationUserInfo(res.data)
      } else {
        try { localStorage.setItem('user_info', JSON.stringify(res.data)) } catch {}
      }
    })()
    try {
      await fetchingUser
    } finally {
      fetchingUser = null
    }
  }

  async function loginWithTelegram(data: any) {
    const res: any = await telegramLoginApi(data)
    clearRequestSessionCache()
    clearImpersonation()
    token.value = res.data.access_token
    refreshTokenVal.value = res.data.refresh_token || ''
    localStorage.setItem('token', token.value)
    localStorage.setItem('refresh_token', refreshTokenVal.value)
    prefetchCSRFToken()
    if (res.data.user) {
      userInfo.value = res.data.user
    } else {
      await fetchUser()
    }
  }

  function logout(skipApi = false) {
    clearRequestSessionCache()
    const oldToken = token.value
    const oldRefreshToken = refreshTokenVal.value

    // 旁观态「退出登录」：只结束本标签页的旁观，**不登出管理员**、不动 localStorage 的管理员会话
    if (isImpersonating()) {
      clearImpersonation()
      token.value = ''
      refreshTokenVal.value = ''
      userInfo.value = null
      return
    }

    token.value = ''
    refreshTokenVal.value = ''
    userInfo.value = null
    localStorage.removeItem('token')
    localStorage.removeItem('refresh_token')
    // 旧版本遗留的管理员旁观光标：普通退出时一并清理
    cleanupLegacyAdminKeys()
    localStorage.removeItem('user_info')
    if (!skipApi && oldToken) {
      try {
        request.post('/auth/logout', { refresh_token: oldRefreshToken || undefined }, {
          headers: { Authorization: `Bearer ${oldToken}` },
        }).catch(() => {})
      } catch {}
    }
  }

  return {
    token,
    refreshTokenVal,
    userInfo,
    isLoggedIn,
    isAdmin,
    login,
    loginWithTelegram,
    fetchUser,
    logout,
    syncImpersonation,
  }
})
