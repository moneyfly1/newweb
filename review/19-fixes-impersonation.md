# 19 管理员旁观 session 根治报告（task-15，per-tab sessionStorage 隔离）

- 执行：frontend-auditor（task-15），2026-11-30；只改 task-15 白名单 7 个文件（新增 utils/impersonation.ts）
- **未触碰**：main.ts、views/**（除两个 admin 页面）、AdminLayout、styles/**、api/**；**未部署、未 commit、无新依赖**
- 目标：管理员点「以用户身份查看」后**不再覆盖同源 localStorage 的用户 token**；其它管理员标签页/重启浏览器不受污染；返回后台可完整恢复；普通登录/注册/退出/管理员登录流程完全不变。

## 验证（最终一次，全量工作区）

```
export PATH="/opt/homebrew/bin:$PATH"; cd frontend
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 9.22s（无警告）
入口 index-*.js 222.53KB / gzip 64.92KB（+3.6KB：新增 impersonation 模块与判断，可接受）
```

## 实现（按 task-15 的 7 项）

1. **`utils/impersonation.ts`（新增，唯一会话存储实现）**
   - sessionStorage key `impersonation_session`：`{ token, refresh_token, user_info, admin_snapshot:{token,refresh_token,user_info}, saved_at }`（per-tab）。
   - `getImpersonation / isImpersonating / startImpersonation / clearImpersonation / updateImpersonationTokens / updateImpersonationUserInfo`。
   - 有效身份读取：`getEffectiveToken / getEffectiveRefreshToken / getEffectiveUserInfo`（优先级 = 旁观会话 > localStorage）。
   - 管理员快照：`buildAdminSnapshotFromCurrentTab()`（取 localStorage 当前管理员会话；兼容旧版 `admin_session/admin_token`）、`exitImpersonationToAdmin()`（恢复快照到 localStorage、清本标签页会话）、`hasLegacyAdminKeys / exitLegacyImpersonationToAdmin / cleanupLegacyAdminKeys`（部署升级兼容老标签页）。
2. **`utils/request.ts`**：请求头 token → `getEffectiveToken()`（旁观优先）；CSRF 获取同样用有效 token；401 刷新用 `getEffectiveRefreshToken()`，**旁观态跳过 claimFreshToken（不认领管理员标签页的 localStorage token）**；刷新成功旁观态只回写 sessionStorage（不写 localStorage）；刷新失败→`exitImpersonationToAdmin()` 有快照则整页回 `/admin`，无快照才登出到登录页。普通用户/管理员的跨标签页 refresh 竞态逻辑保持不变。
3. **`stores/user.ts`**：`token/refreshTokenVal/userInfo` 初始化改用 effective 读取；新增 `syncImpersonation()`（同标签页切身份后同步 store）；`fetchUser()` 在旁观态只更新 sessionStorage、不写 localStorage.user_info；`logout()` 在旁观态只清本标签页会话（不登出管理员、不动管理员 localStorage、不调用用户 logout 接口），普通登出逻辑不变（清 localStorage + 调 /auth/logout）；`login/loginWithTelegram` 成功时清除旁观会话。
4. **`router/index.ts`**：删除旧的「localStorage admin_token 对齐 user_info」逻辑；改为 `isImpersonating()` 判断——旁观标签访问任何 `/admin` 路由重定向 `/`；user_info 缺失时用当前有效 token 拉取；会话失效（401）时旁观态优先回管理后台。
5. **`views/admin/users/Index.vue` + `views/admin/subscriptions/Index.vue`**：`handleLoginAs` 改为：`buildAdminSnapshotFromCurrentTab()` → `startImpersonation({用户 token/refresh/user_info, admin_snapshot})` → `cleanupLegacyAdminKeys()` → `clearRequestSessionCache()`（清掉本标签页缓存的后台数据，防串数据）→ `userStore.syncImpersonation()` → `router.push('/')`。**不再写 localStorage 的 token/refresh_token/user_info，也不再 window.open 新标签页。**
6. **`layouts/UserLayout.vue`**：`isAdminViewing = isImpersonating() || hasLegacyAdminKeys()`；`returnToAdmin` → 有旁观会话则 `exitImpersonationToAdmin()` 后整页跳 `/admin`（localStorage 管理员会话本就没被覆盖），无快照提示「管理员会话已失效」并跳 `/admin/login`；旧版遗留键走 `exitLegacyImpersonationToAdmin`；`handleLogout` 在旁观态改为返回后台。
7. **普通登录流程零改动**：login/register/telegram/管理员登录仍写 localStorage 三件套；`main.ts` 启动未动；store 初始化在无旁观会话时等价于原逻辑。

## 行为矩阵（回归依据）

| 场景 | 改动前 | 改动后 |
|---|---|---|
| 普通用户登录/浏览 | localStorage token+user_info，无旁观键 | **不变**（effective 读取回退 localStorage；sessionStorage 无会话） |
| 管理员登录后台 | localStorage 管理员三件套 | **不变** |
| 管理员点「以用户身份查看」（当前标签页） | 覆盖 localStorage：token=用户、user_info 可能串、保存 admin_token | 只写 sessionStorage；localStorage 管理员会话原样保留；当前标签页跳 `/` 进入用户视图；显示「返回后台」横幅；API 全部用用户 token |
| 管理员**其它**标签页 | 刷新后变成被观察用户（污染） | **不受影响**：localStorage 未被改，刷新/导航仍为管理员；其 refresh 竞态逻辑照旧 |
| 旁观标签刷新/站内导航 | 依赖 localStorage 被覆盖后的状态 | sessionStorage 保留 → 仍是被观察用户；后台路由被守卫重定向 `/` |
| 旁观标签 API 401 自动续期 | 可能用管理员/用户的 refresh token 混续 | 只用旁观会话的 refresh_token，新 token 写回 sessionStorage；失败回管理后台 |
| 旁观标签「退出登录」 | 可能不清登录态或误删管理员快照 | 结束旁观 → 返回后台（管理员会话不受影响） |
| 点击横幅「返回管理后台」 | 用 localStorage/admin_token 拼装恢复 | 清 sessionStorage → 整页 `/admin`（localStorage 管理员会话完整） |
| 重启浏览器 | 若 localStorage 被覆盖 → 变成用户 | sessionStorage 清空 → 回到 localStorage 的管理员会话（预期） |
| 部署升级前遗留的老标签页（旧代码已覆盖 localStorage 且留 admin_token/admin_session） | — | 兼容：横幅仍显示，走 `exitLegacyImpersonationToAdmin()` 恢复管理员 token；返回后清理旧键 |
| 隐私模式/禁用 sessionStorage | 直接写 localStorage（污染） | `startImpersonation` 失败 → 提示「当前浏览器不支持标签页级会话」并中止，**不降级写 localStorage** |

## 关键行为对照（安全相关）

- **不再有跨标签页 token 覆盖**：新代码全仓（本任务 7 个文件）已无 `localStorage.setItem('token'|'refresh_token'|'user_info'|'admin_token'|'admin_session')` 的旁观写入（grep 确认）；`admin/users`、`admin/subscriptions` 的 handleLoginAs 已无旧键写入。
- **不会用管理员 token 打用户接口 / 用用户 token 打后台接口**：请求 token 由 effective 决定；旁观标签进不了 `/admin`（守卫），管理员标签是 localStorage 管理员会话。
- **返回后台恢复完整**：快照含 access+refresh+user_info，恢复后整页重载由 localStorage 重新初始化，避免内存 store 半新半旧。

## 残余风险（可接受/需后续注意）

1. 旁观结束/退出时**不调用后端登出**（旁观用户的 access/refresh token 服务端仍有效直到过期）；如需立即吊销可后续补一次 `POST /auth/logout`（用旁观 token）。旧实现同样未处理。
2. localStorage 中的管理员 token 仍是 XSS 可窃取目标（既有风险，本任务未改变存储位置）。
3. 兼容层只「识别并恢复」旧版 `admin_token/admin_session`，不做数据迁移；旧标签页返回后台后旧键被清理，后续不再产生。
4. sessionStorage 在浏览器「恢复上次会话」时可能随标签页恢复 → 该标签页仍是旁观态；符合 per-tab 语义，若产品希望恢复后回后台需另做标记。
5. 旁观标签无法进后台（设计取舍）：需要看后台时先点横幅返回。
6. 若管理员在**旁观标签**里手动打开 `/login` 登录另一个号：store.login 会清旁观会话并以新账号登录，原管理员快照丢失（需回后台重新登录）——符合「主动登录即离开旁观」的语义。

## 回滚

- 修改文件：`utils/impersonation.ts`（新增，删除即可）、`utils/request.ts`、`stores/user.ts`、`router/index.ts`、`layouts/UserLayout.vue`、`views/admin/users/Index.vue`、`views/admin/subscriptions/Index.vue`
- `git checkout -- <上述已跟踪文件>` + 删除新增文件即回到 task-12 结束状态；前三轮改动不受影响。
- 未 commit，等待 lead 统一部署；部署后建议人工回归矩阵中的 6 条核心路径（普通登录、管理员登录、旁观、旁观刷新、其它管理员标签刷新、返回后台/重启浏览器）。
