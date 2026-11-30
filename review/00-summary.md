# new.moneyfly.top 全站代码审查汇总（2026-11-29）

## 审查方式
多子代理并行只读审查（5 个方向），Lead 复核关键结论并独立做线上实测。生产服务器全程只读，未触碰 dy.moneyfly.top、未改任何配置。

| 报告 | 方向 | 行数 |
|---|---|---|
| `01-backend.md` | Go 后端 bug/安全/资金链路 | 131 |
| `02-performance.md` | 线上性能实测与瓶颈 | 126 |
| `03-frontend.md` | Vue 桌面端 bug/重复/死代码 | 119 |
| `04-mobile.md` | 手机端逐页布局交互 | 59 |
| `05-deadcode.md` | 死代码/冗余清理清单 | 128 |

---

## 一、P0（必须尽快处理）

### P0-1 dy.moneyfly.top 的支付宝回调被打到 new.moneyfly.top（跨站串单）
- 证据：dy 库 `payment_configs.alipay.notify_url = https://new.moneyfly.top/api/v1/payment/notify/alipay`（return_url 同样指向 new）；dy 订单 `ORD202611261132094500` 存在，但它的回调落在 new 站，new 站日志 51 次 `[alipay] ❌ 找不到订单`，`payment_callbacks` 里 485 条未处理。
- 影响：dy 站客户付款后回调不被处理（可能已付款不开通），new 站日志/回调表被污染。这正是“两个网站相互影响”的实例。
- 修复：把 dy 的 alipay notify/return 改为 `https://dy.moneyfly.top/...`（涉及 dy 站，需你确认后我改 dy 后台配置，或你在 dy 后台改）。

### P0-2 源站证书已过期 + certbot 自动续期已坏
- 证据：`/www/server/panel/vhost/cert/new.moneyfly.top/fullchain.pem` notAfter = **2026-11-29 00:28:55 GMT（已过期）**。目前 only 因为 Cloudflare SSL 模式是 Full（非 strict）才没报错；一旦切 Full Strict 全站 526。
- certbot 日志：`[Errno 2] No such file or directory: '/www/server/nginx/sbin/nginx -s reload'` → renewal 配置的 webroot_path 被写成了 reload 命令；dollarsfly.top（订阅域名 cert，Dec 22 到期）续期同样失败，**22 天后订阅域名会挂**。
- 修复：修 renewal 配置的 webroot_path + 用 `certbot renew --cert-name ...` 续期 + 验证 deploy-hook 写法；改完 `nginx -s reload`。低风险但涉及生产，需你确认。

### P0-3 前端无全局错误兜底（白屏不可自恢复）
- `frontend/src/main.ts` 无 `app.config.errorHandler`，`router/index.ts` 无 `router.onError`/`vite:preloadError`；49 条路由全部懒加载。发版后旧标签页点菜单 → 老 chunk 缺失 → 白屏且无法恢复。
- 修复：加全局 errorHandler + 路由 onError（chunk 加载失败时提示刷新并自动 reload 一次），低风险。

### P0-4 支付结果页可能诱导重复付款
- `frontend/src/views/payment/Return.vue:151-157`：任意一次查询异常直接判“支付确认失败”并停止轮询；30s 超时也判 fail，页面还提供「重新支付」按钮。网络抖动就会让已付款用户再付一次。
- 修复：异常只累计不判死，超时改为“继续查询/稍后在订单页确认”，去掉 fail 态的重新支付入口。

---

## 二、P1（高价值，按建议顺序）

1. **余额抵扣非幂等/非事务**（`payment.go:633-689`、`749-760`）：重复调用 CreatePayment 会重复扣余额；扣款后创建交易失败不回退；订单 30 分钟过期（`scheduler.go:274-286`）直接置 expired 不退款（`refundBalanceDeduct` 只在取消路径）。生产 `pay_balance_enabled=true`。
2. **订单过期与支付回调竞态**（`payment.go:1107-1116`）：调度器每 2h 把 pending→expired，回调只认 pending → 钱已收、订阅不开通、无告警/退款。
3. **设备数限制可被绕过**（`subscription.go:221-236`）：任何客户端把 UA 改成浏览器（Chrome/Safari）即走浏览器分支，不登记设备、不校验上限，直接下发全部节点。
4. **退款口径**（`admin_orders.go:417-420`、`487-530`）：只退网关金额不退余额抵扣；退款会 cancel 整个订阅，多次续费后剩余时长被清空。
5. **订阅折现无成本基准**（`subscription.go:1156-1200`、`router.go:168`）：按天折现 vs 按月价目有正偏差，叠加优惠券可形成“下单→折现”套利（当前 coupons 为空，属潜在风险）。
6. **禁用用户 5 分钟内仍可访问**（`admin_users.go:757/1548` 未 `InvalidateUserCache`，`auth.go:91-113` 用 5 分钟缓存判 IsActive）。
7. **登出后 60s 旧 refresh token 仍可用**（`auth.go:526-531` 宽限缓存先于黑名单；`refresh_grace.go:70 deleteRotatedRefreshResult` 从未调用）。
8. **worker 池无 recover**（`worker/pool.go:24-33`）：任务 panic 会杀掉整个进程；池满时 Submit 阻塞 HTTP 线程。
9. **盲 SSRF**（`download.go:306-330`、`361-390`）：只拒 Private/Loopback，`169.254.169.254` 可过；DNS 校验与实际请求分离。
10. **前端 KeepAlive 全部失效**（`UserLayout:155`、`AdminLayout:165`）：用路由名做 include，但全仓无 `defineOptions`，构建产物组件名都是 `__name:"Index"` → 12/14 用户页、20/20 后台页从未缓存，`onActivated` 续轮询逻辑是死代码。
11. **套餐卡单击即建单**（`Shop.vue:556-567`）：浏览 5 个套餐=5 条 pending 单；无防重、优惠码验证又建一单。
12. **路由守卫任何异常都登出**（`router/index.ts:167-174`）：超时/5xx 也 logout，应只对 401 登出。
13. **管理员“以用户身份查看”身份串味**（`admin/users/Index.vue:797-810` 写 `localStorage 'user'`，实际键是 `user_info`；`admin_session` 与 `admin_token` 两套机制不兼容）。

---

## 三、性能（实测结论：慢在网络，不在服务器）

| 指标 | 数值（本机实测） |
|---|---|
| 源站计算 | nginx 首页 5.6ms、Go API 0.32–5.6ms、subscribe 0.42ms |
| 服务器 | load 0.07–0.27（2 核）、CPU 90% idle、0 iowait、内存 3.4/12GB、DB 12.7MB 全走索引 |
| 经 CF 端到端 TTFB | 首页 p50 1.24s / p95 2.29s；API 1.32/2.41s；连 555B favicon 都 1.08/2.39s |
| 直连源站（Tokyo） | methods p50 0.70s（CF 1.32s，CF 反而慢 1.9x） |
| CF 落点 | 本机出口被播到 **AMS（阿姆斯特丹）**，ping 215ms；同机 cloudflare.com→FRA |
| 静态资源 | CF 缓存命中率高（HIT + immutable 30d），只有 HTML no-store 和 API 每次回源 |
| 首屏 | 约 410KB / 125KB gzip；echarts 439KB 已分包，不阻塞首屏 |

根因排序：
1. **客户端→CF 边缘的国际 RTT**（~80-90% 的耗时）+ CF 比直连源站还慢；
2. HTML/API 未在 CF 缓存（每次回源多 0.3–0.75s）；
3. 源站回国链路差（Oracle Tokyo，143ms RTT + 50% ICMP 丢包）；
4. SQLite `busy_timeout=0`、`synchronous=FULL`（偶发写锁风险）；NodeHealth 5min×571 节点、ConfigUpdate 每小时 delete+insert 571 行（写放大）；
5. 首屏串行请求（HTML→JS→config→首屏 API）。

优化清单（收益/风险）：
- **续期证书 + 修 certbot**（P0，低风险）
- **CF Cache Rule 缓存 `/`、`/index.html` 30–60s + 公共 API**（省 0.3–0.75s，配置级）
- **就近接入**：CF China Network / 亚洲 CDN / 境内直连+境外 CF 分流（0.5–1.5s，最大收益，成本/备案问题）
- **改善回国链路**：CN2 GIA / 中转 / 换机房（0.3–1s）
- SQLite：`busy_timeout=5000`、`synchronous=NORMAL`；NodeHealth 5→15min；ConfigUpdate 改 UPSERT（需后端重启）
- nginx：upstream keepalive、`gzip_static on`、删除同名死 vhost `new.moneyfly.top.conf`（当前 `nginx -t` 有 conflicting server name 告警）
- log_format 增加 `$request_time`/`$upstream_response_time`（当前无法量化慢请求）
- 清理 dist 里 928 个历史 chunk（21MB）

---

## 四、手机端（21 条，Top 7）

1. [高] 后台·系统设置 3 张 `n-table` 宽表无横向滚动（`settings/Index.vue:257,397,482`；全局横向滚动只匹配 `.n-data-table`）
2. [高] 手机横屏（844×390）按 `innerWidth<768` 切成桌面布局，侧栏出现、底部导航消失（`stores/app.ts:349`）
3. [中] 登录限制抽屉输入框写死 340px + 5 列 n-table 溢出（`LoginLimitDrawer.vue:21,89,94,121,154`）
4. [中] 后台数据统计 daterange 双月历面板 ~550px 无适配（`admin/stats/Index.vue:19-24`）
5. [中] 知识库/促销活动是最后两个没做手机端卡片化的后台列表页
6. [中] 订阅页手机端仍渲染“二维码”按钮/抽屉（自己扫不了自己）
7. [中] 订阅/商城本地 `isMobile` 快照与 `appStore.isMobile` 双源；AuthLayout `100vh` 键盘遮挡；长表单弹窗无 max-height；底部 tab 对“更多”子页面无高亮

---

## 五、死代码/冗余（可删除约 1.7k–2.0k 行 + ~195MB）

- Go 417 行：`internal/database/query_builder.go`(301) + 测试(198) 整文件无人调用；12 个死函数 116 行；`BasePaymentConfig` 类型。
- 前端 126 行：`RevenueBarChart.vue`/`RevenueTrendChart.vue` 孤儿组件；7 处未使用 import；`api/admin.ts` 与 `api/ticket.ts` 重复 3L。
- 根目录：`deploy.sh`（已失效：`undefined: runSetDomain`、端口 8000 错）、`install.sh`（过期）；`cboard.bak.*` 2×47MB 被 git 跟踪；`cboard`+`server` 101MB、日志 15MB、0B 文件、8 个 `.DS_Store`。
- 重复代码可合并再省 ~890–1130 行（4 个支付页重复 187/238/91 行、Privacy/Tos 72% 相同、epay/codepay 44% 相同等，合并需回归支付）。

---

## 六、建议执行顺序（分批，均可回滚）

- **A 批（P0，先做）**：修 certbot + 续期；修 dy 支付宝回调地址（需确认）；前端全局错误兜底 + 支付结果页重复付款保护。
- **B 批（资金/权限）**：余额抵扣幂等+事务、过期订单退款/告警、回调-订单竞态、设备限制、退款口径。
- **C 批（性能）**：CF Cache Rule（HTML/公共 API）、nginx keepalive/gzip_static/vhost 清理、SQLite pragma、NodeHealth 降频、日志 request_time。
- **D 批（清理）**：死文件/死函数删除 + 前端孤儿组件 + deploy/install 脚本重写；支付页/法律页重复代码合并（最后做，需回归）。
