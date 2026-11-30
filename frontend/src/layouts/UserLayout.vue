<template>
  <div class="user-layout-root">
  <a href="#main-content" class="skip-to-content">跳到主内容</a>
  <!-- Desktop Layout -->
  <n-layout has-sider style="height: 100%" v-if="!appStore.isMobile">
    <n-layout-sider bordered :collapsed="appStore.sidebarCollapsed" collapse-mode="width" :collapsed-width="64" :width="220" show-trigger @collapse="appStore.sidebarCollapsed = true" @expand="appStore.sidebarCollapsed = false">
      <div class="logo" @click="router.push('/')">
        <span v-if="!appStore.sidebarCollapsed">CBoard</span>
        <span v-else>C</span>
      </div>
      <n-menu :collapsed="appStore.sidebarCollapsed" :collapsed-width="64" :options="menuOptions" :value="activeKey" @update:value="handleMenuClick" />
    </n-layout-sider>
    <n-layout>
      <n-layout-header bordered class="desktop-header">
        <div style="font-size: 16px; font-weight: 500;">{{ currentTitle }}</div>
        <n-space align="center">
          <n-badge :value="unreadCount" :max="99">
            <n-button quaternary circle @click="router.push('/notifications')" aria-label="工单通知">
              <template #icon><n-icon><notifications-outline /></n-icon></template>
            </n-button>
          </n-badge>
          <n-dropdown :options="userMenuOptions" @select="handleUserMenu">
            <n-button quaternary>{{ userStore.userInfo?.username || '用户' }}</n-button>
          </n-dropdown>
        </n-space>
      </n-layout-header>
      <!-- Admin return banner -->
      <div v-if="isAdminViewing" class="admin-return-banner" @click="returnToAdmin">
        <n-icon :size="16"><shield-outline /></n-icon>
        <span>正在以用户身份浏览 · 点击返回管理后台</span>
      </div>
      <n-layout-content content-style="padding: 24px;" :native-scrollbar="false">
        <div id="main-content" tabindex="-1">
          <router-view v-slot="{ Component }">
            <transition name="page-slide" mode="out-in">
              <keep-alive :include="cachedViewNames" :max="8">
                <component :is="Component" :key="route.name" />
              </keep-alive>
            </transition>
          </router-view>
        </div>
      </n-layout-content>
    </n-layout>
  </n-layout>
<!-- MOBILE_SECTION -->
  <!-- Mobile Layout -->
  <n-layout style="height: 100%" v-else>
    <n-layout-header bordered class="mobile-header">
      <span class="mobile-logo">{{ currentTitle }}</span>
      <div class="mobile-header-right">
        <n-badge :value="unreadCount" :max="99" :offset="[-4, 4]">
          <n-button quaternary circle size="small" @click="router.push('/notifications')" aria-label="工单通知">
            <template #icon><n-icon :size="20"><notifications-outline /></n-icon></template>
          </n-button>
        </n-badge>
        <n-button quaternary circle size="small" @click="showMobileMore = true" aria-label="更多功能">
          <template #icon><n-icon :size="20"><ellipsis-horizontal-outline /></n-icon></template>
        </n-button>
      </div>
    </n-layout-header>
    <!-- Admin return banner -->
    <div v-if="isAdminViewing" class="admin-return-banner" @click="returnToAdmin">
      <n-icon :size="16"><shield-outline /></n-icon>
      <span>正在以用户身份浏览 · 点击返回管理后台</span>
    </div>
    <n-layout-content
      class="user-mobile-content"
      content-style="padding: 0; padding-bottom: calc(72px + env(safe-area-inset-bottom));"
      :native-scrollbar="false"
    >
      <div id="main-content" tabindex="-1">
        <router-view v-slot="{ Component }">
          <transition name="page-slide" mode="out-in">
            <keep-alive :include="cachedViewNames" :max="8">
              <component :is="Component" :key="route.name" />
            </keep-alive>
          </transition>
        </router-view>
      </div>
    </n-layout-content>
    <div class="mobile-tabbar">
      <div v-for="tab in mobileTabs" :key="tab.key" class="mobile-tab" :class="{ active: activeTabKey === tab.key }" @click="handleMenuClick(tab.key)">
        <n-icon :size="22" :component="tab.icon" />
        <span class="mobile-tab-label">{{ tab.label }}</span>
      </div>
    </div>
    <n-drawer v-model:show="showMobileMore" placement="bottom" :height="'min(76vh, 520px)'" :style="appStore.isMobile ? { margin: '0 12px 12px', borderRadius: '8px', overflow: 'hidden' } : undefined" closable>
      <n-drawer-content title="更多">
        <div class="mobile-more-grid">
          <div v-for="item in moreMenuItems" :key="item.key" class="mobile-more-item" @click="handleMoreClick(item.key)">
            <div class="mobile-more-icon"><n-icon :size="24" :component="item.icon" /></div>
            <span class="mobile-more-label">{{ item.label }}</span>
          </div>
        </div>
        <div class="mobile-theme-section">
          <div class="mobile-theme-label">主题</div>
          <div class="mobile-theme-grid">
            <div
              v-for="t in appStore.availableThemes"
              :key="t.value"
              class="mobile-theme-dot"
              :class="{ active: appStore.currentTheme === t.value }"
              :style="{ background: t.color }"
              @click="appStore.setTheme(t.value)"
            >
              <span class="mobile-theme-dot-label">{{ t.label }}</span>
            </div>
          </div>
        </div>
      </n-drawer-content>
    </n-drawer>
  </n-layout>

  <!-- Theme Picker Drawer（公共组件：与 AdminLayout 共用） -->
  <ThemePickerDrawer v-model:show="showThemeDrawer" />
  </div>
</template>
<!-- SCRIPT_SECTION -->
<script setup lang="ts">
import { computed, ref, h, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { NIcon, useMessage } from 'naive-ui'
import {
  HomeOutline, CloudOutline, CartOutline, StorefrontOutline,
  ChatbubblesOutline, ServerOutline, PhonePortraitOutline, PeopleOutline,
  SettingsOutline, NotificationsOutline, EllipsisHorizontalOutline,
  LogOutOutline, ShieldOutline, KeyOutline,
  TimeOutline, WalletOutline, HelpCircleOutline, GiftOutline, PricetagOutline,
  DocumentTextOutline, ShieldCheckmarkOutline,
} from '@vicons/ionicons5'
import { useAppStore } from '@/stores/app'
import ThemePickerDrawer from '@/components/ThemePickerDrawer.vue'
import { useUserStore } from '@/stores/user'
import { getUnreadCount } from '@/api/common'
import {
  exitImpersonationToAdmin,
  exitLegacyImpersonationToAdmin,
  hasLegacyAdminKeys,
  isImpersonating,
} from '@/utils/impersonation'

const router = useRouter()
const route = useRoute()
const appStore = useAppStore()
const userStore = useUserStore()
const message = useMessage()
// KeepAlive 缓存名单（按组件 name 匹配，路由懒加载时已在 router/index.ts 统一注入 name）。
// 只保留「在 onActivated 里会静默刷新数据」的页面：缓存后回来数据才不会变旧。
// 其余页面（Nodes/Devices/Invite/Settings/Coupons/Redeem/MysteryBox/Notifications/LoginHistory）
// 目前只有 onMounted、没有激活刷新，缓存后重新进入将不再重拉数据 —— 保持原先「不缓存」的
// 既有行为，待对应页面补上 onActivated 刷新后再加回名单。
// 支付结果页（PaymentReturn）必须保持不缓存。
const cachedViewNames = ['Dashboard', 'Subscription', 'Orders', 'Shop', 'Recharge']
const unreadCount = ref(0)
const showMobileMore = ref(false)

onMounted(async () => {
  try { const res: any = await getUnreadCount(); unreadCount.value = res.data?.unread_count ?? res.data?.count ?? 0 } catch {}
})

function renderIcon(icon: any) { return () => h(NIcon, null, { default: () => h(icon) }) }

const menuOptions = [
  { label: '仪表盘', key: 'Dashboard', icon: renderIcon(HomeOutline) },
  { label: '我的订阅', key: 'Subscription', icon: renderIcon(CloudOutline) },
  { label: '购买套餐', key: 'Shop', icon: renderIcon(StorefrontOutline) },
  { label: '我的订单', key: 'Orders', icon: renderIcon(CartOutline) },
  { label: '通知中心', key: 'Notifications', icon: renderIcon(NotificationsOutline) },
  { label: '工单', key: 'Tickets', icon: renderIcon(ChatbubblesOutline) },
  { label: '节点状态', key: 'Nodes', icon: renderIcon(ServerOutline) },
  { label: '我的设备', key: 'Devices', icon: renderIcon(PhonePortraitOutline) },
  { label: '邀请返利', key: 'Invite', icon: renderIcon(PeopleOutline) },
  { label: '我的优惠券', key: 'MyCoupons', icon: renderIcon(PricetagOutline) },
  { label: '卡密兑换', key: 'Redeem', icon: renderIcon(KeyOutline) },
  { label: '盲盒', key: 'MysteryBox', icon: renderIcon(GiftOutline) },
  { label: '充值', key: 'Recharge', icon: renderIcon(WalletOutline) },
  { label: '登录历史', key: 'LoginHistory', icon: renderIcon(TimeOutline) },
  { label: '帮助/下载', key: 'Help', icon: renderIcon(HelpCircleOutline) },
]

// Mobile: 5 main tabs at bottom
const mobileTabs = [
  { label: '首页', key: 'Dashboard', icon: HomeOutline },
  { label: '订阅', key: 'Subscription', icon: CloudOutline },
  { label: '商店', key: 'Shop', icon: StorefrontOutline },
  { label: '订单', key: 'Orders', icon: CartOutline },
  { label: '我的', key: 'Settings', icon: SettingsOutline },
]

// Mobile: more menu items (the rest)
const moreMenuItems = [
  { label: '通知中心', key: 'Notifications', icon: NotificationsOutline },
  { label: '工单', key: 'Tickets', icon: ChatbubblesOutline },
  { label: '节点状态', key: 'Nodes', icon: ServerOutline },
  { label: '我的设备', key: 'Devices', icon: PhonePortraitOutline },
  { label: '邀请返利', key: 'Invite', icon: PeopleOutline },
  { label: '我的优惠券', key: 'MyCoupons', icon: PricetagOutline },
  { label: '卡密兑换', key: 'Redeem', icon: KeyOutline },
  { label: '盲盒', key: 'MysteryBox', icon: GiftOutline },
  { label: '充值', key: 'Recharge', icon: WalletOutline },
  { label: '登录历史', key: 'LoginHistory', icon: TimeOutline },
  { label: '帮助/下载', key: 'Help', icon: HelpCircleOutline },
  { label: '服务条款', key: 'Tos', icon: DocumentTextOutline },
  { label: '隐私政策', key: 'Privacy', icon: ShieldCheckmarkOutline },
  ...(userStore.isAdmin ? [{ label: '管理后台', key: 'admin', icon: ShieldOutline }] : []),
  { label: '退出登录', key: 'logout', icon: LogOutOutline },
]

const activeKey = computed(() => route.name as string)

// 手机底部 tab 高亮分组：底部只有 5 个 tab，其余页面（通知/工单/节点/设备/邀请/优惠券…）
// 都从「我的」里的更多抽屉进入，统一点亮「我的」，避免进入这些页面后底部没有任何高亮。
const mobileTabGroup: Record<string, string> = {
  Dashboard: 'Dashboard',
  Subscription: 'Subscription',
  Shop: 'Shop',
  Orders: 'Orders',
  Settings: 'Settings',
}
const activeTabKey = computed(() => mobileTabGroup[String(route.name || '')] || 'Settings')
const currentTitle = computed(() => {
  const item = menuOptions.find(m => m.key === route.name)
  const mobileItem = mobileTabs.find(m => m.key === route.name)
  const moreItem = moreMenuItems.find(m => m.key === route.name)
  return item?.label || mobileItem?.label || moreItem?.label || 'CBoard'
})

function handleMenuClick(key: string) { router.push({ name: key }) }

function handleMoreClick(key: string) {
  showMobileMore.value = false
  if (key === 'logout') { handleLogout() }
  else if (key === 'admin') { router.push('/admin') }
  else { router.push({ name: key }) }
}

const showThemeDrawer = ref(false)

const userMenuOptions = computed(() => {
  const opts: any[] = [
    { label: '个人设置', key: 'settings' },
    { label: '切换主题', key: 'theme-picker' },
    { type: 'divider', key: 'd0' },
    { label: '服务条款', key: 'terms' },
    { label: '隐私政策', key: 'privacy' },
  ]
  if (userStore.isAdmin) opts.push({ label: '管理后台', key: 'admin' })
  opts.push({ type: 'divider', key: 'd1' }, { label: '退出登录', key: 'logout' })
  return opts
})

function handleUserMenu(key: string) {
  if (key === 'logout') { handleLogout() }
  else if (key === 'admin') { router.push('/admin') }
  else if (key === 'theme-picker') { showThemeDrawer.value = true }
  else if (key === 'settings') { router.push({ name: 'Settings' }) }
  else if (key === 'terms') { router.push({ name: 'Tos' }) }
  else if (key === 'privacy') { router.push({ name: 'Privacy' }) }
}

// 管理员「以用户身份查看」：新方案会话在 sessionStorage（per-tab），
// 旧版本遗留的 localStorage admin_token/admin_session 也识别（部署升级后的老标签页兼容）。
const isAdminViewing = computed(() => isImpersonating() || hasLegacyAdminKeys())

/**
 * 返回管理后台：
 * - 新方案：清掉本标签页 sessionStorage 里的旁观会话即可 —— localStorage 里的管理员会话
 *   从头到尾没有被覆盖，整页跳转 /admin 会以管理员身份重新初始化；
 * - 旧方案兼容：把 legacy admin_token/admin_session 快照恢复到 localStorage 后跳转；
 * - 快照缺失：提示重新登录（不再从 localStorage 恢复被观察用户 token）。
 */
function returnToAdmin() {
  if (isImpersonating()) {
    const restored = exitImpersonationToAdmin()
    if (!restored) {
      message.warning('管理员会话已失效，请重新登录')
      window.location.href = '/admin/login'
      return
    }
    window.location.href = '/admin'
    return
  }
  if (hasLegacyAdminKeys()) {
    const restored = exitLegacyImpersonationToAdmin()
    if (restored) {
      window.location.href = '/admin'
      return
    }
  }
  message.warning('管理员会话已失效，请重新登录')
  window.location.href = '/admin/login'
}

/**
 * 退出登录：旁观（以用户身份查看）时改为「结束旁观、返回后台」，
 * 不会把管理员的登录态一起登出（logout() 已改为旁观态只清本标签页会话）。
 */
function handleLogout() {
  if (isAdminViewing.value) {
    returnToAdmin()
    return
  }
  userStore.logout()
  router.push('/login')
}
</script>
<!-- STYLE_SECTION -->
<style scoped>
.user-layout-root { height: 100%; }
.logo { height: 56px; display: flex; align-items: center; justify-content: center; font-size: 20px; font-weight: bold; cursor: pointer; border-bottom: 1px solid var(--border-color, #e8e8e8); }
.desktop-header { height: 56px; display: flex; align-items: center; justify-content: space-between; padding: 0 24px; }

/* Mobile Header */
.mobile-header {
  position: sticky;
  top: 0;
  z-index: 90;
  height: 52px;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  padding: 0 12px;
  background: var(--bg-color, #fff);
}
.mobile-logo { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 17px; font-weight: 700; }
.mobile-header-right { display: flex; align-items: center; gap: 4px; }

/* Mobile Tab Bar */
.mobile-tabbar {
  position: fixed; bottom: 0; left: 0; right: 0; z-index: 100;
  height: calc(56px + env(safe-area-inset-bottom)); display: grid; grid-template-columns: repeat(5, 1fr); align-items: stretch;
  background: var(--bg-color, #fff); border-top: 1px solid var(--border-color, #e8e8e8);
  padding-bottom: env(safe-area-inset-bottom);
}
.mobile-tab {
  display: flex; flex-direction: column; align-items: center; justify-content: center;
  gap: 2px; min-width: 0; padding: 6px 0; cursor: pointer; color: var(--text-color-secondary, #666); transition: color 0.2s, background-color 0.2s;
}
.mobile-tab.active { color: var(--primary-color, var(--primary-color)); background: var(--primary-color-soft, rgba(102,126,234,0.08)); }
.mobile-tab-label { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12px; line-height: 1; }

/* Mobile More Menu */
.mobile-more-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 16px 10px; padding: 4px 0 8px; }
.mobile-more-item { display: flex; flex-direction: column; align-items: center; gap: 8px; cursor: pointer; }
.mobile-more-icon {
  width: 44px;
  height: 44px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--primary-color-soft, rgba(102,126,234,0.08));
  color: var(--primary-color, var(--primary-color));
}
.mobile-more-label { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12px; color: var(--text-color, #333); }

/* Mobile Theme Section */
.mobile-theme-section { margin-top: 16px; padding-top: 16px; border-top: 1px solid var(--border-color, #e8e8e8); }
.mobile-theme-label { font-size: 14px; font-weight: 500; margin-bottom: 12px; color: var(--text-color, #333); }
.mobile-theme-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; }
.mobile-theme-dot {
  width: 100%; aspect-ratio: 1; border-radius: 8px; cursor: pointer;
  display: flex; align-items: flex-end; justify-content: center; padding-bottom: 6px;
  border: 2px solid transparent; transition: background-color 0.2s ease, border-color 0.2s ease, color 0.2s ease, box-shadow 0.2s ease;
}
.mobile-theme-dot.active { border-color: var(--primary-color, var(--primary-color)); box-shadow: 0 0 0 2px var(--primary-color, var(--primary-color))33; }
.mobile-theme-dot-label { font-size: 10px; color: #fff; text-shadow: 0 1px 2px rgba(0,0,0,0.5); }

/* Admin Return Banner */
.admin-return-banner {
  display: flex; align-items: center; justify-content: center; gap: 8px;
  padding: 8px 16px; background: #ff9800; color: #fff; cursor: pointer;
  font-size: 13px; font-weight: 500;
}
.admin-return-banner:hover { background: #f57c00; }
</style>
