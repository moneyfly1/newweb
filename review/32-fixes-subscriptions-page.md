# 32 subscriptions 管理页数据/分页层迁 useTable 报告（task-24）

- 执行：frontend-auditor（task-24），2026-11-30；只改白名单文件：`views/admin/subscriptions/Index.vue`
- **未部署、未 commit、无新依赖**；该页此前的 login-as / usePageLoad / 批量操作等上一轮改动全部保留（未回退）
- 业务动作（行内改期/设备/备注/线路、批量、重置、发邮件、二维码/复制链接、login-as、详情）**零逻辑改动**

## 验证（最终态，全量工作区）

```
export PATH="/opt/homebrew/bin:$PATH"; cd frontend
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 10.51s（无 warning）
```
> 迁移期间曾出现 `views/admin/logs/Index.vue` 的 TS 报错（另一位 fixer 在途编辑，非本任务文件），随后其完成后全量恢复；本页自身 tsc 全程无错误。最终验证以全量工作区通过为准。

## 边界清单（迁移只触碰左列）

| 数据层（本轮迁移） | 业务动作（一行未改） |
|---|---|
| `usePageLoading` + `beginLoad/endLoad` → `useTable.loading` | 行内改期：`inlineAddTime / inlineSetExpire`（乐观更新+失败回滚） |
| `tableData` ref（手工赋值） → `useTable.tableData` | 行内设备：`inlineAddDevice / inlineSetDevice` |
| `sortState` ref → `useTable.sortState`（保留列→接口字段映射） | 行内备注 `saveNotes`、线路 `handleLineTypeChange` |
| `pagination` ref → `useTable.pagination` | 批量：清理/启用/禁用/发邮件/删除（`runBatch` 等） |
| 手写 `fetchData`（拼 page/page_size/search/status/line_type/sort/order + 行派生字段） | 重置订阅、发订阅邮件、启用/禁用、删除用户、清理设备 |
| 手写 `handleSearch` / `handleRefresh` / `handleSorterChange` | 二维码弹窗 `showSingleQR/renderSingleQRCode`、复制通用/Clash 链接 |
| 桌面表格 `@update:page/page-size` 两路手写 | 「后台」旁观 login-as（上一轮 per-tab 实现） |
| 行数据派生 `_expireTs/_deviceLimitEdit` → `useTable.afterLoad` | 详情抽屉 `handleViewDetail`、usePageLoad 激活刷新入口 |

## 改动清单

- `const { loading, tableData, pagination, sortState, loadData } = useTable(listAdminSubscriptions, { defaultPageSize: 10, pageSizes: [10,20,50,100], getParams: () => ({ search, status, line_type }), afterLoad: 补 _expireTs/_deviceLimitEdit })`
- `fetchData` 保留为 `loadData` 的同名包装（所有业务动作里的 `fetchData()` 调用点无需改）；`handleSearch` = `pagination.page = 1; fetchData()`（与旧一致）；`handleRefresh` = `fetchData()`。
- `handleSorterChange` 保留原「`sub_count → universal_count`、未知列 → id、默认 id desc」映射，写入 `useTable.sortState` 后回第 1 页重查。
- 桌面 `n-data-table` 删除手写 `@update:page/@update:page-size`（改由 `pagination.onChange/onUpdatePageSize` 驱动），`@update:sorter` 保留；手机 `ListPagination` 的 `v-model:page` + `@update:page` 绑定原样保留。
- 删除不再使用的：`usePageLoading` import、`beginLoad/endLoad`、手写 `pagination` ref、`tableData` ref、手写请求拼参、旧错误提示分支。

## 行为对照（迁移前后）

| 维度 | 迁移前 | 迁移后 | 结论 |
|---|---|---|---|
| 搜索 | `searchQuery + handleSearch`：page=1 重查 | 同（`pagination.page=1; fetchData()`） | 等价 |
| 状态筛选 / 线路筛选 | 选值即 `handleSearch`，空值不下发 | 同（`getParams` 空值不下发） | 等价 |
| 排序 | 列 key 映射（id/expire_time/device_limit/status/sub_count→universal_count），默认 id desc，回第 1 页 | 同（写入 useTable.sortState，再 fetchData） | 等价 |
| 每页条数 | 默认 10，可选 10/20/50/100；改页大小回第 1 页 | 同（useTable `onUpdatePageSize` 同样回第 1 页） | 等价 |
| 桌面翻页 | `@update:page` 手写 → page + fetchData | `pagination.onChange` → 同语义（useTable 内部序号守卫） | 等价（并消除事件/对象双触发隐患） |
| 手机 ListPagination | `v-model:page` + fetchData；`page-count` 由 itemCount/pageSize 计算 | 同（绑定未改） | 等价 |
| loading 遮罩 | `beginLoad(有数据)`：翻页保留旧数据不遮罩 | useTable.loading：仅首载/空数据为 true | 等价 |
| 快速切换筛选/翻页 | 无请求序号守卫（旧响应可能覆盖新数据） | useTable 带 reqSeq，丢弃过期响应 | 改善 |
| 行内改期/设备/备注 | 乐观更新、失败回滚，不刷新列表 | 完全未改；`_expireTs/_deviceLimitEdit` 仍由 afterLoad 补 | 等价（字段存在性不变） |
| 行内线路切换 | 成功后 `fetchData()` | 同（函数名保留） | 等价 |
| 批量操作/重置/删除/清理设备 | 成功后 `selection.clear()` + `fetchData()` | 同 | 等价 |
| 发邮件 / 复制链接 / 二维码 | 只发请求或本地渲染，不刷新列表 | 同 | 等价 |
| KeepAlive 激活刷新 | `usePageLoad(fetchData)` 静默刷新、不重置分页 | 同（fetchData 别名 loadData，保留当前页） | 等价 |
| URL `?search=` | watch 后写入 searchQuery 并 `fetchData()` | 同 | 等价 |
| 错误提示 | `message.error('获取订阅列表失败')` | useTable 统一 `error.message \|\| '加载失败'` | 轻微文案差异（不影响行为） |

## 风险与回滚

- 风险：① 列表错误提示文案由「获取订阅列表失败」变为接口 message/'加载失败'（轻微）；② useTable 的请求序号守卫会在极快连续操作时丢弃旧响应（期望行为）；③ 业务动作全部未改，仅数据层替换，回归只需验证「翻页/筛选/排序 + 行内编辑 + 批量/重置后刷新」。
- 回滚：`git checkout -- frontend/src/views/admin/subscriptions/Index.vue` 即可；未 commit，其它文件未动。
