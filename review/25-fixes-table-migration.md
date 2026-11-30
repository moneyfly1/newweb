# 25 后台 orders/tickets 迁 useTable + isQrCodeUrl 复核报告（task-19）

- 执行：frontend-auditor（task-19），2026-11-30；只改白名单：`views/admin/orders/`、`views/admin/tickets/`、`utils/payment.ts`
- 未动其它文件；**未部署、未 commit、无新依赖**；工作区前三轮改动未回退
- 协作：迁移中途 mobile-auditor 跑全量 vue-tsc 看到的 tickets 重复声明/`beginLoad` 未定义，是「新旧代码并存」的瞬时状态；最终态已通过验证并已回消息告知「tickets 已稳定、可跑全量」

## 验证（最终态，全量工作区）

```
export PATH="/opt/homebrew/bin:$PATH"; cd frontend
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built（入口 222.66KB / gzip 64.96KB，与上一轮基本持平）
```

## 改动清单

| 文件 | 变化 |
|---|---|
| `views/admin/orders/Index.vue` | 772 → 791 行：删除手写 `pagination` reactive / `orders` ref / `usePageLoading` / 手写 `fetchOrders` 请求；改为 `useTable(listAdminOrders)`；`fetchOrders` 保留为「loadData + 第 1 页刷新统计卡」的包装；桌面表格改由 `pagination.onChange/onUpdatePageSize` 驱动；手机 `ListPagination` 绑定不变 |
| `views/admin/tickets/Index.vue` | 657 → 623 行：删除两套分页状态（`filters.page/page_size` + `pagination` reactive）、手写 `sortState`/`loadTickets`/`handleSorterChange`；改为 `useTable(listAdminTickets)`；`loadTickets` 保留为 `loadData` 别名（兼容所有既有调用点）、`handleSearch` 用 `reload()`；桌面表格去掉重复的 `@update:page/page-size`（原来对象 onChange + 事件两路都会触发，存在双拉）；手机 `ListPagination` + 手机分页 handler 保留 |
| `utils/payment.ts` | `isQrCodeUrl` **逻辑未改**，仅补充「兜底启发式 + 显式 payment_mode 优先」的文档注释（复核结论见下） |

## 行为对照

### orders/Index.vue

| 维度 | 迁移前 | 迁移后 | 结论 |
|---|---|---|---|
| 分页状态 | `reactive({page,pageSize,itemCount,...})` 手写 | `useTable.pagination`（字段一致 + onChange/onUpdatePageSize） | 等价 |
| 桌面翻页 | `@update:page` → `page=…; fetchOrders()` | `pagination.onChange` → 同 `fetchOrders()`（保留统计刷新） | 等价（且不再依赖模板事件） |
| 手机 ListPagination | 改 `pagination` 后 `fetchOrders()` | 不变 | 等价 |
| loading 遮罩 | `usePageLoading.beginLoad(有数据)`：翻页保留旧数据 | `useTable.loading`：仅首载/空数据为 true，翻页保留旧数据 | 等价 |
| 搜索/状态筛选 | `filterValues` → `searchQuery/statusFilter`，page=1，重查 | 不变（`handleSearch` 原样） | 等价 |
| URL `?search=` 联动 | `watch(route.query.search)` → `handleSearch` | 不变 | 等价 |
| 顶部统计卡 | 仅第 1 页请求 `getAdminDashboard` | 在 `fetchOrders` 包装里保留 `page===1` 才请求 | 等价 |
| 排序 | 无 sorter | 无 sorter（未新增） | 等价 |
| 错误处理 | 手写无 catch（异常冒泡） | `useTable` 统一 catch + `message.error`，loading 正常复位 | 改善（前端更稳） |
| 批量操作/详情/退款等 | 操作后 `fetchOrders()` | 同一函数名（现包装 `loadData`） | 等价 |

### tickets/Index.vue

| 维度 | 迁移前 | 迁移后 | 结论 |
|---|---|---|---|
| 分页状态 | **两套**：`filters.page/page_size` + `pagination.page/pageSize` 手工同步 | 一份 `useTable.pagination`；`filters` 只留 status/priority | 等价且消除双份同步（旧代码手机/桌面两处都要手改两个对象） |
| 请求参数 | `{...filters, sort, order}`（含 page/page_size） | `useTable` 组装 `page/page_size/sort/order` + `getParams` 的 status/priority（空值不下发） | 等价 |
| 桌面翻页 | `pagination.onChange` + `@update:page` 两路都调 `loadTickets`（可能双请求） | 只保留 `pagination.onChange` 单路 | 等价（消除潜在双拉） |
| 排序 | 手写 `sortState` + `handleSorterChange`（ascend→asc/desc，空则回 id desc） | `useTable.handleSorterChange`（同样映射、同样默认重置 id desc） | 等价 |
| 状态/优先级筛选 | `handleSearch` 重置 page=1 再查 | `handleSearch` → `reload()`（重置 page=1 再 loadData） | 等价 |
| 手机 ListPagination | `handleTicketPageChange/SizeChange` 同时改两套状态 | 只改 `useTable.pagination`；handler 保留（模板零改动） | 等价 |
| loading 遮罩 | `usePageLoading.beginLoad` | `useTable.loading`（语义一致） | 等价 |
| 回复/快捷状态/批量关闭 | `loadTickets()`（当前页刷新） | `loadTickets = loadData` 别名（当前页刷新） | 等价 |
| KeepAlive 激活刷新 | `usePageLoad(loadTickets)` | 不变 | 等价 |

## isQrCodeUrl 复核（结论：本轮不改代码，仅补文档）

当前判二维码的条件（按顺序短路）：`qr.alipay.com` → `https://qr.` 前缀（<200）→ URL 含 `qrcode`/`qr_code` → `weixin://…wxpay` → **任意 http(s) 且长度 <100**。

关键事实：`resolvePaymentAction` 的优先级为 **显式 `payment_mode` > 启发式**：
`forceCodepay + (mode==='qrcode' || isQrCodeUrl)` → `qrcode`；`forceCodepay || mode==='page' || isCodepayPageUrl` → `codepay`；`mode==='redirect'` → `redirect`；最后才 `mode==='qrcode' || isQrCodeUrl` → `qrcode`；否则 `redirect`。
且 `createPayment` / `createRechargePayment` 的类型声明里后端都会返回 `payment_mode?: 'qrcode'|'page'|'redirect'`（`api/order.ts:17`、`api/common.ts:60`）。

复核矩阵（`payment_mode` 有无 × URL 形态 → 当前行为）：

| 场景 | 当前分流 | 误判风险 |
|---|---|---|
| 后端带 `payment_mode=qrcode`，任意 URL | 二维码（不看启发式） | 无 |
| 后端带 `payment_mode=page` | 收银台（不看启发式） | 无 |
| 后端带 `payment_mode=redirect` | 跳转（不看启发式） | 无 |
| 无 mode，URL 含 `qr.alipay.com`/`https://qr.`/`qrcode` 关键词 | 二维码 | 无（明确特征） |
| 无 mode，码支付短链（<100，如 `https://pay.x.com/pay/ab12`） | 二维码（靠宽规则命中） | 预期行为：码支付通道通常短链即二维码内容 |
| 无 mode，普通短跳转链接（<100，如短链收银台） | 二维码（宽规则误命中） | **有**：用户扫码进入网页而非调起 App（非阻断，可继续支付） |
| 无 mode，长 URL 且无二维码特征 | 跳转 | 无 |

**结论：不修改启发式。** 理由：
1. 有 `payment_mode` 时启发式完全不参与（当前后端契约下是主路径），宽规则只影响缺 mode 的兜底场景；
2. 收紧（删除 <100 规则）会把「无 mode 的码支付短链二维码」改判为收银台/跳转，属于对真实支付链路的未知风险，需要后端确认所有支付渠道必返 `payment_mode` 后才能做；
3. 当前没有线上误判证据（误判不会阻断支付，只是把跳转页渲染成二维码）。

如需收紧的推荐方案（待后端契约确认后单独做）：删除 `<100` 与 `https://qr.` 的宽松前缀，仅保留明确特征（`qr.alipay.com` / 含 `qrcode|qr_code` / 显式 `payment_mode`）；同时 **要求后端所有 `createPayment`/`createRechargePayment` 响应必带 `payment_mode`**，并给码支付通道加白名单域名。本轮仅在 `utils/payment.ts` 增加注释说明该优先级与风险。

## 风险与回滚

- 残余风险：a) useTable 的 loading 语义与旧 usePageLoading 在「有旧数据时刷新」场景一致（都不遮罩），但 useTable 在请求异常时也会 message.error（原来可能静默失败/控制台报错）——属改善；b) tickets 桌面分页旧代码的双通道已消除，若线上曾依赖双请求无意义；c) orders 的统计卡只在第 1 页刷新（与原行为一致，翻回第 1 页会刷新）。
- 回滚：`git checkout -- frontend/src/views/admin/orders/Index.vue frontend/src/views/admin/tickets/Index.vue frontend/src/utils/payment.ts` 即可；未 commit。
