# 42 · 用户端 BatchSelectBar `:selection` 简写收尾（task-29）

- 执行：deadcode-auditor；快照 **2026-11-30 01:25–01:28**；未 commit、未部署。
- 改动范围：`frontend/src/views/` 下 8 个用户端页面（10 处绑定），各 9 行 → 1 行；`components/BatchSelectBar.vue` 本轮**未改**。
- 禁止项遵守：未改 admin 页（15/15 已在前轮完成）、未改 logs 页、未动支付/鉴权/订单状态机、未改批量 API/部分成功逻辑、未改样式断点。

## 一、迁移清单（8 文件 / 10 处，行为等价，共 -80 行）

| 文件 | 绑定变量 | 行数变化 |
|---|---|---|
| views/order/Index.vue（2 处） | `selection`（可取消订单）/ `rechargeSelection`（可取消充值） | 900 → 884（-16） |
| views/notification/Index.vue | `selection` | 305 → 297（-8） |
| views/invite/Index.vue | `selection` | 821 → 813（-8） |
| views/recharge/Index.vue | `selection` | 565 → 557（-8） |
| views/history/Index.vue | `selection` | 279 → 271（-8） |
| views/device/Index.vue | `selection` | 411 → 403（-8） |
| views/node/Index.vue | `selection` | 532 → 524（-8） |
| views/mystery-box/Index.vue（2 处） | `selection`（奖池）/ `historySelection`（记录） | 419 → 403（-16） |
| **合计** | | **-80 行** |

迁移形式（每处 9 行 → 1 行）：
```vue
<!-- 前 -->
<BatchSelectBar
  :total="selection.total.value"
  :selected-count="selection.count.value"
  :all-selected="selection.allSelected.value"
  :indeterminate="selection.indeterminate.value"
  label="条通知"
  @toggle-all="selection.toggleAll"
  @clear="selection.clear"
>
<!-- 后 -->
<BatchSelectBar :selection="selection" label="条通知">
```

**行为等价性核对（逐项）**
- 全选/反选/清空/已选数/indeterminate：迁移前 4 props 分别直连同一个 `useBatchSelection` 返回值的 `total/count/allSelected/indeterminate`，2 事件直连其 `toggleAll/clear`；简写在组件内部读取同一组 computed 并调用同两个方法（round-4 已实现），逐字等价。
- 双 selection 页面按变量分流：order 的 `selection`→订单、`rechargeSelection`→充值各自迁移；mystery-box 的 `selection`（奖池）/`historySelection`（记录）各自迁移，互不混淆。
- slot 内按钮文案/顺序/disabled/loading 全部未动：notification 的 `unreadSelectedCount`、node 的 `onlineSelectedCount`/`batchTesting`、invite 的批量复制、history 的复制所选、device 批量删除等均保持原逻辑。
- 各页批量 API 调用与「部分成功汇总/确认弹窗」逻辑零改动（只改 bar 绑定）。

## 二、保留清单与原因

| 位置 | 情况 | 原因 |
|---|---|---|
| admin/logs/Index.vue（7 个 Tab 各 1 处） | 仍是 4 props + 2 事件写法（`:total="selections.audit.total.value"` 等） | 任务禁止改 logs 页；技术上可等价迁移为 `:selection="selections.audit"` 等（预计再 -7 行），留待获准轮次 |
| components/BatchSelectBar.vue | 文档注释中的示例代码仍是原写法（line 16） | 组件本轮未改；注释保留两种用法示例，无需迁移 |
| admin 15 页 / 用户端 10 处 | — | 均已简写（见核对） |

## 三、重复行数变化（`python3 scripts/dup_check.py`，未更新基线）

| 时点 | 跨文件重复块 | 重复行数 | 门禁 |
|---|---|---|---|
| 本轮改前 | 97 块 | **≈952 行** | 基线 952 / 上限 1067（Lead 已更新基线） |
| 本轮改后 | 96 块 | **≈944 行** | ✓ exit 0 |
| 变化 | -1 块 | **-8 行** | `.dup-baseline.json` 保持 952 未动（未执行 --update-baseline） |

说明：源码实际减少 **-80 行**，但 dup_check 下降为 -8 行——原因是这 10 处绑定块的变量名/label 各页不同（`selection` vs `rechargeSelection` vs 不同 label），规范化后并不构成 8 行窗口的**跨文件完全重复**（仅个别页间命中），因此该指标对「同构但文案不同」的模板不敏感；此轮收益主要体现为代码体积与维护一致性。

## 四、验证

```
export PATH="/opt/homebrew/bin:$PATH"; cd frontend
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 7.80s
python3 scripts/dup_check.py → ✓ 重复代码未超过基线（944 ≤ 1067），baseline 未更新
```

覆盖情况：仓库内真实使用 `BatchSelectBar` 共 32 处（组件文档示例 1 处不计）——用户端 **10/10 已简写**、admin **15/15 已简写**、仅 `admin/logs` 7 处按禁止项保留。

## 五、风险与回滚

- 风险：低。仅模板 props 绑定等价替换，组件 API 未变且前一/二轮同方式已在 21 处验证。
- 回滚：对 8 个文件各恢复 1–2 处多行绑定即可；无新增文件、无组件改动、无接口/样式变化。
- 未 commit、未部署；沿用前几轮工作区改动，未回退。
