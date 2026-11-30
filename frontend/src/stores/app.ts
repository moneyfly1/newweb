import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import type { GlobalThemeOverrides } from 'naive-ui'

interface ThemeConfig {
  primary: string
  success: string
  warning: string
  danger: string
  info: string
  bg: string
  bgPage: string
  text: string
  textSecondary: string
  border: string
  sidebarBg: string
  sidebarText: string
  sidebarHover: string
  sidebarActive: string
}

interface ThemeOption {
  value: string
  label: string
  color: string
}

const themeConfigs: Record<string, ThemeConfig> = {
  indigo: {
    primary: '#4f46e5', success: '#059669', warning: '#d97706', danger: '#dc2626', info: '#6b7280',
    bg: '#ffffff', bgPage: '#e6ebf3', text: '#0f172a', textSecondary: '#64748b', border: '#e2e8f0',
    sidebarBg: '#f1f5f9', sidebarText: '#334155', sidebarHover: '#e2e8f0', sidebarActive: '#4f46e5',
  },
  sky: {
    primary: '#0284c7', success: '#059669', warning: '#d97706', danger: '#dc2626', info: '#64748b',
    bg: '#ffffff', bgPage: '#e6eef8', text: '#0f172a', textSecondary: '#475569', border: '#e0f2fe',
    sidebarBg: '#f0f9ff', sidebarText: '#0c4a6e', sidebarHover: '#e0f2fe', sidebarActive: '#0284c7',
  },
  teal: {
    primary: '#0f766e', success: '#059669', warning: '#d97706', danger: '#dc2626', info: '#64748b',
    bg: '#ffffff', bgPage: '#e4f1ec', text: '#0f172a', textSecondary: '#475569', border: '#ccfbf1',
    sidebarBg: '#f0fdfa', sidebarText: '#134e4a', sidebarHover: '#ccfbf1', sidebarActive: '#0f766e',
  },
  mint: {
    primary: '#0d948d', success: '#059669', warning: '#d97706', danger: '#dc2626', info: '#64748b',
    bg: '#ffffff', bgPage: '#e5f2e9', text: '#0f172a', textSecondary: '#475569', border: '#d1fae5',
    sidebarBg: '#f5fdf8', sidebarText: '#14532d', sidebarHover: '#d1fae5', sidebarActive: '#0d948d',
  },
  amber: {
    primary: '#b45309', success: '#059669', warning: '#d97706', danger: '#dc2626', info: '#78716c',
    bg: '#ffffff', bgPage: '#f5ecdc', text: '#1c1917', textSecondary: '#625D56', border: '#fef3c7',
    sidebarBg: '#fffbeb', sidebarText: '#78350f', sidebarHover: '#fef3c7', sidebarActive: '#b45309',
  },
  rose: {
    primary: '#be185d', success: '#059669', warning: '#d97706', danger: '#dc2626', info: '#6b7280',
    bg: '#ffffff', bgPage: '#f5e6ec', text: '#1a0f14', textSecondary: '#574750', border: '#fce7f3',
    sidebarBg: '#fdf2f8', sidebarText: '#831843', sidebarHover: '#fce7f3', sidebarActive: '#be185d',
  },
  slate: {
    primary: '#374151', success: '#059669', warning: '#d97706', danger: '#dc2626', info: '#6b7280',
    bg: '#ffffff', bgPage: '#e8ebf0', text: '#111827', textSecondary: '#6b7280', border: '#e5e7eb',
    sidebarBg: '#f3f4f6', sidebarText: '#374151', sidebarHover: '#e5e7eb', sidebarActive: '#374151',
  },
  midnight: {
    primary: '#a78bfa', success: '#34d399', warning: '#fbbf24', danger: '#f87171', info: '#9ca3af',
    bg: '#1a1a2e', bgPage: '#12121f', text: '#e2e8f0', textSecondary: '#94a3b8', border: '#4a4a68',
    sidebarBg: '#12121f', sidebarText: '#c4b5fd', sidebarHover: '#1e1e35', sidebarActive: '#a78bfa',
  },
}

const availableThemes: ThemeOption[] = [
  { value: 'indigo', label: '靛蓝', color: '#4f46e5' },
  { value: 'sky', label: '天空', color: '#0284c7' },
  { value: 'teal', label: '青碧', color: '#0f766e' },
  { value: 'mint', label: '薄荷', color: '#0d948d' },
  { value: 'amber', label: '琥珀', color: '#b45309' },
  { value: 'rose', label: '玫瑰', color: '#be185d' },
  { value: 'slate', label: '岩灰', color: '#374151' },
  { value: 'midnight', label: '午夜', color: '#a78bfa' },
  { value: 'auto', label: '跟随系统', color: '#6b7280' },
]

const darkThemes = new Set(['midnight'])

function resolveTheme(theme: string): string {
  if (theme === 'auto') {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'midnight' : 'indigo'
  }
  return theme
}

function getThemeConfig(theme: string): ThemeConfig {
  const resolved = resolveTheme(theme)
  return themeConfigs[resolved] || themeConfigs.indigo
}

function withAlpha(color: string, alpha: number): string {
  const a = Math.round(Math.min(Math.max(alpha, 0), 1) * 255).toString(16).padStart(2, '0')
  if (/^#[0-9a-fA-F]{6}$/.test(color)) return `${color}${a}`
  if (/^#[0-9a-fA-F]{3}$/.test(color)) {
    const hex = color.slice(1).split('').map(c => c + c).join('')
    return `#${hex}${a}`
  }
  return color
}

// 数据行之间的分隔线颜色。
//
// 为什么不用 --border-color：主题里的 border 是给卡片/面板描边用的，
// 多数主题取的是极浅的同色系（#e2e8f0、#e0f2fe、#fce7f3 …），铺在白色行背景上
// 几乎看不见——后台各种列表「行与行之间的网格线看不清」就是这个原因。
// 表格和列表的行分隔线改用「正文色 + 透明度」推导：与主题同源、在 8 套主题
// （含暗色）下都保持一致的可见度，也不用逐个主题去调。
function tableDividerColor(config: ThemeConfig): string {
  return withAlpha(config.text, isDarkBackground(config.bg) ? 0.36 : 0.32)
}

// 列与列之间的竖线。比行分隔线略淡：读表时主要靠「行与行」的边界定位，
// 竖线太重会让整张表看起来像电子表格。
function tableColumnDividerColor(config: ThemeConfig): string {
  return withAlpha(config.text, isDarkBackground(config.bg) ? 0.28 : 0.24)
}

function buildNaiveOverrides(config: ThemeConfig): GlobalThemeOverrides {
  const primarySoft = withAlpha(config.primary, 0.08)
  const primaryHover = withAlpha(config.primary, 0.12)
  const primaryActive = withAlpha(config.primary, 0.18)
  const primaryStrong = withAlpha(config.primary, 0.24)
  const divider = tableDividerColor(config)

  return {
    common: {
      primaryColor: config.primary,
      primaryColorHover: withAlpha(config.primary, 0.82),
      primaryColorPressed: withAlpha(config.primary, 0.7),
      primaryColorSuppl: config.primary,
      successColor: config.success,
      warningColor: config.warning,
      errorColor: config.danger,
      infoColor: config.info,
      bodyColor: config.bg,
      cardColor: config.bg,
      modalColor: config.bg,
      popoverColor: config.bg,
      tableColor: config.bg,
      inputColor: config.bg,
      baseColor: config.bg,
      textColorBase: config.text,
      textColor1: config.text,
      textColor2: config.textSecondary,
      textColor3: config.textSecondary,
      placeholderColor: withAlpha(config.textSecondary, 0.78),
      placeholderColorDisabled: withAlpha(config.textSecondary, 0.52),
      borderColor: config.border,
      dividerColor: config.border,
      borderRadius: '8px',
      borderRadiusSmall: '6px',
      fontSizeSmall: '13px',
      fontSizeMedium: '14px',
      fontSizeLarge: '15px',
      fontWeightStrong: '600',
    },
    Menu: {
      color: config.sidebarBg,
      itemColorHover: primarySoft,
      itemColorActive: primaryActive,
      itemColorActiveHover: primaryStrong,
      itemColorActiveCollapsed: primaryActive,
      itemTextColor: config.sidebarText,
      itemTextColorHover: config.text,
      itemTextColorActive: config.text,
      itemTextColorActiveHover: config.text,
      itemTextColorChildActive: config.text,
      itemTextColorChildActiveHover: config.text,
      itemIconColor: config.textSecondary,
      itemIconColorHover: config.text,
      itemIconColorActive: config.text,
      itemIconColorActiveHover: config.text,
      itemIconColorChildActive: config.text,
      itemIconColorChildActiveHover: config.text,
      arrowColor: config.textSecondary,
      arrowColorHover: config.text,
      arrowColorActive: config.text,
      arrowColorActiveHover: config.text,
      arrowColorChildActive: config.text,
      arrowColorChildActiveHover: config.text,
      groupTextColor: config.textSecondary,
    },
    DataTable: {
      // 行/列分隔线（含表头下边线、外框）——比卡片描边更清晰
      borderColor: divider,
      thColor: primarySoft,
      thColorHover: primaryHover,
      thColorSorting: primaryHover,
      tdColor: config.bg,
      tdColorHover: primaryHover,
      tdColorSorting: primarySoft,
      tdTextColor: config.text,
      thTextColor: config.text,
      thIconColorActive: config.primary,
      borderRadius: '10px',
    },
    List: {
      textColor: config.text,
      color: config.bg,
      colorHover: primaryHover,
      borderColor: divider,
      borderRadius: '10px',
    },
    Card: {
      color: config.bg,
      colorTarget: primarySoft,
      textColor: config.text,
      titleTextColor: config.text,
      borderColor: config.border,
      actionColor: primarySoft,
      borderRadius: '12px',
      paddingMedium: '20px',
    },
    Thing: {
      titleTextColor: config.text,
      textColor: config.textSecondary,
    },
    Tabs: {
      barColor: config.primary,
      tabTextColorLine: config.textSecondary,
      tabTextColorHoverLine: config.text,
      tabTextColorActiveLine: config.text,
      paneTextColor: config.text,
    },
    Tag: {
      borderRadius: '6px',
    },
    Button: {
      borderRadiusSmall: '6px',
      borderRadiusMedium: '8px',
      borderRadiusLarge: '10px',
    },
    Input: {
      borderRadius: '8px',
    },
  }
}

// 粗略判断 hex 背景色是否为暗色（midnight 等暗色主题）
function isDarkBackground(bg: string): boolean {
  const m = /^#([0-9a-fA-F]{6})$/.exec(bg)
  if (!m) return false
  const n = parseInt(m[1], 16)
  const r = (n >> 16) & 0xff
  const g = (n >> 8) & 0xff
  const b = n & 0xff
  // 感知亮度（YIQ）
  return (r * 299 + g * 587 + b * 114) / 1000 < 128
}

function applyCSSVariables(config: ThemeConfig) {
  const root = document.documentElement
  const dark = isDarkBackground(config.bg)
  const vars: Record<string, string> = {
    '--primary-color': config.primary,
    '--success-color': config.success,
    '--warning-color': config.warning,
    '--danger-color': config.danger,
    '--info-color': config.info,
    '--bg-color': config.bg,
    '--bg-page-color': config.bgPage,
    '--text-color': config.text,
    '--text-color-secondary': config.textSecondary,
    '--border-color': config.border,
    // 数据行分隔线（表格/列表/移动端卡片行），见 tableDividerColor 注释
    '--table-divider-color': tableDividerColor(config),
    '--table-column-divider-color': tableColumnDividerColor(config),
    '--primary-color-soft': withAlpha(config.primary, 0.08),
    '--primary-color-hover': withAlpha(config.primary, 0.12),
    '--primary-color-active': withAlpha(config.primary, 0.2),
    '--list-hover-color': withAlpha(config.primary, 0.12),
    '--list-active-color': withAlpha(config.primary, 0.2),
    '--sidebar-bg': config.sidebarBg,
    '--sidebar-text': config.sidebarText,
    '--sidebar-hover': config.sidebarHover,
    '--sidebar-active': config.sidebarActive,
    '--radius-sm': '6px',
    '--radius-md': '8px',
    '--radius-lg': '12px',
    // 统一品牌渐变（此前 10+ 文件各自硬编码 #667eea→#764ba2 等，暗色主题下刺眼）
    '--brand-gradient': dark
      ? 'linear-gradient(135deg, #4c1d95 0%, #6d28d9 100%)'
      : 'linear-gradient(135deg, #667eea 0%, #764ba2 100%)',
  }
  for (const [k, v] of Object.entries(vars)) {
    root.style.setProperty(k, v)
  }
  document.body.style.backgroundColor = config.bgPage
  document.body.style.color = config.text
  applyThemeColor(config)
}

// 动态状态栏颜色（移动端浏览器/WebApp，跟随主题明暗）
function applyThemeColor(config: ThemeConfig) {
  const dark = isDarkBackground(config.bg)
  let meta = document.head.querySelector('meta[name="theme-color"]') as HTMLMetaElement | null
  if (!meta) {
    meta = document.createElement('meta')
    meta.setAttribute('name', 'theme-color')
    document.head.appendChild(meta)
  }
  meta.setAttribute('content', dark ? config.bg : config.bgPage)
}

export const useAppStore = defineStore('app', () => {
  const currentTheme = ref(localStorage.getItem('cboard-theme') || 'indigo')
  const sidebarCollapsed = ref(false)
  const isMobile = ref(false)
  const mobileMenuOpen = ref(false)
  const viewMode = ref<'table' | 'grid'>((localStorage.getItem('cboard-view-mode') as 'table' | 'grid') || 'table')

  const isDark = computed(() => {
    const resolved = resolveTheme(currentTheme.value)
    return darkThemes.has(resolved)
  })

  const themeOverrides = computed<GlobalThemeOverrides>(() => {
    const config = getThemeConfig(currentTheme.value)
    return buildNaiveOverrides(config)
  })

  function setTheme(theme: string) {
    currentTheme.value = theme
    localStorage.setItem('cboard-theme', theme)
    const config = getThemeConfig(theme)
    applyCSSVariables(config)
  }

  function toggleTheme() {
    setTheme(isDark.value ? 'indigo' : 'midnight')
  }

  function setViewMode(mode: 'table' | 'grid') {
    viewMode.value = mode
    localStorage.setItem('cboard-view-mode', mode)
  }

  function toggleViewMode() {
    setViewMode(viewMode.value === 'table' ? 'grid' : 'table')
  }

  /**
   * 是否使用移动端布局。
   *
   * 只看 innerWidth 的旧判定在「手机横屏」时会误判：横屏 iPhone 视口约 844×390，
   * 宽度 ≥768 于是切成桌面布局 —— 220px 侧栏 + 24px 内容内边距，底部 tabbar 与
   * App 顶栏全部消失，可用高度只剩 390px。
   *
   * 这里补一个「触屏 + 视口很矮（横屏）」的判定：触摸设备（pointer: coarse）且
   * 可视高度 ≤500px 时仍按移动端处理。桌面浏览器（pointer: fine）不受影响；
   * 平板横屏（1024×768）高度足够，也不会被误判。
   */
  function computeIsMobile(): boolean {
    if (typeof window === 'undefined') return false
    const coarse = typeof window.matchMedia === 'function'
      && window.matchMedia('(pointer: coarse)').matches
    if (coarse && window.innerHeight > 0 && window.innerHeight <= 500) return true
    return window.innerWidth < 768
  }

  function checkMobile() {
    isMobile.value = computeIsMobile()
    if (isMobile.value) sidebarCollapsed.value = true
    // 标记根元素：组件 scoped 样式无法改写全局媒体查询时，可用
    // html.is-mobile-layout 选择器按「当前是否移动布局」分流（本轮全局样式已用
    // 扩展后的媒体查询覆盖横屏，这个类名作为显式钩子留给组件级样式/调试使用）。
    if (typeof document !== 'undefined') {
      document.documentElement.classList.toggle('is-mobile-layout', isMobile.value)
    }
  }

  let resizeHandler: (() => void) | null = null
  let mediaHandler: ((e: MediaQueryListEvent) => void) | null = null
  let resizeTimer: ReturnType<typeof setTimeout> | null = null

  function initApp() {
    applyCSSVariables(getThemeConfig(currentTheme.value))
    checkMobile()
    resizeHandler = () => {
      if (resizeTimer) clearTimeout(resizeTimer)
      resizeTimer = setTimeout(() => checkMobile(), 150)
    }
    window.addEventListener('resize', resizeHandler)
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    mediaHandler = () => {
      if (currentTheme.value === 'auto') {
        applyCSSVariables(getThemeConfig('auto'))
      }
    }
    mq.addEventListener('change', mediaHandler)
  }

  function cleanup() {
    if (resizeTimer) clearTimeout(resizeTimer)
    if (resizeHandler) window.removeEventListener('resize', resizeHandler)
    if (mediaHandler) {
      window.matchMedia('(prefers-color-scheme: dark)').removeEventListener('change', mediaHandler)
    }
  }

  function initTheme() { initApp() }
  function toggleSidebar() { sidebarCollapsed.value = !sidebarCollapsed.value }
  function toggleMobileMenu() { mobileMenuOpen.value = !mobileMenuOpen.value }
  function closeMobileMenu() { mobileMenuOpen.value = false }

  return {
    currentTheme, isDark, sidebarCollapsed, isMobile, mobileMenuOpen, viewMode,
    themeOverrides, availableThemes,
    setTheme, toggleTheme, toggleSidebar, toggleMobileMenu, closeMobileMenu,
    setViewMode, toggleViewMode,
    initTheme, initApp, cleanup, checkMobile,
  }
})
