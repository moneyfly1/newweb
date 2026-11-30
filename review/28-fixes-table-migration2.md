# 28 · invites/redeem 迁 useTable + mystery-box 评估 + 手写分页复查（task-21）

- 依据：task-21；只改白名单（`views/admin/invites/`、`views/admin/redeem/`、`views/admin/mystery-box/`），未部署、未 git commit。
- 结果：`invites`（两张列表）与 `redeem` 完成 `useTable` 迁移，`invites` 从 page-count 模式切到 item-count（后端已有 total，等价）；`redeem` 补「生成后回第 1 页」「删除末页空页回退」；`mystery-box` 评估后确认不适用、未改。admin 下已无「服务端分页 + 手写 pagination」的列表页（除 logs/subscriptions 两页，见第四节）。
- 验证：`npx vue-tsc --noEmit` exit 0；`npm run build` ✓ 7.89s exit 0。

## 一、改动清单

| 文件 | 改动 |
|---|---|
| `views/admin/invites/Index.vue` | 新增 2 个 `useTable` 实例（`codeTable` / `relTable`，`defaultPageSize: 20`，codes 带 `getParams: search`）；删除 `codes/relations/loadingCodes/loadingRels/codePage/relPage/codeTotalPages/relTotalPages/pageSize` 与手写 `fetchCodes/fetchRelations`；两个 `ListPagination` 由 `:page-count` 改 `:item-count + :page-size`；其余模板靠 `codes = codeTable.tableData` 等别名零改动 |
| `views/admin/redeem/Index.vue` | 迁 `useTable(listRedeemCodes, { defaultSort: id desc })`；删除 `usePageLoading/beginLoad/endLoad`、手写 `pagination/loadCodes/handleSorterChange`、`codes` 状态；`codes → tableData`；新增 `refreshAfterDelete()`（末页空页回退）与生成后 `reload()`（回第 1 页） |
| `views/admin/mystery-box/Index.vue` | **未改动**（仅评估；现有 `usePageLoad` 为 task-13 遗留，本轮无新 diff） |

## 二、行为对照

### invites（两张 page-count → item-count 列表）

| 行为点 | 迁移前 | 迁移后 |
|---|---|---|
| 请求参数 | codes：`page, page_size: 20, search`；relations：`page, page_size: 20` | 相同（`useTable` 生成 `page/page_size` + getParams search） |
| 页数来源 | 手算 `Math.ceil(total / 20)`（page-count 模式） | `item-count = total` + `page-size = 20`，n-pagination 内部计算，页数等价 |
| 排序 | 无（固定后端默认） | 无（未传 defaultSort，保持后端默认） |
| 桌面表格 | `:pagination="false"` + 外部 `ListPagination` | 同（未改） |
| 手机卡片列表 | `codes` / `relations` ref | `codeTable.tableData` / `relTable.tableData`（通过别名 `codes`/`relations` 保持模板不变） |
| loading | 两个独立 ref | `codeTable.loading` / `relTable.loading`（别名 `loadingCodes`/`loadingRels`，模板不变） |
| 批量选择 | `useBatchSelection(() => codes.value)` + 桥接 `checkedRowKeys` | 改为 `() => codeTable.tableData.value`，其余不变（useTable 自带 checkedRowKeys 未接管，避免双源） |
| 搜索 | 输入后 `fetchCodes()`，**不重置页码** | 相同（`fetchCodes = loadData`，保持原行为；页码重置留作后续优化） |
| 启用/禁用、删除、批量删除 | 操作后 `fetchCodes()+fetchStats()` | 相同（`fetchCodes` 为别名，无需改 handler） |
| 统计 | `fetchStats()` 独立 | 同（stats 与列表解耦） |
| 错误提示 | `e.message || '获取邀请码失败'` | `useTable` 统一 `error.message || '加载失败'`（轻微文案差异） |
| 竞态 | 无守卫 | 采用 `useTable` 请求序号守卫（增强，翻页/搜索快速切换不串数据） |

### redeem

| 行为点 | 迁移前 | 迁移后 |
|---|---|---|
| 请求参数 | `page, page_size, sort, order` | 相同（`useTable` 生成，`sortState` 默认 id desc） |
| 分页默认值 | pageSize 10 / `[10,20,50,100]` / showSizePicker | `useTable` 默认相同 |
| 桌面表格分页 | `:pagination` + 手写对象的 `onChange/onUpdatePageSize` | `useTable` 内置同名回调，逻辑相同（仍一次请求） |
| 表头排序 | 本地 `handleSorterChange`（清除时回 id desc） | `useTable` 内置同逻辑 |
| 手机分页 | `v-model:page/page-size` + `@update="loadCodes"` | 相同（`loadCodes = loadData`） |
| 批量生成 | 成功后 `loadCodes()`（停留当前页） | 成功后 `reload()`（**回第 1 页**，按任务要求；新码按 id desc 在最前） |
| 单条删除 | 成功后 `loadCodes()` | `refreshAfterDelete()`：先刷新；若当前页为空且 page>1 回退一页再拉（**末页空页处理**，正常路径行为不变） |
| 批量删除 | 成功后 `selection.clear()+loadCodes()` | `selection.clear()+refreshAfterDelete()`（同上） |
| 批量删除校验 | 已使用的不可删除（前端拦截） | 不变 |
| 错误提示 | `加载兑换码列表失败` | `useTable` 统一文案（轻微差异） |

## 三、mystery-box 评估结论（不适用，未迁移）

- 数据结构：`listAdminMysteryBoxPools()` **无分页参数**、一次返回全部奖池；渲染为 `n-collapse`（奖池）→ 内部 `n-data-table`（奖品），属「嵌套对象」而非分页列表。
- 分页一致性：管理端本来就没有分页入口（奖池通常个位数，全量加载可接受），不存在「该有分页却缺失」的问题；列表加载由 `usePageLoad` 统一（task-13 已做），与其它后台页一致。
- 结论：`useTable` 的分页/排序/筛选语义与嵌套结构不匹配，**保留现状**，无需强行迁移。

## 四、全量复查：admin 剩余的手写分页/列表状态

**已迁移 useTable（13 个页面）**：users、abnormal-users、orders、packages、nodes、custom-nodes、announcements、coupons、email-queue、levels、invites、redeem、tickets。

**仍保留手写状态（清单 + 原因）**：

| 页面 | 现状 | 保留原因 / 建议 |
|---|---|---|
| `logs/Index.vue` | 7 个 Tab（审计/登录/注册/订阅/余额/佣金/系统）各自 `xxxPagination` reactive + 6 个 `loadXxxLogs()`，模板重复 7 段 `ListPagination` | **下一批首选**：可 7 个 `useTable` 实例统一；改动面较大（每个 Tab 有独立批量选择/筛选），本轮白名单外 |
| `subscriptions/Index.vue` | `pagination = ref({...})` + `usePageLoading` + 手写 `fetchData`；但页面主体是行内日期编辑、批量、重置、二维码等业务逻辑 | 分页只占小部分，迁移需连带回归行内编辑/批量/搜索，风险中高；白名单外，建议单独任务 |
| `settings/Index.vue`（备份列表） | `backupPage/backupPageSize` 对 `filteredBackupList` 做**客户端切片** | 非服务端分页，数据已在本地；迁 useTable 无收益 |
| `knowledge/Index.vue`、`promotions/Index.vue` | 桌面 `n-data-table :pagination="{pageSize:20}"` 客户端分页 + 手机端 `mobileArticlePage/mobilePage` 客户端分页 | 后端一次返回全量、属客户端分页；迁 useTable 需改后端分页，超出范围 |
| `mystery-box/Index.vue` | 无分页（奖池折叠 + 奖品嵌套表） | 不适用（见第三节） |
| `config-update/Index.vue` | URL 行编辑/拖拽排序，非列表分页 | 非列表页 |
| `Dashboard.vue`、`stats/Index.vue`、`DeviceUsageSection.vue` | 无 `pagination` 状态（统计卡/图表/明细表不分页） | 非列表页 |

**附带发现（未改，因不在白名单）**：`coupons/Index.vue:419` 的 `handlePageChange` 已无任何引用（表格走 `:pagination` 回调），属死代码，可在下批删除；而 abnormal-users / email-queue / levels / packages / users 中的 `handlePageChange/handlePageSizeChange` 仍被模板 `@update:page(-size)` 使用（`ListPagination` 不透传 naive 的 onChange），**不是死代码**，保留。

## 五、验证

```
cd frontend
export PATH="/opt/homebrew/bin:$PATH"
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 7.89s，exit 0（无 warning/error）
```
- 静态核对：invites / redeem 已无 `usePageLoading/beginLoad/endLoad` 与手写 `pagination`/`fetchCodes async`；两文件均 import `useTable`；invites 两个 `ListPagination` 已从 `:page-count` 改为 `:item-count + :page-size`；redeem 模板 `codes → tableData` 完成、桌面 `@update:sorter` 保留。
- 迁移后 admin 内 `useTable` 页面 13 个；剩余手写状态仅 logs/subscriptions（+ 客户端分页/非列表页若干）。

## 六、风险与回滚

- 风险：
  1. invites 改 item-count 模式依赖后端返回 `total`——迁移前的 page-count 也由同一 `total` 计算，等价；若某后端接口不返回 total，页数会退化为 0（两接口均返回 total，已核对旧代码）。
  2. redeem 的「生成后回第 1 页」「删除末页回退」是**有意的行为变化**（task-21 要求）；正常非空页删除路径与之前一致。
  3. 错误提示文案统一为「后端 message 优先」，属轻微可感知差异。
  4. invites 搜索仍不重置页码（保持原行为）；如后续需要改为回到第 1 页，只需把 `fetchCodes` 换成 `codeTable.reload`（1 行）。
- 回滚：仅 `invites/Index.vue`、`redeem/Index.vue` 两个文件，`git checkout --` 即可还原；`mystery-box` 未改。未动后端/数据库，未部署、未 commit。
