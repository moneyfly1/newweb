/**
 * useClientDownloads —— 用户端「客户端下载」数据与交互的唯一实现。
 *
 * 背景：仪表盘（views/dashboard）与帮助中心（views/help）此前各写了一份
 * 客户端清单 + 显示过滤 + 平台判定 + 点击下载逻辑（约 130 行两份拷贝），
 * 经常一处改了另一处漏改。这里统一为一份：
 *   · clientCatalog：客户端清单（dashboard 用 iconUrl，help 用 desc，字段并集）
 *   · useClientDownloads(config)：基于公共配置计算各平台可见客户端、当前平台 tabs，
 *     以及「点击卡片 → 走 /download/gh 解析或直接打开」的统一行为。
 *
 * 两页只保留各自的配置来源（dashboard: clientConfig，help: config）与模板。
 */
import { computed, ref, watch, type Ref } from 'vue'
import { resolvePanDownloadUrl } from '@/utils/githubDownload'

export interface ClientItem {
  key: string
  name: string
  icon: string
  /** 本地图标（存在则优先显示；help 页只用 emoji） */
  iconUrl?: string
  /** GitHub 自动解析用的客户端 key（配了它即使没有 URL 也展示） */
  clientKey?: string
  /** macOS 双架构的第二配置键（Intel / Apple 芯片拆成两条） */
  armKey?: string
  /** 过滤后动态写入的架构标签 */
  chip?: string
  /** 说明文案（help 页展示） */
  desc?: string
  /** 自研客户端：用户端加「推荐」标签并高亮 */
  self?: boolean
}

export type ClientPlatform = 'windows' | 'android' | 'macos' | 'ios'

export interface ClientEntry extends ClientItem {
  url?: string
  auto?: boolean
  forcedArch?: string | null
}

/**
 * 客户端清单（windows/android/macos/ios）。
 * 注意：这里是两页字段的并集，dashboard 读取 iconUrl、help 读取 desc，互不影响。
 */
export const clientCatalog: Record<ClientPlatform, ClientItem[]> = {
  windows: [
    { key: 'client_mclash_windows_url', name: 'Mclash', icon: '🚀', self: true, desc: '官方自研客户端，方便好用，登录即自动同步订阅' },
    { key: 'client_clash_windows_url', name: 'Clash for Windows', icon: '🔵', iconUrl: '/client-icons/clash.png', desc: 'Clash 内核，支持多种协议' },
    { key: 'client_v2rayn_url', name: 'V2rayN', clientKey: 'v2rayN', icon: '🟢', iconUrl: '/client-icons/v2ray.png', desc: 'V2Ray 图形化客户端' },
    { key: 'client_clashparty_windows_url', name: 'Clash Party', clientKey: 'clash-party', icon: '🟣', iconUrl: '/client-icons/clash-party.png', desc: 'Clash Party GUI 客户端' },
    { key: 'client_clashverge_windows_url', name: 'Clash Verge', clientKey: 'clash-verge', icon: '🟣', iconUrl: '/client-icons/clash-party.png', desc: 'Clash Verge GUI 客户端' },
    { key: 'client_hiddify_windows_url', name: 'Hiddify', clientKey: 'hiddify-app', icon: '🟠', iconUrl: '/client-icons/hiddify.svg', desc: '多协议代理客户端' },
    { key: 'client_flclash_windows_url', name: 'FlClash', clientKey: 'FlClash', icon: '⚡', iconUrl: '/client-icons/flclash.png', desc: 'Flutter 跨平台 Clash 客户端' },
  ],
  android: [
    { key: 'client_mclash_android_url', name: 'Mclash', icon: '🚀', self: true, desc: '官方自研客户端，方便好用，登录即自动同步订阅' },
    { key: 'client_clash_android_url', name: 'Clash Meta', clientKey: 'clash-meta', icon: '🔵', iconUrl: '/client-icons/clash.png', desc: 'Android Clash 客户端' },
    { key: 'client_v2rayng_url', name: 'V2rayNG', clientKey: 'v2rayNG', icon: '🟢', iconUrl: '/client-icons/v2ray.png', desc: 'Android V2Ray 客户端' },
    { key: 'client_hiddify_android_url', name: 'Hiddify', clientKey: 'hiddify-app', icon: '🟠', iconUrl: '/client-icons/hiddify.svg', desc: 'Android 多协议客户端' },
    { key: 'client_flclash_android_url', name: 'FlClash', clientKey: 'FlClash', icon: '⚡', iconUrl: '/client-icons/flclash.png', desc: 'Android FlClash 客户端' },
  ],
  macos: [
    { key: 'client_mclash_macos_url', armKey: 'client_mclash_macos_arm_url', name: 'Mclash', icon: '🚀', self: true, desc: '官方自研客户端，方便好用，登录即自动同步订阅' },
    { key: 'client_flclash_macos_url', armKey: 'client_flclash_macos_arm_url', name: 'FlClash', clientKey: 'FlClash', icon: '⚡', iconUrl: '/client-icons/flclash.png', desc: 'macOS Clash 客户端' },
    { key: 'client_clashparty_macos_url', armKey: 'client_clashparty_macos_arm_url', name: 'Clash Party', clientKey: 'clash-party', icon: '🟣', iconUrl: '/client-icons/clash-party.png', desc: 'macOS Clash Party 客户端' },
    { key: 'client_clashverge_macos_url', armKey: 'client_clashverge_macos_arm_url', name: 'Clash Verge', clientKey: 'clash-verge', icon: '🟣', iconUrl: '/client-icons/clash-party.png', desc: 'macOS Clash Verge 客户端' },
    { key: 'client_v2rayn_macos_url', armKey: 'client_v2rayn_macos_arm_url', name: 'V2rayN', clientKey: 'v2rayN', icon: '🟢', iconUrl: '/client-icons/v2ray.png', desc: 'macOS V2Ray 客户端' },
    { key: 'client_hiddify_macos_url', armKey: 'client_hiddify_macos_arm_url', name: 'Hiddify', clientKey: 'hiddify-app', icon: '🟠', iconUrl: '/client-icons/hiddify.svg', desc: 'macOS 多协议客户端' },
  ],
  ios: [
    { key: 'client_shadowrocket_url', name: 'Shadowrocket', icon: '🚀', iconUrl: '/client-icons/shadowrocket.png', desc: '需外区 Apple ID 购买' },
    { key: 'client_stash_url', name: 'Stash', icon: '🟡', iconUrl: '/client-icons/stash.png', desc: '基于规则的代理客户端' },
  ],
}

function detectPlatform(): ClientPlatform {
  if (typeof navigator === 'undefined') return 'windows'
  const ua = navigator.userAgent.toLowerCase()
  const platform = navigator.platform?.toLowerCase() || ''
  if (/iphone|ipad|ipod/.test(ua)) return 'ios'
  if (/android/.test(ua)) return 'android'
  if (platform.includes('mac')) return 'macos'
  return 'windows'
}

export function useClientDownloads(config: Ref<Record<string, string>>) {
  const activeClientTab = ref<ClientPlatform>('windows')
  const downloadingKey = ref('')

  // 显示规则：配置了 URL 的客户端，或配置了 clientKey（GitHub 自动解析）的客户端都显示；
  // macOS 配置了 armKey 的拆分为 Intel / Apple 芯片两个下载选项。
  const filterClients = (list: ClientItem[]): ClientEntry[] => {
    const out: ClientEntry[] = []
    list.forEach((raw) => {
      const c = raw
      const url = config.value[c.key] || ''
      const armUrl = c.armKey ? (config.value[c.armKey] || '') : ''
      const showIntel = url || c.clientKey
      const showArm = c.armKey && (armUrl || c.clientKey)
      if (showIntel) {
        out.push({
          ...c, url,
          auto: !url || String(url).startsWith('pan://'),
          chip: c.armKey ? 'Intel' : '',
          forcedArch: c.armKey ? 'intel' : null,
        })
      }
      if (showArm) {
        out.push({
          ...c, key: c.armKey as string, url: armUrl,
          auto: !armUrl || String(armUrl).startsWith('pan://'),
          chip: 'Apple 芯片',
          forcedArch: 'apple',
        })
      }
    })
    return out
  }

  const windowsClients = computed(() => filterClients(clientCatalog.windows))
  const androidClients = computed(() => filterClients(clientCatalog.android))
  const macClients = computed(() => filterClients(clientCatalog.macos))
  const iosClients = computed(() => filterClients(clientCatalog.ios))

  /** 仪表盘口径：过滤后是否有任何可展示的客户端 */
  const hasAnyClientUrl = computed(() =>
    windowsClients.value.length || androidClients.value.length || macClients.value.length || iosClients.value.length
  )

  /** 帮助页口径（保持原实现）：清单中是否存在已配置 URL 或 clientKey 的客户端 */
  const hasAnyClient = computed(() =>
    Object.values(clientCatalog).flat().some(c => config.value[c.key] || c.clientKey)
  )

  const detectedPlatform = computed<ClientPlatform>(detectPlatform)

  const clientTabSource = computed(() => [
    { name: 'windows' as const, label: 'Windows', clients: windowsClients.value },
    { name: 'android' as const, label: 'Android', clients: androidClients.value },
    { name: 'macos' as const, label: 'macOS', clients: macClients.value },
    { name: 'ios' as const, label: 'iOS', clients: iosClients.value },
  ].filter(t => t.clients.length))

  const preferredClientTab = computed<ClientPlatform>(() => {
    if (clientTabSource.value.some(t => t.name === detectedPlatform.value)) return detectedPlatform.value
    return clientTabSource.value[0]?.name || 'windows'
  })

  const clientTabs = computed(() => {
    const preferred = preferredClientTab.value
    return [...clientTabSource.value].sort((a, b) => {
      if (a.name === preferred) return -1
      if (b.name === preferred) return 1
      return 0
    })
  })

  const currentClientTabLabel = computed(() => {
    const tab = clientTabSource.value.find(t => t.name === activeClientTab.value)
    return tab ? `当前系统：${tab.label}` : ''
  })

  watch(preferredClientTab, (tab) => {
    activeClientTab.value = tab
  }, { immediate: true })

  /**
   * 客户端点击：统一走后端解析（VPS 查 GitHub 最新版 + 国内加速镜像 302 直链）
   * - 配置值为 pan:// 或为空 → /download/gh?key=<配置键>（后端自动检测版本+匹配架构+加代理）
   * - 配置值为普通 URL → 直接用
   */
  const handleClientClick = async (c: ClientEntry) => {
    if (downloadingKey.value) return
    const needAuto = !c.url || String(c.url).startsWith('pan://')
    if (needAuto) {
      downloadingKey.value = c.key
      try {
        // key 用配置键（arm 分支已是 *_macos_arm_url 等），后端按平台/架构匹配
        window.open(`/api/v1/download/gh?key=${encodeURIComponent(c.key)}`, '_blank')
      } finally {
        downloadingKey.value = ''
      }
      return
    }
    if (c.url) window.open(resolvePanDownloadUrl(c.url), '_blank')
  }

  return {
    clientCatalog,
    windowsClients,
    androidClients,
    macClients,
    iosClients,
    hasAnyClientUrl,
    hasAnyClient,
    detectedPlatform,
    clientTabSource,
    preferredClientTab,
    clientTabs,
    currentClientTabLabel,
    activeClientTab,
    downloadingKey,
    handleClientClick,
    filterClients,
  }
}

export default useClientDownloads
