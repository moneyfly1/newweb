# 第七轮修复上线记录（2026-11-30 00:55）

## 一、本轮已上线

### 前端：最后的手写分页迁移（task-21）
- `admin/invites`：两张 page-count 列表各建 `useTable` 实例，page-count→item-count（后端有 total，页数等价）；搜索/统计/批量/启用禁用/手机卡片行为不变
- `admin/redeem`：迁 `useTable`；批量生成后回第 1 页；删除末页空页自动回退一页
- `admin/mystery-box`：评估为「奖池→奖品嵌套、无分页参数」→ 不适用，保留现状（报告说明）
- 全站复查：已迁 useTable **13 个页面**；剩余 logs（7 个 Tab 各一套，下批首选）、subscriptions（行内编辑复杂、单独立项）、settings 备份（客户端切片）、knowledge/promotions（客户端分页）等已列清单与原因

### 后端：admin 样板去重 + 请求体/响应健壮性（task-22 + Lead 接线）
- `bindJSONOrBadRequest` 替换 **40 处** ShouldBindJSON 失败处理（文案逐字保留）
- `parseIDParamValue` 扩展到 **38 处** admin id 解析；4 个文件清理无用 strconv import
- 新增 **`JSONBodyLimit` 中间件（默认 8MiB）**：仅 JSON/form，multipart 上传跳过，GET/HEAD/OPTIONS 跳过；超限 413 `{code:41300,message:"请求体过大"}`（chunked 超限报 400，不静默截断）；已在 router 接线
- 支付网关 `io.ReadAll` 全部改为 `readPaymentResponseLimited`（默认 2MiB，超限报错不截断）——Lead 接线 4 处（stripe/epay/codepay 建单+退款），清理无用 io import
- 新增测试 10+ 个（middleware 6 / handlers 2 / services 2），全 PASS

### 基础设施（Lead）
- nginx **安全响应头**在 HTML/静态资源/直连域名全部生效：HSTS、X-Content-Type-Options、Referrer-Policy、X-Frame-Options、Permissions-Policy（CF 已 purge 后 HTML 可见）
- 任务看板重写为「当前状态」视图，历史轮次归档到 `review/1x-deploy-*`

## 二、验证（00:56）
- Go：build OK、vet 干净、`go test ./internal/...` 全绿（8 包 0 FAIL）
- 前端：`vue-tsc` 0 error、`npm run build` 通过
- 生产：服务 active、0 error；首页/API/订阅 200；登录 POST 401（正常）
- **请求体上限端到端验证：9MiB JSON → 413** ✅
- 安全头经 CF 生效；CF 缓存 HIT；首页热连接 TTFB 0.30s

## 三、回滚点
- 后端 `cboard.bak-round7-*`；前端 `dist.bak-round7-*.tar.gz`；nginx `*.bak-*`
- 本轮新增：`middleware/bodylimit*.go`、`handlers/handler_helpers*.go`、`payment_shared.go` 追加段、路由 +3 行

## 四、剩余
1. logs 页 7 个 Tab 迁 useTable；coupons 死代码 `handlePageChange` 清理
2. subscriptions 页 useTable（中高风险，建议单独立项）
3. review/17 剩余 admin 页面级重复（~700 行）里中低风险项
4. 全站回归抽查（手机端关键页 + 支付分流 + 管理端列表）
5. **待用户**：产品决策 3 项、commit/push、`.git` 瘦身
