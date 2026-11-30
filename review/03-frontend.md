# 03 前端审查报告（frontend/src，Vue3 + TS + Vite + naive-ui）

- 范围：`/Users/apple/v2/frontend/src`（108 个文件 / 33,537 行，排除 node_modules、dist、assets 二进制）
- 基线：commit `7ed9bbc` + 工作区未提交改动（此前已有 6 个 src 文件 +176/-67 未提交；本报告基于当前工作区，审查过程未改任何源码）
- 方法：入口/路由/store/请求层/4 个支付页/布局/公共组件/composables/utils 全量精读 + 后台抽样 + 类型检查与生产构建
- 验证（`export PATH="/opt/homebrew/bin:$PATH"`）：
  - `./node_modules/.bin/vue-tsc --noEmit` → **0 error**（strict 开启但 `noUnusedLocals:false`，死变量不会被拦）
  - `./node_modules/.bin/vite build` → 成功 12.72s，**无警告**（`chunkSizeWarningLimit:1000` 会吞掉大 chunk 警告）
  - 产物：入口 `index-*.js` 215KB/63KB gzip；echarts 439KB/147KB gzip（懒加载，仅后台图表）；36 个懒加载 chunk 全部命名 `Index-*`，线上排障无法定位页面
  - 构建副作用：`dist/`（已 gitignore）与 `components.d.ts` 被 unplugin 重新生成，内容与既有工作区一致

---

## P0（白屏 / 资金风险）

**P0-1 无任何全局异常兜底，发版后动态 import 失败 = 白屏（必现窗口）**
- 证据：`src/main.ts:7-10` 只有 `createApp/use/mount`，无 `app.config.errorHandler`；全仓 grep 无 `router.onError`、`vite:preloadError`、`unhandledrejection`；`src/router/index.ts:5-55` 所有视图均为 `() => import(...)`；`index.html:9` 只有 `<title>加载中...</title>`
- 影响：发版替换 dist 后，仍在旧标签页的用户点任意菜单 → 老 chunk 404 → 导航中止且 RouterView 空白，无提示、无法自恢复；首屏路由 chunk 404 同样白屏
- 修复：main.ts 加 `app.config.errorHandler`；`router.onError` 命中 `Failed to fetch dynamically imported module` 时 `location.reload()`（sessionStorage 防重入）；监听 `vite:preloadError` 并 `preventDefault()+reload`；index.html 加失败兜底文案

**P0-2 支付回跳页把「一次网络错误」判为支付失败并给「重新支付」入口 → 重复付款风险**
- 证据：`src/views/payment/Return.vue:151-157` `catch { status.value='fail'; stopPolling(); message.error(...) }`；`:143-149` 3s×10 次（约 30s）后同样直接 fail；模板 `:30` 在 fail 态渲染「重新支付」按钮
- 影响：用户实际已付款，回跳页查询接口一次超时/500/CF 抖动即显示「支付确认失败」，且提供重新支付入口 → 可能二次付款（资金级问题）；30s 上限对扫码后慢确认的支付也偏短
- 修复：catch 只计数继续轮询（连续 5 次异常降级为 pending 提示）；fail 态移除「重新支付」改为「查看订单」；上限提到 60-90s 或以订单列表状态为准

---

## P1（功能性缺陷 / 结构性错误）

**P1-1 KeepAlive 名单全部匹配不上，`onActivated/onDeactivated` 大面积为死代码**
- 证据：`layouts/UserLayout.vue:155` 名单 `['Dashboard','Subscription','Orders','Shop','Nodes',...]`（14 项），`layouts/AdminLayout.vue:165-172` 名单 `['AdminDashboard','AdminUsers',...]`（20 项）；但全仓无 `defineOptions({name})`，`<script setup>` 组件名取自文件名 → 构建产物中 **36 个组件 `__name:"Index"`**（如 `dist/assets/js/Index-*.js`，实测 grep）
- 影响：只有 `Dashboard.vue`、`Shop.vue` 与名单匹配，其余 12/14 用户页、20/20 后台页从未被缓存；`order/Index.vue:761-772`、`subscription/Index.vue:1025-1036`、`recharge/Index.vue:426-436` 的「离开停轮询、回来续轮询」逻辑全部不执行（现在靠 `onUnmounted:stopPolling` 兜底，未泄漏）；每次切菜单整页重挂载重拉数据，「切换不闪烁」的设计目标未达成
- 修复：各 Index.vue 加 `defineOptions({ name: 'Orders' })`（与路由名一致）或用路由 `meta.keepAlive` 驱动 `<keep-alive>`；修好后注意 order/Index 同时注册了 `onMounted:1059` 与 `onActivated:1061` 两个加载点，会双拉（现有 `request` 在途去重可掩盖，但应只保留一处）

**P1-2 管理员「以用户身份查看」身份串味，且两种实现互不兼容**
- 证据：`views/admin/users/Index.vue:797-810` 写入 `localStorage.setItem('user', JSON.stringify(user))`、读取 `localStorage.getItem('user')`；而 store 只认 `user_info`（`stores/user.ts:23-28,44,58`）→ `admin_user` 永远为空，`user` 键全仓无人读取
- 影响 1：同一 origin 的 localStorage 被两个标签页共享，被观察页拿到的是**用户 token + 管理员 user_info** → `isAdmin` 仍为 true（路由守卫 `router/index.ts:184-186` 放行 /admin），页面显示管理员身份/菜单；管理员原标签页刷新后 token 变成用户 token（后台会话丢失）
- 影响 2：`views/admin/subscriptions/Index.vue:596-611` 改用 `admin_session` 且删除 `admin_token`，而「返回后台」横幅只认 `admin_token`（`UserLayout.vue:252-266`）→ 横幅不出现，无法切回后台；`admin_session.expires` 写入后全仓无读取，注释「2 小时自动清理」不存在
- 修复：用独立 key 保存管理员身份并在切回时同步恢复 `token/refresh_token/user_info` 三者；或不做同源标签页模拟，改为后端 sign-in-as 的只读视图；`admin_session` 过期逻辑要么实现要么删除

**P1-3 套餐卡片单击即创建订单：重复 pending 订单 / 优惠码验证又建一单**
- 证据：`views/order/Shop.vue:556-567`（卡片 `@click="handleBuy(pkg)"`，`handleBuy` 内 `await createOrder` 直接建单）与 `:515-528`（`handleVerifyCoupon` 再次 `createOrder`，旧单不取消）；`:43` `v-for` 以索引为 key 仅小问题
- 影响：用户点 5 个套餐浏览即产生 5 条 pending 订单；验证优惠码再建一单，原价单残留；`buyingId`（`:364`）只写不读，没有 loading/防重
- 修复：拆成「选中 → 确认购买」两步；下单前查询/复用同套餐 pending 订单；优惠码改为「改价预览（后端 calc 接口）」而非重建订单

**P1-4 余额抵扣由前端按本地余额计算并提交 `balance_amount`（资金校验依赖后端，待验证）**
- 证据：`Shop.vue:410-417` 用挂载时拉的 `userBalance` 算抵扣，`:692-695` 提交 `use_balance/balance_amount`；`subscription/Index.vue:1246-1252` 同款；`Shop.vue:685-688` 余额支付分支不校验余额是否足够（UI 仅拦 `<=0`，`:495-498`）
- 影响：页面停留期间余额可能被其它标签页/管理员调账/并发下单改变；若后端以 `balance_amount` 为准，存在超扣/负余额风险；若后端忽略，则只是展示与实际不符 → **待后端确认**
- 修复：提交时不再传金额或仅作展示；后端按当前余额重算并返回实际抵扣；支付前 refresh 一次余额

**P1-5 路由守卫把任何 `fetchUser` 失败都当登录失效**
- 证据：`src/router/index.ts:167-174` `catch { userStore.logout(true); return next('/login') }`
- 影响：本地 `user_info` 缺失（换设备/清缓存/首次）时，冷启动碰上一次超时/5xx/CF 抖动就强制退出登录
- 修复：仅在 `e.response.status===401` 时登出，其它错误继续放行（页面内各自提示重试）

---

## P2（逻辑 / 数据一致性 / 可维护性）

| # | 位置 | 问题与证据 | 修复 |
|---|---|---|---|
| P2-1 | `utils/request.ts:27-40,68-70`、`api/common.ts:6-23` | GET 缓存 20s（注释写 10s）覆盖 `/config`、`/packages`、`/admin/*` 等前缀；`getPublicConfig` 另做 localStorage 5 分钟缓存 → 后台改支付方式/客服联系方式/套餐后，存量用户最长 5 分钟看旧配置 | 缓存加版本号/ETag；配置类接口发版后强制刷新 |
| P2-2 | `views/order/Index.vue:795` | 充值轮询 target 只带 `{type:'recharge'}`，每轮读可变 `currentRecharge.value?.id` → 关掉抽屉再开另一条待支付记录时，旧轮询在查新记录，成功提示可能张冠李戴 | target 固化 `rechargeId` |
| P2-3 | `order/Index.vue:723-740`、`subscription/Index.vue:1078-1105` | 无请求序号守卫：快速切筛选/分页时旧响应可覆盖新数据（`composables/useTable.ts:67-96` 已有 reqSeq 正解，这两个页面没用） | 复用 useTable 或补 seq |
| P2-4 | `subscription/Index.vue:1010-1021,1189-1252` | 升级「合计」用本地 `upgradeResult`（用户改设备数后不重算也能点「去支付」）；成功弹窗用**当前输入**而非订单快照拼装（amount 取 `upgradeResult.total`）→ 展示与实际支付可能不一致 | 订单创建后用服务端返回金额/快照渲染 |
| P2-5 | `utils/payment.ts:7-20` | `isQrCodeUrl` 把「任意 http(s) 且长度<100」判为二维码 → 短链收银台/跳转页会被渲染成二维码，用户扫码后到的是网页而非拉起 App（**待验证**具体网关） | 只认明确二维码域名/字段，其余按 `payment_mode` 走 |
| P2-6 | `recharge/Index.vue:550` vs `order/Index.vue:961-967` | 充值「首次创建」不传 `is_mobile`，而「继续支付」都传 → 后端若按它选 H5/二维码，手机端首发充值可能拿到错误支付形态（**待验证**） | 统一传 `is_mobile` |
| P2-7 | `order/Index.vue:954-957` + 模板 `:317-330` | 无可用支付方式时抽屉显示提示，但「确认支付」按钮仍可点，handler 直接 `return` 静默失败 | 置灰按钮并给文案 |
| P2-8 | `stores/app.ts:318-326,365-371` | `themeOverrides` 只依赖 `currentTheme`，`resolveTheme('auto')` 里的 `matchMedia` 未被追踪 → 系统深色切换后 CSS 变量变了、naive 组件主题没变 | 把 prefers-color-scheme 做成 reactive 并 watch |
| P2-9 | 全站 | 无跨标签页登录态同步（无 `storage` 监听）：A 标签登出/换号后 B 标签仍显示旧身份；仅 `request.ts:187-208` 处理了 refresh token 竞态 | 监听 `storage` 同步 token/logout |
| P2-10 | `order/Shop.vue:461-463` | `loadPackages` 失败只 toast，`packages=[]` → 商城空白且无空态/重试按钮（对比 dashboard 用 `Promise.allSettled`） | 加空态+重试 |
| P2-11 | 全站 4 个支付页 | 移动端 `jumpToPay` 直接 `location.href`；`paymentMode==='redirect'` 手机端分支**不启动轮询**（`order/Index:877-880`、`subscription:1217-1220`、`recharge:521-524`）→ 从支付 App 切回页面不刷新状态/余额 | 跳转前记录 pending 单，页面 `visibilitychange`/`onActivated` 时补查 |
| P2-12 | `api/*.ts` 全量 | 类型安全：约 **670 处 `any`**、75 处 `as` 断言、3 处非空断言；API 返回多为 any，`payment_mode/pay_type/crypto_info` 等支付字段无编译期保护 | 关键接口（order/payment/subscription）先落类型 |

---

## P3（整洁度 / 死代码 / 构建）

**死代码与不可达 UI（均已人工核实）**
1. `router/index.ts:3` `prefetchCSRFToken` 导入后从未使用
2. `order/Shop.vue:364` `buyingId` 只写不读（无 loading 反馈）；`:368` `mobilePayUrl` 声明后从未赋值却被模板 `:228` 使用；`:385` `customCouponCode` 无输入 UI，`:543` 分支永不执行；`:641` `cryptoOrderNo` 只写不读
3. `order/Index.vue:558,788,801` `showMobilePayDrawer` 从未置 true → 整个「手机支付」抽屉不可达；`recharge/Index.vue:349,410` `showMobilePayModal` 同；4 个支付页 `mobilePayUrl` 均从未赋值 → 移动支付面板是死 UI
4. `views/admin/subscriptions/Index.vue:601` `adminSession.expires` 写入后无读取
5. `tsconfig.json:14-15` `noUnusedLocals/noUnusedParameters:false` 放行上述所有死变量（这也是 vue-tsc 0 error 的原因之一）
6. 双份 `formatDateTime`：`utils/date.ts:11-16`（无秒）vs `utils/format.ts:136-141`（有秒），用户页用前者、后台页用后者 → 同一时间口径不一
7. `v-for` 索引 key：`Shop.vue:43`、`admin/stats:101,142,170` 等多处 `:key="i"`，列表重排时 DOM 复用错位（低风险）
8. `index.html` 标题写死「加载中...」，App.vue:24-44 再异步改 title → 弱网首屏标题/图标闪烁
9. 构建：`vite.config.ts:60` `chunkSizeWarningLimit:1000` 掩盖大 chunk；懒加载 chunk 全为 `Index-[hash]`（36 个重名）→ 线上 sourcemap/排障困难，建议 `chunkFileNames` 用视图目录名或显式 `/* @vite-ignore */` 命名
10. 外部图标依赖 `fastly.jsdelivr.net` / `raw.githubusercontent.com`（`subscription:632-700`、dashboard 同款）→ 国内网络常不可达，图标空白（非崩溃）
11. 订阅地址「隐藏」态 `maskUrl`（`subscription:661-664`）仍暴露 token 尾 6 位；`localStorage` 存 `token/refresh_token/user_info`（含 `is_admin`，`stores/user.ts:20-28`）→ 任意 XSS 可接管会话，前端 `isAdmin` 可被篡改（仅 UI 层，需后端强校验）

---

## 4 个支付页重复度与可抽象性（重点）

- 体量：`order/Shop.vue` 987 行、`order/Index.vue` 1174 行、`subscription/Index.vue` 1515 行、`recharge/Index.vue` 711 行，合计 **4,387 行（占 src 13%）**
- 重复清单（同逻辑多份实现）：
  - 支付方式元数据/文案：`pmMetaList/pmMeta` ×2（`Shop:477-492`、`order/Index:578-593`），`getPaymentLabel` ×3（`recharge:366-369`、`subscription:969-976` 等），且 `recharge` 版缺 `crypto` 文案
  - 发起支付后的分支路由（二维码/码支付/手机跳转/redirect/加密货币）：`Shop:681-741`、`order/Index:849-905`、`subscription:1189-1237`、`recharge:493-540` —— **4 份 ~55-60 行同构代码**，且行为已分叉（手机端 redirect 是否轮询、是否弹码支付窗口不一致）
  - 轮询：`Shop:592-637`、`order/Index:773-833`、`subscription:1042-1076`、`recharge:438-474`、`payment/Return:121-169` —— **5 套 start/stop/attempts/超时文案**
  - 抽屉模板：二维码/加密/手机/码支付 4 类抽屉在 3-4 个页面重复（每套约 30-40 行），`watch(showCryptoModal)` 画二维码 ×4，`openCodepayWindow` ×4，`handleCryptoTransferred` ×4，`fetchUserBalance` ×2，`loadPaymentMethods` ×3
  - 订阅 URL 工具：`dashboard/Index.vue:499-530` 与 `subscription/Index.vue:802-828` 各自实现 `buildTypedSubscriptionUrl/withExcludedProtocols/maskUrl`，且两者异常分支行为不同
- 保守估计重复 **900~1,200 行（≈4 页 25%）**；语义重复的支付 bug 需改 4 处（P2-11 即典型）
- 建议抽象（按收益排序）：
  1. `composables/usePaymentFlow.ts`：入参 `{ orderId/orderNo | rechargeId, amount, methods, balance }`，导出 `pay(methodValue, {useBalance, balanceAmount})`，内部完成 createPayment → `resolvePaymentAction(data)` → 打开对应抽屉/跳转 → 统一轮询 → 成功回调；`utils/payment.ts` 增加纯函数 `resolvePaymentAction(data): 'qrcode'|'codepay'|'crypto'|'redirect'|'mobile'`（可单测，替掉 4 份 if/else）
  2. `composables/usePolling.ts`：统一 start/stop/attempts/超时、keep-alive 暂停续传（现 5 份），并修 P1-1 后真正生效
  3. `components/PaymentMethodPicker.vue`（含余额抵扣 UI）+ `components/PaymentDrawers.vue`（4 类抽屉 + QR 渲染）+ `composables/usePaymentMethods.ts`（methods/balance_enabled/isCodepay 判定）
  4. `utils/subscriptionUrl.ts`：下沉 `buildTypedSubscriptionUrl/withExcludedProtocols/maskUrl`，dashboard 与 subscription 共用
- 结构建议：`subscription/Index.vue`（1515 行）按 HeroCard/UrlCard/FormatGrid/DeviceCard/UpgradeDrawer/PaymentDrawers 拆分；`admin/settings/Index.vue`（1566 行）按邮件/支付/公告/客户端/危险操作分组拆分

---

## 修复优先级建议

1. P0-1 白屏兜底、P0-2 回跳页重复支付（当天可改、收益最高）
2. P1-2 管理员身份串味、P1-3 重复下单、P1-5 误登出
3. P1-1 KeepAlive 名单（`defineOptions` 一行/页，修好后支付轮询续传才生效）
4. P1-4 余额抵扣前后端对齐（需后端确认 P1 结论）
5. P2-1/2/3/4 数据一致性与竞态，再做支付四页抽象（一次性消除 P2-11 等 4 处同源 bug）
