# 07 前端 P0/P1 修复报告（task-7）

- 执行：frontend-auditor（task-7 实施），时间 2026-11-29 深夜；只改 task-7 白名单文件，**未部署、未 git commit**
- 未触碰：`views/admin/**`、`styles/**`、`components/**`、`views/auth/**`、`stores/app.ts`（归 mobile-fixer）
- 基线：工作区含其它 fixer 的在途改动（backend internal/**、mobile-fixer 的 admin/styles/AuthLayout/stores/app 等）；本报告只对下列文件负责

## 验证结果（最终一次，全量工作区）

```
export PATH="/opt/homebrew/bin:$PATH"; cd frontend
npx vue-tsc --noEmit      → exit 0（0 error）
npm run build             → ✓ built in 11.83s（vue-tsc + vite build 均通过，无警告）
入口 index-*.js 218.73 KB / gzip 64.12 KB（+3.2KB：新增错误兜底与路由命名包装）
其余 chunk 体积与改动前持平；echarts 439.59 KB 仍为懒加载
```
构建副作用：`dist/`（gitignore）与 `components.d.ts`（unplugin 生成）被重新生成；未改任何源码以外的产物。

## 修改文件清单（11 改 + 1 新增）

| 文件 | 变更 | 对应任务项 |
|---|---|---|
| `src/utils/errorBoundary.ts`（新增，+118） | chunk 加载失败识别 / 自动刷新一次 / 不依赖 UI 库的顶部提示条 | 1 |
| `src/main.ts`（+31） | `app.config.errorHandler`、`vite:preloadError`、`unhandledrejection` | 1 |
| `src/router/index.ts`（+81/-7） | `router.onError`、KeepAlive name 注入、守卫仅 401 登出、旁观身份对齐 | 1/3/4/8 |
| `src/layouts/UserLayout.vue`（+77/-13） | 缓存名单裁剪、返回后台恢复完整快照、旁观态退出登录 | 3/8 |
| `src/layouts/AdminLayout.vue`（+9/-6） | 后台缓存名单裁剪、`:max` | 3 |
| `src/stores/user.ts`（+13/-3） | 旁观态登出保留管理员快照 | 8 |
| `src/views/payment/Return.vue`（+58/-16） | 查询异常不再判失败、去掉「重新支付」、pending 刷新入口 | 2 |
| `src/views/order/Shop.vue`（+194/-88） | 只打开确认抽屉、点「去支付」才建单、防重复、统一 isMobile、清死代码 | 5/6 |
| `src/views/order/Index.vue`（+82/-58） | 充值轮询固化 id、手机 redirect 轮询、seq 守卫、双加载防重、删死抽屉 | 6/7 |
| `src/views/subscription/Index.vue`（+60/-30） | isMobile 响应式、手机端隐藏二维码、redirect 轮询、seq 守卫、双加载防重 | 6/7 |
| `src/views/recharge/Index.vue`（+54/-45） | 手机 redirect 轮询、seq 守卫、激活刷新、删死抽屉、crypto 文案 | 6/7 |

## 逐项说明

### 1) P0 白屏兜底
- `utils/errorBoundary.ts`：`isChunkLoadError()` 识别 Vite/浏览器 chunk 失败文案（`Failed to fetch dynamically imported module`、`Importing a module script failed`、`Loading chunk` 等）；`handleChunkLoadError()` 自动 `location.reload()`，用 sessionStorage 记录时间戳，**10s 内只刷一次**防死循环；超窗口则显示不依赖 naive-ui 的顶部提示条（「页面版本已更新，请刷新」+ 立即刷新按钮）。
- `main.ts:13-21` `app.config.errorHandler`：记录 `window.__lastVueError`（生产 `drop_console` 会把 console.error 删掉，这个内存记录留作排障）+ 非 chunk 异常时显示提示条；`main.ts:26-29` 监听 `vite:preloadError` 并 `preventDefault()`；`main.ts:32-37` 监听 `unhandledrejection`。
- `router/index.ts:188-195` `router.onError`：chunk 错误走同一兜底；其它导航错误记录 `window.__lastRouterError`。
- 回归点：刷新只在真实 chunk 404 时触发；同一网络内 10s 连续两次失败改为提示条（不会无限刷新）。

### 2) P0 支付回跳页语义
- `Return.vue:133-190`：查询异常**不再**置 `fail`/停轮询，改为累计 `consecutiveErrors`（阈值 6 次≈18s）后停在 `pending` 并提示「切勿重复付款」；中间态轮询加到 `MAX_POLLS=24`（≈72s），超时也只停在 pending 给「刷新状态」；只有 `cancelled/expired` 终态才 fail；无 `order_no` 视为链接无效（fail 但无重付入口）。
- `Return.vue:30-32` 删除 fail 态的「重新支付」按钮，pending 态新增「刷新状态」（`refreshNow`，`Return.vue:198-206` 重置计数重查）；新增 `checking` 并发锁，慢请求时不叠发。
- 回归点：用户已付款但确认慢时不会再看到「失败 + 重新支付」；真实取消/过期仍显示失败并可去订单页。

### 3) KeepAlive 失效
- `router/index.ts:58-78`：不在每个页面写 `defineOptions`（admin/** 不在我的白名单，逐文件改会与 mobile-fixer 冲突），改为**懒加载完成时给组件注入路由名**：`component.name ||= 路由名`。KeepAlive 的匹配逻辑是 `getComponentName(Component) = Component.name || Component.__name`（已核对 vue@3.5.28 runtime-core 源码），且 vue-router 在导航守卫里会把懒加载结果写回 `record.components[name]`（已核对 vue-router 源码 `extractComponentsGuards`），所以组件对象上的 `name` 一定生效。一处修复覆盖用户端 + 后台全部页面（含 admin/**，无需改它们）。
- 缓存名单裁剪（避免「缓存后不刷新」的数据变旧回归）：
  - `UserLayout.vue:160`：`['Dashboard','Subscription','Orders','Shop','Recharge']`（均有 `onActivated` 静默刷新）；移除 Nodes/Devices/Invite/Settings/Coupons/Redeem/MysteryBox/Notifications/LoginHistory —— 这些页面只有 onMounted，保持原先「不缓存」的既有表现，待补 onActivated 后再加回。
  - `AdminLayout.vue:168-173`：保留 16 个有 onActivated 的后台页；移除 AdminDashboard/AdminSettings/AdminStats/AdminLogs（同样是只在 onMounted 拉数据）。
  - 两个布局都加 `:max`（8/20）限制缓存数量。
- 双加载点防重：`order/Index.vue:1062-1068`、`subscription/Index.vue:1298-1303`、`recharge/Index.vue:634-638` 用「首次激活跳过」标记，避免 onMounted 与 onActivated 同时拉一次；`Shop.vue:649-657` 首次激活不刷新、之后激活静默刷新套餐/余额。
- 支付结果页 `PaymentReturn` 不在任何 include 名单内 → 保持不缓存（也确认它不会被命名注入影响）。
- 回归点：只有确实能自我刷新的页面被缓存，其余维持原行为；后台 16 页首次进入仍是「onMounted+onActivated 各拉一次」（后台文件归 mobile-fixer，未改；GET 在途去重会合并，影响为 1 次冗余请求）。

### 4) 路由守卫登出条件
- `router/index.ts:200-204` `isSessionExpired()`：`401` 或拦截器固定文案「登录已过期，请重新登录」才登出；`router/index.ts:238-249`：超时/5xx/断网**不清登录态**，继续导航（页面内请求各自提示重试）。
- 回归点：弱网冷启动不再被踢下线；真实过期仍回登录页并带 redirect。

### 5) Shop 重复下单
- 点击套餐卡（`Shop.vue:571-581`）只打开确认抽屉并清空上一单，不再 `createOrder`；自定义套餐「立即购买」（`Shop.vue:549-566`）同样只打开抽屉。
- `ensureOrder()`（`Shop.vue:583-613`）：点「去支付」时才建单，`orderInfo` 已存在则复用；`creatingOrder` 防重入；优惠码随建单提交（`coupon_code`），服务端结算金额。
- `handlePay`（`Shop.vue:753-...`）：先 `paying/creatingOrder` 判重 → `ensureOrder` → 支付分支；余额支付前校验 `userBalance >= finalPayAmount`（不足直接提示，不再等后端报错）。
- 优惠码校验（`Shop.vue:530-550`）：只调 `verifyCoupon`，不再建单；若已有未支付订单会先 `cancelOrder` 丢弃旧单（金额会变）；自定义套餐禁用优惠码输入。
- 关闭抽屉（`Shop.vue:615-635`）：未发起支付的订单主动 `cancelOrder`，已发起支付（`paymentStarted`）只清本地状态。订单状态轮询成功后清空 `orderInfo`。
- 模板：确认抽屉按钮 `confirm-text="去支付"`；未建单时金额标注「预估，点击去支付后以服务端订单金额为准」。
- 回归点：一次确认流程最多 1 条 pending 订单；服务端金额为准（前端不再本地算 final_amount 做展示交易依据）。

### 6) 统一 isMobile + 死代码
- `Shop.vue:363`、`subscription/Index.vue:696`：`const isMobile = computed(() => appStore.isMobile)`，删除 `innerWidth` 快照（旋转/缩放后不再卡在旧断点）。
- 删除不可达 UI/死变量：`order/Index.vue` 的「手机支付」抽屉 + `showMobilePayDrawer`/`mobilePayUrl`；`recharge/Index.vue` 的「手机支付」抽屉 + `showMobilePayModal`/`mobilePayUrl`；`Shop.vue`/`subscription/Index.vue` 支付二维码抽屉里的手机面板 + `mobilePayUrl`；`Shop.vue` 的 `buyingId`、`customCouponCode`、`customOrdering`、`cryptoOrderNo`；`subscription/Index.vue` 的 `cryptoOrderNo`。这些入口在手机端都会先 `jumpToPay` 当前窗口跳转，抽屉永远打不开、URL 也从未赋值。
- 订阅页手机端（≤767px）隐藏「二维码」按钮（`subscription/Index.vue:169/189/212`），`showQrCode` 加手机端兜底提示（`:948-952`）；页内只留复制/一键导入。
- 回归点：桌面端二维码、码支付、加密支付流程不变；手机端仍为当前窗口跳转支付。

### 7) 移动端 redirect 轮询 / 充值轮询 id / 请求序号
- 4 个支付页 `paymentMode === 'redirect'` 及最后兜底分支，手机端改为「先 startPolling 再 jumpToPay」：`order/Index.vue:863-892`（含最后兜底分支）、`subscription/Index.vue:1217-1226`、`recharge/Index.vue:499-508`、`Shop.vue`（handlePay 内 redirect/兜底分支）。从支付 App 切回时状态/余额能自动更新。
- 充值轮询 target 固化 id：`order/Index.vue:546-549` `PollTarget = ... | { type:'recharge'; rechargeId:number }`，轮询用 `target.rechargeId`（`:785`），调用方传 `recharge.id`（`:970/976`）；删除每轮读可变 `currentRecharge` 的写法。
- 请求序号守卫：`order/Index.vue:703-737`（订单/充值各一个 seq）、`subscription/Index.vue:1075-1098`、`recharge/Index.vue:352-374`、`Shop.vue:443-...`；丢弃过期响应，快速切筛选/分页不再出现旧数据覆盖新数据。
- 回归点：`startPolling` 在跳转前执行，页面卸载时 `onUnmounted`/`onDeactivated` 会 stop，无泄漏。

### 8) admin 身份串味（跨 owner 协作）
- `views/admin/users/Index.vue` 归 mobile-fixer，其改动已实现：写入 `token/refresh_token/user_info` 三件套、用 `admin_token/admin_user` + 完整 `admin_session`（token/refresh_token/user_info）保存管理员快照、弹窗被拦截时提示。**我没有改该文件。**
- 我在自己文件内做的兼容/兜底：
  - `UserLayout.vue:259-273`：`isAdminViewing` 同时认 `admin_token` 与 `admin_session`（兼容后台订阅页旧实现）；`returnToAdmin`（`:275-320`）优先用 `admin_session` 恢复 `token + refresh_token + user_info` 三者，并清 `cbl-impersonation-synced`；旧格式（无 user_info）则清空 user_info 让守卫重拉。
  - `UserLayout.vue:322-329`：旁观态点「退出登录」改为「结束旁观、回后台」，避免 `logout()` 把 `admin_token/admin_session` 删掉导致回不去。
  - `stores/user.ts:82-110`：`logout()` 在检测到 `admin_token/admin_session`（旁观态）时**保留**管理员快照键，401 踢下线后仍能返回后台；普通退出行为不变。
  - `router/index.ts:210-235`：检测到 `admin_token` 时强制用当前 token 拉一次 `/users/me` 对齐 `user_info`（兼容尚未写入 user_info 的旧实现；sessionStorage 标记只对齐一次）。
- 残余风险（架构性，建议后续单独处理）：同源 localStorage 被两个标签页共享。旁观页会把用户 token 写进共享存储，**管理员原标签页一旦刷新就会变成被观察用户**；从旁观页点「返回后台」可写回管理员快照恢复。彻底方案：后端 sign-in-as 下发短时效只读 token；或前端用 `sessionStorage` + `BroadcastChannel` 做「每标签页会话」而非共享 localStorage。此改动需同时动 admin 页面与 store 会话模型，未在本轮做。

## 未覆盖 / 保留项

- 未改 admin/**、styles/**、components/**、auth/**、stores/app.ts（他人白名单）。
- 4 个支付页的重复逻辑抽象（usePaymentFlow 等，`review/03-frontend.md` P1 建议）本轮未做，避免与 mobile-fixer 的支付页改动冲突；已修的同源 bug（手机 redirect 不轮询）在 4 处分别补齐。
- `utils/payment.ts#isQrCodeUrl` 短链启发式（P2 待验证）、订阅升级「合计金额」前端缓存展示（P2）未在本次 8 项内。
- 刷新守卫/提示条样式为内联 DOM（白屏时 naive-ui Provider 可能不可用），不影响主题系统。

## 需要 lead 注意

1. 上线前建议：先本地/预发验证「部署后旧标签页点菜单」是否自动刷新一次（P0-1 的核心路径）。
2. `npm run build` 是本轮最终验证基线；后续若 mobile-fixer 再改 admin/styles，请以其最终构建为准重跑一次。
3. 未 commit，可按 `git diff frontend/src/{main.ts,router,stores/user.ts,utils/errorBoundary.ts,layouts,views/payment,views/order,views/subscription,views/recharge}` 审阅或整体回滚。
