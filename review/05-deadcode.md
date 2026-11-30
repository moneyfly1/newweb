# 05 · 死代码 / 冗余文件审计（只读，未执行任何删除）

- 仓库：`/Users/apple/v2` @ `7ed9bbc`（工作区另有 7 个未提交改动，均属 frontend 支付相关，审计期间未触碰；`go.mod` 曾被 `go build` 自动改写，已 `git checkout` 还原，后续命令均加 `-mod=readonly`）
- 范围：`internal/`、`cmd/`、`frontend/src/`；排除 node_modules、frontend/dist、二进制、*.db、.git、backups、uploads、tmp、review
- 工具/证据：`deadcode -test ./...`（x/tools v0.50.0 调用图）、`golangci-lint v1.64.8 -E unused`、自写 grep/import 解析/diff/git 脚本
- 基线：`GOFLAGS=-mod=readonly go build ./...` 通过；`npx vue-tsc --noEmit` 通过（exit 0）；`go vet` 仅 1 条**既有**告警（`internal/api/handlers/admin_device_usage.go:643` 的 `fmt.Sprintf` 格式串含裸 `%`），与本次清理无关
- 适用边界：deadcode 不含反射/动态调用分析；仓库 `reflect.` 仅 1 处（`internal/utils/response.go:38`），无 `map[string]func` 注册表，故判定可信。未使用 struct 字段、未引用 CSS class 不在本报告覆盖范围

验证命令代号（每条清单项引用）：
- **V1**=`deadcode ./...` 与 `deadcode -test ./...` 不再列出该符号　**V2**=`grep -rn '<符号>' --include='*.go' internal cmd` 仅剩定义/注释
- **V3**=`GOFLAGS=-mod=readonly GOCACHE=/Users/apple/v2/tmp/gocache go build ./...`（`go vet` 现有 1 条既有告警且 exit=1，不宜作门禁）　**V4**=`cd frontend && npx vue-tsc --noEmit && npx vite build`
- **V5**=`grep -rn '<Name>' frontend/src` 输出为空　**V6**=`git ls-files <path>` / `git check-ignore -v <path>`
- **V7**=`bash -n <sh>`；`go build -o /tmp/x cmd/server/main.go`（当前必失败）　**V8**=`grep -n '<name>' <file>` 仅命中 import 行

## A. 可安全删除清单

### A1 Go：运行时不可达函数/类型（deadcode -test 判定，逐个 grep 复核）

| # | 位置 | 内容/规模 | 依据（谁引用） | 删除影响 | 风险 | 验证 |
|---|---|---|---|---|---|---|
| 1 | `internal/database/query_builder.go` 整文件 301L + `query_builder_test.go` 198L | `QueryBuilder` + 22 个方法 + 构造函数，共 23 个函数 | 仅本文件测试引用（12 处 `NewQueryBuilder` 全在 `_test.go`）；生产零引用 | 无运行时影响；需连测试一起删，否则测试编译失败 | 低-中（若计划复用则保留） | V1/V2/V3 |
| 2 | `internal/api/middleware/auth.go:177` | `OptionalAuth` 24L | V2 仅 2 条（注释+定义）；`router.go` 全量 grep 无引用 | 无（未被任何路由使用） | 低（可能是预留中间件） | V1/V2 |
| 3 | `internal/services/epay.go:113` | `EpayQueryOrder` 33L | V2 仅注释+定义；`EpayQueryOrder(` 全仓 0 调用 | 无（注释自述 optional） | 低 | V1/V2 |
| 4 | `internal/cache/dashboard_cache.go:54` | `ClearDashboardCache` 6L | V2 仅注释+定义 | 无；缓存本就走 TTL 过期 | 低 | V1/V2 |
| 5 | `internal/services/gateway.go:31-35` | `BasePaymentConfig` 未使用类型 5L | V2 仅注释+定义（`grep BasePaymentConfig` 只命中 gateway.go） | 无 | 低 | V1/V2 |
| 6 | `internal/services/gateway.go:37` | `ValidatePaymentConfig` 7L | V2 仅注释+定义 | 无 | 低 | V1/V2 |
| 7 | `internal/services/github_nodes.go:102` | `IsRunning`+`IsScheduled` 8L | V2 仅定义；同名方法在 `ConfigUpdateService` 上另有实现且在用 | 无 | 低 | V1/V2 |
| 8 | `internal/models/security.go:66` | `CleanExpiredTokens` 2L | V2 仅定义；`scheduler.go:364 cleanExpiredTokensTask` 内联同一 SQL，已重复实现 | 无（调度任务不经过它） | 低 | V1/V2 |
| 9 | `internal/services/crypto.go:41` | `IsCryptoConfigured` 6L | V2 仅注释+定义；`payment.go:559` 用 `cfgMap["pay_crypto_wallet_address"]` 内联等价判断 | 无 | 低 | V1/V2 |
| 10 | `internal/services/node_universal.go:117` | `writeYAMLInlineValue` 2L 薄包装 | V2 仅定义；实际调用的是 `writeYAMLInlineValueForKey` | 无 | 低 | V1/V2 |
| 11 | `internal/services/git/git.go:689` | `UploadStatusManager.CleanOldStatuses` 17L | V2 仅注释+定义 | 无（该类其余方法在用） | 低 | V1/V2 |
| 12 | `internal/services/software_sync/sync.go:170` | `IsRunning` 4L | V2 仅注释+定义 | 无 | 低 | V1/V2 |
| 13 | `internal/services/node_clash_map.go:982` | 悬挂注释「GenerateClashYAML generates…」2L | 该函数已迁至 `node_clash_yaml.go`，此处无函数体 | 无 | 低 | V2 |

小计：**417 行**生产代码（另 198 行测试随 #1 删除）。golangci-lint `unused` 额外确认：`writeYAMLInlineValue`、`deleteRotatedRefreshResult` 为全仓唯一 2 条未使用未导出函数。

### A2 前端：未被引用组件/导出/导入

| # | 位置 | 内容/规模 | 依据（谁引用） | 删除影响 | 风险 | 验证 |
|---|---|---|---|---|---|---|
| 1 | `frontend/src/views/admin/components/RevenueBarChart.vue` | 组件 51L | `grep -rn 'RevenueBarChart' frontend/src` 0 命中（无 import、无标签、无异步 import） | 无 | 低 | V5/V4 |
| 2 | `frontend/src/views/admin/components/RevenueTrendChart.vue` | 组件 64L | 同上，0 命中 | 无 | 低 | V5/V4 |
| 3 | `frontend/src/api/admin.ts:80-82` | `uploadTicketAttachment`/`deleteTicketAttachment` 3L | 与 `api/ticket.ts:12-14` 请求路径完全相同；实际使用方 `components/TicketAttachmentUploader.vue:86` 从 `@/api/ticket` 导入；admin.ts 这两个导出 0 import | 无 | 低 | V5/V8 |
| 4 | `frontend/src/api/auth.ts:9` | `logout()` 1L | 0 import；`stores/user.ts:82` 自己封装 logout 并直接 `request.post('/auth/logout')` | 无 | 低 | V8 |
| 5 | 7 处未使用 import | 共 7 个标识符 | 见下 | 无 | 低 | V8 |
| 5a | `src/router/index.ts:3` | `prefetchCSRFToken` | 仅本文件 import 行；真正调用在 `stores/user.ts:40,74` | 无 | 低 | V8 |
| 5b | `src/views/admin/custom-nodes/Index.vue:504` | `importCustomNodeLinks` | 仅 import 行 | 无 | 低 | V8 |
| 5c | `src/views/admin/abnormal-users/Index.vue:132` | `SearchOutline` | 仅 import 行（模板无 `search-outline`） | 无 | 低 | V8 |
| 5d | `src/views/admin/users/Index.vue:346` | `EllipsisVertical` | 仅 import 行 | 无 | 低 | V8 |
| 5e | `src/views/admin/stats/Index.vue:319/320/328` | `reactive`、`NTag`、`formatDateTime` | 均仅 import 行（`reactive` 由 unplugin-auto-import 提供；`n-tag` 由 NaiveUiResolver 提供） | 无 | 低 | V8 |
| 6 | `src/composables/useBatchSelection.ts` | `BatchSelectionOptions` 去掉多余 `export` 关键字 | 仅本文件内部使用（导出后 0 外部引用） | 无 | 低 | V5 |

小计：**126 行**（2 个孤儿组件 115L + 死导出/死导入 11L）。`components.d.ts` 的 10 个组件均有模板使用，无其他孤儿组件；`router/index.ts` 的 49 个 `viewLoaders` = 47 个路由页面 + 2 个 layout，views 下 54 个 `.vue` 中另 7 个为子组件且全部有 import，无未注册页面。

### A3 仓库根：重复/过期文件（均不含业务数据）

| # | 位置 | 内容/规模 | 依据/证据 | 删除影响 | 风险 | 验证 |
|---|---|---|---|---|---|---|
| 1 | `deploy.sh` | 82L | 三重失效：①`line 22 go build ... cmd/server/main.go` 实测报 `undefined: runSetDomain`；②`line 60` 健康检查端口 `8000`，实际后端 `9000`（start.sh:15）；③二进制名 `cboard-server`，start/install 用 `cboard`。已被 `install_bt.sh` 的部署流程取代（该脚本 2026-09-23 专门修复过同一编译问题，commit 30841e0） | 无（脚本已不可用） | 低（建议删除或按 install_bt.sh 重写） | V7 |
| 2 | `cboard.bak.20261027_073842`、`cboard.bak.20261102_105132` | 2×47MB，**被 git 跟踪** | `git ls-files` 可见；`git rev-list --objects --all` 可见 2 个大对象；`.git` 已达 **274.6 MiB**（`git count-objects -vH`）。同目录 `cboard`/`server` 均被 ignore，说明这是历史误提交 | 删工作区文件 94MB；彻底瘦身需 `git rm --cached` + `git filter-repo`（改写历史，先打 tag/备份） | 删文件低；改写历史中 | V6 |
| 3 | `cboard`(51MB)、`server`(50MB) | 2 个构建产物 | 均被 `.gitignore` 忽略（`git check-ignore` = IGNORED），可由 `go build -o cboard ./cmd/server/` 重建；`server` 停在 2026-08-04 | 释放 101MB，不影响源码 | 低（本地保留最新 `cboard` 即可） | V6 |
| 4 | `backend.log` 6.2MB、`logs/*.log` 8.4MB | 运行日志（stale 至 2026-09/11） | 均被 `*.log` 忽略；`logs/` 目录由 `utils/logger.go:18` 运行时自动创建 | 无（可保留最近 N 天） | 低 | V6 |
| 5 | `database.db` 0B、`dlv.log` 0B、`frontend/cboard.db` 0B、`backend.pid` 6B | 空/失效文件 | 4 个 0/6 字节；`database.db`、`dlv.log`、`frontend/cboard.db` 被 ignore；`backend.pid`（2026-08-30）为残留 | 无 | 低 | V6 |
| 6 | `.DS_Store` ×8 | 72KB | 根/`frontend`、`frontend/src`、`frontend/src/views`、`internal`、`internal/api`、`uploads`、`uploads/config`；git 已忽略 | 无 | 低 | `find . -name .DS_Store -not -path './node_modules/*'` |
| 7 | `output/playwright/` | 空目录 | 自 2026-07-13 起为空，代码无 `output/` 引用 | 无 | 低 | `grep -rn 'output/' --include='*.go' internal` |
| 8 | `.well-known/acme-challenge/probe.txt`（8B `acme-ok`） | ACME 探测残留 | 唯一文件；证书续期由 nginx/面板动态写 challenge，与静态文件无关 | 无业务影响；建议留到下次续期成功后再删 | 低 | `find .well-known -type f` |

磁盘合计：**约 195MB 二进制（其中 94MB 已进 Git）+ 约 15MB 日志 + 72KB .DS_Store**。

## B. 重复实现：可合并清单（评估收益/风险，非直接删除）

| 位置 | 重复证据 | 合并方案 | 净省行数 | 风险 |
|---|---|---|---|---|
| `frontend/src/views/legal/Privacy.vue` vs `Tos.vue` | 367 行 vs 367 行，**267 行完全相同（72%）**，`bindScroll/unbindScroll/updateActiveSection` 逐字节一致 | 抽 `LegalArticle.vue`（目录/滚动 spy/样式）+ 内容 slot；两页只留正文 | 180–220 | 低-中（纯展示，回归两条路由即可） |
| 4 个支付页 `order/Index.vue`、`order/Shop.vue`、`recharge/Index.vue`、`subscription/Index.vue` | order↔Shop 187 行相同、order↔recharge 238 行相同、order↔subscription 91 行相同；`openCodepayWindow` 4 份逐字相同、`pmMeta`/`isCodepayPaymentMethod` 2 份相同、`startPolling/stopPolling` 3 份高度相似；扫码/加密/收银台 7/4/6/9 个 `<common-drawer>` 重复 | 抽 `PaymentQrDrawer.vue`/`PaymentCryptoDrawer.vue` + `usePaymentPolling.ts`；二维码/跳转/轮询逻辑收口（`utils/payment.ts` 已是先例） | 220–300 | **中-高**：扫码/跳转/回调+轮询时序，需真机回归（支付宝/微信/码支付/USDT） |
| `.pull-indicator` CSS | 7 个页面各 19 行同款（order/notification/admin Dashboard/admin coupons/packages/dashboard/ticket） | 移入 `src/styles/mobile-app-ui.css` | 114 | 低 |
| `dashboard/Index.vue` vs `help/Index.vue` | 60 行相同：`filterClients`(27L)、`handleClientClick`(14L) 等客户端下载逻辑 | 抽 `useClientDownloads.ts` | 40–50 | 低-中 |
| 订阅链接拼装 | `buildTypedSubscriptionUrl` 3 份（dashboard:499、subscription:802、UserDetailDrawer:244，12L 相似度 0.92）；`withExcludedProtocols` 2 份；`maskUrl` 2 份 | 收口到 `utils/subscriptionUrl.ts` | 35–45 | 低（纯函数，需核对 3 条 URL 格式） |
| `bindScroll/unbindScroll/updateActiveSection` | Privacy/Tos/help 三份（约 28L×3，逐字节一致） | 抽 `useScrollSpy.ts` | 50 | 低 |
| 管理端零散重复 | `getLineTypeTag` 2 份完全一致（admin users:507/subscriptions:309）；`handleBatchEnable/Disable` announcements:326 vs coupons:517（90%）；`handleDelete` redeem/levels；`handleSorterChange` tickets/redeem | 抽 `utils/display.ts` + `useBatchToggle.ts` | 40–50 | 低 |
| Go `epay.go` vs `codepay.go` | 382 vs 429 行，**169 行相同（44%）**：`GetConfig`/`ValidateConfig`/`VerifyCallback` 仅错误文案与签名函数不同，码支付基本是易支付克隆 | 抽 `epayCompatibleParams()`/公共 `ValidateConfig`，两网关薄封装 | 100–140 | 中（支付回调验签，必须有回调测试） |
| Go `github_nodes.go` vs `config_update.go` | 99 行相同：`Start/Stop/StartSchedule/StopSchedule/IsRunning/IsScheduled/GetLogs/ClearLogs/addLog` 同一套异步服务生命周期 | 抽 `services/asynctask` 通用组件 | 80 | 低-中 |
| Go `node_clash_yaml.go` Clash/Stash | 两个导出函数各约 45L 的节点→proxies 循环逐行重复，仅模板文件不同 | 抽 `buildProxyList(nodes)` | 44 | 中（订阅输出，已有 node_parser_test 可回归） |
| Go 支付适配器 | `GetConfig`×4（10L，相似度 0.80）；`ValidateConfig`×4；`VerifyCallback`×3 | 抽 `paymentCommon` 公共段 | 55 | 中 |
| Go `isPrivateIP` | `utils/ip.go:354`（21L，字符串版）与 `services/node_fetch.go:281`（9L，net.IP 版）两份实现 | 统一到 `utils` 一份 | 10 | 低 |

合并净收益：**Go 约 290–330 行；前端约 600–800 行**。

## C. 保留 / 谨慎清单（禁止直接删）

1. **`internal/api/handlers/refresh_grace.go:69 deleteRotatedRefreshResult`（2L）**：注释写明「登出时必须主动清除宽限记录」，但 `Logout`（auth.go:469）没有调用它。删除无影响，但**更可能是漏调用**——登出后旧 refresh token 若命中 `lookupRotatedRefreshResult` 宽限缓存，可换到新令牌对（登出即时生效存疑）。建议先做安全评审/接入调用，而非删。
2. **`internal/services/userlevel/level.go:76 ForUser`（16L）**：注释要求「折扣计算与前台展示都必须走这里」，实际 `handlers/user.go:328-334` 另写一套查询。属**一致性疑点**，建议确认后接入或删。
3. **仅测试引用的 3 个生产函数**：`GenerateClashYAML`(node_clash_yaml.go:13, 3L)、`GenerateShadowrocketBase64`(subscription.go:515, 3L 薄包装)、`Pool.Wait`(worker/pool.go:35, 3L) —— `deadcode ./...`（39 条）vs `deadcode -test ./...`（26 条）的差集含它们与 `QueryBuilder` 测试方法；删除需同步改测试，收益低，建议保留。
4. **`install.sh`（857L）**：已过期——`line 330` 用 `go build ... cmd/server/main.go`（同样会 `undefined: runSetDomain`）；无多域名/`set-domain` 支持（`grep SUBSCRIPTION_DOMAIN|MIRROR_DOMAINS` 0 处，install_bt.sh 有 23 处）；最后更新 2026-09-09，`install_bt.sh` 为 2026-09-23（含 30841e0 修复）。若仍有「纯净 Linux 非宝塔」安装场景则必须留（建议先修构建命令+补 set-domain）；若生产只走宝塔，可删（+857 行）。
5. **`cboard.db`（5.4MB，SQLite 256 张表）**：本地/迁移数据库副本，含数据，**勿删**；`.env`、`go.sum`、`.gitignore` 同理。
6. **`backups/`(19MB)、`logs/`、`uploads/`、`frontend/dist`(5.3MB)、`tmp/`(458MB)**：运行时/构建产物（多数已 ignore），不在本次源码范围；`logs` 与 `backups` 按保留期策略清理即可。
7. **`frontend/docs/mobile-app-spec.md`**：被 `frontend/scripts/mobile-audit.mjs` 引用，保留；`frontend/scripts/*.mjs` 为本地体检工具，保留。
8. **`.claude/settings.local.json`**：含多条**已过期 JWT** 与命令白名单，git 已忽略；建议清理敏感内容（属工具配置，非死代码）。
9. **未审计项**：Go struct 未使用字段、前端未引用 CSS class、Vue 模板中未使用的响应式变量 —— 现有工具无法可靠覆盖，需 `staticcheck U1000`（字段）/Stylelint/ESLint 专项。

## D. 删除量估算与执行建议

| 类别 | 可减少行数/体积 |
|---|---|
| Go 纯删除（A1） | 417 行 + 测试 198 行 |
| 前端纯删除（A2） | 126 行 |
| 根目录脚本（A3-1） | 82 行（`deploy.sh`）；另 `install.sh` 857 行可选 |
| 重复代码合并（B） | Go 290–330 行；前端 600–800 行 |
| **源码合计** | **约 1.7k–2.0k 行**（含 `install.sh` 则约 2.6k–2.8k 行） |
| 磁盘 | 约 195MB 二进制（94MB 在 Git）+ 15MB 日志；Git 历史可再瘦身（当前 pack 274.6MiB） |
| 前端产物体积 | 孤儿组件/死导入本就不进产物，体积不变；合并 CSS/组件后可小幅减小（未实测） |

建议顺序（每步独立提交、可回滚）：
1. 零风险：删 A2 孤儿组件/死导入、A3 的 0B/pid/DS_Store/空目录、`deploy.sh` → `V4`。
2. Go 纯删除 A1（先 #1 整文件连测试，再 #2–#13）→ `V3` + （可选）`go test ./...`。
3. `install.sh` 决策：修复 or 删除（需确认非宝塔部署是否仍在用）。
4. `cboard.bak.*`：`git rm --cached` 后打 tag/备份，再 `git filter-repo --path cboard.bak... --invert-paths` 瘦身历史（需团队协调）。
5. 合并重构分两批：先低风险（CSS/utils/scrollspy）→ 再支付页/订阅生成/支付网关（真机与回调回归）。
6. 收尾：`deadcode -test ./...` 与 `golangci-lint run -E unused` 作为 CI 门禁，防止死代码回潮。

关键证据摘录：
```
deadcode ./...        → 39 条 unreachable；deadcode -test ./... → 26 条（13 条仅测试引用）
golangci-lint unused  → writeYAMLInlineValue / deleteRotatedRefreshResult
go build -o /tmp/x cmd/server/main.go → cmd/server/main.go:32:3: undefined: runSetDomain
grep -rn 'RevenueBarChart|RevenueTrendChart' frontend/src → 0
git count-objects -vH → size-pack: 274.61 MiB；git rev-list --objects --all | grep cboard.bak → 2 个大对象
```
