# 第四轮修复上线记录（2026-11-30 00:38）

## 一、本轮已上线

### 跨标签页管理员旁观 session 根治（task-15）
- 新增 `utils/impersonation.ts`：旁观会话只写 **sessionStorage（per-tab）**，含管理员快照
- 请求 token 优先级 impersonation > localStorage；401 刷新用旁观 refresh_token，失败自动回后台
- 普通登录/注册/Telegram/管理员登录流程**零改动**；旁观标签访问 /admin 重定向回用户端
- 效果：管理员「以用户身份查看」不再覆盖 localStorage，**其他管理员标签页刷新不会被串成用户**

### 后台 UI 组件化与去重（task-16）
- 新增 `views/admin/components/ListPagination.vue`（drop-in 替换 naive n-pagination），替换 **26 处 / 17 文件**
- `.list-pagination` 样式下沉全局，删除 4 页 scoped 重复 + 10 处重复 inline style
- 顺手修复 **admin/tickets 手机端没有分页入口**（只能看第一页）的 bug
- UserDetailDrawer 删本地 16 行重复订阅 URL 实现，改用 `utils/subscriptionUrl.ts`

### Go handlers 样板去重（task-17）
- 新增公共 helper：节点测试、字段白名单过滤、注册校验/密码哈希、设备查询、ID 参数解析
- 消除 22 处重复样板（10 文件 +130/−218，净 −88 行）+ 10 个新增测试
- 保留错误文案/权限/状态机语义；`go test ./internal/...` 全绿

### Lead 自查并修复的 2 个真实 bug
1. **订阅缓存 key 未区分客户端类别**（review/01 P3）：V2RayN 会额外剔除 socks 节点，而缓存 key 只含 subType → 同 token 下 V2RayN 与 Hiddify 等可能互相拿到对方裁剪结果。已加入 `clientClass`（v2rayn/shadowrocket/generic），并新增缓存 key 回归测试。
2. **「先验证再注册」必失败**（review/01 P2）：`VerifyCode` 会把验证码置 used，而 `Register` 要求 used=0。已改为 VerifyCode 只校验不消费（注册时消费），防爆破仍由 RateLimit/失败锁定保证。

## 二、验证（00:38）
- Go：build OK、vet 干净、`go test ./internal/...` 全绿（含新增缓存 key 测试）
- 前端：`vue-tsc` 0 error、`npm run build` 通过
- 生产：服务 active、0 error、0 5xx；首页/深链/API/订阅/登录 POST 全部正常；CF purge 成功
- 边缘缓存 HIT：`/`、`/login`、`/admin/login`；**首页热连接 TTFB 0.30s**，API 热连接 0.29s
- 订阅缓存 key 修复验证：Shadowrocket 与 V2RayN 各自 146 行/142 anytls（该用户为纯专线，无 socks 差异，符合预期）；公共节点用户将不再串味

## 三、回滚点
- 后端：`cboard.bak-round4-*`（round1-3 保留）
- 前端：`frontend/dist.bak-round4-*.tar.gz`
- 本轮新增代码集中：`utils/impersonation.ts`、`components/ListPagination.vue`、handlers helpers、subscription.go/auth.go 两处小改

## 四、下一轮（继续）
1. help 页与 LegalArticle 抽 `useScrollSpy`（约 -60 行）；ThemePickerDrawer 抽公共组件（layouts UserLayout/AdminLayout 各一份）
2. 6 个手写分页后台页迁 `useTable`（先 custom-nodes 低风险）
3. 剩余 P3：盲盒次数并发绕过、PlayOrder 余额流水事务、isQrCodeUrl 启发式、admin/subscriptions 迁 usePageLoad
4. 产品决策（需用户）：UA 伪装浏览器绕过设备限制、订阅折现套利、退款口径
5. 工程项（需用户确认）：`.git` 瘦身 274MB、commit/push
