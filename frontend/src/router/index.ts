import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { handleChunkLoadError, isChunkLoadError } from '@/utils/errorBoundary'
import { exitImpersonationToAdmin, isImpersonating } from '@/utils/impersonation'

const rawViewLoaders = {
  Login: () => import('@/views/auth/Login.vue'),
  Register: () => import('@/views/auth/Register.vue'),
  ForgotPassword: () => import('@/views/auth/ForgotPassword.vue'),
  AdminLogin: () => import('@/views/admin/Login.vue'),
  UserLayout: () => import('@/layouts/UserLayout.vue'),
  AdminPromotions: () => import('@/views/admin/promotions/Index.vue'),
  AdminKnowledge: () => import('@/views/admin/knowledge/Index.vue'),
  Dashboard: () => import('@/views/dashboard/Index.vue'),
  Subscription: () => import('@/views/subscription/Index.vue'),
  Orders: () => import('@/views/order/Index.vue'),
  Shop: () => import('@/views/order/Shop.vue'),
  Tickets: () => import('@/views/ticket/Index.vue'),
  TicketDetail: () => import('@/views/ticket/Detail.vue'),
  Nodes: () => import('@/views/node/Index.vue'),
  Devices: () => import('@/views/device/Index.vue'),
  Invite: () => import('@/views/invite/Index.vue'),
  Settings: () => import('@/views/settings/Index.vue'),
  Help: () => import('@/views/help/Index.vue'),
  Tos: () => import('@/views/legal/Tos.vue'),
  Privacy: () => import('@/views/legal/Privacy.vue'),
  PaymentReturn: () => import('@/views/payment/Return.vue'),
  LoginHistory: () => import('@/views/history/Index.vue'),
  Notifications: () => import('@/views/notification/Index.vue'),
  MyCoupons: () => import('@/views/coupons/Index.vue'),
  Recharge: () => import('@/views/recharge/Index.vue'),
  Redeem: () => import('@/views/redeem/Index.vue'),
  MysteryBox: () => import('@/views/mystery-box/Index.vue'),
  AdminLayout: () => import('@/layouts/AdminLayout.vue'),
  AdminDashboard: () => import('@/views/admin/Dashboard.vue'),
  AdminUsers: () => import('@/views/admin/users/Index.vue'),
  AdminAbnormalUsers: () => import('@/views/admin/abnormal-users/Index.vue'),
  AdminOrders: () => import('@/views/admin/orders/Index.vue'),
  AdminPackages: () => import('@/views/admin/packages/Index.vue'),
  AdminNodes: () => import('@/views/admin/nodes/Index.vue'),
  AdminCustomNodes: () => import('@/views/admin/custom-nodes/Index.vue'),
  AdminConfigUpdate: () => import('@/views/admin/config-update/Index.vue'),
  AdminSubscriptions: () => import('@/views/admin/subscriptions/Index.vue'),
  AdminCoupons: () => import('@/views/admin/coupons/Index.vue'),
  AdminTickets: () => import('@/views/admin/tickets/Index.vue'),
  AdminLevels: () => import('@/views/admin/levels/Index.vue'),
  AdminRedeem: () => import('@/views/admin/redeem/Index.vue'),
  AdminInvites: () => import('@/views/admin/invites/Index.vue'),
  AdminMysteryBox: () => import('@/views/admin/mystery-box/Index.vue'),
  AdminSettings: () => import('@/views/admin/settings/Index.vue'),
  AdminAnnouncements: () => import('@/views/admin/announcements/Index.vue'),
  AdminStats: () => import('@/views/admin/stats/Index.vue'),
  AdminLogs: () => import('@/views/admin/logs/Index.vue'),
  AdminEmailQueue: () => import('@/views/admin/email-queue/Index.vue'),
  NotFound: () => import('@/views/NotFound.vue'),
} satisfies Record<string, () => Promise<unknown>>

/**
 * KeepAlive 的 include 按组件 name 匹配，而 <script setup> 未写 defineOptions 时
 * 组件名取自文件名 —— views 下各页面的 Index.vue 全部叫 "Index"，UserLayout/AdminLayout
 * 里按路由名写的 include 名单因此完全失效（切换菜单每次重挂载）。
 *
 * 这里在懒加载完成时给组件补上「路由名」作为 name（KeepAlive 取 name || __name），
 * 一处修复即覆盖用户端与后台所有页面，也避免逐文件 defineOptions 与其它改动产生冲突。
 * 注意：支付结果页 PaymentReturn 不在任何 include 名单内，保持不缓存。
 */
const viewLoaders = Object.fromEntries(
  (Object.keys(rawViewLoaders) as (keyof typeof rawViewLoaders)[]).map((name) => {
    const load = rawViewLoaders[name]
    const namedLoader = () =>
      load().then((mod: any) => {
        const component = mod?.default
        if (component && !component.name) component.name = name
        return mod
      })
    return [name, namedLoader]
  }),
) as Record<keyof typeof rawViewLoaders, () => Promise<any>>

const preloadedViews = new Set<string>()

export function preloadRouteComponent(routeName: string) {
  const loader = viewLoaders[routeName as keyof typeof viewLoaders]
  if (!loader || preloadedViews.has(routeName)) return
  preloadedViews.add(routeName)
  loader().catch(() => preloadedViews.delete(routeName))
}

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'Login',
    component: viewLoaders.Login,
    meta: { guest: true },
  },
  {
    path: '/register',
    name: 'Register',
    component: viewLoaders.Register,
    meta: { guest: true },
  },
  {
    path: '/forgot-password',
    name: 'ForgotPassword',
    component: viewLoaders.ForgotPassword,
    meta: { guest: true },
  },
  {
    path: '/admin/login',
    name: 'AdminLogin',
    component: viewLoaders.AdminLogin,
    meta: { guest: true },
  },
  {
    path: '/',
    component: viewLoaders.UserLayout,
    meta: { auth: true },
    children: [
      { path: '', name: 'Dashboard', component: viewLoaders.Dashboard },
      { path: 'subscription', name: 'Subscription', component: viewLoaders.Subscription },
      { path: 'orders', name: 'Orders', component: viewLoaders.Orders },
      { path: 'shop', name: 'Shop', component: viewLoaders.Shop },
      { path: 'tickets', name: 'Tickets', component: viewLoaders.Tickets },
      { path: 'tickets/:id', name: 'TicketDetail', component: viewLoaders.TicketDetail },
      // 注意：不能用 /nodes —— nginx 把 /nodes/ 代理给了后端节点文件目录，会 301→404
      { path: 'node-status', name: 'Nodes', component: viewLoaders.Nodes },
      { path: 'nodes', redirect: '/node-status' },
      { path: 'devices', name: 'Devices', component: viewLoaders.Devices },
      { path: 'invite', name: 'Invite', component: viewLoaders.Invite },
      { path: 'settings', name: 'Settings', component: viewLoaders.Settings },
      { path: 'help', name: 'Help', component: viewLoaders.Help },
      { path: 'terms', name: 'Tos', component: viewLoaders.Tos, meta: { auth: true } },
      { path: 'privacy', name: 'Privacy', component: viewLoaders.Privacy, meta: { auth: true } },
      { path: 'payment/return', name: 'PaymentReturn', component: viewLoaders.PaymentReturn },
      { path: 'login-history', name: 'LoginHistory', component: viewLoaders.LoginHistory },
      { path: 'notifications', name: 'Notifications', component: viewLoaders.Notifications },
      { path: 'coupons', name: 'MyCoupons', component: viewLoaders.MyCoupons },
      { path: 'recharge', name: 'Recharge', component: viewLoaders.Recharge },
      { path: 'redeem', name: 'Redeem', component: viewLoaders.Redeem },
      { path: 'mystery-box', name: 'MysteryBox', component: viewLoaders.MysteryBox },
    ],
  },
  {
    path: '/admin',
    component: viewLoaders.AdminLayout,
    meta: { auth: true, admin: true },
    children: [
      { path: '', name: 'AdminDashboard', component: viewLoaders.AdminDashboard },
      { path: 'users', name: 'AdminUsers', component: viewLoaders.AdminUsers },
      { path: 'abnormal-users', name: 'AdminAbnormalUsers', component: viewLoaders.AdminAbnormalUsers },
      { path: 'orders', name: 'AdminOrders', component: viewLoaders.AdminOrders },
      { path: 'packages', name: 'AdminPackages', component: viewLoaders.AdminPackages },
      { path: 'nodes', name: 'AdminNodes', component: viewLoaders.AdminNodes },
      { path: 'custom-nodes', name: 'AdminCustomNodes', component: viewLoaders.AdminCustomNodes },
      { path: 'config-update', name: 'AdminConfigUpdate', component: viewLoaders.AdminConfigUpdate },
      { path: 'subscriptions', name: 'AdminSubscriptions', component: viewLoaders.AdminSubscriptions },
      { path: 'coupons', name: 'AdminCoupons', component: viewLoaders.AdminCoupons },
      { path: 'promotions', name: 'AdminPromotions', component: viewLoaders.AdminPromotions },
      { path: 'knowledge', name: 'AdminKnowledge', component: viewLoaders.AdminKnowledge },
      { path: 'tickets', name: 'AdminTickets', component: viewLoaders.AdminTickets },
      { path: 'levels', name: 'AdminLevels', component: viewLoaders.AdminLevels },
      { path: 'redeem', name: 'AdminRedeem', component: viewLoaders.AdminRedeem },
      { path: 'invites', name: 'AdminInvites', component: viewLoaders.AdminInvites },
      { path: 'mystery-box', name: 'AdminMysteryBox', component: viewLoaders.AdminMysteryBox },
      { path: 'settings', name: 'AdminSettings', component: viewLoaders.AdminSettings },
      { path: 'announcements', name: 'AdminAnnouncements', component: viewLoaders.AdminAnnouncements },
      { path: 'stats', name: 'AdminStats', component: viewLoaders.AdminStats },
      { path: 'logs', name: 'AdminLogs', component: viewLoaders.AdminLogs },
      { path: 'email-queue', name: 'AdminEmailQueue', component: viewLoaders.AdminEmailQueue },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'NotFound',
    component: viewLoaders.NotFound,
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior() {
    return { top: 0 }
  },
})

// 懒加载失败兜底（P0）：发版后旧标签页拉不到已删除的 chunk，
// 导航会直接失败并让 RouterView 停在上一个画面/空白。这里统一识别并自动刷新一次。
router.onError((error, to) => {
  if (isChunkLoadError(error)) {
    handleChunkLoadError()
    return
  }
  ;(window as any).__lastRouterError = { error, to: to?.fullPath, at: Date.now() }
  console.error('[router-error]', to?.fullPath, error)
})

function isSessionExpired(error: any): boolean {
  const status = error?.response?.status ?? error?.status
  // request 拦截器在 refresh 失败后抛的固定文案（此时没有 response 引用）
  return status === 401 || error?.message === '登录已过期，请重新登录'
}

router.beforeEach(async (to, _from, next) => {
  const userStore = useUserStore()
  /**
   * 管理员「以用户身份查看」：旁观会话只存在于本标签页的 sessionStorage
   * （见 utils/impersonation.ts），store 初始化时已优先读取它。
   * 这里只做两件事：缺 user_info 时补齐；禁止旁观标签页进入后台路由。
   */
  const impersonating = isImpersonating()

  if (userStore.token && !userStore.userInfo) {
    try {
      await userStore.fetchUser()
    } catch (e: any) {
      if (isSessionExpired(e)) {
        if (impersonating) {
          // 旁观会话失效：回管理后台（有快照），没有快照只能回登录页
          const restored = exitImpersonationToAdmin()
          if (restored) {
            window.location.assign('/admin')
            return
          }
        }
        userStore.logout(true)
        if (to.meta.guest) return next()
        // 携带原始目标路由，登录成功后跳回（深链接如 /tickets/5 不丢失）
        const redirect = encodeURIComponent(to.fullPath)
        return next(`/login?redirect=${redirect}`)
      }
      // 网络抖动/5xx 不清登录态（旧逻辑会在弱网时把用户踢下线）：
      // 继续导航，页面内的请求失败各自提示重试即可。
    }
  }

  if (to.meta.auth && !userStore.isLoggedIn) {
    const redirect = encodeURIComponent(to.fullPath)
    return next(`/login?redirect=${redirect}`)
  }
  // 旁观标签页不能进后台：它的管理员快照只在 sessionStorage 里，进后台只会用看用户 token 打后台接口
  if (impersonating && (to.meta.admin || String(to.path || '').startsWith('/admin'))) {
    return next('/')
  }
  if (to.meta.guest && userStore.isLoggedIn) {
    return next(userStore.isAdmin ? '/admin' : '/')
  }
  if (to.meta.admin && !userStore.isAdmin) {
    return next('/')
  }
  next()
})

export default router
