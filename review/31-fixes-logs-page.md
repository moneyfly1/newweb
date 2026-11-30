# 31 · logs 页 7 Tab 迁 useTable + coupons 死代码清理（task-23）

- 依据：task-23；只改白名单（`views/admin/logs/`、`views/admin/coupons/`），未部署、未 git commit。
- 结果：`logs` 页 7 个 Tab 的独立手写分页/排序/加载状态全部收敛到 7 个 `useTable` 实例（文件 −278 行），行为保持；`coupons` 删除已无引用的 `handlePageChange`；全量复查确认 admin 内**已无手写 `pagination` 状态的服务端列表页**（剩余仅客户端分页/嵌套结构/非列表页）。
- 验证：`npx vue-tsc --noEmit` exit 0；`npm run build` ✓ 7.93s exit 0。

## 一、改动清单

| 文件 | 改动 |
|---|---|
| `views/admin/logs/Index.vue` | 新增 `asPage()` 归一化 + `makeTableOptions()` 工厂 + 7 个 `useTable` 实例（audit/login/registration/subscription/balance/commission/system）；删除 7 份 `xxxSortState` ref、7 份 `xxxPagination` reactive、7 组 `xxxLoading/xxxData` ref、6 个 `loadXxxLogs` + `loadSystemLogs`、7 个 `handleXxxSorterChange`；原变量名以别名方式保留（`auditData = auditTable.tableData` 等），模板零改动；顺带清理 7 个未使用的 naive 具名导入 | 1185 → 907 行（−278） |
| `views/admin/coupons/Index.vue` | 删除死代码 `handlePageChange`（4 行，已无引用；表格分页走 `:pagination` 的 useTable 回调） | −4 |

## 二、logs 行为对照

| 行为点 | 迁移前 | 迁移后 |
|---|---|---|
| 分页状态 | 7 个 `reactive pagination`（各自 page/pageSize/itemCount/showSizePicker/pageSizes + onChange/onUpdatePageSize） | 7 个 `useTable` 实例的 `pagination`（默认值相同：pageSize 10、`[10,20,50]`、showSizePicker） |
| 加载态 | 7 个 ref，`loading=true/false` 包住整个请求 | 各实例的 `loading`（有数据时翻页不遮罩） |
| 排序 | 7 个 `xxxSortState` + 7 个手写 `handleXxxSorterChange`（清除时回 id desc） | `useTable` 内置同逻辑；每个实例 `defaultSort` **独立对象**（工厂克隆，避免共享排序串台） |
| 请求参数 | `page/page_size/sort/order`；system Tab 另加 `level/module` | 相同（system 通过 `getParams` 注入 level/module） |
| 响应形状 | `res.data?.items \|\| res.data \|\| []`（兼容数组） | `asPage()` 归一化：`{items,total}` 原样、数组则 `items=数组, total=length`（数组形状下分页页数从 0 修正为正确值，属修正） |
| 初始加载 | `onMounted(loadAuditLogs)` | 相同（`loadAuditLogs = auditTable.loadData`） |
| 切换 Tab 懒加载 | `handleTabChange` 中 `if (xxxData.length===0) loadXxxLogs()` | 不变（`xxxData` 为 `tableData` 别名 ref） |
| 清空当前日志 | `handleClearCurrent` 后按 `loaders[currentTab]` 刷新当前 Tab | 不变（loaders 中的 `loadXxxLogs` 为别名） |
| 全局搜索弹窗 | 独立 `request.get('/admin/logs/global-search')`，与分页无关 | 未改 |
| 批量「复制所选」 | 7 个 `useBatchSelection` + checked 桥接 + `lineFormatters` | 未改（选择源为新 `tableData` 别名，行为一致；useTable 内部 checkedRowKeys 未接管，无双源） |
| 分页 UI | 7 个 `ListPagination`（v-model + `@update` 手调加载） | 模板未改（`@update:page` 调 `loadXxxLogs` 别名） |
| 请求竞态 | 无 | `useTable` 内置请求序号守卫（增强：快速翻页/切 Tab 时旧响应不覆盖） |
| 错误提示 | `error.message \|\| '加载失败'` | `useTable` 同一文案，无变化 |

## 三、死代码清理（coupons + 全站复查）

- 删除 `views/admin/coupons/Index.vue` 的 `handlePageChange`（review/28 已指出无引用；该页表格 `:pagination="pagination"` 走 `useTable` 回调，不需要手写 handler）。
- 全站复查 `const handlePageChange` / `const handlePageSizeChange` 定义与引用：剩余文件中均为「2 处定义 + 2 处模板 `@update` 引用」（`abnormal-users`、`email-queue`、`users`、`packages`、`levels`，以及用户端 `views/redeem`、`views/device`、`views/node`），**全部仍被使用，无其它死代码**；`ListPagination` 不透传 naive 的 `onChange`，所以这些 handler 仍是分页加载所必需的（非冗余）。

## 四、复查：admin 剩余手写 pagination 清单

- admin 内 `xxxPagination = reactive/ref` 的服务端列表分页状态：**已归零**（logs 本轮迁完；`subscriptions` 也已在并行修复中迁到 `useTable`——该文件 00:58 由其它 fixer 修改，我未触碰，仅在最终状态核实）。
- admin 使用 `useTable` 的文件：**15 个**（abnormal-users、announcements、coupons、custom-nodes、email-queue、invites、levels、logs、nodes、orders、packages、redeem、subscriptions、tickets、users）。
- 仍保留的「非 useTable 分页」及原因：

| 页面 | 类型 | 保留原因 |
|---|---|---|
| `settings/Index.vue`（备份列表） | 客户端切片：`backupPage/backupPageSize` 对 `filteredBackupList` 分页 | 数据已在本地、非服务端分页，迁 useTable 无收益 |
| `knowledge/Index.vue`、`promotions/Index.vue` | 客户端分页：桌面 `n-data-table :pagination="{pageSize:20}"` + 手机端 `mobileArticlePage/mobilePage` | 后端一次返回全量，属客户端分页；迁 useTable 需改后端分页接口 |
| `mystery-box/Index.vue` | 无分页：奖池折叠 + 奖品嵌套表 | 嵌套结构，useTable 语义不匹配（review/20、28 已评估） |
| `config-update/Index.vue` | URL 行编辑器（无分页） | 非列表页 |
| `Dashboard.vue`、`stats/Index.vue`、`DeviceUsageSection.vue` | 统计卡/图表/明细（无分页状态） | 非分页列表页 |

## 五、验证

```
cd frontend
export PATH="/opt/homebrew/bin:$PATH"
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 7.93s，exit 0（无 warning/error）
# 收尾复跑（工作区仍有其它 fixer 改动）：vue-tsc exit 0、✓ built in 7.99s，exit 0
```
- 静态核对：logs 内 `useTable` 实例 7 个、`ListPagination` 7 处、无 `reactive`/`xxxSortState` 残留、无手写 `loadXxxLogs async`；`handleTabChange`/`handleClearCurrent`/`onMounted` 引用均为别名；模板 `@update:sorter`/`@update:page` 全部指向别名或 useTable 内置函数。
- coupons：`handlePageChange` 已不存在；全站 grep 无其它未引用 pagination handler。

## 六、风险与回滚

- 风险：
  1. `asPage()` 统一响应形状：若某日志接口返回 `{ data: { list: [...] } }` 这类非 `items` 结构，会显示为空——已核对 7 个接口旧代码都是 `items` 或数组两种形状，无第三形态。
  2. 7 个 `useTable` 实例各自持有 `useMessage`/请求序号，内存开销可忽略（原来 7 组 reactive 状态同样存在）。
  3. 数组形状响应下 itemCount 由 0 变为数组长度（分页页数更准确，属修正而非回归）。
  4. coupons 仅删死代码，行为无变化。
- 回滚：`logs/Index.vue`、`coupons/Index.vue` 两文件 `git checkout --` 即可还原；未动后端/数据库，未部署、未 commit。
