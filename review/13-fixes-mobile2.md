# 13 · 手机端/身份剩余修复（task-11）

- 依据：task-11（admin/subscriptions login-as、admin/settings 容器类名、pull-indicator CSS 7 份去重、复核 08 修复）。
- 约束：只改白名单文件；未部署、未 git commit；工作区已有其它 fixer 改动（本报告只描述本轮改动，`git diff` 里同文件的其它 hunk 属前几轮批次）。
- 本轮净效果：**+104 / -147 行（净 -43）**——删除 7×21=147 行重复 CSS，新增全局指示器 35 行 + subscriptions/settings 身份与容器修复 69 行。

## 一、修改文件清单

| 文件 | 本轮改动 |
|---|---|
| `frontend/src/views/admin/subscriptions/Index.vue` | ① login-as 身份写入修复（与 admin/users 对齐）；② 首屏 onMounted+onActivated 双拉修复 |
| `frontend/src/views/admin/settings/Index.vue` | 根容器挂 `.admin-page-shell`（保留 `.settings-page`）；补手机吸顶标题；手机卡片内容区 padding 归零覆盖；手机 `min-height:700px` 归零 |
| `frontend/src/styles/mobile-app-ui.css` | 新增第 14 节：全站 `.pull-indicator` + `.fade-*` 过渡（35 行） |
| `views/order/Index.vue`、`views/notification/Index.vue`、`views/dashboard/Index.vue`、`views/admin/Dashboard.vue`、`views/admin/coupons/Index.vue`、`views/admin/packages/Index.vue`、`views/ticket/Index.vue` | 各删除 21 行重复的 `.pull-indicator` + fade 过渡（仅删该块，不动其它样式） |

## 二、逐项说明

### 1) admin/subscriptions login-as 修复（完成）

**问题（原 594-610 行）**：`admin_session` 的 `user` 取自 `localStorage['user']`——全仓无人写这个键，store 只认 `user_info`，于是
① 管理员快照里 user 永远为空；② 被观察标签页只换 `token`、`user_info` 仍是管理员 → `isAdmin` 仍为 true；
③ `refresh_token` 没换 → 被观察页续期可能续成管理员会话。

**修复**（与 `admin/users/Index.vue:813-858` 完全同款）：
```ts
const { access_token, refresh_token, user } = res.data
const currentUserInfo = JSON.parse(localStorage.getItem('user_info') || 'null')
if (currentUserInfo?.is_admin && currentToken) {
  localStorage.setItem('admin_token', currentToken)
  localStorage.setItem('admin_user', currentUserInfoRaw)
  localStorage.setItem('admin_session', JSON.stringify({ token, refresh_token, user_info, saved_at }))
}
localStorage.setItem('token', access_token)
localStorage.setItem('refresh_token', refresh_token || '')
localStorage.setItem('user_info', JSON.stringify(user))
localStorage.removeItem('user')
```
- 与 `layouts/UserLayout.vue:286-320 returnToAdmin` 兼容：它优先读 `admin_session.token/refresh_token/user_info` 三件套完整恢复，其次回落 `admin_token/admin_user`；`isAdminViewing` 同时认 `admin_token || admin_session`。
- `window.open` 返回 null 时提示「浏览器拦截了新标签页」（管理员快照已保存，不会丢身份）。
- 全仓 login-as 只有 users / subscriptions 两处，现已一致（`grep loginAsUser` 确认）。

### 2) admin/settings 根容器统一为 `.admin-page-shell`（完成）

- 根元素改为 `class="admin-page-shell settings-page"`（保留 `.settings-page`，否则本页 40+ 处 scoped 样式全部失效）。这样 `admin-mobile.css` 中以 `.admin-page-shell` 为前缀的手机规则对该页生效，不再需要页面自行重复定义。
- 手机端新增吸顶标题条（`v-if="appStore.isMobile"` + `.mobile-toolbar.app-sticky-toolbar`）：「系统设置」。页面头部 `.page-header` 被全局 `.admin-page-shell > .page-header{display:none!important}` 隐藏后，仍有页面标题；保存入口用原本就有的右下角 FAB（`mobile-fab`，同文件 616-620 行）。
- **防回退的两处覆盖**（都在同一手机媒体查询内，`(max-width:767px),(pointer:coarse) and (max-height:500px)`）：
  ```css
  /* 1. 本页 settings-card 是「侧边导航 + 表单」App 分栏，content-style 本为 0；
        admin-page-shell 的全局 12px 卡片内边距会把它挤成内缩方块，用更高特异度保持 0 */
  .settings-page :deep(.settings-card > .n-card__content) { padding: 0 !important; }
  /* 2. 桌面为左右分栏等高写死 700px，手机上内容短时会被撑出一大段空白 */
  .settings-card, .settings-layout { min-height: 0; }
  ```
  编译产物验证：`.settings-page[data-v-…] .settings-card > .n-card__content{padding:0!important}`（特异度 0,4,0）> 全局 `.admin-page-shell .n-card > .n-card__content`（0,3,0），覆盖成立。
- 左右留白：`.settings-page{padding:12px}` 的 left/right 被 `.admin-page-shell{padding-left/right:0!important}` 接管（gutter 变量为 0，实际横向留白由全局滚动内容 10px 提供）；纵向改为 `padding-top:8px; padding-bottom:calc(56px + safe-area)`，给 FAB 让位。
- 回归检查（代码层）：桌面端不受影响（`.admin-page-shell` 的隐藏/内边距规则都在 ≤767px/横屏媒体查询内）；手机端页面标题、保存入口、分栏宽度、卡片圆角均已覆盖；本页仅 1 个 `n-card`，不会误伤其它卡片。

### 3) pull-indicator CSS 去重（完成）

- 7 份完全相同的块：`.pull-indicator{…19 行…}` + `.fade-enter-active/.fade-leave-active` + `.fade-enter-from/.fade-leave-to`。
- 抽取到全局 `styles/mobile-app-ui.css` 第 14 节（`global.scss` 最后引入的移动层，所有用户端/后台页面都加载），7 个页面各删 21 行（仅删该块，模板结构不动）。
- 优先级：原来每页是 `scoped` 样式（`.pull-indicator[data-v-x]`），现在是全局单类；内容完全相同，无覆盖冲突。`views/admin/nodes/Index.vue:743` 另有一套 0.3s 的 `.fade-*`（该页没有 `name="fade"` 的 transition，属独立遗留），未被触碰。
- 构建产物验证：全部 CSS chunk 中 `.pull-indicator{` 只出现 **1 次**（去重前为 8 次），`.fade-enter-active` 只剩全局 1 组。
- 收益：约 -147 行重复 CSS，后续调指示器样式只需改一处。

### 4) 复核上一轮（08）手机端修复 + P2（完成复核，P2 部分落地）

复核清单（在最新工作区上逐项 grep/编译验证，全部仍成立）：

| 08 修复项 | 最新代码状态 |
|---|---|
| settings 3 张 n-table 包 `.table-scroll` | 3 处包裹仍在（`grep table-scroll`=3 处 + 注释） |
| LoginLimitDrawer 查询行/3 张表 | 修改仍在，编译通过 |
| stats 手机区间预设下拉 | `mobileRangeOptions/handleMobileRangeChange` 仍在 |
| knowledge/promotions mobile-card-list | 两页 isMobile 分支仍在 |
| stores/app.ts 横屏 isMobile + html 类 | `computeIsMobile` + `is-mobile-layout` 仍在 |
| styles 断点扩展（5 文件） | 共 7 处 `(pointer: coarse) and (max-height:500px)` 命中仍一致 |
| `.table-scroll` / `.n-modal max-height` 全局规则 | 仍在 mobile-app-ui.css（689/711 行） |
| AuthLayout 100dvh + focusin | 仍在（98 行 / 85 行） |
| admin/users login-as 三件套 | 仍在（816 行） |

**P2：后台 onMounted + onActivated 双拉**——普查 `views/admin/*/Index.vue`：**16 个页面**同时注册了两者（abnormal-users、announcements、config-update、coupons、custom-nodes、email-queue、invites、levels、mystery-box、nodes、orders、packages、redeem、subscriptions、tickets、users）。由于前几轮已修好 KeepAlive 的组件 name 匹配（onActivated 现在真的会触发，以前是死代码），首屏会**发两次列表请求**。

- 本轮在可改的 `admin/subscriptions/Index.vue` 落地（白名单内）：
  ```ts
  let skipFirstActivated = true
  onMounted(() => fetchData())
  onActivated(() => {
    if (skipFirstActivated) { skipFirstActivated = false; return }
    fetchData()
  })
  ```
- 其余 **15 个后台列表页不在本任务白名单**，通用方案（建议 C 批统一）：
  ```ts
  // 方案 A：抽 composables/usePageLoad.ts（推荐，16 页各改 2 行）
  export function usePageLoad(load: () => void) {
    let firstActivated = true
    onMounted(() => load())
    onActivated(() => {
      if (firstActivated) { firstActivated = false; return }
      load()
    })
  }
  // 页面：usePageLoad(() => fetchData())   // 删除本地 onMounted/onActivated 两处

  // 方案 B：不新增文件，逐页加 4 行 skipFirstActivated 标记（同 subscriptions）
  ```
  注意：`settings`、`stats`、`knowledge`、`promotions`、`logs` 只有 onMounted、无 onActivated，不需要改；改动时保留各页 onActivated 的「静默刷新（不显示 loading）」语义。

## 三、验证结果（本仓库当前工作区）

```
cd frontend
export PATH="/opt/homebrew/bin:$PATH"
npx vue-tsc --noEmit   → exit 0（0 error）
npm run build          → ✓ built in 9.13s，exit 0（无 warning/error）
# 期间其它 fixer 仍在改文件，收尾复跑：vue-tsc exit 0、✓ built in 8.45s，exit 0
```
构建产物抽查：
- `dist/assets/css/*.css` 中 `.pull-indicator{` 唯一（去重生效）；`.fade-enter-active` 仅全局一组。
- `dist/assets/js/Index-*.js` 含 `admin-page-shell settings-page`（settings 挂类生效）。
- `dist/assets/css/Index-*.css` 含 `.settings-card[data-v-…],.settings-layout[data-v-…]{min-height:0}` 与 `.settings-page[data-v-…] .settings-card>.n-card__content{padding:0!important}`。

## 四、遗留 / 建议（超出本轮白名单，供 lead 排期）

1. **其余 15 个后台列表页双拉**：按第二节 P2 方案 A 抽 `usePageLoad` 统一替换（每个页面-2/+2 行，风险低）。属其它 fixer 的 admin 页面文件，本轮未动。
2. **跨标签页身份串号**：login-as 现在两侧实现一致（写全三件套 + 完整快照），但同一 origin 的 localStorage 仍被管理员标签页与「被观察」标签页共享；管理员侧刷新仍可能读到用户 token。根治需 sessionStorage + 一次性 bootstrap（URL fragment/postMessage）或后端只读 sign-in-as 视图，属 C 批架构改动。
3. `admin/settings` 的 `.settings-page` 类保留（本页 scoped 样式依赖），只新增 `.admin-page-shell`；后续若继续统一，可把本页 40+ 处 scoped 选择器逐步迁移到 `.admin-page-shell` 下，避免两套命名并存。
4. pull-indicator 抽全局后，若后续有页面需要不同指示器尺寸，用页面级选择器覆盖即可（不要再复制整块）。

## 五、风险与回滚

- 风险：settings 挂 `.admin-page-shell` 后，手机端页面头部被隐藏（设计如此，保存走 FAB）；已在同页补吸顶标题条，桌面不受影响。pull-indicator 从 scoped 变全局，若有页面依赖 scoped 覆盖需改用页面级类（目前无）。
- 回滚：本轮只涉及上表 10 个文件，可单文件 `git checkout --` 回退；未改后端/数据库/生产配置，未执行部署与 commit。
