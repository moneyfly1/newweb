# 第五轮（P3 收尾）修复上线记录（2026-11-30 00:42）

## 一、本轮已上线（Lead 自查 P3 + 前端小收尾）

### 1. 盲盒开箱次数并发绕过（review/01 P3）
- 原实现：每日/总次数限制在事务**外**检查，并发请求可同时通过 → 超限开箱
- 修复：事务内、扣款取得写锁后**复查**每日/总次数，超限返回错误并回滚扣款；错误映射为 400 文案
- 外部预检查保留（快速失败），不影响正常体验

### 2. 余额流水与扣款/退款不同事务（review/01 P3）
- 新增 `utils.CreateBalanceLogEntryTx`（事务内同步写；原 `CreateBalanceLogEntry` 仍异步供无事务路径用）
- `PayOrder` 余额支付：流水改为同事务提交（失败回滚扣款）
- `ConvertToBalance`（订阅转余额）：流水移入事务，提交后不再异步补写
- 效果：余额变动与流水原子一致，进程崩溃不再丢审计记录

### 3. 订阅缓存 key 客户端差异（上一轮已修，本轮验证）
- 该用户为纯专线（无 socks），Shadowrocket/V2RayN 载荷一致属预期；公共节点用户不再串味

### 4. admin/subscriptions 迁移 usePageLoad（收尾）
- 删除手写 `skipFirstActivated` 标记，统一走 `usePageLoad`，行为不变

## 二、验证
- Go：build OK、`go test ./internal/...` 全绿（8 包 0 FAIL）
- 前端：`vue-tsc` 0 error、`npm run build` 通过
- 生产：服务 active、0 error、0 5xx；首页/深链/订阅/登录 POST 正常
- CF 缓存 HIT：`/`、`/login`；**首页热连接 TTFB 0.227s**

## 三、回滚点
- 后端 `cboard.bak-round5-*`；前端 `dist.bak-round5-*.tar.gz`
- 本轮改动集中：`utils/logs.go`、`handlers/order.go`、`handlers/subscription.go`、`handlers/mysterybox.go`、admin/subscriptions 页

## 四、剩余（下一轮 + 待用户）
1. useScrollSpy 抽取（help + LegalArticle，约 -60 行）；ThemePickerDrawer 抽 components（UserLayout/AdminLayout 各一份）
2. 6 个后台手写分页页迁 useTable（先 custom-nodes 低风险）
3. 支付适配器共享段（高风险，需真实回调回归）+ 可选 CI（go test / vue-tsc）
4. **待用户决策**：UA 伪装浏览器绕过设备限制、订阅折现套利、退款口径
5. **待用户确认**：commit + push（约 140 文件未提交）、`.git` 瘦身 274MB（需 filter-repo 强推）
