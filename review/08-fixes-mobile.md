# 08 · 手机端修复实施报告（C 批前置，task-8）

- 依据：`review/04-mobile.md` + task-8 清单；只改白名单文件，未改动 main.ts/router/utils/api/views/order/views/subscription/views/recharge/layouts/UserLayout|AdminLayout，未部署、未 git commit。
- 本轮完成：清单 1~7 全部落地；清单 8（底部 tab 高亮映射）按 lead 要求输出「映射表 + 补丁片段」，不改 UserLayout/AdminLayout。
- 路径说明：task-8 写的是 `frontend/src/layouts/AuthLayout.vue`，但仓库里 AuthLayout 实际在 `frontend/src/components/AuthLayout.vue`（`layouts/` 下只有 UserLayout/AdminLayout），按意图改的是 components 那份。
- 改动规模：13 个文件，+459 / -52 行（见下表）。

## 一、修改文件清单

| # | 文件 | 改动 | 对应清单 |
|---|---|---|---|
| 1 | `frontend/src/stores/app.ts` | `isMobile` 判定增加「触屏 + 视口高 ≤500px（横屏）」；同步 `html.is-mobile-layout` 钩子类；其余逻辑未动 | 2 |
| 2 | `frontend/src/styles/admin-mobile.css` | 手机端断点扩为 `(max-width:767px), (pointer:coarse) and (max-height:500px)` | 2 |
| 3 | `frontend/src/styles/user-mobile.css` | 同上 | 2 |
| 4 | `frontend/src/styles/app-mobile.css` | 4 处手机端断点扩展；`(min-width:768px)` 桌面规则加 `and (pointer:fine)` 防横屏手机被桌面样式覆盖 | 2 |
| 5 | `frontend/src/styles/unified.css` | 手机端断点扩展；桌面 `min-width:768px` 加 `pointer:fine` | 2 |
| 6 | `frontend/src/styles/mobile-app-ui.css` | 新增 `.table-scroll`（n-table 横向滚动容器）；手机端 `.n-modal{max-height:calc(100dvh-96px);overflow-y:auto}`；触屏横屏布局修正 | 1/2/7 |
| 7 | `frontend/src/components/AuthLayout.vue` | `height/min-height` 改 `100dvh`（保留 vh 回落）；`focusin` 监听 + 键盘弹出时聚焦控件滚入可视区；移动端断点扩展 | 6 |
| 8 | `frontend/src/views/admin/settings/Index.vue` | 域名体检（7 列）、备份列表（5 列）、GitHub 文件（4 列）三张 `n-table` 包 `.table-scroll` | 1 |
| 9 | `frontend/src/views/admin/users/components/LoginLimitDrawer.vue` | 查询行改 flex、输入框去掉写死 340px；锁定账号过滤框移出 divider 并手机端整行；3 张 5 列 `n-table` 包 `.table-scroll` | 3 |
| 10 | `frontend/src/views/admin/stats/Index.vue` | 手机端不再弹双月历 daterange，改为与桌面 shortcuts 同算法的区间预设下拉（桌面保持原日期区间） | 4 |
| 11 | `frontend/src/views/admin/knowledge/Index.vue` | 补 `isMobile` 分支：文章/分类均卡片列表 + 手机工具条（新增/分类筛选）+ 客户端分页；修正分类筛选只改值不刷新列表的旧问题 | 5 |
| 12 | `frontend/src/views/admin/promotions/Index.vue` | 补 `isMobile` 分支：手机工具条 + 卡片列表 + 分页；桌面表格不变 | 5 |
| 13 | `frontend/src/views/admin/users/Index.vue` | 「以用户身份查看」localStorage 键名修复：写 store 真正读取的 `token/refresh_token/user_info`；管理员快照改取 `user_info` 并兼容 `admin_session`；仅管理员会话时刷新快照 | 附加（身份串味） |

## 二、逐项说明与关键代码

### 1) 系统设置 3 张 n-table 宽表横向滚动（完成）
- 新增全局容器（`styles/mobile-app-ui.css` 第 11 节）：
  ```css
  .table-scroll { width:100%; max-width:100%; overflow-x:auto; overflow-y:hidden; -webkit-overflow-scrolling:touch; }
  .table-scroll > .n-table { min-width: 680px; } /* 低于此宽度 7 列会一行一个字 */
  ```
- 三处包裹：`settings/Index.vue:257-296`（域名体检）、`:400-433`（备份）、`:488-505`（GitHub 文件）。原来 `n-table` 是 `width:100%;overflow:hidden`，窄屏没有可滚动父级；现在横向滑动，列宽不再被压成窄条。`v-if` 移到包裹 div 上，`n-empty` 的 `v-else` 配对保持有效。

### 2) 手机横屏保持移动布局（完成）
- `stores/app.ts`：`computeIsMobile()` = `innerWidth<768` **或** `(pointer:coarse) && innerHeight<=500`；`checkMobile()` 里同步 toggle `document.documentElement.classList('is-mobile-layout')`。桌面（pointer:fine）不受影响，平板横屏（1024×768 高 768）不误判。
- CSS 侧：把 5 个全局移动样式文件的 `@media (max-width:767px)` 扩为 `(max-width:767px), (pointer: coarse) and (max-height:500px)`，并把 `@media (min-width:768px)` 限定为 `pointer:fine`，避免横屏手机「JS 走移动布局、CSS 却是桌面断点」的错位。`mobile-app-ui.css` 第 13 节补横屏下 tabbar/顶栏高度与内容底部留白。
- 结果：844×390 横屏时底部 tabbar 保留、不再出现 220px 侧栏与 24px 内边距。

### 3) LoginLimitDrawer 输入框与宽表（完成）
- 查询行：`n-space` → `.unlock-query-row{display:flex}`，`.n-input{flex:1;min-width:0}`、按钮 `flex:0 0 auto`；`style="width:340px"` 删除（手机端抽屉内容宽约 341px）。
- 过滤框：从 `n-divider` 标题内移出为独立 `n-input.lock-filter`（桌面 220px，手机 100%）。
- 3 张表（锁定账号/限流 IP/近 24h 失败）包 `.table-scroll`，`v-if/v-else` 配对改写为 `<n-empty v-if>` + `<div v-else class="table-scroll">`。

### 4) 统计页 daterange 手机端适配（完成）
- 手机端渲染 `n-select`（全部时间/最近7天/最近30天/最近90天），选项与桌面 `dateShortcuts` 共用同一套算法；桌面仍用 `type="daterange"`（`stats/Index.vue:18-40`）。选值后写回 `dateRange` 并 `loadFinancialReport()`；清空即 `dateRange=null`。
- 这样避开 naive 双月历面板（约 550px 宽）在 393px 视口的溢出，也不再依赖不存在的 `.n-date-panel` 窄屏样式。

### 5) 知识库 / 促销活动手机卡片化（完成）
- 两页补齐 `v-if="!appStore.isMobile"` 桌面表 + 手机 `mobile-card-list`（卡片头/`.card-body`/`.card-row`/`.card-actions`，沿用 coupons 的写法），手机端操作按钮在卡片内、不再藏在横向滚动区外。
- 知识库额外补：手机工具条（当前 Tab 的新增按钮 + 分类筛选，吸顶）、桌面/移动两套入口互斥、手机分页 20 条/页；顺手修掉「分类筛选 select 只改值、不重新请求」的旧 bug（`watch(filterCategory)` → `loadArticles()` 并回第 1 页）。
- 促销活动：类型/折扣文案复用桌面列的展示逻辑（`typeLabel`/`discountText`），时间区间拆成两行避免长文本折行。

### 6) AuthLayout 100dvh + 键盘（完成）
- CSS：`.auth-layout{height:100vh;height:100dvh;min-height:100vh;min-height:100dvh}`（旧 WebView 自动回落 vh）；移动断点扩展为 `(max-width:768px), (pointer:coarse) and (max-height:500px)`。
- JS：`focusin` 监听仅处理 `.auth-main` 内的 input/textarea/select；`visualViewport` 判断键盘是否弹出（`innerHeight - vv.height > 120`），延迟 280ms（等 iOS 键盘动画）后 `scrollIntoView({block:'center'})`；未弹键盘时 `nearest`，不打断正常输入。卸载时移除监听。

### 7) 长表单弹窗高度（完成，全局方案）
- `styles/mobile-app-ui.css` 第 12 节：
  ```css
  @media (max-width:767px), (pointer:coarse) and (max-height:500px) {
    .n-modal { max-height:calc(100vh - 96px)!important; max-height:calc(100dvh - 96px)!important; overflow-y:auto!important; -webkit-overflow-scrolling:touch; }
  }
  ```
- 覆盖知识库「编辑文章（textarea 10 行）」、促销「创建活动（10 字段）」、以及 `AdminLayout` 的「修改密码」弹窗（该文件归 frontend-fixer，此处用全局 CSS 解决，不必改它），底部「保存/确认」不再落在键盘后面。

### 8) 底部 tab 对「更多」子页面高亮（未改布局文件，输出映射 + 补丁）
**A. UserLayout（5 tab：首页/订阅/商店/订单/我的；无「更多」tab，非 tab 页统一点亮「我的」）**

```ts
// layouts/UserLayout.vue <script setup> 内新增
const mobileTabGroup: Record<string, string> = {
  Dashboard: 'Dashboard', Subscription: 'Subscription', Shop: 'Shop', Orders: 'Orders',
  Settings: 'Settings',
  // 「更多」抽屉里的页面 → 都归到「我的」
  Notifications: 'Settings', Tickets: 'Settings', Nodes: 'Settings', Devices: 'Settings',
  Invite: 'Settings', MyCoupons: 'Settings', Redeem: 'Settings', MysteryBox: 'Settings',
  Recharge: 'Settings', LoginHistory: 'Settings', Help: 'Settings', Tos: 'Settings', Privacy: 'Settings',
}
const activeTabKey = computed(() => mobileTabGroup[String(route.name || '')] || 'Settings')
```
模板第 82 行：`<div v-for="tab in mobileTabs" ... :class="{ active: activeKey === tab.key }">`
→ 改为 `:class="{ active: activeTabKey === tab.key }"`。

**B. AdminLayout（4 tab：仪表盘/用户/订阅/更多；非 tab 页点亮「更多」）**

```ts
// layouts/AdminLayout.vue <script setup> 内新增
const adminTabGroup: Record<string, string> = {
  AdminDashboard: 'AdminDashboard',
  AdminUsers: 'AdminUsers', AdminAbnormalUsers: 'AdminUsers',
  AdminSubscriptions: 'AdminSubscriptions',
  // 其余全部归到「更多」
  AdminNodes: 'more', AdminCustomNodes: 'more', AdminConfigUpdate: 'more', AdminOrders: 'more',
  AdminPackages: 'more', AdminSettings: 'more', AdminAnnouncements: 'more', AdminCoupons: 'more',
  AdminPromotions: 'more', AdminKnowledge: 'more', AdminInvites: 'more', AdminRedeem: 'more',
  AdminMysteryBox: 'more', AdminLevels: 'more', AdminStats: 'more', AdminLogs: 'more',
  AdminEmailQueue: 'more', AdminTickets: 'more',
}
const activeTabKey = computed(() => adminTabGroup[String(route.name || '')] || 'more')
```
模板第 87 行：`:class="{ active: activeKey === tab.key || (tab.key === 'more' && showDrawer) }"`
→ `:class="{ active: activeTabKey === tab.key || (tab.key === 'more' && showDrawer) }"`。
附带建议（同文件）：`pageTitles` 缺 `AdminPromotions: '促销活动'`、`AdminKnowledge: '知识库'`，手机顶栏目前显示「管理后台」，建议补上。

### 附加：管理员「以用户身份查看」身份串味（完成，限本文件）
`views/admin/users/Index.vue` 的 `handleLoginAs` 原实现：`admin_user` 读的是无人使用的 `user` 键（永远为空）；被观察用户只写 `token`/`user`，`user_info` 仍是管理员 → 新标签页 `isAdmin` 仍为 true；且 `refresh_token` 未替换（被观察页可能用管理员 refresh token 续期）。现改为：
1. 写全 store 真正读取的三件套：`token`、`refresh_token`、`user_info`（用户档案）；
2. 管理员快照：`admin_token` / `admin_user` 取自真实的 `user_info`，并额外写 `admin_session{token,refresh_token,user_info,saved_at}`（兼容 UserLayout 的返回逻辑），**只有当前标签页仍是管理员会话时才刷新快照**，嵌套模拟不会把上一个用户误存成管理员；
3. 清理旧实现遗留的 `user` 键；`window.open` 被拦截时给出提示（不再静默失败）。

## 三、验证结果

> 说明：本轮与 frontend-fixer（task-7）并行改同一仓库，其文件在验证时仍在途，因此分两层验证。

1. **隔离类型检查（我的改动 0 error）**：将 `frontend/src` 快照复制到 `/tmp/fe-check`，只把 `router/index.ts` 注释里提前闭合块注释的 `views/**/Index.vue` 临时改成 `views 下各 Index.vue`（该文件属 task-7，未在仓库里动），执行 `npx vue-tsc --noEmit`：唯一报错为 `src/views/order/Index.vue(753,3) PollTarget` 类型不匹配（task-7 在途文件），**我负责的 13 个文件 0 error**。
2. **隔离构建（可编译）**：同目录 `npx vite build --outDir /tmp/fe-check/dist` → `✓ built in 9.27s`，产物正常（含改动后的 settings/knowledge/promotions 页面 chunk），说明模板/CSS/import 均可编译。
3. **仓库内全量校验（在 frontend-fixer 宣布全部稳定后执行）**：
   - `cd frontend && export PATH="/opt/homebrew/bin:$PATH" && npx vue-tsc --noEmit` → **exit 0，0 error**；
   - `npm run build` → **✓ built in 15.66s，exit 0**；收尾（仅改了一处注释）后复跑：`npx vue-tsc --noEmit` exit 0、`npm run build` **✓ built in 8.54s，exit 0**，全程无 warning/error；
   - 抽查构建产物确认新样式已生效：`dist/assets/css/index-*.css` 含 `.table-scroll{...overflow-x:auto}` / `.table-scroll>.n-table{min-width:680px}` / `.n-modal{max-height:calc(100dvh - 96px)!important;overflow-y:auto!important}`；`.n-modal` 的 767px 断点已替换为 `(max-width:767px), (pointer: coarse) and (max-height:500px)`（AuthLayout 与页面 chunk 均命中）；`AuthLayout-*.css` 含 `100dvh` 与 `pointer: coarse ... max-height: 500px`。
   - 结论：本批（task-8）改动与 task-7 改动在仓库内可共存，全量类型检查 + 生产构建均通过。

## 四、遗留 / 交给 lead 合并的建议补丁

1. **UserLayout/AdminLayout tab 高亮**：按第二节第 8 项补丁合并（属 frontend-fixer 文件）。
2. **returnToAdmin 恢复 refresh_token**（`layouts/UserLayout.vue`）：当前只恢复 access token，管理员 access 过期后需重新登录；我在 `admin_session` 里已写入 `refresh_token/user_info`，把 `returnToAdmin` 改成 `localStorage.setItem('refresh_token', session.refresh_token)` 并 `localStorage.setItem('user_info', session.user_info)` 即可完整恢复。属 frontend-fixer 文件，未代改。
3. **admin/subscriptions 的 login-as 也要同款修复**（`views/admin/subscriptions/Index.vue:594-612`）：仍写 `localStorage 'user'`、`admin_session.user` 也取自 `user`、未替换 `refresh_token`；授权范围外，建议按 `admin/users` 的写法改（可把这段抽成 `utils/impersonation.ts` 共用）。
4. **跨标签页 session 竞态未根治**：管理员标签页与新开「被观察」标签页共享同一 origin 的 localStorage，管理员侧刷新页面仍会读到用户 token（review/03 P1-2 影响 1 的另一半）。彻底方案是用 `sessionStorage` + 一次性 bootstrap（URL fragment/`postMessage`）传 token，或后端 sign-in-as 只读视图；需要动 main/store/router，属 C 批。
5. `admin/settings` 根容器仍是 `.settings-page` 而非 `.admin-page-shell`，`admin-mobile.css` 里以 `.admin-page-shell` 为前缀的一批手机规则对它不生效（本页已自带 1487-1516 行覆盖）。建议后续统一类名，减少两套规则漂移（本轮未改，避免与其它人冲突）。
6. 手机端 `n-modal` 现在统一 `max-height + overflow-y:auto`：如果后续有弹窗需要「body 内部滚动、头尾固定」，需要给该弹窗单独加类覆盖（目前无此场景）。

## 五、风险与回滚

- 风险点：横屏判定依赖 `pointer: coarse`；个别「触屏 + 外接鼠标且窗口高度 ≤500px」的桌面环境会走移动布局（概率极低，且 CSS 断点同步扩展，视觉一致）。
- 回滚：`git diff` 仅涉及上表 13 个文件，可单文件 `git checkout --` 回退；`styles/*` 的断点改动是纯文本替换，回退后与现状完全一致。未改动数据库/后端/生产。
