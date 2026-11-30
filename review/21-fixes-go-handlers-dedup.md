# Go handlers 样板去重实施报告（task-17）

- 仓库：`/Users/apple/v2`，只改 `internal/api/handlers/**`（未动 frontend/生产、未 commit、未部署）；保留前两轮工作区改动未回退。
- 约束：`GOFLAGS=-mod=readonly`，未引入新依赖，`go.mod`/`go.sum` 未变；涉及状态机/权限/金额/支付回调的 handler 一律未动。
- 验证：`go build ./...` 通过；`go vet ./...` 干净；**`go test -count=1 ./internal/...` 全绿（8 包 ok / 0 FAIL）**，含原有 handlers 测试（admin_security、订阅兼容、设备聚合等）与新增 10 个测试。

## 一、改动清单

| 文件 | 类型 | 内容 |
|---|---|---|
| `internal/api/handlers/handler_helpers.go` | 新增 116L | 8 个公共 helper：`parseIDParamValue`、`filterAllowedUpdates`、`currentUserDevices`、`loadNodeForConnectivityTest`、`nodeConnectivityStatus`、`saveNodeTestResult`、`userExistsBy`、`hashPasswordOrAbort` |
| `internal/api/handlers/handler_helpers_test.go` | 新增 358L | 10 个测试：7 个 helper 单测 + 3 个 handler 级行为等价测试 |
| `internal/api/handlers/node.go` | 改 | TestNode 复用节点测速 helper（-20/+5 行） |
| `internal/api/handlers/admin_nodes.go` | 改 | AdminTestNode 复用测速 helper；AdminUpdateNode 复用 id 解析+字段过滤 |
| `internal/api/handlers/admin_custom_nodes.go` | 改 | AdminUpdateCustomNode 复用 id 解析+字段过滤 |
| `internal/api/handlers/admin_packages.go` | 改 | AdminUpdatePackage 复用 id 解析+字段过滤 |
| `internal/api/handlers/admin_marketing.go` | 改 | AdminUpdateCoupon/Ticket/UserLevel/Announcement 4 处复用字段过滤（+id 解析） |
| `internal/api/handlers/admin_subscriptions.go` | 改 | AdminUpdateSubscription 复用 id 解析+字段过滤（保留 expire_time 解析/状态同步语义） |
| `internal/api/handlers/subscription.go` | 改 | GetSubscriptionDevices 复用设备查询 |
| `internal/api/handlers/user.go` | 改 | GetUserDevices 复用设备查询；ChangePassword 复用密码哈希 helper |
| `internal/api/handlers/auth.go` | 改 | Register 复用查重/密码哈希；ResetPassword 复用密码哈希 |
| `internal/api/handlers/admin_users.go` | 改 | AdminCreateUser 复用查重/密码哈希；AdminResetUserPassword 复用密码哈希 |

`git diff --stat`（10 个 handler 文件）：**+130 / −218（净 −88 行）**；重复块消除：字段过滤 8 处（每处 12–15 行循环 → 1 次 helper 调用）、id 解析 9 处（5→4 行/处）、节点测速 2 处、设备查询 2 处、注册查重+密码哈希 5 处；新增公共 116 行 + 测试 358 行。

调用点计数（`grep` 复核，不含定义）：`parseIDParamValue` 9、`filterAllowedUpdates` 8、`userExistsBy` 4、`hashPasswordOrAbort` 5、`currentUserDevices` 2、`loadNodeForConnectivityTest` 2、`nodeConnectivityStatus` 2、`saveNodeTestResult` 2。

## 二、逐项行为对照（抽前 grep 唯一性，抽后保留错误码/文案/语义）

### 1) 节点测试重复 helper（review#21）
- 原两处（`admin_nodes.go AdminTestNode`、`node.go TestNode`）逐字重复：解析 id → 加载节点 → 校验 config 非空 → 测速 → 计算 status →（管理员）回写。
- 抽取：`loadNodeForConnectivityTest`（id/不存在/无配置三种错误文案与原实现一致：`无效的节点ID`/`节点不存在`/`节点无配置信息`）、`nodeConnectivityStatus`、`saveNodeTestResult`。
- **行为保持不变**：`TestNode` 仍只在 `user.IsAdmin` 时回写（越权写面防护逻辑原样保留）；`AdminTestNode` 仍回写并写 `test_node` 审计、响应仍含 `address`；两者的响应字段集合未变。
- 测试：`TestLoadNodeForConnectivityTest`（成功/不存在 404/无配置 400/非法 id 400）、`TestSaveNodeTestResult`（在线/离线回写 status+latency+last_test）。

### 2) 用户「允许更新字段」白名单/map 重复（review#22/#23/#24）
- 原 8 处相同循环（admin_nodes / admin_custom_nodes / admin_packages / admin_marketing ×4 / admin_subscriptions）：`allowed` 白名单过滤 + JSON null 剔除 + `len==0` 分支。
- 抽取：`filterAllowedUpdates(req, allowed)`（非 nil map，null 与未白名单字段剔除）。
- **行为保持不变**：各 handler 保留自己的白名单字面量、`len(updates)==0` 的 400 与错误文案（`无有效更新字段` / `没有可更新的字段`）；admin_subscriptions 的 `expire_time` 仍走 `parseExpireTimeParam`（非法值 400、不静默跳过），状态/is_active 同步逻辑未动。
- 新增 `admin_nodes` `pinned_online → status=online` 等处理都保留在 helper 调用之后。
- 测试：`TestFilterAllowedUpdates`（白名单/未知字段/null/全过滤）；`TestAdminUpdatePackageAllowedFieldsBehaviour`（HTTP 级：合法字段更新、null/未知忽略、全无效 400+原文案、非法 id 400+原文案）；`TestAdminUpdateSubscriptionExpireTimeBehaviour`（合法时间落库+status 同步、非法时间 400、全无效 400+原文案）。

### 3) 注册/用户校验重复（review#26）
- 原重复：`Register` 与 `AdminCreateUser` 各自 `var count; Count(username/email)` 查重 + `utils.HashPassword` 错误处理；`ResetPassword`/`ChangePassword`/`AdminResetUserPassword` 各自重复 hash 错误处理。
- 抽取：`userExistsBy(db, field, value)`（仅受控列 username/email）与 `hashPasswordOrAbort(c, pwd)`（失败统一 500 `密码加密失败`）。
- **行为保持不变**：查重顺序与错误文案逐字保留（Register：用户名→邮箱，`用户名已存在`/`邮箱已被注册`；AdminCreateUser：邮箱→用户名，`邮箱已存在`/`用户名已存在`）；哈希失败响应与原实现一致。
- 测试：`TestUserExistsBy`；`TestHashPasswordOrAbort`（正常密码可校验；>72 字节触发 bcrypt 错误 → 500+`密码加密失败`，覆盖失败分支）。

### 4) 设备查询/聚合重复（review#30）
- 原两处相同（`GetSubscriptionDevices`、`GetUserDevices`）：按 user 取订阅 → 查询 `subscription_id=? AND is_active=1` 限制 100 台。
- 抽取：`currentUserDevices(userID) (devices, hasSubscription)`，只查询一次订阅（避免「先查订阅再让 helper 再查一次」的重复查询）。
- **行为保持不变**：无订阅仍返回空数组 `[]`；有订阅零设备仍返回 `null`（helper 保持 nil slice）；`LIMIT 100`、过滤条件、无排序均与原来一致。
- 测试：`TestCurrentUserDevices`（2 在用 + 1 停用 + 无订阅）；`TestUserDeviceEndpointsReturnSamePayload`（两个路由响应体逐字节相同）。

### 5) 其他低风险机械抽取（review 补充项，纯参数解析层）
- `parseIDParamValue(c, param, badMsg)`：覆盖 9 个 handler 的 `strconv.ParseUint(c.Param)` 样板（沿用原错误文案；`id==0` 额外校验的 handler 保留原判断，如 AdminUpdateCoupon）。
- 未做：`admin_*` CRUD 的 `First→Bind→Updates→审计` 整体泛型化（review#25 评估为「改动面广/中风险」），以及分页/排序抽取（分页已统一走 `utils.GetPagination`，再抽收益低）；这些不在「纯参数解析/分页/排序机械抽取」的收益区间内，且涉及 handler 权限/状态语义，按任务约束不动。

## 三、测试

新增 10 个测试（全部 PASS）：
`TestParseIDParamValue`、`TestFilterAllowedUpdates`、`TestCurrentUserDevices`、`TestLoadNodeForConnectivityTest`、`TestSaveNodeTestResult`、`TestUserExistsBy`、`TestHashPasswordOrAbort`、`TestAdminUpdatePackageAllowedFieldsBehaviour`、`TestAdminUpdateSubscriptionExpireTimeBehaviour`、`TestUserDeviceEndpointsReturnSamePayload`。

```
$ export GOCACHE=/Users/apple/v2/tmp/gocache GOFLAGS=-mod=readonly
$ go build ./...                      → BUILD_OK
$ go vet ./...                        → 无告警
$ go test -count=1 ./internal/...     → 全绿：
  ok internal/api/handlers   ok internal/api/middleware  ok internal/api/router
  ok internal/models         ok internal/services        ok internal/services/software_sync
  ok internal/utils          ok internal/worker
```

## 四、残余风险 / 回滚

- **残余风险**：
  1. 字段过滤 8 处中仅 packages/subscriptions 有 HTTP 级等价测试，其余 6 处依赖「helper 与原循环逐字等价 + 原 handler 既有测试」；已人工 diff 复核（白名单字面量、null 语义、错误文案均未改）。
  2. `filterAllowedUpdates` 的返回 map 一定非 nil；各调用点只用 `len()` 判断，无 nil/empty 语义差异。
  3. 设备接口改为「helper 内部查一次订阅」，不再在 handler 与 helper 各查一次；输出与 LIMIT 不变，少一次 DB 查询。
  4. 节点测速 helper 未改变 `services.TestNodeConnectivity` 的调用方式与超时；未对网络行为加测试（避免测试依赖外网）。
  5. 未触碰任何状态机/权限/金额/支付回调 handler；`auth.go` 只做了查重/哈希样板抽取，注册事务、验证码、邀请码逻辑未动。
- **回滚**：`git checkout -- internal/api/handlers/{node.go,admin_nodes.go,admin_custom_nodes.go,admin_packages.go,admin_marketing.go,admin_subscriptions.go,subscription.go,user.go,auth.go,admin_users.go}`，并删除新增的 `handler_helpers.go`/`handler_helpers_test.go` 即可（无 DB schema/配置变更，无迁移）。
- **未做项**：review#25 的 CRUD 泛型化、支付适配器/状态机类去重（高风险，按任务约束排除）；pages 分页/排序未再抽（`utils.GetPagination` 已收敛）。
