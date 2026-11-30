import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import { handleChunkLoadError, isChunkLoadError, showReloadBanner } from './utils/errorBoundary'
import './assets/styles/global.scss'

const app = createApp(App)

// 全局兜底 1：渲染/生命周期里未捕获的异常统一记录，避免只留一行控制台错误。
// 生产构建会 drop_console，这里额外保留一份内存记录，便于线上排查时通过
// window.__lastVueError 读取（配合错误提示条）。
app.config.errorHandler = (err, _instance, info) => {
  ;(window as any).__lastVueError = { error: err, info, at: Date.now() }
  if (isChunkLoadError(err)) {
    handleChunkLoadError()
    return
  }
  console.error('[vue-error]', info, err)
  // 首屏/关键页面渲染失败时给出可操作的提示，而不是留一块白屏
  showReloadBanner('页面加载出现问题，请刷新重试；若持续出现请联系客服')
}

// 全局兜底 2：发版后旧标签页懒加载 chunk 404 → Vite 会派发 vite:preloadError。
// 阻止默认抛错，走「自动刷新一次 + 手动刷新提示」流程。
window.addEventListener('vite:preloadError', (event) => {
  event.preventDefault()
  handleChunkLoadError()
})

// 全局兜底 3：未被 catch 的 Promise 拒绝（例如动态 import 在守卫外失败）
window.addEventListener('unhandledrejection', (event) => {
  if (isChunkLoadError(event.reason)) {
    event.preventDefault()
    handleChunkLoadError()
  }
})

app.use(createPinia())
app.use(router)
app.mount('#app')
