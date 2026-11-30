/**
 * 白屏/崩溃兜底（P0）
 *
 * 场景：
 *  1) 发版后旧标签页里未加载过的路由 chunk 已被替换删除，动态 import 会 404/超时 →
 *     Vue Router 抛错、RouterView 永久空白（经典白屏）。
 *  2) 组件渲染期未捕获异常 → Vue 卸载该子树，页面局部/整体空白。
 *
 * 这里统一识别 chunk 加载失败并自动刷新一次（sessionStorage 防死循环），
 * 无法自动恢复时给一个不依赖 naive-ui 的顶部提示条，让用户手动刷新。
 */

const RELOAD_GUARD_KEY = 'cbl-chunk-reload-at'
/** 10s 内重复失败多半不是发版而是网络/服务异常，不再自动刷新，避免刷新死循环 */
const RELOAD_GUARD_WINDOW = 10_000
const BANNER_ID = 'cbl-error-banner'

const CHUNK_ERROR_PATTERNS = [
  'failed to fetch dynamically imported module',
  'error loading dynamically imported module',
  'importing a module script failed',
  'loading chunk',
  'chunkloaderror',
  'dynamically imported module',
]

function errorMessage(error: unknown): string {
  if (!error) return ''
  if (error instanceof Error) return error.message
  if (typeof error === 'string') return error
  const maybe = (error as { message?: unknown })?.message
  return typeof maybe === 'string' ? maybe : ''
}

/** 是否为「懒加载 chunk 拉取失败」（发版后旧标签页最典型） */
export function isChunkLoadError(error: unknown): boolean {
  const msg = errorMessage(error).toLowerCase()
  if (!msg) return false
  return CHUNK_ERROR_PATTERNS.some(p => msg.includes(p))
}

function lastReloadAt(): number {
  try {
    return Number(sessionStorage.getItem(RELOAD_GUARD_KEY) || 0) || 0
  } catch {
    return 0
  }
}

function markReloaded(): void {
  try {
    sessionStorage.setItem(RELOAD_GUARD_KEY, String(Date.now()))
  } catch {
    /* 隐私模式下 sessionStorage 不可用时只能尽量刷新一次 */
  }
}

/**
 * 顶部错误提示条：window/dialog 级别的兜底，不依赖 naive-ui Provider
 * （白屏时 Provider 可能还没挂载或已经崩掉）。
 */
export function showReloadBanner(message = '页面版本已更新，请刷新后继续操作'): void {
  if (typeof document === 'undefined' || !document.body) return
  if (document.getElementById(BANNER_ID)) return

  const bar = document.createElement('div')
  bar.id = BANNER_ID
  bar.setAttribute('role', 'alert')
  bar.style.cssText = [
    'position:fixed',
    'top:0',
    'left:0',
    'right:0',
    'z-index:2147483647',
    'display:flex',
    'align-items:center',
    'justify-content:center',
    'gap:12px',
    'padding:10px 16px',
    'background:#fff7e6',
    'border-bottom:1px solid #ffd591',
    'color:#874d00',
    'font-size:14px',
    'line-height:1.5',
    'font-family:system-ui,-apple-system,"Segoe UI",sans-serif',
    'box-shadow:0 2px 8px rgba(0,0,0,.08)',
  ].join(';')
  bar.textContent = message

  const btn = document.createElement('button')
  btn.type = 'button'
  btn.textContent = '立即刷新'
  btn.style.cssText = [
    'flex-shrink:0',
    'padding:4px 12px',
    'border:1px solid #d46b08',
    'border-radius:6px',
    'background:#d46b08',
    'color:#fff',
    'font-size:13px',
    'cursor:pointer',
  ].join(';')
  btn.addEventListener('click', () => window.location.reload())
  bar.appendChild(btn)
  document.body.appendChild(bar)
}

/**
 * chunk 加载失败处理：优先自动刷新（10s 内只刷一次），否则展示手动刷新入口。
 * `force` 用于「首次进入页面就失败」的场景，允许直接刷新。
 */
export function handleChunkLoadError(force = false): void {
  if (typeof window === 'undefined') return
  const now = Date.now()
  const last = lastReloadAt()
  if (!force && last && now - last < RELOAD_GUARD_WINDOW) {
    showReloadBanner()
    return
  }
  markReloaded()
  window.location.reload()
}
