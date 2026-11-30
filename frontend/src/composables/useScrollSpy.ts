import { onActivated, onDeactivated, onMounted, onUnmounted, ref } from 'vue'
import { useAppStore } from '@/stores/app'

export interface UseScrollSpyOptions {
  /**
   * 目录项 id 列表（按页面从上到下顺序）。
   * 用函数返回而不是直接传数组：调用方可能是 props/computed，需要每次读取最新值。
   */
  ids: () => string[]
  /**
   * 高亮判定线（px）：元素顶部距视口顶部 <= offset 时，视为「当前项」。
   * 默认 130 —— 适配「52px 吸顶顶栏 + ~58px 目录条」的移动端布局。
   */
  offset?: number
  /**
   * 是否只在移动端启用滚动监听（目录条只在手机端渲染），默认 true。
   * 桌面端不监听、不高亮，避免无意义滚动计算。
   */
  mobileOnly?: boolean
}

/**
 * useScrollSpy —— 目录（TOC）滚动高亮 + 锚点跳转（法律条款页 / 帮助中心共用）。
 *
 * 从 `components/LegalArticle.vue` 与 `views/help/Index.vue` 两处重复实现中抽取，
 * 行为完全一致：
 *  · rAF 节流：滚动事件每帧最多计算一次；
 *  · 判定：取「顶部已越过 offset 线」的最后一个目录项；滚动到底时强制高亮最后一节
 *    （末节通常滚不到顶部，否则选中态会停在上一节）；
 *  · KeepAlive：onMounted / onActivated 绑定 scroll 监听，onDeactivated / onUnmounted 解绑，
 *    重复绑定由 scrollBound 标记防抖；
 *  · jumpTo(id)：先置 activeSection 再平滑滚动到该锚点（点击目录项立即高亮）。
 *
 * 用法：
 * ```ts
 * const { activeSection, jumpTo } = useScrollSpy({
 *   ids: () => props.tocSections.map(s => s.id),
 *   // offset / mobileOnly 可选
 * })
 * ```
 */
export function useScrollSpy(options: UseScrollSpyOptions) {
  const appStore = useAppStore()
  const offset = options.offset ?? 130
  const mobileOnly = options.mobileOnly ?? true

  const activeSection = ref(options.ids()[0] || '')

  let scrollBound = false
  let spyRaf = 0
  let disposed = false

  function updateActiveSection() {
    spyRaf = 0
    if (disposed) return
    const ids = options.ids()
    if (!ids.length) return
    if (mobileOnly && !appStore.isMobile) return
    let current = ids[0]
    for (const id of ids) {
      const el = document.getElementById(id)
      if (el && el.getBoundingClientRect().top <= offset) current = id
    }
    // 滚到底时高亮最后一节（末节通常滚不到顶部）
    if (window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 4) {
      current = ids[ids.length - 1]
    }
    activeSection.value = current
  }

  function onPageScroll() {
    if (!spyRaf) spyRaf = requestAnimationFrame(updateActiveSection)
  }

  function bindScroll() {
    if (scrollBound) return
    scrollBound = true
    window.addEventListener('scroll', onPageScroll, { passive: true })
    updateActiveSection()
  }

  function unbindScroll() {
    if (!scrollBound) return
    scrollBound = false
    window.removeEventListener('scroll', onPageScroll)
    if (spyRaf) {
      cancelAnimationFrame(spyRaf)
      spyRaf = 0
    }
  }

  /** 点击目录项：立即高亮并平滑滚动到该锚点 */
  function jumpTo(id: string) {
    activeSection.value = id
    document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  onMounted(bindScroll)
  onActivated(bindScroll)
  onDeactivated(unbindScroll)
  onUnmounted(() => {
    disposed = true
    unbindScroll()
  })

  return { activeSection, jumpTo, updateActiveSection }
}
