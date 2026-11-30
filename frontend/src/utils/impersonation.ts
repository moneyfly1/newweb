/**
 * 管理员「以用户身份查看」的 per-tab 会话（根治跨标签页身份串味）。
 *
 * 背景：旧实现把「被观察用户的 token/refresh_token/user_info」写进同源 localStorage，
 * 而 localStorage 是所有标签页共享的 —— 管理员自己的后台标签页一刷新就会变成被观察用户，
 * 返回后台还需要把管理员的 token 再写回去（互相覆盖，且 refresh_token 容易串）。
 *
 * 新方案：
 *  · 旁观会话只存 **sessionStorage**（每个标签页独立）：
 *    { token, refresh_token, user_info, admin_snapshot: { token, refresh_token, user_info }, saved_at }
 *  · localStorage 里的管理员会话完全不动 → 其它管理员标签页/重启浏览器都不受影响；
 *  · 请求 token 优先级由 utils/request.ts 按「impersonation.token > localStorage.token」取；
 *  · 「返回后台」= 清掉本标签页的 sessionStorage 里的旁观会话，localStorage 里的管理员会话仍在。
 */
const SESSION_KEY = 'impersonation_session'

/** 兼容旧版本遗留的 localStorage 键（只在迁移/清理时读取） */
const LEGACY_ADMIN_TOKEN_KEY = 'admin_token'
const LEGACY_ADMIN_USER_KEY = 'admin_user'
const LEGACY_ADMIN_SESSION_KEY = 'admin_session'
const LEGACY_UNUSED_USER_KEY = 'user'

export interface ImpersonationUserInfo {
  id?: number
  username?: string
  email?: string
  is_admin?: boolean
  [key: string]: any
}

export interface AdminSnapshot {
  token: string
  refresh_token: string
  user_info: ImpersonationUserInfo | null
}

export interface ImpersonationSession {
  token: string
  refresh_token: string
  user_info: ImpersonationUserInfo | null
  admin_snapshot: AdminSnapshot | null
  saved_at: number
}

function safeGet(storage: Storage | undefined, key: string): string {
  try {
    return storage?.getItem(key) || ''
  } catch {
    return ''
  }
}

function safeSet(storage: Storage | undefined, key: string, value: string): void {
  try {
    storage?.setItem(key, value)
  } catch {
    /* 隐私模式/存储满：静默失败，调用方按能力降级 */
  }
}

function safeRemove(storage: Storage | undefined, key: string): void {
  try {
    storage?.removeItem(key)
  } catch {
    /* ignore */
  }
}

function normalizeUserInfo(raw: unknown): ImpersonationUserInfo | null {
  if (!raw) return null
  if (typeof raw === 'string') {
    try {
      return JSON.parse(raw)
    } catch {
      return null
    }
  }
  return typeof raw === 'object' ? (raw as ImpersonationUserInfo) : null
}

function normalizeSnapshot(raw: any): AdminSnapshot | null {
  if (!raw || typeof raw !== 'object') return null
  const token = typeof raw.token === 'string' ? raw.token : ''
  if (!token) return null
  return {
    token,
    refresh_token: typeof raw.refresh_token === 'string' ? raw.refresh_token : '',
    user_info: normalizeUserInfo(raw.user_info),
  }
}

/** 读取当前标签页的旁观会话；无会话/数据损坏时返回 null */
export function getImpersonation(): ImpersonationSession | null {
  const raw = safeGet(typeof sessionStorage === 'undefined' ? undefined : sessionStorage, SESSION_KEY)
  if (!raw) return null
  try {
    const parsed = JSON.parse(raw)
    if (!parsed || typeof parsed.token !== 'string' || !parsed.token) return null
    return {
      token: parsed.token,
      refresh_token: typeof parsed.refresh_token === 'string' ? parsed.refresh_token : '',
      user_info: normalizeUserInfo(parsed.user_info),
      admin_snapshot: normalizeSnapshot(parsed.admin_snapshot),
      saved_at: typeof parsed.saved_at === 'number' ? parsed.saved_at : 0,
    }
  } catch {
    return null
  }
}

export function isImpersonating(): boolean {
  return !!getImpersonation()
}

/**
 * 开始旁观：写 sessionStorage 的 per-tab 会话，**不碰 localStorage 的用户/管理员 token**。
 * @returns 写入后的会话；sessionStorage 不可用（极端隐私模式）时返回 null，调用方应提示。
 */
export function startImpersonation(input: {
  token: string
  refresh_token?: string
  user_info?: ImpersonationUserInfo | null
  admin_snapshot?: AdminSnapshot | null
  saved_at?: number
}): ImpersonationSession | null {
  if (!input?.token) return null
  const session: ImpersonationSession = {
    token: input.token,
    refresh_token: input.refresh_token || '',
    user_info: normalizeUserInfo(input.user_info),
    admin_snapshot: normalizeSnapshot(input.admin_snapshot),
    saved_at: input.saved_at || Date.now(),
  }
  safeSet(typeof sessionStorage === 'undefined' ? undefined : sessionStorage, SESSION_KEY, JSON.stringify(session))
  // 写不进去时读回来会是 null，用读回结果作为真实状态
  return getImpersonation()
}

export function clearImpersonation(): void {
  safeRemove(typeof sessionStorage === 'undefined' ? undefined : sessionStorage, SESSION_KEY)
}

/** 旁观会话 token 刷新后回写（只改 sessionStorage，管理员会话不受影响） */
export function updateImpersonationTokens(token: string, refreshToken?: string): void {
  const session = getImpersonation()
  if (!session || !token) return
  safeSet(
    typeof sessionStorage === 'undefined' ? undefined : sessionStorage,
    SESSION_KEY,
    JSON.stringify({ ...session, token, refresh_token: refreshToken || session.refresh_token }),
  )
}

/** fetchUser 拿到最新用户信息后回写旁观会话（不覆盖 localStorage.user_info） */
export function updateImpersonationUserInfo(userInfo: ImpersonationUserInfo | null): void {
  const session = getImpersonation()
  if (!session) return
  safeSet(
    typeof sessionStorage === 'undefined' ? undefined : sessionStorage,
    SESSION_KEY,
    JSON.stringify({ ...session, user_info: userInfo }),
  )
}

/* ============================================================================
 * 有效身份（请求 token / store 初始化共用）
 * ==========================================================================*/

/** 当前有效 access token：旁观会话优先，否则 localStorage 普通登录态 */
export function getEffectiveToken(): string {
  return getImpersonation()?.token || safeGet(typeof localStorage === 'undefined' ? undefined : localStorage, 'token')
}

/** 当前有效 refresh token：旁观会话优先 */
export function getEffectiveRefreshToken(): string {
  return (
    getImpersonation()?.refresh_token ||
    safeGet(typeof localStorage === 'undefined' ? undefined : localStorage, 'refresh_token')
  )
}

/** 当前有效用户信息：旁观会话优先，否则 localStorage.user_info */
export function getEffectiveUserInfo(): ImpersonationUserInfo | null {
  const session = getImpersonation()
  if (session?.user_info) return session.user_info
  return normalizeUserInfo(safeGet(typeof localStorage === 'undefined' ? undefined : localStorage, 'user_info'))
}

/* ============================================================================
 * 管理员快照 / 返回后台
 * ==========================================================================*/

/**
 * 从当前标签页的 localStorage 取管理员快照（管理员后台标签页发起旁观时用）。
 * 兼容旧版本写在 `admin_session` 里的 JSON，以及旧版 admin_token/admin_user。
 */
export function buildAdminSnapshotFromCurrentTab(): AdminSnapshot | null {
  const token = safeGet(typeof localStorage === 'undefined' ? undefined : localStorage, 'token')
  const refresh = safeGet(typeof localStorage === 'undefined' ? undefined : localStorage, 'refresh_token')
  const userInfo = normalizeUserInfo(safeGet(typeof localStorage === 'undefined' ? undefined : localStorage, 'user_info'))
  if (token) return { token, refresh_token: refresh, user_info: userInfo }

  // 旧版本兼容：admin_session JSON
  const legacyRaw = safeGet(typeof localStorage === 'undefined' ? undefined : localStorage, LEGACY_ADMIN_SESSION_KEY)
  if (legacyRaw) {
    try {
      const legacy = JSON.parse(legacyRaw)
      const legacySnapshot = normalizeSnapshot(legacy)
      if (legacySnapshot) return legacySnapshot
    } catch {
      /* ignore */
    }
  }
  const legacyToken = safeGet(typeof localStorage === 'undefined' ? undefined : localStorage, LEGACY_ADMIN_TOKEN_KEY)
  if (legacyToken) {
    const legacyUser = normalizeUserInfo(safeGet(typeof localStorage === 'undefined' ? undefined : localStorage, LEGACY_ADMIN_USER_KEY))
    return { token: legacyToken, refresh_token: '', user_info: legacyUser }
  }
  return null
}

/** 清理旧版本遗留的 localStorage 键（不碰新方案的 token/refresh_token/user_info） */
export function cleanupLegacyAdminKeys(): void {
  const storage = typeof localStorage === 'undefined' ? undefined : localStorage
  safeRemove(storage, LEGACY_ADMIN_TOKEN_KEY)
  safeRemove(storage, LEGACY_ADMIN_USER_KEY)
  safeRemove(storage, LEGACY_ADMIN_SESSION_KEY)
  safeRemove(storage, LEGACY_UNUSED_USER_KEY)
}

/**
 * 「以用户身份查看」的公共调用（admin/users 与 admin/subscriptions 共用）。
 *
 * 入参为 /admin/users/:id/login-as 的响应：成功时启动本标签页的 per-tab 旁观会话，
 * 并清理旧版遗留的 admin_session/admin_token 键；**不碰 localStorage 的管理员会话**。
 * 返回 false 表示当前环境不支持 sessionStorage（隐私模式等），调用方应提示。
 */
export function startImpersonationFromLoginAs(res: any): boolean {
  const data = res?.data || {}
  const started = startImpersonation({
    token: data.access_token,
    refresh_token: data.refresh_token,
    user_info: data.user,
    admin_snapshot: buildAdminSnapshotFromCurrentTab(),
  })
  if (!started) return false
  cleanupLegacyAdminKeys()
  return true
}

/** 是否还有旧版本遗留的管理员快照（用于部署升级后仍处于旁观态的老标签页） */
export function hasLegacyAdminKeys(): boolean {
  const storage = typeof localStorage === 'undefined' ? undefined : localStorage
  return !!(safeGet(storage, LEGACY_ADMIN_TOKEN_KEY) || safeGet(storage, LEGACY_ADMIN_SESSION_KEY))
}

/**
 * 结束旁观并回到管理员会话。
 * - 有快照：把管理员 token/refresh/user_info 写回 localStorage（与旧方案一致，管理员会话本来就在
 *   localStorage 里，这里只是确保快照完整），清掉本标签页 sessionStorage 的旁观会话；
 * - 无快照：只清旁观会话，返回 false，调用方提示重新登录。
 */
export function exitImpersonationToAdmin(): boolean {
  const session = getImpersonation()
  const snapshot = session?.admin_snapshot || null
  clearImpersonation()
  cleanupLegacyAdminKeys()
  if (!snapshot?.token) return false
  const storage = typeof localStorage === 'undefined' ? undefined : localStorage
  safeSet(storage, 'token', snapshot.token)
  safeSet(storage, 'refresh_token', snapshot.refresh_token || '')
  if (snapshot.user_info) {
    safeSet(storage, 'user_info', JSON.stringify(snapshot.user_info))
  } else {
    safeRemove(storage, 'user_info')
  }
  return true
}

/** 旧版本「返回后台」的兼容：把 legacy admin_token/admin_session 恢复到 localStorage 后清理 */
export function exitLegacyImpersonationToAdmin(): boolean {
  const storage = typeof localStorage === 'undefined' ? undefined : localStorage
  const snapshot = buildAdminSnapshotFromCurrentTab()
  cleanupLegacyAdminKeys()
  if (!snapshot?.token) return false
  safeSet(storage, 'token', snapshot.token)
  safeSet(storage, 'refresh_token', snapshot.refresh_token || '')
  if (snapshot.user_info) safeSet(storage, 'user_info', JSON.stringify(snapshot.user_info))
  return true
}
