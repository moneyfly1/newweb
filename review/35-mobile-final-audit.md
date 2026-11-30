# 35 · 最终手机端回归审查（重构后全页面复核 + 小修复）（task-26）

- 依据：task-26；只读审查为主，发现 3 处确定的小问题已修（`views/admin/coupons`、`tickets`、`email-queue`），未部署、未 git commit。
- 范围：用户端 18 组页面 + 后台 19 个页面，重点核对 useTable/ListPagination 迁移、卡片/表格分支、抽屉弹窗限高、横屏、支付方式卡片、日志 7 Tab、订阅行内编辑。
- 结论：**本轮重构未造成手机端回归**；global 手机层（断点/横屏/弹窗限高/触控尺寸/安全区）均仍在；发现 1 个中等问题（coupons 手机端缺分页入口）+ 2 个低风险问题（详情区两列描述），已修。
- 验证：`npx vue-tsc --noEmit` exit 0；`npm run build` ✓ 7.82s exit 0（收尾复跑 7.78s，仍全绿）。

## 一、修复清单（3 处，均为单文件 <20 行）

| # | 页面 | 问题 | 级别 | 修复 |
|---|---|---|---|---|
| 1 | `views/admin/coupons/Index.vue` | useTable 是**服务端分页**，桌面由 n-data-table 内置分页承担，但手机卡片分支没有任何分页入口 → 手机上只能看到第一页 | 中 | 手机分支补 `<list-pagination v-model:page/page-size + item-count + @update="loadData">`，并 import 组件（约 12 行） |
| 2 | `views/admin/tickets/Index.vue` | 工单详情抽屉 `<n-descriptions :column="2">`：手机端抽屉内容宽约 369px，两列每格 <180px，工单号/标题频繁折行 | 低 | 改 `:column="appStore.isMobile ? 1 : 2"` |
| 3 | `views/admin/email-queue/Index.vue` | 邮件详情弹窗 `<n-descriptions :column="2" label-placement="left">`：95vw 弹窗内两列 + 左 label，邮箱/主题/错误信息多行挤压 | 低 | 改 `:column="appStore.isMobile ? 1 : 2"` |

## 二、逐页结论

### 用户端（18 组）

| 页面 | 结论 |
|---|---|
| 登录 / 注册 / 找回密码（auth + AuthLayout） | OK：AuthLayout `100dvh` + 键盘 focusin 滚动仍在；45px 输入框、44px 链接/提交按钮；Telegram widget 居中 |
| 首页 dashboard | OK：CSS 断点单列布局、欢迎卡统计横滑 scroll-snap、下拉刷新、卡片入场动画 |
| 套餐购买 Shop | OK：手机单列套餐卡、`pm-card-grid` 在 ≤400px 转单列、购买抽屉 `bottom + 85vh`、支付分流按 `appStore.isMobile` 走 jumpToPay |
| 订单列表 + 支付 order/Index | OK：状态筛选横向滑动吸顶、手机卡片列表 + 批量取消、6 个支付抽屉均 `:width="isMobile ? '100%' : N"`、二维码仅桌面（手机跳转支付） |
| 充值 recharge | OK：金额 chip ≥40px、PaymentMethodPicker（≤400px 单列）、待支付卡片 2 列按钮 |
| 订阅 / 设备升级 subscription | OK：手机端二维码按钮已 `v-if="!appStore.isMobile"` 隐藏（只留复制/一键导入）；快速导入 2 列；设备列表卡片；升级/支付抽屉 `bottom` 响应式 |
| 节点 node | OK：桌面表 `display:none`，手机区组卡片 + 筛选吸顶 + 批量测速 |
| 工单列表 ticket/Index | OK：桌面表/手机卡片分支完整，手机无分页（数据量小，与迁移前一致） |
| 工单详情 ticket/Detail | OK：消息气泡整宽、meta 行两列自适应、附件文件名折行、composer 整宽按钮 |
| 个人中心/设置 settings | OK：tabs 吸顶、手机 label 置顶、登录历史卡片、Telegram 绑定区 |
| 帮助 help | OK：抽 `useScrollSpy` 后板块目录吸顶/高亮正常；教程折叠卡、下载 tabs 40px、客户端卡网格 |
| 法律 Tos / Privacy | OK：LegalArticle 统一壳（目录 chip + 滚动高亮）正常，章节 id 与 toc 对齐 |
| 通知 notification | OK：筛选吸顶、未读描边卡、批量已读/删除底栏、40px 分页 |
| 邀请 invite | OK：手机卡片 + 批量复制/删除、3 列按钮网格 |
| 优惠券（用户）coupons | OK：纯卡片列表（无分页，历史行为） |
| 盲盒（用户）mystery-box | OK：卡片/奖品池布局；已知低风险遗留：奖品 `n-tooltip trigger="hover"` 触屏不可触发（review/04 已记录，未改） |
| 卡密兑换 redeem | OK：输入区 + 结果卡片、复制按钮 40px |
| 设备 device / 登录历史 history / 支付返回 payment/Return | OK：设备卡片、历史卡片+分页、返回页单列结果卡 + 自动跳转 |

### 后台（19 个页面）

| 页面 | 结论 |
|---|---|
| 仪表盘 admin/Dashboard | OK：`n-grid` 2 列统计卡 + 图表按容器宽度自适应 |
| 用户 admin/users | OK：useTable 卡片+分页、详情抽屉手机 100%、登录限制/身份相关抽屉 100vw-24px |
| 订阅 admin/subscriptions | OK：useTable 迁移后**手机卡片保留行内编辑**（+1月/+3月/半年/1年/2年、日期选择器单面板、设备 ±、备注输入）；按钮网格手机 3 列、≤360px 2 列；分页仍在 |
| 订单 admin/orders | OK：卡片列表 + 批量栏 + 手机分页 |
| 套餐 admin/packages | OK：卡片列表 + 分页 |
| 节点 admin/nodes | OK：桌面/手机两套分页（手机 `size=small` page-count 模式），卡片区组 |
| 专线 admin/custom-nodes | OK：搜索吸顶、卡片列表 + 分页、订阅来源宽表横向滚动 |
| 公告 admin/announcements | OK：卡片 + 分页 |
| 优惠券 admin/coupons | **已修**：补手机分页入口（见第一节） |
| 促销 admin/promotions | OK：手机工具条 + 卡片 + 分页（前轮补齐） |
| 知识库 admin/knowledge | OK：手机工具条 + 文章/分类卡片 + 分页 |
| 邀请码 admin/invites | OK：两表 item-count 模式分页（每页 20），卡片/表格分支完整 |
| 卡密 admin/redeem | OK：useTable 迁移后手机分页/卡片正常，生成后回第 1 页 |
| 盲盒 admin/mystery-box | OK：奖池折叠 + 奖品嵌套表（无分页，评估结论保留） |
| 统计 admin/stats | OK：手机「筛选」折叠 + 区间预设下拉（不再弹双月历）、图表/明细单列 |
| 日志 admin/logs | OK：7 Tab 卡片 + 各自分页；tabs 导航 `overflow-x:auto` 可横滑；系统 Tab 级别/模块筛选在手机工具条内 |
| 邮件队列 admin/email-queue | **已修**：详情弹窗描述单列（见第一节） |
| 工单 admin/tickets | **已修**：详情抽屉描述单列（见第一节） |
| 设置 admin/settings | OK：`admin-page-shell` 生效、手机吸顶标题、3 张 n-table 有 `.table-scroll`、FAB 保存、700px 强制高度已归零 |

## 三、重点检查项结论

| 检查项 | 结论 |
|---|---|
| useTable 迁移页手机分页 | 15 个 useTable 页中 14 个手机分支已有 `ListPagination`；仅 coupons 缺失 → **已修**。其余（tickets/nodes/orders 等）桌面/手机两套分页均保留 |
| ListPagination 绑定 | 已逐页核对 `v-model:page/page-size`、`:item-count` / `:page-count`、`show-size-picker`、`@update` 加载回调；`invites` 两条 item-count、`nodes` 桌面/手机 page-count、`settings` 客户端切片、`tickets` 手动同步 `filters.page` 均正确；无缺页/双请求绑定 |
| 卡片列表 vs 桌面表格分支 | 15 个 useTable 页全部为「桌面 `n-data-table` + 手机 `mobile-card-list`」成对分支，无「手机仍渲染桌面表」；优惠券修复后手机有翻页 |
| 抽屉/弹窗 max-height | 全局规则仍在（`styles/mobile-app-ui.css`：`.n-modal{max-height:calc(100dvh-96px);overflow-y:auto}`），长表单弹窗（知识库/促销/改密）不超屏；CommonDrawer 手机端 `calc(100vw-24px)` + body 可滚动 |
| 横屏判定 | `stores/app.ts` 仍是「宽度<768 或 (pointer:coarse && 高度≤500)」；全局样式断点已同步扩展，横屏保持 App 布局 |
| 支付方式卡片 393px | `PaymentMethodPicker`：正常 2 列 `minmax(0,1fr)`，≤400px 转单列（393px 命中单列）；卡片内文字 `min-width:0` + 折行，无溢出；余额/抵扣区 span 全宽 |
| 日志 7 Tab 手机布局 | 7 个 Tab 均为「手机卡片 + 分页」，tab 条横滑；每个 Tab 的挑选/排序/加载态独立（useTable 7 实例） |
| 订阅行内编辑手机可用性 | admin/subscriptions 手机卡片具备完整行内编辑（加时长、日期选择、设备上限、备注），日期选择器为单面板不溢出；按钮网格 3/2 列自适应 |
| 全局手机层回归 | 触控 40px、安全区、吸顶工具条、批量底栏、`100dvh`、横屏断点、`html.is-mobile-layout` 钩子均在；构建产物 CSS 抽查确认 |

## 四、只报告不修（低风险/历史遗留）

1. `logs` 手机卡片列表在加载时没有 `n-spin` 包装（切 Tab 首载有短暂空白）；改动应为单文件 7 处包裹，但会让 7 个 Tab 结构重复增加，收益低。
2. 用户端 `order/Index` 手机分页仍用原生 `n-pagination`（未组件化为 `ListPagination`）：功能正常、40px 可点区已有，属用户端与后台组件化范围差异，不强行统一。
3. 用户端盲盒 `n-tooltip trigger="hover"`（触屏不可触发）：历史遗留（review/04），改交互需产品确认。
4. `views/order/Shop` 等支付抽屉的 `width` 默认值 400 在手机端被 `CommonDrawer` 统一覆盖为 `calc(100vw-24px)`，无溢出；保留默认值不影响移动端。

## 五、验证

```
cd frontend
export PATH="/opt/homebrew/bin:$PATH"
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 7.82s，exit 0（无 warning/error）
# 收尾复跑：vue-tsc exit 0、✓ built in 7.78s，exit 0
```
- 产物抽查：`dist/assets/css/index-*.css` 含全局 `.list-pagination` 桌面/手机两条规则、`.n-modal{max-height:calc(100dvh - 96px)}`；AuthLayout chunk 含 `pointer: coarse ... max-height:500px` 横屏断点；coupons chunk 含 `list-pagination` 绑定。
- 本轮只改 3 个白名单文件（`views/admin/coupons`、`tickets`、`email-queue`），其余为只读复核。

## 六、残余风险

- coupons 补分页后手机端行为由「只有第一页」变为可翻页（修复而非回归）；若后端某筛选组合 total 不返回会退化为单页（该接口一直返回 total）。
- tickets/email-queue 描述列改为单列后，桌面端仍为两列（`:column` 按 `appStore.isMobile` 分支），无桌面回归。
- 未做真机/浏览器实测（本轮按任务要求为静态复核 + 构建验证）；建议部署后对 393×852 与 844×390 横屏各抽查：优惠券翻页、工单/邮件详情、日志 7 Tab、订阅行内编辑四处。
- 未部署、未 commit；回滚只需 `git checkout --` 上述 3 个文件。
