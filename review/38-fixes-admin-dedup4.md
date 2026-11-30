# 38 · 第四轮前端去重：userLineType / BatchSelectBar 简写 / AdminTableCard 评估（task-27）

- 执行：deadcode-auditor；快照 **2026-11-30 01:14–01:20**；未 commit、未部署。
- 白名单内改动：`utils/userLineType.ts`（新增）、`components/BatchSelectBar.vue`、`views/admin/**`（users/subscriptions/announcements/packages/coupons/levels/email-queue/abnormal-users）。
- 禁止项遵守：未改支付/鉴权/订单状态机；未改 subscriptions/logs 业务动作（subscriptions 仅把线路类型展示映射换成公共纯函数，`handleLineTypeChange` 原样未动）；未改 styles 全局断点；未创建 AdminTableCard/AdminFormDrawer 文件（评估后只报告）。
- 验证：`npx vue-tsc --noEmit` **exit 0**；`npm run build` **✓ built in 7.93s**。

## 一、当前重复（admin + dashboard/help 聚焦重跑）

检测器 `/tmp/dup_admin.py`（66 文件）：**精确重复块 70 个 / 累计 674 行 / 最大块 16 行**（第三轮为 682 行 / 16 行）；无 16 行以上的重复块，**无业务逻辑级重复**，剩余集中在「n-card + data-table + 手机卡片 + ListPagination」骨架与 BatchSelectBar/工具栏用法。

| # | 文件:行 ≤> 文件:行 | 行数 | 类型 | 内容 | 处理 |
|---|---|---|---|---|---|
| 1 | admin/coupons:32-49 ≤> admin/custom-nodes:169-186 | 16 | 整块相同 | BatchSelectBar 按钮槽 + n-data-table 开头骨架 | custom-nodes 未迁移简写（见 §四） |
| 2 | admin/email-queue:150-166 ≤> admin/users:198-213 | 15 | 整块相同 | n-card + data-table + ListPagination 骨架 | 建议 AdminTableCard |
| 3 | admin/packages:97-112 ≤> admin/users:201-217 | 14 | 整块相同 | ListPagination 用法模板 | 建议组件加 `:pagination` 简写 |
| 4 | components/LegalArticle:109-123 ≤> help:527-540 | 14 | 整块相同 | help 复制法律页壳样式 | help 复用 LegalArticle（下轮） |
| 5 | PaymentCodepayDrawer:1-13 ≤> PaymentQrDrawer:1-13 | 13 | 整块相同 | 支付抽屉 script 壳 | 支付区只报告 |
| 6 | admin/custom-nodes:167-179 ≤> admin/redeem:29-41 | 12 | 整块相同 | BatchSelectBar 用法（两页均未迁移） | 可继续迁移简写 |
| 7 | admin/nodes:124-135 ≤> admin/redeem:50-61 | 12 | 整块相同 | 列表骨架/分页绑定 | AdminTableCard |
| 8 | admin/coupons:402-413 ≤> admin/custom-nodes:656-667 | 12 | 整块相同 | 表格操作列 h(NSpace+NButton) render | 可抽 column helper |
| 9 | admin/announcements:24-36 ≤> admin/redeem:36-48 | 12 | 整块相同 | BatchSelectBar 用法（redeem 未迁移） | 同上 |
| 10 | admin/email-queue:153-166 ≤> admin/packages:97-109 | 12 | 整块相同 | 列表骨架/分页 | AdminTableCard |
| 11 | PaymentCodepayDrawer:52-65 ≤> PaymentQrDrawer:59-72 | 12 | 整块相同 | 支付抽屉模板段 | 支付区只报告 |
| 12 | admin/custom-nodes:148-160 ≤> admin/nodes:79-91 | 11 | 整块相同 | 筛选工具栏 / BatchSelectBar 前置区 | AdminTableCard |
| 13 | admin/custom-nodes:188-198 ≤> admin/nodes:125-135 | 11 | 整块相同 | 手机卡片列表/分页 | AdminTableCard |
| 14 | admin/custom-nodes:188-198 ≤> admin/redeem:51-61 | 11 | 整块相同 | 同上 | 同上 |
| 15 | admin/coupons:412-422 ≤> admin/custom-nodes:677-687 | 11 | 整块相同 | 操作列 render | column helper |

重复质量分布（每文件被重复行数）：redeem 144 · custom-nodes 143 · levels 128 · users 123 · coupons 114 · announcements 98 · nodes 94 · packages 70 —— 全部为列表页骨架类，非业务逻辑。

## 二、已实施合并（行为等价）

### 1) `utils/userLineType.ts`（新增 64L，低风险；已完成）
- 抽出两页完全相同的：
  - `LINE_TYPE_OPTIONS`（普通线路/仅专线/专线+普通，顺序不变）
  - `getCustomNodeCount` / `isDedicatedUser` / `getEffectiveLineType` / `getLineTypeTag`
- `admin/users/Index.vue` **1128→1109（-19）**、`admin/subscriptions/Index.vue` **860→841（-19）**：删除本地 4 个函数 + 选项数组，改为 import（模板 `lineTypeOptions`/`getLineTypeTag` 引用名不变）。
- 行为保持：返回值文案与 n-tag type（default/warning/success）逐字一致；`getEffectiveLineType` 的兼容顺序（line_type → special_node_subscription_type → dedicated_only → 自建节点 → normal）不变；两页原有 `handleLineTypeChange`（含 subscriptions 的 `fetchData()` 刷新）未改动。
- 检测器复核：users↔subscriptions 原 15L 精确重复块已消失。

### 2) `BatchSelectBar` `:selection` 简写（中低风险；已完成 6 页）
- `components/BatchSelectBar.vue` **96→135（+39）**：新增可选 `selection?: BatchSelection<any>` prop（类型来自 `composables/useBatchSelection`）：
  - 传入时内部直接读 `selection.total/count/allSelected/indeterminate`，全选/清空直接调用 `selection.toggleAll()/clear()`；
  - 不传时完全走原 props + `@toggle-all/@clear` 事件（**向后兼容**，props 默认值与隐藏逻辑不变）；
  - body `has-batch-bar` 标记改为 watch 有效 total，原手机底部安全区行为不变。
- 迁移 6 个最简单列表页（binding 从 9 行→1 行）：
  - `announcements` 380→372、`abnormal-users` 326→317（另有 `:disabled="loading"` 一并保留）、`packages` 555→547、`coupons` 566→558、`levels` 408→400、`email-queue` 629→621，合计 **-49 行**。
  - 每页仅改 `<BatchSelectBar :selection="selection" [label/disabled]>`；槽内按钮（`selection.count.value` 禁用判断等）、`selection` 的其它用法全部保留。
- 仍保留原写法 9 页（users/orders/custom-nodes/nodes/redeem/tickets/subscriptions/invites/mystery-box）：其表单/列结构较复杂或与业务动作耦合，按任务要求「其余保持原写法」；后续逐页迁移预计再省 ~70 行。

### 3) AdminTableCard / AdminFormDrawer（评估完成，本轮只报告）
统计（21 个 admin 页面）：
- 「单 n-card + 单 n-data-table + 单 list-pagination」骨架：**12 页**（abnormal-users、announcements、coupons、levels、orders、packages、promotions、redeem、settings、subscriptions、tickets、users）。
- 「common-drawer + show-footer + n-form」抽屉表单：**9 页**（announcements、coupons、custom-nodes、levels、mystery-box、nodes、packages、redeem、users）。
- 抽屉外层骨架（drawer 8 行 + form 开头 2 行）：4 个候选页（announcements/packages/levels/coupons）中仅 **4/10 行完全相同**，其余差异为 title 表达式、width（600/700）、loading ref、@confirm/@cancel、form ref/model/rules/label-width。
- 表格骨架：12 页的工具栏按钮集合、筛选器、列定义、手机卡片字段均不同，需要 ≥5 个 slot 才能覆盖（toolbar/table/mobile-card/pagination/empty），单页仅省 8–12 行且插槽转发降低可读性。

结论：**本轮不实施**（符合任务「先评估后实施」约定）：
- `AdminFormDrawer` 可覆盖 4 页、预计 -24~-32 行，但需 `formRef` 透传（页面现有 `formRef.value?.validate()` 依赖页面自己的 ref；必须新增 form-ready 事件/`defineExpose` 适配，属运行时风险），建议单列任务并配真实表单校验回归。
- `AdminTableCard` 覆盖 12 页但异质性太高，预计 -80~-110 行、涉及 15+ 页模板改造，属中期重构（建议先统一 `ListPagination`/`BatchSelectBar` 简写，再抽骨架）。
- 若后续实施，建议 API：
  - `AdminTableCard`：props `{ title?, cardClass?, pagination: TablePagination, mobile?: boolean }`，slots `toolbar / default(table) / mobile-card / pagination / empty`。
  - `AdminFormDrawer`：props `{ show(v-model), title, width, loading, model, rules, labelWidth }`，事件 `update:show / confirm / cancel / form-ready`，slot 默认 = 表单项。

## 三、行数与效果汇总

| 项 | 行数 |
|---|---|
| 页面侧删除 | **-87**（users -19、subscriptions -19、6 个 BatchSelectBar 迁移页合计 -49） |
| 新增/扩展公共实现 | **+103**（userLineType 64 + BatchSelectBar +39） |
| 净变化 | +16 行（但消除 2 类重复实现；BatchSelectBar 简写使后续 9 页可再 -70，抽屉/骨架可再 -100~-140） |
| 精确重复检测 | 682 → 674 行；users↔subscriptions 15L 块消失；剩余最大块 16L 且均为骨架/用法模板 |

## 四、未合并原因（汇总）

1. **剩余 9 页 BatchSelectBar 未迁移**：按要求只迁 6 页最简者；其余页面同时含复杂表单/批量业务分支，单独迁移需逐页回归（无行为收益差异）。
2. **AdminTableCard/AdminFormDrawer**：见 §二.3，异质/ref 透传风险，只出方案。
3. **help ↔ LegalArticle 壳（14L）**：help 有独立板块导航/教程区，改用 `LegalArticle` 壳属中风险重构，下轮。
4. **支付抽屉 script 壳（13L/12L）**：支付区禁止项，只报告。
5. **表格操作列 `h(NSpace+NButton)` 模板（12L×2）**：各页按钮集合不同，可抽 `adminTableActionColumn(options)` helper，建议下轮（低-中风险）。
6. **ListPagination 用法模板（14~15L）**：需给 `ListPagination` 增加 `:pagination` 简写 props（组件 API 变更），单独评审。

## 五、验证与回滚

- 验证：`export PATH="/opt/homebrew/bin:$PATH"; cd frontend && npx vue-tsc --noEmit && npm run build` → exit 0 / ✓ 7.93s。
- 回滚：新增 1 文件（`utils/userLineType.ts`）+ 修改 9 文件；BatchSelectBar 的 `selection` prop 为纯增项，回滚页面 binding 即可；userLineType 可把函数复制回页面（原实现保留在 git diff 中）。
- 未 commit；未回退前几轮改动；未触碰支付/鉴权/订单状态机、subscriptions/logs 业务动作、styles 断点。
