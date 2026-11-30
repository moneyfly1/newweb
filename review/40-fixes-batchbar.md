# 40 · BatchSelectBar `:selection` 简写收尾（task-28）

- 执行：deadcode-auditor；快照 **2026-11-30 01:21–01:25**；未 commit、未部署。
- 改动范围：仅 `frontend/src/views/admin/**`（9 个页面各 1 处模板）；`components/BatchSelectBar.vue` 本轮**未改**（上一轮已新增 `selection` prop 且向后兼容）。
- 禁止项遵守：未改 logs 页、未改订阅/订单等业务动作、未改批量 API 调用逻辑、未改 styles 断点；未回退前几轮改动。

## 一、迁移清单（9 页，全部行为等价）

上一轮已迁移 6 页（announcements/abnormal-users/packages/coupons/levels/email-queue）。本轮把剩余 **9 个仍是多 props 绑定**的 admin 页全部迁移：

| 页面 | 迁移前 → 后（行数） | 绑定差异 |
|---|---|---|
| admin/custom-nodes/Index.vue | 1240 → 1232（-8） | 无（4 个 props 直连 selection；2 个事件直连 selection.toggleAll/clear） |
| admin/invites/Index.vue | 304 → 296（-8） | 无 |
| admin/mystery-box/Index.vue | 427 → 419（-8） | 无 |
| admin/nodes/Index.vue | 742 → 734（-8） | 无 |
| admin/orders/Index.vue | 791 → 783（-8） | 无 |
| admin/redeem/Index.vue | 455 → 447（-8） | 无 |
| admin/subscriptions/Index.vue | 841 → 832（-9） | 保留额外 `:disabled="loading"`（原样透传） |
| admin/tickets/Index.vue | 624 → 616（-8） | 无 |
| admin/users/Index.vue | 1109 → 1101（-8） | 无（slot 内 `n-popconfirm` 等原样保留） |
| **合计** | **-73 行** | 全站 admin 共 15 个使用页中 15 处已用简写 |

迁移形式（每页 9–10 行 → 1 行）：
```vue
<!-- 迁移前 -->
<BatchSelectBar
  :total="selection.total.value"
  :selected-count="selection.count.value"
  :all-selected="selection.allSelected.value"
  :indeterminate="selection.indeterminate.value"
  :disabled="loading"          <!-- 仅 subscriptions 有 -->
  label="条订阅"
  @toggle-all="selection.toggleAll"
  @clear="selection.clear"
>
<!-- 迁移后 -->
<BatchSelectBar :selection="selection" :disabled="loading" label="条订阅">
```

**行为等价性核对（逐项）**
- 全选/反选/清空/已选数/indeterminate：迁移前 4 个 props 分别直连 `selection.total/count/allSelected/indeterminate` 的 `.value`，2 个事件直连 `selection.toggleAll/clear`；`BatchSelectBar` 简写在内部读取**同一组** computed 并调用**同两个**方法（round-4 已实现），语义逐字一致。
- loading/disabled：subscriptions 的 `:disabled="loading"` 原样保留；其余页原本无 disabled prop。
- 按钮文案与顺序、slot 结构未改（在 `<BatchSelectBar>` 子内容中，全部保留）；users 的 `n-popconfirm` 批量删除交互未改。
- 批量 API/部分成功汇总逻辑零改动：users/orders/abnormal-users 等仍是各页原有 `batchUserAction`/`batchOrderAction`/逐条循环逻辑（本轮只动了 bar 的 props 绑定）。
- 页面数据源 none 被替换：`selection` 仍是各页 `useBatchSelection(...)` 的同一实例；`checkedRowKeys` / `selection.isSelected` 等其它用法未动。

## 二、保留清单与原因

| 位置 | 情况 | 保留原因 |
|---|---|---|
| admin/logs/Index.vue（7 个 Tab 各 1 处） | 仍是多 props 绑定，形如 `:total="selections.audit.total.value"` + `@toggle-all="selections.audit.toggleAll"` | 任务禁止改 logs 页（刚迁移完成）。技术上可等价迁移为 `:selection="selections.audit"`（无需改组件），预计再 -7 行；留待后续获准的轮次。 |
| 非 admin 用户端页面：order/Index（2 处，含 `rechargeSelection`）、notification、invite、recharge、history、device、node、mystery-box（2 处） | 仍多 props 绑定 | 不在本任务白名单（本轮仅 admin 页）；其中 order/Index 的 `rechargeSelection` 为另一套 selection，需逐页核对后单独迁移（预计 -30~-40 行），留作后续。 |
| components/BatchSelectBar.vue | 本轮未改 | 上一轮已加可选 `selection` prop 且原 props/@events 全兼容，9 页迁移无需再改组件。 |

## 三、重复行数变化（`python3 scripts/dup_check.py`，未更新基线）

| 时点 | 跨文件重复块 | 重复行数 | 门禁 |
|---|---|---|---|
| 本轮改前 | 106 块 | **≈1056 行** | 基线 1064 / 上限 1190 → ✓ |
| 本轮改后 | 97 块 | **≈952 行** | ✓ 未超基线（exit 0） |
| 变化 | **-9 块** | **-104 行** | 基线文件保持 1064（未执行 --update-baseline，由 Lead 统一更新） |

说明：每页源码仅减 8~9 行，但 9 行绑定块在 dup_check 的 8 行窗口下按跨文件重复计数（同一块在多页各计一次），故重复行数下降（-104）大于源码行数（-73）。当前最高重复块已降为 5 次/8 行（custom-nodes/nodes/abnormal-users 的列表骨架），剩余重复集中在表格/分页/手机卡片骨架（见 review/38 的 AdminTableCard 评估）。

## 四、验证

```
export PATH="/opt/homebrew/bin:$PATH"; cd frontend
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 7.82s
python3 scripts/dup_check.py → ✓ 重复代码未超过基线（952 ≤ 1190）
git status             → 仅 9 个 admin 页面绑定行改动；BatchSelectBar.vue 本轮无 diff 变动
```

## 五、风险与回滚

- 风险：低。仅模板 props 绑定等价替换，组件已兼容且上一轮 6 页已按同方式验证；无逻辑/接口/样式变化。
- 回滚：对 9 个页面各恢复 1 处多行绑定即可（其余 6 页不受影响）；无新增文件、无组件 API 变更。
- 未 commit、未部署；未触碰支付/鉴权/订单状态机、logs 页、订阅/订单批量业务逻辑。
