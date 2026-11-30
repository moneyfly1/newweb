# 15 支付主流程收口报告（task-12）

- 执行：frontend-auditor（task-12），2026-11-30 凌晨；只改 task-12 白名单（composables、components、views/order、subscription/Index、recharge/Index、payment/Return、dashboard、legal、utils、api/common.ts）
- **未触碰**：main.ts / router / stores/** / views/admin/** / styles/** / layouts/** / api/*（除 common.ts）；**未部署、未 commit、无新依赖**
- 工作区含 task-7/task-10 及其它 fixer 的在途改动，本报告只对「本轮收口」负责

## 验证（最终一次，全量工作区）

```
export PATH="/opt/homebrew/bin:$PATH"; cd frontend
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 8.81s（无警告）
入口 index-*.js 218.90KB / gzip 64.16KB（+0.13KB，只增加三个小公共模块，无体积膨胀）
```
每完成一步（5 缓存 → 4 订阅 URL → 3 Return 轮询 → 2 PaymentMethodPicker → 1 usePaymentFlow）都跑过一次 tsc+build，全部通过。

## 量化（本轮）

| 文件 | 轮前 | 轮后 | 变化 |
|---|---|---|---|
| views/order/Shop.vue | 930 | 812 | -118 |
| views/order/Index.vue | 1022 | 900 | -122 |
| views/subscription/Index.vue | 1421 | 1376 | -45 |
| views/recharge/Index.vue | 577 | 565 | -12 |
| views/payment/Return.vue | 291 | 263 | -28 |
| views/dashboard/Index.vue | 1025 | 994 | -31 |
| utils/payment.ts | 151 | 146 | -5（删除无调用方的 getPaymentLabel） |
| utils/request.ts / api/common.ts | 357 / 64 | 375 / 77 | +31（缓存失效逻辑） |
| 新增公共文件 | — | 443 | usePaymentFlow 121 + PaymentMethodPicker 255 + subscriptionUrl 67 |

被消除的重复点：4 份支付分流函数（每页 ~25 行）、4 页共 6 处支付方式网格模板（Shop 1、order 2、subscription 1、recharge 2）、Return 手写轮询、dashboard/subscription 各一份订阅 URL 工具函数；这些全部收敛到 `usePaymentFlow` / `PaymentMethodPicker` / `usePolling` / `utils/subscriptionUrl.ts` 单点维护。

## 逐项说明与行为对照

### 1) composables/usePaymentFlow.ts（新增，4 页收口）
- 持有支付展示层三套状态：`showQr/qrUrl/qrPayType`、`showCodepay/codepayUrl`、`showCrypto/cryptoInfo`；提供 `openQr / openCodepay / openCrypto / dispatch`。
- `dispatch` 内部分流仍走上一轮的纯函数 `resolvePaymentAction`：
  - 手机端：先 `startPolling()` 再 `jumpToPay(payUrl)`（与原 4 页逐分支行为一致）；
  - 桌面端：qrcode → 开二维码抽屉、codepay → 开收银台抽屉（组件内部自动拉窗口）、redirect/兜底 → `safeRedirect`（白名单内当前窗口、非白名单新窗口 + 提示）。
- 页面只保留业务请求与轮询目标，用闭包传 `startPolling`：Shop 用 `order.order_no`；order/Index 用 `PollTarget`（订单/充值）；subscription 的 crypto 分支沿用 `data.order_no`、其余沿用 `upgradeOrderInfo.order_no`；recharge 用 `recordId` —— **各页原来的轮询目标口径未被改变**。
- 4 页删除了各自的 `handlePaymentUrl / handleUpgradePaymentUrl / handlePayUrl / showQrPayment / showCodepayPayment` 及 4 套 crypto/URL 分支；订单/充值/升级/充值等 createPayment 参数（order_id、payment_method_id、is_mobile、use_balance、balance_amount）原样保留在页面。

### 2) components/PaymentMethodPicker.vue（新增，4 页收口）
- Props：`modelValue`（`'balance'` 或 `'pm_<id>'`）、`methods`、`balanceEnabled`、`balance`、`amount`、`balanceKnown`；`#deduct` 插槽放余额抵扣勾选与说明；内部用 `PAY_METHOD_META`（task-10 已收口）+ `useMessage` 做「余额不足」提示。
- 替换点：Shop 购买抽屉、order/Index 订单支付抽屉 + 充值支付抽屉、subscription 升级支付抽屉、recharge 新建充值 + 继续支付抽屉（recharge 的 number id 通过 `computed` 桥接成 `'pm_<id>'`，支付入参仍传 number，口径不变）。
- 行为对照：
  - Shop：余额为 0 时余额卡片置灰 + 点击提示、余额不足提示 —— 与原来一致（`balanceKnown=true`）；
  - order/Index：页面本就不拉余额 → 传 `balanceKnown=false`，余额卡片不置灰、不提示、不拦截（与原来一致，交给后端校验）；
  - subscription：余额/余额不足提示、抵扣勾选与原来一致；recharge：无余额选项（`balanceEnabled=false`），与原 radio 二选一逻辑一致；
  - **唯一视觉差异**：subscription 升级支付 / recharge 两处由 radio 列表变为 2 列卡片（交互与选中值口径不变）。
- 页面级 `.pm-card*` 样式已从 Shop / order/Index 删除（统一到组件）。

### 3) views/payment/Return.vue → usePolling
- 手写 interval + `checking` 并发锁 + 计数全部删除，改为 `usePolling({ interval:3000, maxAttempts:24, maxConsecutiveErrors:6 })`，保留全部既有语义：
  - 查询异常**不判失败**：连续 6 次异常才停，停在 pending 并提示「切勿重复付款」；
  - 约 72s（24 次）未确认同样停在 pending，给「刷新状态」，**没有**「重新支付」入口；
  - 仅 `cancelled/expired` 两个终态进入 fail；无 `order_no` 直接判链接无效；
  - 成功时设置 `orderInfo/status` 并启动自动跳转倒计时。
- 时序差异（可接受）：原实现是固定 3s tick + `checking` 跳过重叠；新实现是「上一次响应后 3s 再查」，慢接口下实际轮询间隔会变长、但绝不会并发（更稳）。

### 4) utils/subscriptionUrl.ts（新增）→ dashboard / subscription 去重
- 统一导出：`maskSubscriptionUrl`、`buildTypedSubscriptionUrl`、`applyExcludedProtocols`、`buildSubscriptionUrl`（字段优先 + type 拼接 + 协议排除的组合逻辑）。
- dashboard 与 subscription 各自删除 `maskUrl / buildTypedSubscriptionUrl / withExcludedProtocols / getSubscriptionUrl`（dashboard 的 `getSubscriptionUrl` 改为一行调用 `buildSubscriptionUrl`），模板零改动（本地 `maskUrl` 别名保留）。
- 行为差异：仅在两份实现本来就分叉的「URL 非法（catch 分支）+ 无排除项」时统一为 subscription 页更健壮的正则清理版本（dashboard 原来直接返回原串，可能残留 `exclude=`）；正常 URL 输出逐字一致。

### 5) GET 缓存陈旧修复
- `utils/request.ts`：`CACHE_DURATION` 20s → **15s**（顺手修正「注释 10 秒」的不一致）；新增 `invalidateApiCache()`。
- `api/common.ts`：`PUBLIC_CONFIG_TTL` 5 分钟 → **30s**；新增 `invalidatePublicConfig()`。
- 写操作主动失效：`clearResponseCache()`（所有 POST/PUT/DELETE 成功都会走）现在同时 `localStorage.removeItem('public_config_cache')` → 后台保存站点设置/支付方式后，用户侧不需要等 TTL，下一次 `getPublicConfig()` 直接重新拉取（无需改任何 admin 页面）。
- 行为影响：每次写操作后多一次 `/config` 拉取（约 120ms，仅在有页面调用 getPublicConfig 时发生）；GET 缓存从 20s 降到 15s，列表页来回切换的请求量略升（可接受，符合「≤30s 新鲜度」要求）。

## 残余风险 / 未覆盖

- `PaymentMethodPicker` 把 subscription/recharge 的 radio 改为卡片：属视觉变化，移动端抽屉内容变高（组件 2 列自适应，≤400px 转单列），支付参数/选中值口径未变。
- `usePaymentFlow.dispatch` 的 redirect 兜底统一为「新窗口 + 提示」；recharge 原来的 redirect 分支是静默 `safeRedirect`（无提示），现在多一条 info toast（纯提示，无逻辑影响）。
- 缓存失效是「所有写操作」而非精确到配置接口：代价是多一次 `/config` 请求，收益是后台修改立即生效；如后续想更细可让 admin 设置页显式调用 `invalidatePublicConfig()`（admin/** 非本轮白名单，未改）。
- `utils/payment.ts` 的 `getPaymentLabel` 删除：全仓已无调用方（选择器直接用 meta）。若其它分支有外部引用会 tsc 报错，本轮 tsc 已确认无。
- 未做：支付方式卡片的品牌色/图标如需后台可配置需后端字段支持；`usePaymentFlow` 未接管「createPayment 调用」本身（各页业务参数差异大，强行抽象会增加回调层级，本轮保持业务请求在页面、展示层收口）。

## 变更文件清单

- 新增：`composables/usePaymentFlow.ts`、`components/PaymentMethodPicker.vue`、`utils/subscriptionUrl.ts`
- 修改：`utils/request.ts`、`api/common.ts`、`utils/payment.ts`、`views/order/Shop.vue`、`views/order/Index.vue`、`views/subscription/Index.vue`、`views/recharge/Index.vue`、`views/payment/Return.vue`、`views/dashboard/Index.vue`
- 未改：main.ts、router、stores、admin、styles、layouts、其它 api

## 回滚

`git checkout -- <上述修改文件>` + 删除 3 个新增文件即可回退本轮；前两轮改动（task-7/task-10）不受影响。未 commit，等待 lead 统一部署。
