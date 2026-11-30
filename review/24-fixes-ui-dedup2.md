# 24 · useScrollSpy / ThemePickerDrawer 抽取 + custom-nodes 迁 useTable（task-18）

- 依据：task-18；只改白名单（`composables/`、`components/`、`layouts/UserLayout.vue`、`layouts/AdminLayout.vue`、`views/help/`、`views/legal/`、`views/admin/custom-nodes/`），未部署、未 git commit。
- 结果：新增 2 个公共模块（`useScrollSpy.ts` 107 行、`ThemePickerDrawer.vue` 88 行），4 处调用点删除约 **210 行**重复实现（3 份滚动高亮、2 份主题抽屉、1 套手写分页/排序状态收敛为各 1 份）；custom-nodes 完成 `useTable` 迁移。
- 验证：`npx vue-tsc --noEmit` exit 0；`npm run build` ✓ 9.15s exit 0（期间 frontend-auditor 并行改 tickets，已等其稳定后跑全量）。

## 一、改动清单

| 文件 | 改动 | 行数变化 |
|---|---|---|
| `composables/useScrollSpy.ts`（新增） | 目录滚动高亮 + 锚点跳转：rAF 节流、offset 判定、滚到底高亮末节、KeepAlive 绑/解绑、mobileOnly | +107 |
| `components/ThemePickerDrawer.vue`（新增） | 主题抽屉：`v-model:show` + `title` 可配置；主题网格/选中态/移动端 280px→`calc(100vw-24px)` 全保留 | +88 |
| `components/LegalArticle.vue` | 删除内联高亮逻辑（约 54 行），改用 `useScrollSpy({ ids: () => props.tocSections.map(s => s.id) })` | -53 |
| `views/help/Index.vue` | 删除内联高亮逻辑（约 62 行）与手写 `onMounted/onActivated/onUnmounted/onDeactivated` 绑/解绑，改用 `useScrollSpy` | -59 |
| `layouts/UserLayout.vue` | 主题抽屉模板 16 行 + scoped `.theme-picker-*` 18 行 → `<ThemePickerDrawer v-model:show="showThemeDrawer" />` | -32 |
| `layouts/AdminLayout.vue` | 同上 | -32 |
| `views/admin/custom-nodes/Index.vue` | 迁 `useTable`（见第四节） | 约 -37（手写状态/请求 -55，新增 useTable 块 +18） |

## 二、useScrollSpy 行为对照（保持一致）

| 行为点 | 原两处实现 | 抽取后 |
|---|---|---|
| 高亮判定 | 元素 `getBoundingClientRect().top <= 130` 的最后一个 | 同（`offset` 默认 130，可配） |
| 滚到底 | `scrollY + innerHeight >= scrollHeight - 4` → 强制高亮最后一节 | 同 |
| 节流 | 滚动事件内 `requestAnimationFrame`，`spyRaf` 去重 | 同 |
| 首次高亮 | 初始为第一个 id；绑定时立即计算一次 | 同 |
| KeepAlive | `onMounted/onActivated` 绑定（`scrollBound` 防重复），`onDeactivated/onUnmounted` 解绑 + 取消 rAF | 同（`onUnmounted` 额外置 disposed 标记） |
| 移动端限定 | help/LegalArticle 都是 `if (!appStore.isMobile) return` | `mobileOnly` 默认 true，判定同 |
| 点击目录 | 先置 activeSection 再 `scrollIntoView({behavior:'smooth', block:'start'})` | 同（`jumpTo`） |
| 空目录 | LegalArticle 判 `!tocSections.length` 直接返回 | `ids()` 为空直接返回 |

- 差异仅为「目录 id 来源」由各页面通过 `ids()` 提供（help 用 `pageSections`，LegalArticle 用 props），高亮阈值/顺序/边界行为不变；两页的模板绑定 `activeSection` / `jumpTo` 名称保持不变，模板零改动。

## 三、ThemePickerDrawer 行为对照

- 用户端（UserLayout 用户下拉「切换主题」）与后台（AdminLayout 用户下拉「切换主题」）两个入口不变，仍各自维护 `showThemeDrawer` ref 与菜单 handler。
- 抽屉内容/交互完全一致：`placement="right"`、桌面 `280px`、手机 `calc(100vw - 24px)` + 12px 圆角外边距；网格 2 列、每项颜色圆点 + 名称、当前主题高亮、点击 `appStore.setTheme(t.value)`。
- 可配置项：`v-model:show`（是否显示）、`title`（默认「选择主题」）；触发按钮留在各 layout（属于导航菜单职责，未下沉）。
- 样式从两个 layout 的 scoped 迁到组件自身 scoped，选择器与优先级等价（组件根为 n-drawer，teleport 后 scoped 属性仍随元素）。

## 四、custom-nodes 迁 useTable 行为对照

**迁移前**：手写 `usePageLoading`（`beginLoad/endLoad`）+ `const tableData = ref([])` + `const pagination = reactive({page,pageSize,itemCount,showSizePicker,pageSizes})` + `const sortState = ref({sort:'id',order:'desc'})` + 本地 `fetchData()`/`handleSorterChange()`/`handlePageChange()`。

**迁移后**：
```ts
const { loading, tableData, pagination, sortState, loadData, reload, handleSorterChange } =
  useTable(listCustomNodes, {
    defaultSort: { sort: 'id', order: 'desc' },
    getParams: () => ({ search: searchKeyword.value.trim() || undefined }),
  })
const fetchData = loadData // 兼容原有 20+ 处调用点，改动最小
```

| 行为点 | 迁移前 | 迁移后 |
|---|---|---|
| 请求参数 | `{page, page_size, sort, order, search}` | 相同（search 为空时由 `''` 变为省略参数，后端两种都等价于不过滤） |
| 默认排序 | id desc | 表头排序同；清除排序时回退 id desc（useTable 内置与本地实现逐行同逻辑） |
| 分页默认值 | pageSize 10 / pageSizes [10,20,50,100] / showSizePicker true | `useTable` 默认相同 |
| loading 语义 | 有数据时翻页不遮罩（`beginLoad(hasData)`） | `useTable` 同样的「首载/空数据才遮罩」 |
| 桌面表格分页 | 表格 `:pagination` + 显式 `@update:page/page-size`（各自调 fetchData） | 删除显式 handler，由 useTable 的 `pagination.onChange/onUpdatePageSize` 统一调 loadData（与其它已迁移页一致，仍是一次请求） |
| 手机分页 | `ListPagination` v-model + `@update:page="fetchData"` | 不变（`fetchData = loadData`） |
| 搜索/清空 | 置 page=1 + fetchData | `reload()`（page=1 + loadData）；清空后再 reload |
| 选择状态 | `useBatchSelection` + 桥接 computed `checkedRowKeys` | 不变（不接管 useTable 内部 checkedRowKeys，避免双源；useBatchSelection 的 pruneOnChange 仍生效） |
| 并发竞态 | 无守卫 | useTable 内置请求序号守卫（翻页/搜索快速切换时丢弃过期响应，属增强） |
| 错误提示 | 固定「获取专线节点列表失败」 | `error.message || '加载失败'`（后端 message 更具体；属轻微差异） |

- 其余调用点（创建/编辑/删除/批量/订阅来源同步后刷新）继续调用 `fetchData()`，无需改动；`usePageLoad(() => { fetchData(); loadSources() })` 组合同样保留。

## 五、验证

```
cd frontend
export PATH="/opt/homebrew/bin:$PATH"
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 9.15s，exit 0（无 warning/error）
```

- 过程说明：期间 frontend-auditor 正在把 `views/admin/tickets/Index.vue` 迁 useTable（新旧代码并存导致全量 tsc 报错），我未改该文件；先用隔离副本（tickets 回退 HEAD）验证我的改动 `vue-tsc=0 error`、`vite build` 通过，待对方确认稳定后跑全量 → 全绿。
- 产物抽查：`dist/assets/js/ThemePickerDrawer-*.js`、`LegalArticle-*.js` 含 `useScrollSpy`；两个 layout 的 bundle 引用公共组件；源码中 `LegalArticle.vue`/`help/Index.vue` 已无 `spyRaf/bindScroll` 残留；`custom-nodes` 已无 `usePageLoading/beginLoad/手动 pagination` 声明；layouts 已无 `.theme-picker-*` scoped 样式。

## 六、残余风险与回滚

- 风险：
  1. `useScrollSpy` 内部使用 `useAppStore()`，调用方无需再传 mobile 标记；若未来某页需要在桌面也高亮，传 `mobileOnly: false`。
  2. `ThemePickerDrawer` 使用 `defineModel`（Vue 3.4+），本项目 Vue 3.5 无兼容问题；若未来降级 Vue 需改回 props+emit。
  3. custom-nodes 的错误提示文案由固定文案变为「后端 message 优先」，属轻微可感知差异；如需完全一致可在 getParams 外层包 catch，但不建议。
  4. tickets 的 useTable 迁移由 frontend-auditor 并行完成（不在本轮范围），本报告不覆盖其行为验证。
- 回滚：删除两个新增文件并把 4 处调用点 `git checkout --` 即可还原；`custom-nodes` 单文件回退不影响其它页；未改后端/数据库，未部署、未 commit。
