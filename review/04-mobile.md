# 04 · 手机端（H5，≤767px）布局与交互审查

- 范围：`/Users/apple/v2/frontend/src`（Vue3 + naive-ui），逐页覆盖：登录/注册/找回密码、仪表盘、套餐商城（order/Shop）、订单列表与支付（order/Index）、充值、订阅与设备升级、节点状态、工单（列表+详情）、个人中心/设置、通知、邀请/优惠券/设备/历史/兑换/盲盒、帮助/公告、支付回跳页，以及后台 admin 全部 20+ 页（表格、批量条、抽屉、弹窗）。
- 方法：纯代码审查（grep `isMobile` / `@media` / 固定宽高 / 表格 / 弹窗 / 触控尺寸），未改源码、未连生产、未触碰 dy.moneyfly.top；无本地渲染服务（本轮限时，代码证据足够定位问题）。
- 基线（已做好的部分，不重复报）：全局手机层 `styles/mobile-app-ui.css`（16px 卡片、44px 触控、吸顶工具条、批量底栏、`body.has-batch-bar` 底部留白）、`admin-mobile.css`（`.n-data-table` 横向滚动兜底/卡片化）、`user-mobile.css`、`app-mobile.css`（安全区、`.mobile-header` 毛玻璃、转场）；布局层 `UserLayout/AdminLayout` 已实现底部 tabbar + `env(safe-area-inset-bottom)` + "更多"抽屉；订单/充值/节点/通知/邀请/设备/历史/优惠券/工单列表、后台 20 个列表页均已做 `isMobile` 卡片列表 + 批量条，未发现横向溢出。下面只列**仍未解决**的问题。

## 问题表（页面｜问题｜级别｜证据｜建议）

| 页面 | 问题 | 级别 | 证据（文件:行） | 修复建议 |
|---|---|---|---|---|
| 手机横屏（全局） | 断点只看宽度：`isMobile = innerWidth < 768`。手机横屏（如 844×390）会切成桌面布局（220px 侧栏 + 24px 内容内边距），底部 tabbar/顶部 App 头消失，可用高度只剩 390px；`global.scss` 的横屏规则只改 `.mobile-tabbar/.mobile-header`，此时这两个元素根本不存在 | 高 | `stores/app.ts:349`；`layouts/UserLayout.vue:5`；`layouts/AdminLayout.vue:4`；`assets/styles/global.scss:178-193` | 判定加设备维度：`matchMedia('(pointer: coarse)')` 或 `(max-width:767px),(max-height:500px) and (orientation:landscape)`；或横屏时保留 App 布局、只压缩头/栏高度 |
| 后台·系统设置 | 用 naive `n-table`（不是 `n-data-table`）渲 3 张宽表：域名体检 **7 列**、备份列表 5 列、GitHub 同步文件 4 列。全局"手机端表格横向滚动"兜底选择器是 `.n-data-table`，完全不覆盖 `n-table`（`.n-table{width:100%;overflow:hidden}`），窄屏只能把列挤成窄条/撑出卡片 | 高 | `views/admin/settings/Index.vue:257-286`、`:397-420`、`:482-499`；兜底规则 `styles/admin-mobile.css:130-145` | 外面包 `<div class="table-scroll">`（`overflow-x:auto`）+ 表格 `min-width:720px`；或换 `n-data-table`（自带 scroll-x）；7 列体检表建议手机端改卡片行 |
| 后台·用户详情·登录限制抽屉 | 查询输入框写死 `style="width:340px"`，与"查询"按钮同排；手机端抽屉内容宽约 369px → 输入框被压/按钮挤出；抽屉里 3 张 `n-table`（账号/来源IP/失败次数/最近一次/操作，5 列）无横向滚动兜底 | 中 | `views/admin/users/components/LoginLimitDrawer.vue:21-22`（340px 输入框）、`:89`（180px）、`:94/:121/:154`（n-table） | 输入框改 `flex:1; min-width:0`；表格换 `n-data-table`（scroll-x）或手机端改卡片行 |
| 后台·数据统计 | `n-date-picker type="daterange"`（双月历并排，面板约 550px 宽）没有任何窄屏适配：全站样式只给 `n-date-picker` 宽度（`text-selection.css:36`），无 `.n-date-panel` 覆盖；393px 视口下日历面板横向溢出/被裁 | 中 | `views/admin/stats/Index.vue:19-24`（daterange + `filter-range`，仅 `max-width` 无面板处理） | 手机端换快捷区间按钮（近7/30天，代码已有 `dateShortcuts`）+ `type="date"` 单月；或给 `.n-date-panel--daterange` 加 `transform:scale(.72); transform-origin:top center` |
| 后台·知识库 / 促销活动 | 全站仅剩的两个**没有手机端分支**的后台列表页：仍是桌面 `n-data-table`，行内"编辑/删除"在横向滚动区外，用户要左右滑才能点到；其它列表页都已有 `v-if="!appStore.isMobile"` + `mobile-card-list` | 中 | `views/admin/knowledge/Index.vue:17-19`、`views/admin/promotions/Index.vue:8-14`；对照 `views/admin/coupons/Index.vue:42-59` | 按 coupons 的写法补 `v-if="!appStore.isMobile"` 桌面表 + 手机卡片列表 |
| 订阅（subscription） | 手机端仍渲染"二维码"按钮并打开二维码抽屉：同一台手机无法扫自己屏幕上的码，且抽屉只画 canvas 无"复制/一键导入" | 中 | `views/subscription/Index.vue:169,189,212`（二维码按钮，无 isMobile 分支）、`:341-346`（QR 抽屉） | ≤767px 隐藏二维码按钮，保留"复制 + 导入"；QR 抽屉仅桌面渲染（或在手机上改为"复制订阅地址"） |
| 订阅 / 商城 | 两页各自定义 `const isMobile = ref(window.innerWidth <= 767)`，只在 setup 时求值一次、不随 resize 更新，且与全站统一的 `appStore.isMobile`（`<768`，含 resize 监听）是双数据源；旋转/分屏后支付分支判断与抽屉 placement 可能不一致 | 中 | `views/subscription/Index.vue:701`、`views/order/Shop.vue:367`；对照 `stores/app.ts:348-362` | 删除本地 ref，统一用 `appStore.isMobile` |
| 登录/注册/找回密码 | `AuthLayout` 用 `height:100vh; min-height:100vh; overflow:hidden` + 内层 `overflow-y:auto`：iOS/Android 地址栏展开时 100vh 大于可视高度，底部"注册/重置密码"按钮会被地址栏/键盘压住，内层滚动区高度也算错 | 中 | `components/AuthLayout.vue:56-59`、`:72`（`.auth-main` 滚动）、`:211`（移动端断点） | 改 `height:100dvh; min-height:100dvh`，键盘弹出时对聚焦控件 `scrollIntoView({block:'center'})` |
| 后台·知识库/促销/改密弹窗 | 长表单弹窗（知识库文章编辑 `textarea :rows="10"`、促销活动 10 个字段、`AdminLayout` 改密 3 个密码框）用 `n-modal preset="card"` 居中，全局只约束宽度（92vw/95vw），无 `max-height`/键盘适配：393×~660 视口弹键盘后底部"保存"落在键盘后面 | 中 | `views/admin/knowledge/Index.vue:31-49`、`views/admin/promotions/Index.vue:16-54`、`layouts/AdminLayout.vue:118-136`；宽度规则 `assets/styles/global.scss:167-168`、`styles/admin-mobile.css:153-154` | 弹窗加 `:style="{maxHeight:'calc(100dvh - 96px)', overflow:'auto'}"`；长表单改 `n-drawer placement="bottom"` 并给 footer 加安全区 |
| 底部导航（用户端 + 后台） | 当前页不在 5/4 个 tab 里时（工单、节点、设备、通知、日志、系统设置…），底部 tab 全部不高亮，用户失去"我在哪"的定位；后台"更多"仅在抽屉打开瞬间高亮，关闭后无高亮 | 中 | `layouts/UserLayout.vue:82`（`active: activeKey === tab.key`）、`layouts/UserLayout.vue:184-190`；`layouts/AdminLayout.vue:87`、`:187-192` | 维护"页面→tab 分组"映射：非 tab 页统一高亮"更多"/"我的"，抽屉内当前项加选中态 |
| 后台·邮件队列详情 | 详情弹窗内 `n-descriptions :column="2"` + 720px 卡片在手机上被压成两列窄格，收件人/主题/错误信息反复折行；内嵌 `iframe min-height:400px` 与信息区抢高度 | 中 | `views/admin/email-queue/Index.vue:178-214`（`:180` column=2、`:202` iframe 400px） | 手机端 `:column="appStore.isMobile ? 1 : 2"`；iframe 改 `min-height:45dvh` |
| 帮助中心·知识库文章 | 文章是 `v-html` 富文本，移动端样式只兜了 `pre/code`；`img`、`table` 没有 `max-width`/横向滚动 → 后台插入大图或表格会撑破 95vw 弹窗 | 中 | `views/help/Index.vue:41`（720px 弹窗）、`:42`（v-html）、`:939-942`（移动端仅 pre/code） | 加 `.kb-article img{max-width:100%;height:auto}`、`.kb-article table{display:block;overflow-x:auto;max-width:100%}` |
| 工单详情 | 消息区 `max-height:58vh + overflow-y:auto` 与文档滚动形成嵌套滚动；输入区（textarea 96px + 整宽按钮）在键盘弹出后被顶出可视区，用户需先收键盘再滚动才能看到"发送回复" | 中 | `views/ticket/Detail.vue:455`（`.td-thread` 58vh）；输入区 `:118-128` | 手机端取消 `.td-thread` max-height（随页面滚动），或把 composer 做成吸底条 + `padding-bottom: env(safe-area-inset-bottom)` |
| 登录/注册 | 验证码/邀请码按钮写死 `width:120px` / `width:80px` 与输入框同排，≤360px 设备上输入框只剩 ~150px，占位文案折行 | 低 | `views/auth/Register.vue:30`、`:50` | 输入框 `flex:1;min-width:0`，按钮 `flex:0 0 auto`（输入框已是同组 flex，改 `min-width` 即可） |
| 后台·系统设置（结构） | 页面根容器是 `.settings-page`，不是 `.admin-page-shell`，导致 `admin-mobile.css` 里一批"后台手机端统一规则"（隐藏 `.page-header`、卡片 padding、`.mobile-toolbar`）对该页全部失效，只能在本页再写一套 1487-1516 行覆盖，两套规则已开始漂移 | 低 | `views/admin/settings/Index.vue:2`、`:1487-1516`；规则 `styles/admin-mobile.css:47-49` | 根容器补 `admin-page-shell` 类（或在 admin-mobile.css 中补 `.settings-page` 别名） |
| 后台·系统设置 | `.settings-card / .settings-layout { min-height:700px }` 在手机端也生效：短内容页被强制拉高 700px，底部出现大片空白（移动端 Safari 滚动距离变长） | 低 | `views/admin/settings/Index.vue:1424`、`:1429` | 移动端 `min-height:0` 或 `min-height:auto` |
| 后台·盲盒管理 | 奖池折叠面板头部 `header-extra` 里同时塞复选框 + 编辑 + 删除（每个 40px 触控目标），393px 上奖池名被挤成换行/省略 | 低 | `views/admin/mystery-box/Index.vue:44-50` | 手机端把"编辑/删除"收进 `n-dropdown`，或放正文 `pool-brief` 区（页面已有该结构） |
| 盲盒（用户端） | 奖池奖品用 `n-tooltip trigger="hover"`，文案却写"点击查看详情"：触屏无 hover，点标签无任何反应，奖品类型/库存看不到 | 低 | `views/mystery-box/Index.vue:105`（`trigger="hover"`）、`:103`（"点击查看详情"文案） | 改 `trigger="click"` 或手机端直接展开奖品行 |
| 支付弹窗（扫码/跳转） | 手机支付分支处理正确（`jumpToPay` 当前窗口跳转，`order/Index.vue:851-895`、`Shop.vue:647-690`、`subscription:1188-1234` 均按 isMobile 分流），但残留一段**不可达的手机支付 UI**：`showMobilePayDrawer` 从未置 true、`mobilePayUrl` 从未赋值，模板里却是 `tag="a" :href="mobilePayUrl" target="_blank"`（首次真被触发会打开空 href + 新窗口被 WebView 拦截） | 低 | `views/order/Index.vue:454-467,558,561,788,801`；`views/subscription/Index.vue:421-423,698` | 删除死代码，或改用 `jumpToPay` + 明确的按钮点击时机（保留 `payment_mode` 判断） |

## 覆盖情况（已核查、未发现新增问题）

- **仪表盘 `dashboard/Index.vue`**：欢迎卡统计改横向 scroll-snap；`main-grid` 用 `minmax(0,1fr)` 防溢出；下拉刷新有 `atTop()` 守卫。OK。
- **套餐商城 `order/Shop.vue`**：移动端单列商品卡、44px 主按钮、`pm-card-grid` 400px 转单列、购买抽屉 `bottom + 85vh`、支付按 mobile 走 `jumpToPay`。OK（仅 isMobile 双源问题已列）。
- **订单列表/支付 `order/Index.vue`**：手机端状态筛选横向滑动、卡片列表 + 底部批量取消、分页 40px、支付分流正确。OK。
- **充值 `recharge/Index.vue`**：金额 chip ≥40px、待支付卡片两列按钮、无横向溢出。OK。
- **节点 `node/Index.vue`**：`desktop-table` 手机隐藏、`mobile-cards` 卡片 + 筛选吸顶、`mobile-info-item` 两列自适应。OK。
- **通知 `notification/Index.vue`、邀请 `invite/Index.vue`、设备 `device/Index.vue`、历史 `history/Index.vue`、优惠券 `coupons/Index.vue`、工单列表 `ticket/Index.vue`**：均为"桌面表 v-if + 手机卡片列表 + 批量条 + 40px 分页"，未见溢出。
- **后台列表页**（users/orders/subscriptions/nodes/custom-nodes/config-update/coupons/packages/announcements/invites/redeem/levels/logs/abnormal-users/tickets/email-queue/mystery-box）：统一 `isMobile` 卡片化 + `BatchSelectBar`（手机上变固定底栏，`body.has-batch-bar` 已给 158px 底部留白）。仅 knowledge/promotions 两页遗漏（已列）。
- **支付回跳 `payment/Return.vue`**：`n-descriptions :column="1"`、≤767px padding 收紧，结果页无溢出。
- **安全区**：`layouts/UserLayout.vue:68,290-294`、`layouts/AdminLayout.vue:68,364-368` 均已 `env(safe-area-inset-bottom)` + `padding-bottom:72px`，无遮挡问题。

## Top 10 优先修复（按 ROI 排序）

1. `admin/settings`：3 张 `n-table` 宽表补横向滚动/换 data-table（7 列体检表手机端不可读）——`views/admin/settings/Index.vue:257,397,482`。
2. 横屏判定：手机横屏不要切成桌面 220px 侧栏布局——`stores/app.ts:349` + `global.scss:178`。
3. `LoginLimitDrawer`：340px 输入框改 flex + 3 张 n-table 加滚动——`:21,94,121,154`。
4. `admin/stats` daterange 双月历面板窄屏适配——`views/admin/stats/Index.vue:19-24`。
5. 知识库/促销活动补手机卡片分支（全站仅剩的桌面表后台页）——`knowledge:17`、`promotions:8`。
6. 订阅页手机端隐藏二维码按钮，只留复制/导入——`views/subscription/Index.vue:169,189,212,341`。
7. 去掉两处本地 `isMobile` ref，统一 `appStore.isMobile`——`subscription:701`、`Shop:367`。
8. `AuthLayout` 改 `100dvh` 并处理键盘回滚——`components/AuthLayout.vue:56-59,72`。
9. 长表单弹窗加 `max-height:calc(100dvh-96px)` + 底部安全区（知识库/促销/改密/邮件详情）——`knowledge:31`、`promotions:16`、`AdminLayout:118`、`email-queue:178`。
10. 底部 Tab 当前页高亮分组映射（用户端 5 tab / 后台 4 tab 之外页面无高亮）——`layouts/UserLayout.vue:82,184-190`、`layouts/AdminLayout.vue:87,187-192`。

## 备注 / 限制

- 本轮为代码静态审查，未起本地服务做设备级渲染；日期面板宽度、`n-table` 溢出等结论来自 naive-ui 组件实现（`node_modules/naive-ui/es/table|date-picker/src/styles/index.cssr.mjs`：`.n-table{width:100%;overflow:hidden}`、daterange 为 `left-calendar | right-calendar` 双栏网格）+ 全站缺少对应覆盖规则，建议修复后以 393×852 真机/DevTools 复核。
- 全部结论均为只读发现，未修改 `frontend/src` 任何文件；仅写本报告。
