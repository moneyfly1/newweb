# CBoard Go 后端审查报告（01-backend）

- 项目：`/Users/apple/v2`（Gin + GORM + SQLite，线上 new.moneyfly.top），审查范围 `internal/**`、`cmd/server`，排除 node_modules/dist/二进制/DB/git/backups/uploads/tmp。
- 方式：只读源码审查 + 静态工具 + 生产服务器**只读**核验（ssh vps-moneyfly 仅 cat/ls/sqlite3 -readonly，未改任何文件/配置/数据；未触碰 dy.moneyfly.top）。
- 构建：`GOCACHE=tmp/gocache go build ./...` → **BUILD_OK**。
- 工具结论：`go vet` 1 条 format 错（见 P3-1）；`staticcheck` 8 条（1 条 SA5009、7 条简化/死代码）；`deadcode` 37 个不可达函数（含整份 `database/query_builder.go`）。
- 生产实测（只读 SQL）：`custom_package_price_per_device_year=40`、`custom_package_duration_discounts` 三档均为 0%、`coupons` 表 0 行、`pay_balance_enabled=true`、`register_email_verify=true`、包年 5 设备=200 元/365 天。

> 总体判断：支付回调验签（易支付/码支付 MD5 全参数、Stripe 签名+金额、支付宝 SDK）、订单状态 CAS、nonce 唯一索引等资金主链路已被加固，**未发现可直接免费开通/伪造回调的 P0**。剩余问题集中在「资金非幂等扣款/退款口径」「设备限制绕过」「缓存与登录态」「并发与资源」四类。

---

## P0（无）

资金回调链路：`payment.go:964 PaymentNotify` 对未知 type 一律拒绝；`handleFormGatewayNotify`（325-460）验签+金额校验+条件更新；`models.PaymentNonce` 有 `(transaction_id,callback_type)` 唯一索引（`models/payment.go:85-86`）。未发现可绕过点。

---

## P1

### P1-1 设备数限制可被「UA 伪装浏览器」完全绕过
- 位置：`internal/api/handlers/subscription.go:221-236`（browser 分支在设备登记前 return）；`:237-260` 才开始设备指纹/登记；`:321` 指纹；`:401-444` 事务内限额校验。
- 问题：只要请求头 `User-Agent` 含 `chrome/`、`safari/` 等浏览器标记（`services/ua_parser.go:57-67` + `handlers/subscription_access.go:47-60`），`buildSubscriptionContext` 直接返回完整节点并 `return ctx`，**跳过设备登记与 `device_limit` 判定**。任何客户端都可自定义 UA，一个订阅 token 可无限设备共享。
- 证据：`go vet`/代码阅读；`subscription_access.go` 注释即写明「浏览器访问：可看节点但不登记设备」。
- 修复：浏览器通道不要下发真实节点（只给占位/提示页），或给浏览器通道加独立令牌+IP 维度限流；至少对 `/client/subscribe` 的浏览器响应做 per-token 日 IP 上限（代码里已有统计 `sub_ips:*` 但未启用拦截，`:199-214`）。

### P1-2 余额抵扣非幂等、非事务：重复扣款 / 失败不退 / 过期不退
- 位置：`internal/api/handlers/payment.go:633-689`（先 `UPDATE balance-?`，再写 `extra_data.balance_deducted`，再创建 PaymentTransaction）；`:749-760`（支付方式不存在、创建交易失败时直接 return，**未回退已扣余额**）；`internal/api/handlers/order.go:481-504`（退款仅在 `CancelOrder`/`AdminCancelOrder` 调用）；`internal/services/scheduler.go:274-286`（`cancelExpiredOrdersTask` 批量 pending→expired，**不调 refundBalanceDeduct**）。
- 问题：`CreatePayment` 每次调用都重新按 `order.FinalAmount` 计算并再扣一次余额（`balance_deducted` 只覆盖写、不校验已存在），用户重复点击/客户端重试会重复扣款；取消只退最后一笔。订单自然过期（30 分钟，`order.go:166`）后余额永久损失。
- 证据：`grep -rn 'refundBalanceDeduct' → 仅 order.go:527、admin_orders.go:588`；`grep 'balance_deducted' → payment.go:664, order.go:489`（无幂等判断）。生产 `pay_balance_enabled=true`，功能在线。
- 修复：把「扣余额+创建交易/记录抵扣」放进同一事务并在 `orders.extra_data` 记录累计抵扣；回调/取消/过期三条路径统一退未消费部分；或改为支付成功后再按 `balance_amount` 扣（下单只做冻结校验）。

### P1-3 订单过期定时任务与支付回调竞态：钱已收、订阅不开、无退款
- 位置：`internal/services/scheduler.go:274-286`（每 2 小时把 `expire_time < now` 的 pending 订单置 `expired`）；`internal/api/handlers/order.go:166`（订单 30 分钟过期）；`internal/api/handlers/payment.go:1107-1116`（回调只在订单 `status=pending` 时激活，否则返回 error 仅记 `PaymentCallback`）。
- 问题：订单支付后若回调晚于调度器执行（网关重试、异步到账），订单已被置 expired → 回调失败，用户已付款但订阅不激活、系统无退款/告警闭环。同理 `AdminMarkOrderPaid` 外的自动补偿不存在。
- 证据：`payment.go:1110 tx.Where("id = ? AND status = ?", transaction.OrderID, OrderStatusPending)`；调度器无条件 `Update("status", expired)`。
- 修复：回调侧允许 `expired`（及宽限期内 cancelled）订单复活激活；或调度器只标记、不改变资金语义，并增加「已支付未激活」对账任务+告警。

### P1-4 订阅转余额无成本基准，价格/优惠不一致时形成套利闭环
- 位置：`internal/api/handlers/subscription.go:1156-1200`（`value = DeviceLimit × price_per_device_year × 剩余天数/365`，不参考实付金额）；路由 `internal/api/router/router.go:168` 未加限流（对比 reset-subscription 有 3 次/30 分钟）；下单折扣见 `order.go:606-640`（自定义套餐折扣）、`order.go:906-960`（升级订单折扣/优惠券）。
- 问题：只要「实付 < 折现价」即可：下单带折扣/优惠券 → 支付激活 → `ConvertToBalance` 折现 → 净赚差额，可循环。当前生产 `coupons` 为空、折扣 0%，但价目表本身存在正偏差：自定义套餐按 30.44 天/月计费（`services/subscription.go:39-44`），折现按 365 天/年，每轮约 +0.05~0.11 元/设备（可从生产 SQL 复算），叠加任意优惠券即放大到 ~折扣比例。
- 证据：生产只读 SQL `SELECT ... FROM packages` → 包年 5 设备 200 元 = 40×5 持平；`custom_package_duration_discounts` 为 0 档。
- 修复：折现基准改为「该订阅实际支付金额 × 剩余比例」，并加转换次数/冷却限流；对冲会员等级、赠送天数、优惠券来源。

### P1-5 退款口径：不退还「余额抵扣」部分；退款会把整个订阅停用
- 位置：`internal/api/handlers/admin_orders.go:417-420`（refundAmount 只取 `final_amount`）、`:487-530`（退款后 `subscription.status=cancelled/is_active=false`）；`refundBalanceDeduct` 未被退款路径调用（仅取消路径）。
- 问题：①订单若含余额抵扣，原路退款只退网关金额，抵扣的余额不退；②同一订阅多次续费后，退款任一续费订单会 `shouldCancel` 整个订阅（`admin_orders.go:512-530`），用户剩余全部时长被清空；③`markRefunded` 不校验 RowsAffected，后续事务失败仅返回 500 提示「请勿重复退款」。
- 修复：退款金额=网关金额+余额抵扣；按订单时长回滚 expire_time 而非整订阅取消；`markRefunded` 校验 RowsAffected 并做幂等键。

---

## P2

### P2-1 用户被禁用后最长 5 分钟仍可访问（认证缓存未失效）
- 位置：`internal/api/middleware/auth.go:26`（userCacheTTL=5min）、`:91-113`（缓存 user 指针，`AuthRequired` 用缓存判 `IsActive`）；失效调用仅 4 处：`user.go:154`、`auth.go:775`、`admin_users.go:822,1413`。
- 问题：`AdminToggleUserActive`（`admin_users.go:757-782`）与批量 disable（`:1548-1556`）改库后未 `InvalidateUserCache`，被禁用账户在 5 分钟内仍能登录态访问全部用户接口（含拉订阅、下单）；降级管理员同理。
- 修复：禁用/启用/改角色/改版本号统一走 `InvalidateUserCache`；缓存值改为不可变快照或 TTL 降到 30s。

### P2-2 登出后 60 秒内可用旧 refresh token 换新令牌（宽限缓存未清）
- 位置：`internal/api/handlers/auth.go:526-531`（RefreshToken 先查 `lookupRotatedRefreshResult`，再查黑名单）；`internal/api/handlers/refresh_grace.go:70`（`deleteRotatedRefreshResult` 注释「登出时用」但**从未被调用**，staticcheck U1000 证实）；`auth.go:425-450`（Logout）。
- 问题：refresh 轮换后 60s 内旧 token 命中宽限缓存直接签发新令牌，且 Logout 不清理该缓存 → 登出无法立即吊销该窗口内的旧 refresh token。
- 修复：Logout 时调用 `deleteRotatedRefreshResult(oldHash)`；宽限命中前先校验黑名单/用户 token_version。

### P2-3 worker 池无 panic 恢复，且池满时阻塞 HTTP 处理
- 位置：`internal/worker/pool.go:24-33`（goroutine 内仅 release/`wg.Done`，无 `recover`）；调用方 `handlers/subscription.go:459,511`（请求线程内 `pool.Submit`，容量 100）。
- 问题：任一异步任务 panic（如 nil 断言、DB 句柄异常）会直接终止整个进程（Go 未捕获 panic 的 goroutine 会 crash）；高并发设备登记时 `p.workers <- struct{}{}` 阻塞会反向拖死 HTTP 请求，与「避免无限 goroutine」初衷相悖。
- 修复：`Submit` 内加 `defer recover()`；池满返回降级或改为非阻塞丢弃+计数；调用方用 `go` + 队列。

### P2-4 公开下载解析存在盲 SSRF（link-local / DNS 重绑定）
- 位置：`internal/api/handlers/download.go:306-330`（只拒 `IsLoopback/IsPrivate`，`169.254.169.254` 等 link-local 可通过）、`:361-390`（校验用一次 `LookupIP`，实际请求再解析，TOCTOU）。
- 问题：`GET /api/v1/download/resolve?target=http://169.254.169.254/...` 会让服务端发起 HEAD/GET（响应被丢弃→盲 SSRF，可用于探测内网/云元数据 GET 副作用）。仅按 IP 限流 60/分钟。
- 修复：用 `net.Dialer.Control`/自定义 Transport 校验解析后的 IP 并禁用重定向；拒绝 `IsLinkLocalUnicast/IsUnspecified/IsMulticast`；或改为仅允许 GitHub 域名白名单（`/download/gh` 已是白名单模式）。

### P2-5 同一订单可创建多笔支付交易，重复支付无自动退款
- 位置：`internal/api/handlers/payment.go:48-69`（`createPaymentTransaction` 每次新建 `PAY<ts><rand>`）、`:1107-1116`（只认第一笔回调）。
- 问题：用户打开两个支付页/换支付方式支付两次：第二笔网关回调因订单已 paid 返回 error（仅记 `payment_callbacks.ErrorMessage`），**不会自动退款也不告警**，属真实资金投诉风险。
- 修复：下单即锁定单一活跃 transaction（order_id 唯一 pending 约束）；回调发现订单已 paid 时对重复流水标记 `refund_pending` 并自动发起退款/告警。

### P2-6 验证码状态机自相矛盾：先 verify 再 register 必失败
- 位置：`internal/api/handlers/auth.go:634-665`（`VerifyCode` 校验后 `vc.MarkAsUsed()`）；`auth.go:100-114`（`Register` 要求 `used = 0`）。
- 问题：按「发码→验证→注册」的常规流程，验证码在 verify 时已被置 used，注册查不到可用码直接报「验证码无效」；前端目前跳过了 verify（`frontend/src/api/auth.ts` 无 verify 调用），但接口一旦被调用就自断注册。另 `vc.MarkAsUsed(); db.Save(&vc)` 非条件更新，存在并发重复消费窗口（email 唯一索引兜底）。
- 修复：统一消费点：`Register`/`ResetPassword` 内用 `WHERE used=0` 条件更新并检查 RowsAffected；`VerifyCode` 只做校验不置 used（或改为发放一次性 ticket）。

---

## P3

### P3-1 邮件模板 fmt 串含裸 `%`，按钮 CSS 被写坏（go vet / staticcheck SA5009）
- 位置：`internal/api/handlers/admin_device_usage.go:643-646`（`fmt.Sprintf` 的格式串里 `linear-gradient(135deg,#667eea 0%,#764ba2 100%)`，`%,` 被解析为非法动词）。
- 证据：`go vet ./internal/api/handlers/` → `admin_device_usage.go:643:10: fmt.Sprintf format %, has unknown verb ,`；staticcheck `admin_device_usage.go:644:4: couldn't parse format string (SA5009)`。
- 影响：生成 HTML 中渐变样式变为 `0%!,...`，邮件按钮样式损坏（不丢参数）。修复：格式串中 `%` 转义为 `%%`。

### P3-2 `PayOrder` 余额流水在事务外异步写，回滚后仍留日志
- 位置：`internal/api/handlers/order.go:325`（`utils.CreateBalanceLogEntry` 内部取 `database.GetDB()`，`utils/logs.go:28-37` 异步 goroutine），调用发生在 `tx` 提交之前；后续 `tx.Commit` 失败或回滚时日志已落库。
- 修复：流水用 `tx.Create` 与扣款同事务；异步仅用于非资金日志。

### P3-3 盲盒次数限制在事务外检查，可并发绕过
- 位置：`internal/api/handlers/mysterybox.go:311-331`（日开/总开次数 `Count` 在 `db.Transaction`（`:340`）之前），扣款在事务内。
- 影响：并发请求可超过 `MaxOpensPerDay/Total`（不产生免费金额，但破坏运营上限与概率分布）。修复：次数校验与扣款同事务，并用条件 UPDATE 原子占位。

### P3-4 订阅响应缓存命中会跳过客户端差异化过滤/计数
- 位置：`internal/api/handlers/subscription.go:832-880`（缓存命中直接返回）、`:968-991`（cacheKey 只含 subID/type/expire/devices/nodeVersion/exclude）、`:938-947`（V2RayN socks 过滤、Shadowrocket 跳过滤在生成阶段）。
- 影响：先由普通客户端写入的缓存会被 V2RayN/Shadowrocket 命中，可能拿到含 socks/被过滤协议的 payload；同时缓存命中不计 `clash_count/universal_count`。修复：cacheKey 加入 `clientInfo.SoftwareName`（或过滤 profile 标识）与过滤模式。

### P3-5 死代码/未使用导出符号（deadcode 实测 37 项）
- 整文件不可达：`internal/database/query_builder.go`（`NewQueryBuilder` 及 25 个方法全部 unreachable，301 行）。
- 未调用导出函数：`middleware.OptionalAuth`（auth.go:178）、`cache.ClearDashboardCache`、`models.CleanExpiredTokens`、`services.EpayQueryOrder`、`services.IsCryptoConfigured`、`services.ValidatePaymentConfig`、`services.GenerateClashYAML`、`services.GenerateShadowrocketBase64`、`software_sync.IsRunning`、`userlevel.ForUser`、`worker.Pool.Wait`、`node_universal.go:117 writeYAMLInlineValue`、`refresh_grace.go:70 deleteRotatedRefreshResult`（后者另有 P2-2 语义问题）。
- 证据：`deadcode ./cmd/server/` 输出；`staticcheck U1000`。
- 修复：删除或补齐调用；`deleteRotatedRefreshResult` 应按注释接入 Logout。

### P3-6 其他低风险
- `cmd/server/main.go:170-200 createDefaultAdmin`：随机初始密码生成后既不打日志也不落盘，仅提示 `--reset-password`；`ADMIN_EMAIL` 缺失时回退 `admin@example.com`，首装易产生无法登录的管理员。
- `internal/utils/security.go`/`models/security.go:43`：`VerificationCode.IsUsed` 定义后从未使用（与 `CleanExpiredTokens` 同属死代码）。
- `internal/api/handlers/node.go TestNode`：普通用户可对任意 node id 触发服务端连通性探测并回写 `status/latency`（节点表写入由用户请求触发），建议限制为「可下发节点」并只读探测。
- SQLite 并发：`internal/database/database.go:86-89` 设 50 连接 + WAL，而多处仍依赖 `clause.Locking{FOR UPDATE}`（`order.go:213,961`、`subscription.go:402`）在 SQLite 下无效；当前靠条件 UPDATE/唯一索引兜底，高并发下仍可能出现 `SQLITE_BUSY`/500，建议开启 `_txlock=immediate` 或全局串行写入（**待验证**：需压测复现）。
- 生产 nginx（只读核对 `vhost/nginx/cboard.conf`）：`X-Forwarded-For $proxy_add_x_forwarded_for` 会追加客户端伪造值，但 Go 侧 `utils/network.go:57-80` 优先取 nginx 覆盖写入的 `X-Real-IP` 且仅信任私网/CF 直连，当前不可外部伪造；若未来改为直连 Go（`HOST=0.0.0.0`）则 IP 限流/设备识别可被伪造——建议文档中固化「仅反代」部署约束。

---

## 已核验为安全的加固项（避免重复排查）
- 支付回调：`payment.go:964` 未知 type 拒绝；epay/codepay 签名覆盖全部参数（`services/epay.go:91-111`、`codepay.go:77-96`）；Stripe 验签+时间戳+金额（`stripe.go:102-140`、`payment.go:1400-1440`）；支付宝 SDK 验签+app_id 校验（`payment.go:1180-1215`）。
- 订单/卡密/签到/设备登记均使用「条件 UPDATE + RowsAffected」或唯一索引防并发（`checkin.go:47-101`、`redeem.go:36-67`、`subscription.go:401-444`、`admin_orders.go:397-415`）。
- 上传路径穿越、备份 zip 解压体积、`/nodes` 文件服务、CSP/HSTS、JWT 仅 HMAC+token_version 校验均已处理。

---

## 建议修复顺序
1. P1-2/P1-3（余额与订单过期：直接影响用户资金/投诉）→ 2. P1-1（设备限制绕过，商业化命门）→ 3. P1-5/P1-4（退款口径、折现套利）→ 4. P2-1/P2-2（登录态）→ 5. P2-3/P2-4/P2-5 → 6. P3。

---
*工具命令留档：`go build ./...`；`go vet ./internal/api/handlers/`；`staticcheck -checks 'all,-ST1xxx,-SA1019' ./internal/... ./cmd/...`；`deadcode ./cmd/server/`；生产只读 `sqlite3 -readonly cboard.db "SELECT ..."`。*
