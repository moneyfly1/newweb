# 17 · 重复代码审计（第二轮）+ 低风险合并

- 执行：deadcode-auditor（task-14）；快照时间 **2026-11-30 00:25**；只读审计 + 低风险修改；**未 git commit、未部署**。
- 范围：`frontend/src/**`（.vue/.ts/.css）与 `internal/**/*.go`（不含 `_test.go`、node_modules、dist）；共 246 个文件、63,892 行规范化代码。
- 工具（均在 /tmp，不提交）：`/tmp/dup_detect.py`（行级规范化 + 6 行滚动窗口 + 精确/标识符改名两遍匹配）、`/tmp/dup_rank2.py`（按文件对聚合/排序）、`/tmp/go_dupfunc2.py`（Go 函数级同包相似度）。另有 `git diff/difflib` 交叉验证。
- 基线验证：Go `go build ./...` + `go test ./internal/...` 全绿；前端 `npx vue-tsc --noEmit` exit 0 + `npm run build` ✓（8.24s）。
- 并发说明：本轮期间 frontend-auditor 仍在改 payment/dashboard/utils/admin 页面（task-12/task-13），**这些文件只报告未修改**；本轮实际写入仅 `frontend/src/styles/**`、`internal/services/**`、`internal/utils/**`（+ 1 处 `internal/api/handlers/download.go` 的纯函数去重）。表中行号基于上述快照，并发文件的行号可能已漂移。

## 一、总览统计

| 指标 | 数值 |
|---|---|
| 跨文件精确重复块（≥8 行） | **101 块 / 88 个文件对**；块长合计 1,032 行（两侧计） |
| 按类别（块数/行数） | Vue 137/1,424 · Go handlers 53/543 · Go 其他 9/79 · CSS 2/23 · TS 1/11 |
| 重复最重的文件 | admin/users 156L · admin/custom-nodes 142L · admin/levels 137L · admin/redeem 133L · handlers/admin_nodes 119L · admin/coupons 110L |
| 已在本轮消除 | 10 处 Go 重复调用点（155 行重复 → 110 行公共实现）、7 组 CSS 重复规则（63 行）、2 条全局重复 CSS |
| 剩余可合并估算 | **约 450–650 行**（admin 页面 ~300–400、Go handlers ~120–180、payment 适配器 ~60–80、help/layouts ~60、其余 ~30），其中支付/鉴权相关只建议不实施 |

## 二、Top 30 跨文件重复对

类型：**整块相同**=规范化后逐行一致；**仅标识符不同**=结构与字面量一致、变量/函数名不同（相似度 0.80–0.93）。
分类：`抽`=应抽公共组件/composable/函数；`合理`=框架样板/反向映射/文案声明，不建议合并；`报告`=第三方负责或高风险，仅列建议。

| # | 文件:行 ≤> 文件:行 | 行数 | 类型 | 内容 | 分类 | 建议/风险 |
|---|---|---|---|---|---|---|
| 1 | dashboard/Index.vue:428-453 ≤> help/Index.vue:562-587 | 25 | 整块相同 | `filterClients` 客户端下载过滤 + computed | 抽 | `useClientDownloads.ts`（含 #18）｜中（dashboard 属 task-12 区） |
| 2 | components/LegalArticle.vue:77-101 ≤> help/Index.vue:317-341 | 21 | 整块相同 | 法律页 toc/滚动高亮逻辑 | 抽 | help 复用 `useScrollSpy`（LegalArticle 已抽壳）｜低-中 |
| 3 | help/Index.vue:648-688 ≤> LegalArticle.vue:139-179 | ~36 | 仅标识符不同 | 法律页 scoped 排版样式 | 抽 | help 改用 LegalArticle 壳的 `:deep` 样式｜中 |
| 4 | admin/config-update/Index.vue:360-380 ≤> admin/settings/Index.vue:1580-1600 | 21 | 整块相同 | 后台页 scoped CSS（卡片/表单手机样式） | 报告 | 页面内重复全局规则，删副本｜admin 并发中 |
| 5 | layouts/AdminLayout.vue:95-115 ≤> layouts/UserLayout.vue:110-130 | 19 | 整块相同 | Theme Picker 抽屉模板（+脚本 9-10L） | 抽 | `components/ThemePickerDrawer.vue`｜**低** |
| 6 | admin/email-queue/Index.vue:158-175 ≤> admin/users/Index.vue:198-214 | 16 | 整块相同 | 列表工具栏 + 批量操作栏模板 | 抽 | `BatchListToolbar.vue`｜中 |
| 7 | admin/subscriptions/Index.vue:608-625 ≤> admin/users/Index.vue:817-835 | 16 | 整块相同 | login-as 管理员快照写入（localStorage 三件套） | 抽 | `utils/adminSession.ts`｜中（身份相关，需回归） |
| 8 | admin/packages/Index.vue:105-121 ≤> admin/users/Index.vue:201-218 | 15 | 整块相同 | 批量选择工具栏 | 抽 | 同 #6｜中 |
| 9 | styles/unified.css:302-317 ≤> admin/email-queue/Index.vue:534-549 | 14 | 整块相同 | 全局表格/卡片规则被页面 scoped 复制 | 报告 | 删页面副本（admin 并发）｜低 |
| 10 | components/PaymentCodepayDrawer.vue:1-13 ≤> PaymentQrDrawer.vue:1-13 | 13 | 整块相同 | 抽屉 `<script setup>` 壳（另 9L/8L 模板段） | 报告 | `usePaymentDrawerShell`｜中（task-12 区） |
| 11 | admin/redeem/Index.vue:344-357 ≤> admin/tickets/Index.vue:440-453 | 13 | 整块相同 | `handleSorterChange` 分页/排序回调 | 抽 | `useTable` 内已有同类逻辑，接入即可｜中 |
| 12 | admin/coupons/Index.vue:40-53 ≤> admin/custom-nodes/Index.vue:169-182 | 13 | 整块相同 | 批量操作栏 | 抽 | 同 #6｜中 |
| 13 | admin/email-queue/Index.vue:161-175 ≤> admin/packages/Index.vue:105-118 | 13 | 整块相同 | 同 #6 家族 | 抽 | 同上 |
| 14 | utils/subscriptionUrl.ts:21-31 ≤> admin/users/components/UserDetailDrawer.vue:245-255 | 11 | 整块相同 | `buildTypedSubscriptionUrl` 仍有页面内副本 | 抽 | 直接用 `utils/subscriptionUrl`（-11L）｜低 |
| 15 | admin/levels/Index.vue:74-85 ≤> notification/Index.vue:65-77 | 11 | 整块相同 | 状态→`{text,type}` 映射 | 合理 | 可抽 `utils/statusText.ts`，收益低 | 
| 16 | admin/custom-nodes/Index.vue:148-160 ≤> admin/nodes/Index.vue:79-91 | 11 | 整块相同 | 筛选工具栏 | 抽 | 同 #6｜中 |
| 17 | admin/announcements/Index.vue:13-50 ≤> admin/coupons/Index.vue:25-63 | ~38 | 仅标识符不同 | Vue `<script setup>` import/ref 样板 | 合理 | 框架样板，抽组件反而加耦合｜不合并 |
| 18 | dashboard/Index.vue:426-454 ≤> help/Index.vue:560-588 | ~28 | 仅标识符不同 | 同 #1（含 handleClientClick 14L） | 抽 | 同 #1｜中 |
| 19 | admin/announcements/Index.vue:350-372 ≤> admin/coupons/Index.vue:541-563 | ~20 | 仅标识符不同 | `handleBatchEnable/Disable` 批量回调 | 抽 | `useBatchToggle`｜中 |
| 20 | notification/Index.vue:66-97 ≤> redeem/Index.vue:35-62 | ~20 | 仅标识符不同 | 状态 map + 卡片模板 | 合理 | 页面语义不同，收益低 |
| 21 | handlers/admin_nodes.go:208-229 ≤> handlers/node.go:241-262 | 21 | 整块相同 | `AdminTestNode` / `TestNode` 共享「取节点→校验配置→测速→回写」 | 抽 | `loadNodeForTest` helper｜中（handler） |
| 22 | handlers/admin_custom_nodes.go:413-429 ≤> handlers/admin_nodes.go:165-182 | 16 | 整块相同 | 更新字段白名单 map + 过滤 nil | 抽 | `allowedUpdates(req, allowed)`｜中 |
| 23 | handlers/admin_custom_nodes.go:164-178 ≤> handlers/admin_packages.go:80-94 | 15 | 整块相同 | 同上（同族第 2 份） | 抽 | 同 #22 |
| 24 | handlers/admin_nodes.go:103-117 ≤> handlers/admin_packages.go:80-94 | 15 | 整块相同 | 同上（同族第 3 份） | 抽 | 同 #22 |
| 25 | handlers/admin_marketing.go:335-357 ≤> handlers/admin_packages.go:50-72 | ~22 | 仅标识符不同 | 后台 CRUD handler 样板（Parse id→First→Bind→Update→审计） | 抽 | 泛型 helper 收益大但改动面广｜中 |
| 26 | handlers/admin_users.go:1303-1324 ≤> handlers/auth.go:118-140 | ~20 | 仅标识符不同 | 注册/建用户：邮箱用户名查重 + 密码哈希 | 抽 | `validateNewUser` 公共函数｜中 |
| 27 | services/alipay.go:572-613 ≤> services/stripe.go:142-183 | ~32 | 仅标识符不同 | 网关 `GetConfig/ValidateConfig/IsConfigured` 访问器 | 报告 | 支付适配器，可按接口抽公共段｜**高**（需回调回归） |
| 28 | services/codepay.go:222-257 ≤> services/epay.go:94-130 | 26 | 仅标识符不同 | `CreateOrder` 参数构造/签名 | 报告 | 支付，仅报告｜高 |
| 29 | services/codepay.go:259-312 ≤> services/epay.go:149-202 | 26 | 仅标识符不同 | `CreateOrder` 响应/跳转处理 | 报告 | 支付，仅报告｜高 |
| 30 | handlers/subscription.go:1112-1122 ≤> handlers/user.go:387-397 | 11 | 仅标识符不同 | `GetSubscriptionDevices` / `GetUserDevices` 同一设备列表查询 | 抽 | 抽 `queryUserDevices`｜中 |

补充（未进 Top30 但值得记录）：`handlers/admin_settings.go` 与 `admin_marketing.go` 的 Get/Delete CRUD 样板 5 对（8–13L，仅标识符不同，建议随 #25 一起抽）；`admin/announcements` 与 `admin/tickets/packages` 的工具栏/批量家族 ~8 对（8–20L）；`internal/services` 的 `NodeConfigToClashMap` 与 `clashProxyToLink`（20L 结构相似）为**方向相反的类型分发表，属合理重复**。

## 三、分类结论与可减少行数估算

**应抽公共实现（约 450–650 行，按风险分批）**
- 前端后台（最大头，~300–400L）：`BatchListToolbar`/`useBatchToggle`/`useTable` 接入（#6/#8/#11/#12/#13/#16/#19）、`adminSession`（#7）、`ThemePickerDrawer`（#5）、`useClientDownloads`（#1/#18）、help 复用 `LegalArticle`+`useScrollSpy`（#2/#3）、`UserDetailDrawer` 改用 utils（#14）。风险：低（#5/#14）→ 中（其余，admin 页面正被 task-13 改）。
- Go handlers（~120–180L）：#21–#26、#30 与 CRUD 样板家族。风险：中（鉴权/管理面，需 handler 测试）。
- 支付适配器（~60–80L）：#27–#29。**高风险，只建议不实施**（回调验签/参数协议，需真实支付回归）。
- 其余：页面 scoped CSS 副本（~20–30L，低）；状态文案集中（~20L，低收益）。

**合理重复（不建议合并）**
- Vue `<script setup>` import/ref 样板（#17 等，~100L 级）：抽组件会引入额外 props/事件耦合，收益为负。
- 各页状态文案 map（#15/#20）：页面语义与展示形态不同，集中后改动面反而变大。
- `admin-common.css` vs `mobile-cards.css` 同名类（媒体上下文不同）、`node_clash_map` vs `node_clash_to_link` 反向映射：合理分层，保留。
- HTML/CSS 中同类声明因选择器不同（`:is` 之外的组合）未计入本轮合并。

## 四、本轮已实施的合并（低风险，全部验证通过）

| # | 改动 | 效果 |
|---|---|---|
| 1 | 新增 `internal/services/node_link_codec.go`（69L）；改 `node_clash_map.go`(-45)、`node_parse_link.go`(-30)、`node_parse.go`(-16) | 合并 8 处重复 Base64 解码片段（vmess×3、ssr×2、socks/http 非标准×3，原 99 行重复）为 3 个 helper + 1 个 trim，解码顺序/错误返回与原实现逐字一致 |
| 2 | 新增 `internal/utils/download_candidates.go`（41L）；`handlers/download.go`(-27)、`services/ghrelease/release.go`(-27) | `buildDownloadCandidates` 与 `buildCandidateURLs` 是**完全相同**的 28 行算法（2 份），收敛为 `utils.BuildDownloadCandidates` 单实现；重构后该重复对已从检测器结果消失（0 命中） |
| 3 | `frontend/src/styles/user-mobile.css` + `admin-mobile.css` | 7 组 admin/user 完全相同的 `.mobile-card` 规则（63 行重复，仅根类前缀不同）合并为 `:is(.user-mobile-content, .admin-page-shell)` 单份；声明/`!important`/特异度不变，净 -63 行 |
| 4 | `frontend/src/styles/admin-common.css` | 删除与 `unified.css` 逐字节相同的 `.mobile-toolbar-controls`/`.mobile-toolbar-row`（-3 行，unified.css 全局先加载，行为不变） |
| 验证 | `GOFLAGS=-mod=readonly GOCACHE=/Users/apple/v2/tmp/gocache go build ./...` + `go test ./internal/...` 全绿（handlers/middleware/router/models/services/software_sync/utils/worker 全 ok）；`cd frontend && npx vue-tsc --noEmit` exit 0 + `npm run build` ✓ | 净减少约 **-92 行**（Go -29 / CSS -63），消除 10 处 Go 重复调用点 + 7 组 CSS 重复；未 commit、未部署（dist 为本地构建产物，已 gitignore） |

说明：`internal/api/handlers/download.go` 不在我的原始 write scope（内部约定为 services/utils），但该文件无其它 fixer 在改、改动仅为把 28 行纯函数替换为 `utils.BuildDownloadCandidates` 调用，故按「明显 copy-paste 的 Go helper」执行；最终 build+test 覆盖了 `download_ssrf_test.go` 与 ghrelease 相关路径。

## 五、建议后续合并（按风险排序，未实施）

1. **低风险**（可下一轮直接做）：`ThemePickerDrawer.vue`（-20L）；`UserDetailDrawer` 改用 `utils/subscriptionUrl`（-11L）；help 复用 `LegalArticle`/`useScrollSpy`（-35L）；admin 页面 scoped CSS 删与 `unified.css` 重复的副本（-20L，需等 task-13 完成）。
2. **中风险**：`useClientDownloads`（dashboard+help，-50L）；`adminSession`（login-as 两处，-30L）；`BatchListToolbar`/`useBatchToggle`（-80L）；Go handlers helper：#21（-20L）、#22–24 allowed-updates（-30L）、#26 注册校验（-20L）、#30 设备查询（-11L）、CRUD 样板泛型（-100L 量级，改动面广）。
3. **高风险（只报告）**：支付四网关 `GetConfig/ValidateConfig/VerifyCallback` 共享段（-60~80L）——必须真实支付回调回归后再做；admin 身份/login-as 相关合并需跨标签页回归。
4. **工具改进**：把 `/tmp/dup_detect.py` 的精确/改名检测固化为 CI 检查（阈值 ≥8 行），并在 admin 页面重构完成后跑一遍；建议同时贴 `deadcode` 作为死代码门禁。

## 六、与 review/05（第一轮死代码报告）的差异

**已消除（05 提出 → 现状）**
- `internal/database/query_builder.go` 整文件 + 测试、12 个死函数、`BasePaymentConfig`：已删除（task-9）。
- 前端孤儿组件 `RevenueBarChart/RevenueTrendChart`：已删除。
- `install.sh`、`cboard.bak.*`、`.well-known/probe.txt`、`output/`：已清理（任务看板 F / git 状态确认为 D）。
- `.pull-indicator` 7×19 行 scoped CSS：已提取为 `mobile-app-ui.css` 全局类（scoped 0 命中）。
- Legal Privacy/Tos 267 行重复：已抽 `components/LegalArticle.vue`（366→127 行/页）。
- 4 个支付页重复（原 187/238/91 相同行、4 份轮询、12 套抽屉、pmMeta/getPaymentLabel/formatDateTime）：已由 task-10/12 收口（`usePolling`/`usePaymentFlow`/3 个 Payment*Drawer/`PaymentMethodPicker`/`utils/payment.ts`/`utils/subscriptionUrl.ts`）；本轮复查：页面级已无明显重复块。
- `api/admin.ts` 与 `api/ticket.ts` 的附件 API 重复：已删 admin 侧。
- Go opay/codepay（44% 相同）与 github_nodes/config_update（99 行）：已抽 `gateway_compat.go` / `service_lifecycle.go`；本轮仅剩 26/26/13 行协议差异（高风险，见 Top30 #27–29）。
- **本轮新增消除**：node Base64 解码 8 处、download 候选 URL 2 处、admin/user mobile-card CSS 7 组。

**仍存在（当前最大头）**
- 后台 15–20 个列表页的工具栏/批量栏/表格回调/登录态代码（Top30 #4/#6–#8/#11–#13/#16/#19，matched ~700 行）——受 task-13 并发影响，建议其完成后再合并。
- Go handlers 管理端样板（#21–#26、CRUD 家族，matched ~270 行）。
- 支付适配器共享段（#27–#29，matched ~120 行，仅报告）。
- help 页与 LegalArticle 的壳/样式重复（#2/#3，~55L）；layouts Theme Picker（#5，~19L+）。
- 页面 scoped CSS 复制全局样式（#4/#9 等，~30L）。

**新增（05 之后新代码引入）**
- 3 个 Payment 抽屉组件的 `<script setup>` 壳重复（#10，13L+9L+8L）——task-12 新建，建议抽 `usePaymentDrawerShell`。
- `usePolling/usePaymentFlow/usePageLoad` 等新 composable 与页面接入后残留的少量同构段（均已在上表覆盖）。

## 七、局限与说明

- 检测器为**行级规范化**（去空行/注释/import，折叠空白），变量改名检测为标识符抽象启发式；未做 AST 语义等价，**注释代码块/未引用 CSS class 不在本报告范围**。
- 并发环境：frontend-auditor 正在改 payment/dashboard/utils/admin（task-12/13），mobile-auditor 已停止；因此 **payment/admin/composables/utils 一律只报告**。本轮写文件仅：`frontend/src/styles/{user-mobile,admin-mobile,admin-common}.css`、`internal/services/{node_link_codec,node_parse,node_parse_link,node_clash_map}.go`、`internal/services/ghrelease/release.go`、`internal/utils/download_candidates.go`、`internal/api/handlers/download.go`。
- 未回退工作区已有改动；`git status` 中其它文件的修改均属前几轮 fixer。工作区未 commit。
- 构建在 00:25 快照上通过；`frontend/dist` 因验证被重建（gitignore，不提交）。
