# 后端修复实施报告（B 批，task-6）

- 仓库：`/Users/apple/v2`，仅改 `internal/**`（+ 新增测试），**未改 frontend、未改生产、未 git commit、未部署、未触碰 dy 站**。
- 基线：`HEAD 7ed9bbc`；构建/验证环境 `GOCACHE=/Users/apple/v2/tmp/gocache`。
- 验证结论：`go build ./...` 通过；`go vet ./...` 无告警（原 `admin_device_usage.go:643` 的 SA5009 已顺手修复，这也是此前 `go test ./internal/api/handlers` 直接 build failed 的原因）；新增 **20 个单测全部 PASS**；全量 `go test ./internal/...` 仅剩 8 个**改动前就失败**的既有测试（已用 HEAD 干净 worktree 复现，见文末）。

## 一、修改文件清单

| 文件 | 类型 | 对应项 |
|---|---|---|
| `internal/services/order_balance.go` | 新增（公共实现） | 1/2 |
| `internal/services/order_balance_test.go` | 新增测试 | 1/2 |
| `internal/services/scheduler_expire_test.go` | 新增测试 | 2/8 |
| `internal/api/handlers/payment.go` | 修改（CreatePayment 重构 + 回调 expired 处理 + 支付宝返回值语义 + sendinel error） | 1/3 |
| `internal/api/handlers/order.go` | 修改（`refundBalanceDeduct` 收敛到公共实现） | 1/2 |
| `internal/services/scheduler.go` | 修改（过期退款/告警、NodeHealth 可配置） | 2/8 |
| `internal/api/handlers/admin_users.go` | 修改（AdminUpdateUser/批量/删除清缓存） | 4 |
| `internal/api/handlers/auth.go` | 修改（Logout 清宽限缓存、RefreshToken 先校验用户/版本再宽限重放） | 5 |
| `internal/api/handlers/refresh_grace.go` | 修改（pair 记录 userID、新增按用户清理；原死函数接入） | 5 |
| `internal/api/handlers/refresh_grace_test.go` | 新增测试 | 5 |
| `internal/worker/pool.go` | 修改（recover + 非阻塞 Submit 返回 ErrPoolFull） | 6 |
| `internal/worker/pool_test.go` | 新增测试 | 6 |
| `internal/api/handlers/subscription.go` | 修改（适配 Submit 返回 error，池满降级） | 6 |
| `internal/api/handlers/download.go` | 修改（SSRF 黑名单 + 固定 IP 拨号客户端） | 7 |
| `internal/api/handlers/download_ssrf_test.go` | 新增测试 | 7 |
| `internal/api/handlers/payment_callback_status_test.go` | 新增测试 | 3 |
| `internal/api/middleware/auth_cache_test.go` | 新增测试 | 4 |
| `internal/api/handlers/admin_device_usage.go` | 修改（邮件格式串 `%` 转义，go vet/SA5009） | 附加 |

`git diff --stat`：10 个既有文件 +377/−132，新增 6 个源码/测试文件；`internal/` 之外无改动。

## 二、逐项改法 / 理由

### 1) 余额抵扣幂等 + 事务 + 失败回退（P1-2）
- 新增 `services/order_balance.go`：
  - `ApplyOrderBalanceDeduction(tx, order, requested)`：必须在事务内调用；先读订单 `extra_data.balance_deducted`，**已有记录则直接返回旧值、不再扣款**（幂等，根治「重复点击重复扣」）；否则条件扣款（`balance >= ?`）+ 同事务写 `extra_data` + 同事务写 `BalanceLog`（原先是事务外异步写流水）。
  - `RefundOrderBalanceDeduction(db, orderID)`：把 `balance_deducted` 置 0、写 `balance_refunded/balance_refunded_at` 标记后入账，重复调用返回 0（幂等）；退款流水也入库。
- `payment.go CreatePayment` 重构：支付方式校验前移 → 事务内（确认 pending → 幂等抵扣 → 创建 PaymentTransaction）→ 网关创建；**网关创建的任何失败分支（支付宝直连失败/未配置回退失败/易支付创建失败/保存支付信息失败/其他渠道失败）都会调用 `RefundOrderBalanceDeduction` 回退已扣余额**。交易仍在事务内创建，事务失败自动回滚（有测试覆盖）。
- `order.go refundBalanceDeduct` 改为调用公共实现（取消路径与过期/补偿路径不再各写一套）。
- 新增测试：幂等（重复 3 次余额不变、流水仅 1 条）、余额不足、事务回滚保留余额、退款幂等、无抵扣退款为 0。

### 2) 订单过期时退还余额抵扣 + 网关待支付告警（P1-2）
- `scheduler.go cancelExpiredOrdersTask`：
  1. 先查 `status=pending AND expire_time<now AND extra_data LIKE '%balance_deducted%'`，逐单调用 `RefundOrderBalanceDeduction`（幂等）；退款失败只记 SysError 不影响后续置过期；
  2. 统计 `payment_transaction_id` 非空的过期订单，`SysWarn` 告警（钱可能已收/回调丢失，**不自动退款**，交对账）；
  3. 原条件批量 UPDATE 置 expired 保持不变（不会覆盖并发回调刚置 paid 的订单）。
- 测试：过期退余额 40 元、无抵扣订单照常过期、未到期订单不动、重复执行不重复退；带网关流水的过期订单照常过期且不退款。

### 3) 回调 vs 订单过期竞态（P1-3）
- 选择「**支付成功优先、允许补开通 + 告警**」：用户已真实付款时丢服务比多给服务更糟；且原逻辑会让钱收了、订阅不开、无任何告警。
- `payment.go`：新增 `callbackPayableOrderStatuses() = {pending, expired}`；`handleGatewayOrderCallback` 用该状态集查询并把状态更新改为**条件 UPDATE + RowsAffected 校验**（并发回调只有一方能推进到 paid）；命中 expired 时 `SysWarn`，若订单余额已按过期退回则额外告警「需人工对账」。
- 风险/边界：极晚回调 + 余额已退 → 用户相当于少付余额部分，已用告警标记（后续可接对账任务）；已支付/已取消/已退款订单仍不会被二次激活（有测试断言）。
- 测试：`TestCallbackPayableOrderStatuses`。

### 4) 禁用/删除用户后缓存立即失效（P2-1）
- **复核更正**：审查报告里「单条 toggle 未清缓存」不准确——`AdminToggleUserActive` 本就有 `InvalidateUserCache`（admin_users.go:822）。真正缺口是：
  - `AdminUpdateUser` 允许改 `is_active/is_admin/balance` 等，但成功后未清缓存 → 补 `InvalidateUserCache`；
  - `AdminBatchUserAction`（enable/disable/delete/reset_password/set_level）全部未清缓存 → switch 后统一 `invalidateUsersCache(req.UserIDs)`（新增 helper）；
  - `AdminDeleteUser` / `AdminDeleteUserFull` 删除成功后补 `InvalidateUserCache`。
- 测试：middleware 包 `TestInvalidateUserCacheClearsCachedUser`（预热缓存→改库→仍读到旧值→Invalidate→读到新值，证明机制与必要性）。

### 5) 登出 / 轮换宽限缓存吊销语义（P2-2）
- `refresh_grace.go`：`rotatedTokenPair` 增加 `userID`；`storeRotatedRefreshResult` 增加 userID 参数；新增 `deleteRotatedRefreshResultsForUser`；`deleteRotatedRefreshResult` 由死代码变为实际调用。
- `auth.go Logout`：黑名单 refresh token 后同时 `deleteRotatedRefreshResult(hash)` + `deleteRotatedRefreshResultsForUser(userID)`（覆盖「客户端传新 token、旧 token 宽限仍在」的绕吊销场景）。
- `auth.go RefreshToken`：把「取用户 → 校验 IsActive → 校验 token_version」前移到宽限重放之前（否则改密/重置后 60 秒内旧 refresh token 仍可重放出一对新令牌）；黑名单检查仍在重放之后（否则正常轮换重放会被自己刚写入的黑名单打死）。
- 测试：hash 级删除、按用户删除（不影响其他用户）。

### 6) worker 池 panic 恢复 + 非阻塞 Submit（P2-3）
- `worker/pool.go`：`Submit` 用 `select default` 抢 worker，池满立即返回 `ErrPoolFull`（不再阻塞 HTTP handler 线程）；goroutine `defer recover()` 记录日志，避免后台任务 panic 杀进程；`NewPool(size<=0)` 兜底为 1。
- `subscription.go` 两处调用适配：池满时 `SysWarn` 并跳过该非关键异步更新（订阅照常下发）。
- 测试：panic 后 worker 名额被释放且进程存活、池满返回 ErrPoolFull 不阻塞、size<=0 兜底。

### 7) `/download/resolve` SSRF 加固（P2-4）
- `download.go`：
  - `isDisallowedDestinationIP`：拒绝回环/私网/link-local unicast+multicast/interface-local/组播/未指定（覆盖 `169.254.169.254` 云元数据、`0.0.0.0`、`fe80::`、`fd00::`）。
  - `validateDownloadURL`：协议白名单、`localhost/.localhost` 拒绝、DNS 失败直接拒绝、**任一解析 IP 命中黑名单即拒绝**。
  - `newSSRFSafeHTTPClient`：`DialContext` 内解析→校验→**直接用校验通过的 IP 建连**（DNS 与请求同 IP，杜绝重绑定），且不跟随重定向；仅对「host 等于 target host」的候选使用该客户端（镜像前缀是后台配置域，保持原行为）。
- 测试：IP 黑名单表（含 169.254.169.254/::1/fe80::/0.0.0.0/组播）、内网/本地 target 拒绝、公网 IP 字面量放行、safe client 拒绝拨号 loopback、CheckRedirect 固定 ErrUseLastResponse。

### 8) NodeHealth 频率（P2 性能项）
- `scheduler.go`：新增 `defaultNodeHealthIntervalMinutes=15` 与 `nodeHealthCheckInterval()`（读 `node_health_check_interval_minutes`，未配置/非法/<=0 回退 15 分钟），`Start` 用它替代硬编码 `5*time.Minute`。改配置需重启生效（ticker 在 Start 创建），已在代码注释说明。
- 测试：默认 15m、配置 30 生效、配置 0 回退 15m。

### 附加：go vet / SA5009
- `admin_device_usage.go:644` 邮件按钮 `fmt.Sprintf` 格式串中 `linear-gradient(...0%,...)` 的裸 `%` 转义为 `%%`；修复后 `go vet ./...` 干净，且 `go test ./internal/api/handlers` 不再因 vet 直接 build failed（此前 HEAD 上该包测试根本无法执行）。

## 三、测试结果

```
go build ./...                      → 通过
go vet ./...                        → 无告警（仅 go 工具写 module cache 的 sandbox 提示，与应用无关）
新增测试 20 个（全部 PASS）：
  handlers:   TestIsDisallowedDestinationIP / TestValidateDownloadURLRejectsInternalTargets /
              TestValidateDownloadURLAcceptsPublicLiteral / TestSSRFSafeClientBlocksLoopbackDial /
              TestSSRFSafeClientDoesNotFollowRedirect / TestCallbackPayableOrderStatuses /
              TestDeleteRotatedRefreshResult / TestDeleteRotatedRefreshResultsForUser
  services:   TestApplyOrderBalanceDeductionIsIdempotent / ...InsufficientBalance /
              ...RollbackKeepsBalance / TestRefundOrderBalanceDeductionIsIdempotent /
              ...WithoutDeduction / TestCancelExpiredOrdersRefundsBalanceDeduction /
              TestCancelExpiredOrdersKeepsGatewayOrderAndAlerts / TestNodeHealthCheckIntervalConfigurable
  worker:     TestSubmitRecoversTaskPanic / TestSubmitReturnsErrPoolFullInsteadOfBlocking /
              TestNewPoolNonPositiveSizeFallsBack
  middleware: TestInvalidateUserCacheClearsCachedUser
go test ./internal/...（全量）：
  ok: api/middleware, api/router, database, models, services/software_sync, utils, worker 及新增用例所在包（除下列既有失败）
  失败 8 个，均为改动前既有失败（HEAD 干净 worktree 用 -vet=off 复现，失败信息完全一致）：
    handlers: TestLegacySubscribeRouteUsesCurrentSubscriptionControls,
              TestLegacySubWildcardRouteParsesFormatAndToken, TestLoadUserDeviceAggregates
    services: TestParseMirrorDomains, TestExtractDomainPortFromNodeLink(/vmess_json_link),
              TestGenerateSurgeConfigSkipsUnsupportedAndInfoNodes,
              TestGenerateQuantumultXConfigHasValidServerSection,
              TestGenerateLoonConfigHasValidProxySection
```

## 四、未做项 / 风险 / 需决策

1. **未做（不在 8 项清单）**：P1-1「UA 伪装浏览器绕过设备限制」、P1-4「订阅折现无成本基准」、P1-5「退款口径（余额抵扣不退/整订阅取消）」。其中 P1-1 与 P1-5 涉及产品策略（浏览器预览是否给真实节点、退款后订阅时长回滚方式），需你确认后我再改。
2. **行为变化**：CreatePayment 现在先校验支付方式再扣余额（无效支付方式不再白扣）；回调对 `expired` 订单也会补开通并告警——若有依赖「过期订单永不激活」的运营/对账流程需知会。
3. **极晚回调 + 余额已退**：按「支付成功优先」会补开通，等于用户少付了已退的余额部分，已有 SysWarn 标记 `balance_refunded` 供人工对账；如需零风险可改为「若 balance_refunded 则拒绝激活并告警」，需你拍板。
4. **新配置项** `node_health_check_interval_minutes`（可选，不配默认 15 分钟），无 DB 迁移；`orders.extra_data` 新增 `balance_refunded/balance_refunded_at` 仅 JSON 字段，无 schema 迁移。
5. 全量测试中 8 个既有失败与本批改动无关，未在本批修复（可另开任务；services 的 config 生成断言与 handlers 的订阅兼容/设备聚合测试看起来是测试期望过期或行为已变更）。
