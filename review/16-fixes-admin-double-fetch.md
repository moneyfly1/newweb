# 16 · 后台列表页双拉修复（usePageLoad 统一首屏加载）

- 依据：task-13；只改 `frontend/src/composables/usePageLoad.ts`（新增）与 `frontend/src/views/admin/**`，未部署、未 git commit。
- 目标：消除后台列表页「首次进入时 onMounted 与 onActivated 各拉一次」的双请求，同时保留 KeepAlive 切回时的静默刷新语义。
- 结果：新增 1 个 composable（84 行），**15 个列表页**完成迁移（每页净减 0~12 行，多数约 -5 行），`npx vue-tsc --noEmit` 与 `npm run build` 均通过。

## 一、页面清单（实际同时注册 onMounted + onActivated 的页面）

| # | 页面 | 首屏加载内容（onMounted 原逻辑） | 激活刷新内容（onActivated 原逻辑） | 原重复请求数 | 修复后 |
|---|---|---|---|---|---|
| 1 | admin/users | fetchUsers + 按 `?userId` 自动打开详情 | fetchUsers | 1 次列表 | 1 次（详情副作用仅首屏） |
| 2 | admin/abnormal-users | loadData | loadData | 1 次 | 1 次 |
| 3 | admin/orders | fetchOrders | fetchOrders | 1 次 | 1 次 |
| 4 | admin/packages | fetchPackages | fetchPackages | 1 次 | 1 次 |
| 5 | admin/nodes | fetchData + getConfigUpdateConfig + 启动 60s 定时器 | fetchData | 1 次（fetchData） | 1 次（定时器/配置仅首屏） |
| 6 | admin/custom-nodes | fetchData + loadSources | fetchData + loadSources | 2 次 | 各 1 次 |
| 7 | admin/announcements | loadData | loadData | 1 次 | 1 次 |
| 8 | admin/coupons | loadData | loadData | 1 次 | 1 次 |
| 9 | admin/invites | fetchStats + fetchCodes + fetchRelations | 同左 | 3 次 | 各 1 次 |
| 10 | admin/redeem | loadCodes | loadCodes | 1 次 | 1 次 |
| 11 | admin/mystery-box | loadPools + loadStats | 同左 | 2 次 | 各 1 次 |
| 12 | admin/tickets | loadTickets | loadTickets | 1 次 | 1 次 |
| 13 | admin/config-update | fetchConfig + fetchLogs + startPolling + nextTick 初始化拖拽 | fetchConfig + fetchLogs | 2 次 | 各 1 次（轮询/排序仅首屏） |
| 14 | admin/email-queue | fetchEmails + 单独拉一次全队列统计 | fetchEmails | 1 次（列表） | 1 次（统计仅首屏） |
| 15 | admin/levels | loadLevels | loadLevels | 1 次 | 1 次 |

- 合计：**每次首屏进入共少发约 20 个重复请求**（每页 1~3 个）。
- `admin/subscriptions` 上一轮（task-11）已用 `skipFirstActivated` 标记修复，作为参考实现本次未再改（行为等价，可后续统一迁移到 usePageLoad）。
- 只有 onMounted、没有 onActivated 的 `admin/knowledge`、`admin/promotions`、`admin/logs`、`admin/settings`、`admin/stats` **不存在双拉**，未改。
- 迁移后 `views/admin/**` 中仅 `admin/subscriptions` 仍是手写 onMounted+onActivated（带跳过标记），其余均走 composable。

## 二、usePageLoad 设计（`frontend/src/composables/usePageLoad.ts`）

```ts
usePageLoad(load, { refresh?, skipFirstActivate? = true })
```

- `onMounted` → `load()`：首屏加载（可含一次性副作用：详情自动打开、启动轮询/定时器、初始化拖拽）。
- `onActivated` → **首次激活跳过**（KeepAlive 组件首次挂载时 onActivated 会在 onMounted 之后再触发一次，这正是双拉根因）；之后每次从其它菜单切回 → `refresh()`（默认等于 `load`）。
- `onUnmounted` → 置 `disposed` 标记，之后生命周期回调不再触发加载。
- 错误处理：`load` 返回 Promise 时挂一个 `.catch` 记 `console.error`（避免 async 函数 reject 变成 Unhandled Rejection），页面内部原有的 message 提示逻辑不变。
- 非 KeepAlive 场景（组件不在 `<keep-alive>` 内）：`onActivated` 不触发，只有一次首屏加载，与手写 `onMounted` 等价。
- 不改动各页的加载态（`usePageLoading`/`useTable` 的 `beginLoad(hasData)` 逻辑原样保留），所以切回页面仍是「旧数据保留、不闪遮罩」的静默刷新。

**代表性用法**

```ts
// 简单页：首屏和切回都只是刷新数据（15 页里 11 页是这种）
usePageLoad(loadData)

// users：首屏多一个「按 URL 打开详情」副作用，切回只刷新
usePageLoad(async () => {
  await fetchUsers()
  if (route.query.userId) handleViewDetail(...)
}, { refresh: () => { fetchUsers() } })

// nodes：首屏启动 60s 定时器，切回只刷新节点
usePageLoad(() => { fetchData(); loadConfigUrls(); autoRefreshTimer = setInterval(...) },
  { refresh: () => { fetchData() } })
```

## 三、顺带检查：重复的分页器/工具条/表格配置（只评估，未改）

- **`n-pagination` 模板重复**：17 个 admin 文件共 19 处 `n-pagination`，普遍重复
  `v-model:page / v-model:page-size / :item-count(或 :page-count) / :page-sizes / show-size-picker / @update:page / @update:page-size`
  的 7~9 行 Props。**建议（中低风险，另行排期）**：抽 `views/admin/components/ListPagination.vue`（props: page/pageSize/itemCount/pageSizes + emits），可覆盖约 14 处；`page-count` 模式（invites 等）需要兼容分支，先留）。
- **`.list-pagination` 样式重复**：`abnormal-users`、`invites`、`logs`、`redeem` 四页各重复
  `{ margin-top:16px; justify-content:flex-end }` + 移动端 `{ justify-content:center }`。**建议**：下沉到全局样式（本轮 `styles/**` 不在白名单，故仅记录；约 -12 行）。
- **`useTable` 采用率**：15 页中 8 页已用 `useTable`（users/abnormal-users/packages/nodes/announcements/coupons/email-queue/levels）；**orders、custom-nodes、invites、redeem、mystery-box、tickets 仍是手写分页/加载态**。迁移到 `useTable` 属**中高风险**（各页分页模式不同：`page-count` vs `item-count`、本地分页、排序/筛选耦合、静默刷新时机），需要逐页回归，建议后续单独立项。
- **表格 Props 重复**：`:bordered="false" :single-line="false"` 在多数 data-table 上重复（2 行/处），收益小、可随 ListPagination 一起做。

## 四、验证

```
cd frontend
export PATH="/opt/homebrew/bin:$PATH"
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 8.55s，exit 0（无 warning/error）
# 收尾复跑（其它 fixer 仍有在途改动）：vue-tsc exit 0、✓ built in 9.95s，exit 0
```

静态核对：
- `grep "onActivated("` 在 15 个迁移页已全部为 0；`import { usePageLoad } from '@/composables/usePageLoad'` 共 15 处。
- 15 页原 vue import 中 `onMounted/onActivated` 已移除，保留 `onBeforeUnmount`（nodes）/`onUnmounted, nextTick`（config-update）等原有依赖。
- 所有页面均处于 `AdminLayout` 的 `adminCachedViews`（KeepAlive include 名单）内，首次挂载 → 跳过激活 → 切回刷新 的路径成立。

## 五、风险与回滚

- 风险点：
  1. 「首次激活跳过」依赖 Vue 的 KeepAlive 行为（onActivated 在首次挂载后触发一次）——已核对 Vue 3 文档语义；若某页被移出 include 名单（不缓存），则只剩一次 onMounted 加载，不会多发请求，行为安全。
  2. `refresh` 与 `load` 的差异只在 4 个页面（users/nodes/config-update/email-queue）；若这些页面未来把「首屏副作用」改成也需要每次激活执行，需要把它们挪进 refresh。
  3. 未引入请求取消（AbortController）：组件卸载后在途请求仍会返回，行为与修改前一致（只是不再有「卸载后仍触发加载」的情况）。
- 回滚：`git checkout -- frontend/src/views/admin/<页面>/Index.vue` 并删除 `composables/usePageLoad.ts` 即可完全还原；未改后端、未部署、未 commit。
