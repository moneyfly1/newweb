# 34 · admin 聚焦的重复收敛（第三轮 / task-25）

- 执行：deadcode-auditor；快照 **2026-11-30 01:05–01:11**；只改白名单文件；**未 commit、未部署**。
- 范围：`frontend/src/views/admin`、`views/dashboard`、`views/help`、`composables`、`components`、`styles`（+ 任务指定的 `utils/impersonation.ts` 公共调用）。
- 禁止项遵守：支付/鉴权/订单状态机未动；`admin/subscriptions` 业务动作、`admin/logs`（刚迁移）未动；工作区前几轮改动未回退。
- 验证：`npx vue-tsc --noEmit` **exit 0**；`npm run build` **✓ built in 7.98s**（2026-11-30 01:10，dist 为本地构建产物，gitignored）。

## 一、当前重复 Top20（重跑检测器，admin + dashboard/help 聚焦）

检测器：`/tmp/dup_admin.py`（行级规范化 + 6 行窗口 + 精确/标识符抽象两遍匹配；本次 66 个文件，精确块 70 个 / 累计 682 行，**最大块 16 行**，另有 861 个"改名候选"窗口多为页面样板）。
类型：整块相同 = 规范化后逐行一致；仅标识符不同 = 结构/字面量一致、字段或变量名不同。

| # | 文件:行 ≤> 文件:行 | 行数 | 类型 | 内容 | 结论 |
|---|---|---|---|---|---|
| 1 | admin/coupons/Index.vue:107-144 ≤> admin/custom-nodes/Index.vue:243-283 | 37 | 仅标识符不同 | 列表「表格 + 手机卡片」骨架（字段名不同） | 可抽 `AdminListBody`（中风险，下轮） |
| 2 | components/LegalArticle.vue:91-131 ≤> views/help/Index.vue:509-549 | 36 | 仅标识符不同 | help 复制法律页壳的 scoped 样式 | 应让 help 复用 LegalArticle 壳（中） |
| 3 | admin/announcements:28-62 ≤> admin/tickets:45-78 | 33 | 仅标识符不同 | 页面骨架（工具栏 + 表格外壳） | 可抽 `AdminTableCard`（中） |
| 4 | admin/announcements:32-60 ≤> admin/coupons:45-73 | 28 | 仅标识符不同 | 同上（同族） | 同上 |
| 5 | admin/coupons:45-73 ≤> admin/tickets:48-76 | 28 | 仅标识符不同 | 同上（同族） | 同上 |
| 6 | admin/custom-nodes:174-198 ≤> admin/logs:129-152（另有 5 处同构） | 24×6 | 仅标识符不同 | `n-data-table` 外壳（logs 7 个 Tab 各一份） | logs 刚迁移 → 只报告 |
| 7 | admin/announcements:47-67 ≤> admin/packages:69-89 | 21 | 仅标识符不同 | 页面骨架（同 #3 族） | 同 #3 |
| 8 | admin/coupons:117-138 ≤> admin/levels:89-111 | 21 | 仅标识符不同 | 编辑抽屉 + n-form 模板 | 可抽 `AdminFormDrawer`（中） |
| 9 | admin/custom-nodes:253-276 ≤> admin/levels:89-111 | 21 | 仅标识符不同 | 同上（同族） | 同上 |
| 10 | admin/announcements:336-358 ≤> admin/coupons:534-556 | 20 | 仅标识符不同 | 「批量删除」确认框（文案/接口不同） | 只报告（见 §四） |
| 11 | admin/coupons:40-57 ≤> admin/custom-nodes:169-186 | 16 | 整块相同 | `<BatchSelectBar>` 用法模板（props + slot 接线） | 建议给 BatchSelectBar 加 `:selection` 简写（下轮 -80 行级） |
| 12 | admin/email-queue:158-174 ≤> admin/users:198-213 | 15 | 整块相同 | `<ListPagination>` 用法模板（v-model + 4 个 props + 2 事件） | 建议 ListPagination 支持 `:pagination` 一把梭（下轮） |
| 13 | admin/subscriptions:320-334 ≤> admin/users:502-516 | 15 | 整块相同 | 专线/线路类型判定 + 标签（`getCustomNodeCount`/`getEffectiveLineType`/`getLineTypeTag` 纯函数） | **应抽 `utils/userLineType.ts`（低风险，建议下轮）** |
| 14 | admin/packages:105-120 ≤> admin/users:201-217 | 14 | 整块相同 | `<ListPagination>` 用法（同 #12） | 同 #12 |
| 15 | components/LegalArticle.vue:109-123 ≤> help:527-540 | 14 | 整块相同 | 法律页壳样式被 help 再拷一份 | 同 #2 |
| 16 | components/PaymentCodepayDrawer:1-13 ≤> PaymentQrDrawer:1-13 | 13 | 整块相同 | 支付抽屉 `<script setup>` 壳（另 12L 模板段） | 支付区 → 只报告 |
| 17 | admin/custom-nodes:167-179 ≤> admin/redeem:29-41 | 12 | 整块相同 | `<BatchSelectBar>` 用法（同 #11） | 同 #11 |
| 18 | admin/coupons:410-421 ≤> admin/custom-nodes:656-667 | 12 | 整块相同 | 表格「操作列」h(NSpace/ NButton) render 模板 | 可抽 admin column helper（中） |
| 19 | admin/custom-nodes:148-160 ≤> admin/nodes:79-91 | 11 | 整块相同 | 筛选工具栏 / 批量栏模板 | 同 #11/#12 |
| 20 | admin/abnormal-users:50-61 ≤> admin/users:97-108 | 10 | 整块相同 | 批量栏收尾 + `n-data-table` 开头骨架 | 同 #3 |

> 另：`views/admin/Dashboard.vue:4-14 ≤> views/dashboard/Index.vue:5-15`（10L，仅标识符不同）为 Vue `<script setup>` import 头，属**合理重复**，不建议合并。
> 全范围内已无 20L 以上的「业务逻辑重复」块；剩余精确块均为 8–16L 的用法模板/页面骨架。

## 二、与 review/17 的差异（已消除 / 仍存在）

**前几轮已消除（本轮复核证据）**
- `useTable` 已接入 **15 个** admin 页；手写 `pagination = reactive` **0** 处、`handlePageChange` 定义仅 5 处、`handleSorterChange` 手写实现仅 1 处（其余从 useTable 解构）→ review/17 #11（redeem/tickets sorter 13L）等分页/排序重复已消失。
- `ListPagination` 已被 **20 个文件**使用，裸 `<n-pagination>` 仅剩 2 处 → review/17 大量分页模板重复已消除（仅剩用法绑定模板 #12/#14）。
- `usePageLoad` 已被 **16 个 admin 页**使用，`onMounted + onActivated` 双拉写法在 admin 下 **0 页**残留。
- `ThemePickerDrawer.vue`（task-18）→ review/17 #5（layouts 主题抽屉 19L）已消除；`UserDetailDrawer` 改用 `utils/subscriptionUrl`（task-16）→ #14 已消除；`BatchSelectBar + useBatchSelection` 已统一 16 页批量选择逻辑。

**本轮消除（task-25 实施）**
- #1/#18 dashboard↔help 客户端下载（25L+28L+13L）→ `useClientDownloads`。
- #4/#9 admin scoped CSS 重复（21L/14L +10L）→ 全局 `unified.css` 收敛。
- #7 login-as（16L）→ `impersonation.startImpersonationFromLoginAs`。
- #19 批量启用/禁用（20L）→ `useBatchToggle`。

**仍存在（只报告/下轮处理）**：页面骨架与表格/表单壳（#1/#3–#9，~200 行级，需抽 `AdminTableCard`/`AdminFormDrawer`，中风险）；`BatchSelectBar`/`ListPagination` 用法模板（#11/#12/#14/#17/#19，合计 ~80 行，需改组件 API）；线路类型纯函数（#13，低风险，下轮 20 分钟可完成）；help 与 LegalArticle 壳（#2/#15，~50L）；支付抽屉壳（#16，支付区不碰）；logs 7 Tab 表格壳（#6，logs 刚迁移不碰）；批量删除确认框（#10，文案/接口差异大）。

## 三、本轮已实施的合并（全部行为等价）

### a) admin scoped CSS → 全局（-45 行重复）
| 改动 | 内容 |
|---|---|
| `styles/unified.css` +33L（追加全局段） | 新增 `.log-viewer/.log-empty/.log-entry/.log-time/.log-level/.log-*` 公共样式（原 config-update 与 settings 各 34 行、仅 2 处差异） |
| `admin/config-update/Index.vue` −33L | 整段日志样式删除（值全部与全局一致） |
| `admin/settings/Index.vue` −28L | 仅保留差异覆盖：`.log-viewer{min-height:160px}`、`.log-empty{color:#666}` |
| `admin/email-queue/Index.vue` −13L | `.stat-content` 删除、`.stat-icon` 仅保留 `border-radius:8px` 差异（其余走 unified.css 已有规则） |

等价性：声明、选择器语义与特异度不变（scoped 规则原本就覆盖全局，现页面只保留差异项）；已 grep 确认 `.log-*` 类仅这两个页面使用，不会影响其它页；手机上无相关媒体查询覆盖。

### b) `useClientDownloads`（dashboard/help 客户端下载统一）
- 新增 `composables/useClientDownloads.ts`（209L：客户端清单 + 过滤 + 平台判定 + tabs + 点击下载）。
- `views/dashboard/Index.vue` **994→853（-141）**、`views/help/Index.vue` **922→828（-94）**：删除两份 `allClients` 清单、`filterClients`、各平台 computed、平台 tabs 逻辑、`handleClientClick`（约 235 行重复）。
- 行为保持：两页各自保留配置来源（dashboard `clientConfig`、help `config`）与模板字段（dashboard 用 `iconUrl`、help 用 `desc`，清单为字段并集）；`hasAnyClientUrl`（仪表盘口径）与 `hasAnyClient`（帮助页原口径）**分别保留原表达式**；`/download/gh?key=` 与 `resolvePanDownloadUrl` 打开方式不变；平台 tabs 默认选中规则、`当前系统：` 标签不变。
- 模板仅删除未使用的本地类型 `DashClient`/`ClientItem`，模板变量名全部保持。

### c) `useBatchToggle`（批量启用/禁用统一；BatchListToolbar 评估结论）
- 新增 `composables/useBatchToggle.ts`（50L）：`Promise.all(逐条 update)` + 「批量启用/禁用成功/失败」提示 + 清空选择 + 重新加载；`reload()` 保持原「不 await」时序，错误分支与文案逐字一致。
- 接入 `admin/announcements`（394→380）、`admin/coupons`（两 handler 22 行→7 行接线）、`admin/packages`（570→555）：三页的 `handleBatchEnable/Disable` 删除，`update(row, active)` 分别映射 `{is_active}` / `{status}` / `{is_active}`。
- **BatchListToolbar 评估**：`BatchSelectBar.vue + useBatchSelection` 已是全站唯一实现（16 页使用），逻辑重复已消除；剩余的是各页 6–16 行的「props + slot 用法」模板（Top20 #11/#17）。未强行再抽：各页按钮集合/权限差异大，抽 wrapper 需改公共组件 API（建议下轮给 `BatchSelectBar` 增加 `:selection` 简写，可再省 ~80 行）。
- 未套用其它页：`users/abnormal-users/orders`（走后端批量接口并统计部分成功）、`levels`（allSettled 汇总成功/失败）、`subscriptions`（业务动作不同）——保留原实现并在 composable 注释中写明原因。

### d) login-as 公共调用（adminSession）
- `utils/impersonation.ts` 新增 `startImpersonationFromLoginAs(res): boolean`（~22L）：从 login-as 响应建立 per-tab 旁观会话 + 管理员快照 + 清理旧版遗留键，**不改 impersonation 语义**（仍只写 sessionStorage）。
- `admin/users/Index.vue` **1146→1128（-18）**、`admin/subscriptions/Index.vue` **876→860（-16）**：两处 `handleLoginAs` 的会话搭建代码删除，改为调用公共函数；保留两页各自的 `loginAsUser(id)` 参数（`row.id` vs `row.user_id || row.id`）、错误提示、`clearRequestSessionCache / userStore.syncImpersonation / router.push('/')` 顺序，行为与 task-15 一致。

**行数汇总**：页面侧共约 **-386 行**（dashboard -141、help -94、users -18、subs -16、announcements -14、packages -15、config-update -33、settings -28、email-queue -13、coupons ~-14）；新增公共实现 **+314 行**（useClientDownloads 209 + useBatchToggle 50 + unified.css 33 + impersonation helper 22）→ **净约 -70 行**，但 6 类重复实现由多份收敛为单份。

## 四、未合并 / 仅报告（原因）

1. **批量删除确认框**（#10）：公告/优惠券/套餐等 8+ 页结构相似，但标题、确认文案（「此操作不可恢复」有无）、删除接口、成功后刷新函数（1~2 个）、部分成功统计（levels 用 allSettled）均不同；强行参数化会把危险操作文案集中在 helper，收益 ~60–80 行但回归面大 → 下轮再评估。
2. **页面骨架/表格壳**（#1/#3–#9，37L/33L/28L/24L 级）：可抽 `AdminTableCard`（n-card + 工具栏 + 表格/卡片双分支 + 分页）与 `AdminFormDrawer`（common-drawer + n-form），预计 -200 行，但触及 15+ 页模板结构，属中风险，建议单独排期。
3. **logs 页 7 Tab 表格壳**（#6，24L×6）：task-23 刚迁移完成，按任务要求不动。
4. **payment 抽屉 script 壳**（#16）：支付组件，按禁止项只报告；可抽 `usePaymentDrawerShell`（预计 -20 行）。
5. **help 与 LegalArticle 壳**（#2/#15）：help 可改为使用 `LegalArticle` 壳（或把壳样式提到全局），预计 -50 行，中风险（help 有自己的板块导航/教程区）。
6. **线路类型纯函数**（#13）：`getCustomNodeCount/getEffectiveLineType/getLineTypeTag` 在 users/subscriptions 完全一致，可抽 `utils/userLineType.ts`（-15~-20 行，**低风险**）——本轮时间盒原因未做，建议下轮优先。
7. **ListPagination/BatchSelectBar 用法模板**（#11/#12/#14/#17/#19）：需改公共组件 API（加 `:selection` / `:pagination` 简写），属组件契约变更，单独评审。

## 五、验证与回滚

- 验证命令：`export PATH="/opt/homebrew/bin:$PATH"; cd frontend && npx vue-tsc --noEmit && npm run build`；结果为 exit 0 / ✓ 7.98s。
- 回滚：本轮新增 2 个文件（`composables/useClientDownloads.ts`、`composables/useBatchToggle.ts`）+ 修改 12 个文件；按文件反向修改即可（页面侧均为「删本地实现、换公共调用」，无数据/接口变化），回滚不影响后端与路由。
- 未 commit；工作区其它修改均属前几轮 fixer，未回退。
