# 20 · 后台分页组件化 + 样式下沉 + 低风险页面去重（task-16）

- 依据：task-16；只改前端白名单（`views/admin/**`、`views/help/**`、`styles/**`、新增 `views/admin/components/ListPagination.vue`），未部署、未 git commit。
- 结果：新增 `ListPagination.vue`；**26 处分页**统一到组件（17 个文件），另补 tickets 手机端缺失的分页；`.list-pagination` 样式下沉全局并删除 4 页重复 scoped 块 + 10 处重复 inline style；UserDetailDrawer 改用 `utils/subscriptionUrl.ts`。help/ThemePicker 两项经评估不适合本轮白名单内实施（方案见第五节）。
- 验证：`npx vue-tsc --noEmit` exit 0；`npm run build` ✓ 9.19s exit 0。

## 一、改动清单

| 文件 | 改动 |
|---|---|
| `views/admin/components/ListPagination.vue`（新增） | 统一分页器组件（props/事件与 naive n-pagination 对齐，drop-in 替换） |
| 17 个后台列表页 | `<n-pagination>` → `<list-pagination>`，新增组件 import；删除 10 处重复 `style="margin-top:16px; justify-content:flex-end"` 与 4 处显式 `class="list-pagination"` |
| `views/admin/tickets/Index.vue` | 额外修复：手机端原本没有分页入口（只能看第一页），补 `<list-pagination>` + `handleTicketPageChange/handleTicketPageSizeChange`（同步 `filters.page/page_size`） |
| `styles/admin-mobile.css` | 新增全局 `.list-pagination`（桌面右对齐 / 手机居中） |
| `views/admin/abnormal-users/Index.vue`、`invites`、`logs`、`redeem` | 删除各自 scoped `.list-pagination`（基础规则 + 手机居中覆盖）及随之变空的 media 块 |
| `views/admin/users/components/UserDetailDrawer.vue` | 删除本地 `buildTypedSubscriptionUrl` 复制实现（与 `utils/subscriptionUrl.ts` 逐行相同），改为 import |

分页替换明细（26 处）：logs 7、nodes 2、invites 2、stats/DeviceUsageSection 2、users/settings/subscriptions/redeem/promotions/packages/orders/levels/knowledge/email-queue/custom-nodes/announcements/abnormal-users 各 1。替换后全站 admin 内共 27 处 `<list-pagination>`（含 tickets 新增 1）。

## 二、ListPagination 兼容说明（行为零变化）

组件属性/事件名与 naive `n-pagination` **完全一致**，页面只改标签名即可：

| 页面原写法 | 组件行为 |
|---|---|
| `v-model:page` | 声明 `page` prop + `emit('update:page')`，父级 v-model 与显式 `@update:page` 监听器（Vue 会合并成数组）都照旧触发 |
| `v-model:page-size` / `:page-size` | `pageSize` prop + `emit('update:page-size')`（kebab 事件名，与 naive 一致；v-model 与 `@update:page-size` 都能命中） |
| `:item-count` / `:page-count` | 两个都透传；未传的为 `undefined`，naive 内部「pageCount 优先、否则按 itemCount 计算」的规则不变，两种模式均覆盖 |
| `:page-sizes` / `show-size-picker` / `size` | 原样透传（默认 pageSizes `[10,20,50,100]`、showSizePicker `false`、size `medium`，均与 naive 默认一致） |
| `class` / `style` / `v-if` / `v-else` | 组件单根节点为 n-pagination，attrs 自动合并；`v-if/v-else` 分支（nodes 桌面/手机两套分页）保持不变 |
| 分页样式 | 组件根节点固定带 `.list-pagination`：桌面 `margin-top:16px; justify-content:flex-end`，手机（含触屏横屏）居中 |

- 操作后请求参数路径经逐一核对：多数页 `fetchX` 直接读 `pagination.page/pageSize`；tickets 例外，请求取 `filters.page/page_size`，已在其新增的手机分页 handler 里同步两套状态。

## 三、`.list-pagination` 样式下沉

全局新增（`styles/admin-mobile.css` 末尾，非媒体查询内 + 手机媒体查询内两条）：

```css
.list-pagination { margin-top: 16px; justify-content: flex-end; }
@media (max-width: 767px), (pointer: coarse) and (max-height: 500px) {
  .list-pagination { justify-content: center; }
}
```

删除的重复：abnormal-users / invites / logs / redeem 四页 scoped 各 2 条规则（含空 media 块）；10 处 inline `style="margin-top: 16px; justify-content: flex-end"`。保留 knowledge/promotions 两处 `style="margin-top:12px; justify-content:center"`（仅手机端渲染，属页面个别节奏，不做统一）。

## 四、低风险去重（第 3 项）

1. **UserDetailDrawer → `utils/subscriptionUrl.ts`（已完成）**：本地 `buildTypedSubscriptionUrl` 与 util 逐行相同（shadowrocket/v2ray/hiddify 原样、其余补 `type` 参数、URL 非法时字符串拼接），删除本地 16 行改为 import，`getSubscriptionUrl` 的「直取 urls[key] → 回退 universal/clash → 补 type」逻辑不变。
2. **help/Index.vue 复用 LegalArticle（评估后未实施）**：两者结构不兼容——`LegalArticle` 是「标题 + 目录 + 单个 n-card 插槽 + 法务排版」壳；帮助中心是 6 个板块卡片（知识库/FAQ/教程/下载/联系）+ 下载平台 tabs + 客户端卡片网格，套壳会破坏布局与样式。滚动高亮逻辑确实重复约 40 行（`views/help/Index.vue:295-340` 与 `components/LegalArticle.vue:55-105`，阈值 130px、底部特殊处理、rAF 节流、keep-alive 绑/解绑完全一致）。**建议下批**抽 `composables/useScrollSpy.ts`：
   ```ts
   useScrollSpy({ ids: () => string[], getActiveOffset?: () => number })
   // 返回 { activeSection, jumpTo }；内部处理 rAF 节流、scroll 监听、onMounted/onActivated 绑定、
   // onDeactivated/onUnmounted 解绑、滚到底高亮最后一节
   ```
   两处调用方各删 ~40 行，净减约 60 行。**本轮未做原因**：需同时写 `composables/**`（新文件）与 `components/LegalArticle.vue`（改 import/删逻辑），两者都不在 task-16 白名单。
3. **ThemePickerDrawer（不适用）**：`views/admin/components/ThemePickerDrawer.vue` 不存在；主题抽屉在 `layouts/UserLayout.vue:115-130/385-400` 与 `layouts/AdminLayout.vue:100-115/393-404` 各有一份（模板 8 行 + 样式 ~17 行，除容器宽度/关闭逻辑外完全一致）。抽公共组件需要改两个 layout + 新建 `components/ThemePickerDrawer.vue`，均不在白名单（layouts 归其它 fixer / 前几轮已明确归属），**建议交给 layouts owner 或下批**：新建 `components/ThemePickerDrawer.vue`（props: `show`, `v-model:show`；内部渲染现有 `.theme-picker-*` 网格 + `appStore.setTheme`），两个 layout 各删 ~25 行。

## 五、6 个手写分页页迁 `useTable` 可行性（只评估，未实施）

| 页面 | 现状 | 迁移方案 | 风险/结论 |
|---|---|---|---|
| admin/orders | 手写 `pagination` reactive + `usePageLoading` + `fetchOrders`；桌面 `n-data-table :pagination` + 手机独立 `<list-pagination>`；还有 `orderStats` 汇总联动 | `useTable(listAdminOrders, { getParams, afterLoad })`；用 `afterLoad` 在 page==1 时刷新 orderStats；批量选择迁 `useBatchSelection` | **中**：`pagination` 同时被桌面 data-table 与手机分页复用，且搜索/状态筛选分散在 `filterValues/searchQuery` 两套变量；需回归「筛选后重置页码、批量后刷新」两组路径 |
| admin/custom-nodes | 手写 `pagination` + `usePageLoading`；上表 `sort` 状态由 `sortState` 驱动 | 可直接换 `useTable`（含 `defaultSort`/`handleSorterChange`）；分页 UI 已组件化 | **低-中**：`fetchData` 只依赖 pagination/sort/search，改造面小；需验证 sortable 拖拽（`source` 区）不受影响 |
| admin/invites | 两张独立列表（邀请码/邀请记录），`page-count` 模式 + 本地 `codePage/relPage`、`pageSize` 常量 20 | 两个 `useTable` 实例（或 `useTable` + 自定义分页 props） | **中**：两张表在 tabs 里共享 loading/批量状态不同；`page-count` 模式需让 `useTable` 暴露 pageCount（或切换为 item-count，需后端 total 已有） |
| admin/redeem | 手写 `pagination` + `usePageLoading`；含批量生成/删除、排序 | `useTable(listRedeemCodes)` + 批量用 `useBatchSelection` | **中**：生成弹窗成功后要刷新当前页；删除最后一条时的空页回退行为需保持 |
| admin/mystery-box | 无分页（奖池折叠列表全量加载 + 统计），不是标准列表页 | 不适用 `useTable` | **不建议迁**：数据结构是嵌套「奖池→奖品」，`useTable` 的分页/排序语义不匹配 |
| admin/tickets | 手写 `pagination` + `filters.page/page_size`（双状态），桌面 data-table 分页 + 本轮新增手机分页 | `useTable(listAdminTickets, { getParams: () => filters })`，删掉 `filters.page/page_size` 双写 | **中**：需把 `filters.page` 与 `pagination.page` 合一（本轮已加同步函数，迁移时删除）；排序 `sortState` 可直接用 `handleSorterChange` |

结论：custom-nodes 风险最低可先做；orders/tickets 需处理「双套分页状态」；invites/redeem 需回归批量与空页；mystery-box 不适用。建议逐页独立提交 + 回归，不在本轮实施。

## 六、验证与产物抽查

```
cd frontend
export PATH="/opt/homebrew/bin:$PATH"
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 9.19s，exit 0（无 warning/error）
# 收尾复跑（工作区其它 fixer 另有改动）：vue-tsc exit 0、✓ built in 8.51s，exit 0
```
- 源码：`views/admin` 内已无页面级 `<n-pagination>`（仅组件内部使用 1 处）；`<list-pagination>` 共 27 处；18 个文件 import 组件（17 替换 + tickets 新增）。
- 构建产物：`ListPagination.vue_...js` chunk 存在；`dist/assets/css/*.css` 含全局 `.list-pagination{margin-top:16px;justify-content:flex-end}` 与手机端居中覆盖；4 页 scoped 重复规则已消失（源码 grep 无 `.list-pagination` 残留，组件根类除外）。

## 七、残余风险与回滚

- 风险：
  1. 组件事件名用 kebab `update:page-size`（与 naive 一致）；若后续有人给组件加 `emit('update:pageSize')` 的 camel 版本，需确认 Vue 的事件查找仍能命中两种监听写法（当前 vue-tsc + 构建通过，运行期语义与 naive 相同）。
  2. tickets 新增手机分页是本轮唯一的「行为新增」：同步维护 `pagination` 与 `filters` 两套状态；已在报告与注释中标注，后续迁 `useTable` 时应合并为一套。
  3. 部分页面分页从 inline style 改为全局类，手机端居中为统一后的视觉变化（原本就有 4 页如此，其余跟进）。
- 回滚：新增组件可整体删除；页面改动为「标签名 + import + 删除重复样式」，`git checkout -- <file>` 即可逐页回退；未改后端、未部署、未 commit。
