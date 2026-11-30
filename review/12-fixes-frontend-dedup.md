# 12 前端去重报告（task-10：4 个支付页公共 composable/组件）

- 执行：frontend-auditor（task-10），时间 2026-11-30 凌晨；只改 task-10 白名单（views/order、views/subscription/Index.vue、views/recharge/Index.vue、views/legal、utils、composables、components）
- **未触碰**：main.ts / router / stores/** / views/admin/** / styles/** / api/**（其它 fixer 在途改动保持原样，未回退）
- **未部署、未 git commit、无新增依赖**
- 工作区含此前 task-7 与本轮其它 fixer 改动，本报告只对下列文件的「本轮去重」负责

## 验证（最终一次，全量工作区）

```
export PATH="/opt/homebrew/bin:$PATH"; cd frontend
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 9.60s（无警告）
入口 index-*.js 218.77KB / gzip 64.14KB（与去重前 218.73KB 基本持平，未引入新依赖/体积膨胀）
```
每完成一步（1 → 2/5 → 3 → 4-lite）都跑过一次 `vue-tsc + build`，均通过。

## 量化结果

| 文件 | 去重前 | 去重后 | 变化 |
|---|---|---|---|
| views/order/Shop.vue | 1074 | 930 | -144 (-13%) |
| views/order/Index.vue | 1180 | 1022 | -158 (-13%) |
| views/subscription/Index.vue | 1528 | 1421 | -107 (-7%) |
| views/recharge/Index.vue | 704 | 577 | -127 (-18%) |
| views/legal/Privacy.vue | 366 | 127 | -239 (-65%) |
| views/legal/Tos.vue | 366 | 127 | -239 (-65%) |
| **页面/法律页小计** | **5218** | **4204** | **-1014 行** |
| 新增公共文件 | — | 799 | LegalArticle 266 + Qr/Codepay/Crypto 397 + usePolling 136 |
| utils/payment.ts | 65 | 151 | +86（新增元数据/文案/resolvePaymentAction） |
| **统计口径总计** | **5283** | **5154** | **净 -129 行** |

被消除的重复实现：2 份法律页壳（含 2×~157 行 scoped 样式）→ 1、4 份支付分流 if 链 → 1 个纯函数、4 份轮询实现 → 1 composable、4 份「二维码/码支付/加密」抽屉模板（12 套抽屉）→ 3 个公共组件、2 份 pmMeta 列表 → 1、3 份 getPaymentLabel → 1、2 份 formatDateTime 实现 → 1。

## 逐项说明

### 1) components/LegalArticle.vue（风险最低，已完成）
- 抽出两个法律页完全相同的壳：页面标题/更新日期、手机端吸顶目录（`.app-sticky-toolbar` + chip 横滑）、点击平滑跳转 + 滚动高亮（Intersection 式 getBoundingClientRect 判定，逻辑原样搬移）、`n-card` 容器、以及约 157 行 scoped 排版样式。
- 两页只保留差异内容（lead 段落 + 各条款 section + 各自 `tocSections` 数组），通过默认插槽传入；插槽内 `.lead/.legal-section/.section-title/.legal-para/.section-list` 的样式改用 `:deep()` 在壳内统一（scoped 穿透，视觉与原来一致）。
- 结果：366→127 行/页（-65%），两页只剩「内容 + 锚点数组」。

### 2) utils/payment.ts#resolvePaymentAction（纯函数，已完成）
- 新增 `resolvePaymentAction({ paymentUrl, paymentMode, payType, forceCodepayPopup }) -> 'qrcode' | 'codepay' | 'redirect'`，把 4 页各自的「二维码 / 码支付收银台 / 显式 redirect / 手机跳转」判定链收敛为**一条**（纯函数，可直接单测）。
- 4 个页面的 `handlePaymentUrl / handleUpgradePaymentUrl / handlePayUrl / handlePay 内联分支` 全部改为：手机端统一「先 startPolling → jumpToPay」，桌面端 `switch(action)` 后打开对应抽屉或 `safeRedirect`（约 60 行/页 → 约 25 行/页）。
- **一处有意统一的行为差异**：旧 Shop 把 URL 启发式（isQrCodeUrl）判在显式 `payment_mode === 'redirect'` 之前，导致同一份数据在 Shop 与订单页会走不同分支；现统一为「显式 payment_mode 优先」，与其余 3 页一致（更符合后端语义，报告末尾列明）。

### 3) composables/usePolling.ts（已完成，替换 4 页轮询）
- 统一能力：递归 `setTimeout`（慢请求不叠发）、每次 `start()` 递增 runId（**目标 id 固化 + 迟到响应/旧定时器丢弃**）、连续异常容错（默认 3 次才停，网络抖动不提前判超时）、按次数（默认 20 次≈60s）与按最长时长双上限、`onSuccess/onTimeout/onError` 回调、`onUnmounted` 自动清理。
- 接入：
  - `order/Index.vue`：订单/充值双目标改为 `currentPollTarget`（含 `rechargeId`）+ usePolling，成功回调按目标类型刷新对应列表。
  - `subscription/Index.vue`：升级订单轮询 → usePolling（`currentPayOrderNo`）。
  - `recharge/Index.vue`：`startPoll({ immediate: true })` 保持旧实现「发起时立刻查一次再进入 3s 循环」的时序；success 回调组装充值成功抽屉。
  - `Shop.vue`：订单轮询 → usePolling，成功回调关闭抽屉、刷新余额、跳支付结果页。
  - keep-alive 的 `onDeactivated` 停轮询 / `onActivated` 续传逻辑：各页保留（依赖 usePolling 暴露的 `polling` + 页面自己的目标变量），行为不变。
- 时序保持：默认间隔 3s、上限 20 次；recharge 保留 immediate 首查；失败容忍从「每次 catch 都计入 attempts」调整为「连续 3 次异常才停」——更宽容，不会因一次网络抖动提前显示超时。

### 4) 支付抽屉组件（已完成 3/4 的模板合并；`usePaymentFlow` 见方案）
- 新增 3 个公共抽屉组件，替换 4 页共 12 套重复抽屉模板：
  - `components/PaymentQrDrawer.vue`：扫码支付抽屉，内部按 `payUrl` 渲染二维码、按 `payType` 显示扫码 App 文案、`polling` 显示转圈；支持 placement/height 透传（Shop 手机端底部抽屉）。
  - `components/PaymentCodepayDrawer.vue`：码支付收银台抽屉，打开时自动 `window.open`（可能被拦截则保留「打开支付页面」按钮）。
  - `components/PaymentCryptoDrawer.vue`：加密货币抽屉，内部按钱包地址渲染二维码，展示网络/币种/金额/地址，`confirm` 事件 = 「我已转账」，各页提示文案通过 `hint` prop 保留差异（开通 vs 充值）。
- 页面侧随之删除：`qrCanvas/cryptoQrCanvas/payQrCanvas` refs、`watch(showCryptoModal)` 画码逻辑、`openCodepayWindow()`、`QRCode.toCanvas` 调用；`QRCode`/`nextTick`/`PayMethodIcon`/`getScanPayTip/Label` 等不再需要的 import 一并清理。
- **`usePaymentFlow` 本轮未落地**（时间盒 + 支付主流程二次改动风险最高），设计如下，核心重复已由 `resolvePaymentAction` + `usePolling` + 抽屉组件消化：
  ```ts
  usePaymentFlow({ startPolling, redirectFallback? }) => {
    showQr, qrUrl, qrPayType, showCodepay, codepayUrl, showCrypto, cryptoInfo, isMobile,
    openQr(url, payType), openCodepay(url), openCrypto(info),
    dispatch(payUrl, action, payType)  // mobile → startPolling+jumpToPay；桌面 → 抽屉/redirect
  }
  ```
  落地方式：在 options 里注入各页的轮询闭包（目标 id 各页不同），composable 持有抽屉展示状态并把 `dispatch/open*` 做成唯一入口；预计每页再减 ~25-30 行、4 页约 -100 行，剩余风险主要是 4 个支付主流程回归测试，建议配合一次真实下单验证后再做。

### 5) pmMeta / getPaymentLabel / formatDateTime 统一（已完成）
- `utils/payment.ts` 新增 `PAY_METHOD_META`（含 balance/epay/alipay/wxpay/qqpay/stripe/crypto/codepay* 共 10 项）+ `getPayMethodMeta()` + `getPaymentLabel()`：Shop 与 order/Index 的 `pmMetaList/pmMeta`（各 16 行）、recharge 与 subscription 的 `getPaymentLabel`（各 5 行）删除，4 页统一引用。
- `utils/date.ts#formatDateTime(d, { seconds })` 成为**唯一实现**；`utils/format.ts#formatDateTime` 改为 `formatDateTime(d, { seconds: true })` 的薄封装。输出与原来逐字一致（默认用户端「2026/11/30 00:04」；后台列表「2026/11/30 00:04:42」），所有既有调用方无需改动。

## 行为保持清单（支付主流程）

- 手机端：4 页所有支付分支统一为「当前窗口 jumpToPay + 先挂轮询」（旧实现部分分支不挂轮询，属 task-7 已修问题的统一）。
- 桌面端：二维码 → 扫码抽屉；码支付 → 收银台抽屉 + 自动新窗口；redirect/兜底 → `safeRedirect`（白名单内当前窗口、非白名单新窗口 + 提示）。
- 余额抵扣 / `createPayment` / `payOrder` 入参、轮询状态判定（`status === 'paid'`）、结算页（`payment/Return.vue`）均未改。
- 文案差异按页保留：扫码提示/收银台提示/加密支付提示均通过 props 传入；仅统一了「已有支付方式名称」口径（见下）。
- 遗留页面级无用 scoped 样式（`.desktop-pay-panel/.crypto-panel` 等）已从 Shop/订阅页删除。

## 已知的、有意的细微差异（需回归时注意）

1. Shop 支付分流顺序与前 3 页统一：显式 `payment_mode` 优先于 URL 启发式；`payment_mode='redirect'` 且 URL 同时像二维码时，旧 Shop 会展示二维码，现在会跳转（与订单/订阅/充值页一致）。
2. 加密支付抽屉底部按钮统一用 CommonDrawer footer（订阅页原来用自定义 footer）：按钮文案/行为相同，视觉略有差异。
3. 支付方式文案统一：`Stripe`（订阅页原「Stripe (国际卡)」）、`QQ 支付`（原「QQ支付」）、新增 `epay → 在线支付`（此前订阅/充值页各自带映射）。
4. `usePolling` 的失败容忍为「连续 3 次异常」；旧实现每次 catch 都计入 attempts，极端弱网下旧实现会更早提示超时。

## 遗留重复（后续可继续，未在本轮做）

- `views/dashboard/Index.vue` 与 `views/subscription/Index.vue` 各有一份 `buildTypedSubscriptionUrl/withExcludedProtocols/maskUrl`（dashboard 不在 task-10 白名单，未动）：建议下沉 `utils/subscriptionUrl.ts`。
- `views/payment/Return.vue` 的轮询（~40 行）可改用 `usePolling`（该文件不在本轮白名单；task-7 已修其语义）。
- 支付方式选择卡片（pm-card 网格）在 Shop / order/Index / subscription 仍各有一份模板，可抽 `components/PaymentMethodPicker.vue`（含余额抵扣 UI）——建议与 `usePaymentFlow` 一起做。
- 各页支付抽屉的 `show*` 目标变量/回调仍分散在页面（usePaymentFlow 落地后可消除）。

## 变更文件清单

- 新增：`components/LegalArticle.vue`、`components/PaymentQrDrawer.vue`、`components/PaymentCodepayDrawer.vue`、`components/PaymentCryptoDrawer.vue`、`composables/usePolling.ts`
- 修改：`utils/payment.ts`、`utils/date.ts`、`utils/format.ts`、`views/legal/Privacy.vue`、`views/legal/Tos.vue`、`views/order/Shop.vue`、`views/order/Index.vue`、`views/subscription/Index.vue`、`views/recharge/Index.vue`
- 未改：`main.ts`、`router/index.ts`、`stores/**`、`views/admin/**`、`styles/**`、`api/**`

## 回滚

按上述 14 个路径 `git checkout --` 即可回退本轮（新增 5 个文件直接删除）；工作区其它 fixer 改动不受影响。未 commit，等待 lead 统一部署。
