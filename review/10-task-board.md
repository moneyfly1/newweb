# new.moneyfly.top 任务看板（持续修复直到用户叫停）

## 〇、2026-12-01 数据库损坏事故（已恢复，最高优先级）

- **现象**：用户与管理员无法登录、客户订阅加载失败（登录接口 500）
- **根因**：SQLite `cboard.db` 页级损坏（`database disk image is malformed`）；未发现磁盘 I/O 错误或外部写进程，触发源未 100% 定位
- **恢复**：15:33 停服 → 保留故障库 → 校验备份 → 用 12-01 03:29 的完好备份恢复 → 15:35 恢复服务；管理员 15:40 登录成功（已核实）
- **数据影响**：用户/订单/订阅/支付配置**零丢失**；节点少 20 行（自动重同步）；登录历史少 1 条；当天部分系统日志丢失
- **防复发（已上线）**：备份改 `VACUUM INTO` 一致性快照；每小时 `DBIntegrityCheck`；错过窗口自动补跑备份；新增 `scripts/db_recover.sh` 与 DEPLOY.md 恢复手册；已生成恢复后第一份一致性备份
- 详见 `review/44-db-incident.md`

> 状态速览：所有已识别的可修复项已修复并上线（详见各 `review/1x` 记录）；剩余为人工验收、可选中风险重构、以及待你确认的 git push / 历史瘦身。
> 最近更新：2026-11-30 01:35（第十三轮）

## 一、最近一轮：第十三轮（按你的决策调整）

- **订阅转余额**：你说“没有这个服务” → 已移除该功能（用户端 API 路由 + 后端 handler + 前端按钮/抽屉/封装）；接口现返回 404
- **退款**：你说“网站没有退款服务” → 移除商城页退款承诺文案；未新增退款策略（管理员内部退款接口仅用于处理支付异常，保留）
- **UA 伪装浏览器绕过设备限制**：按“先不动”维持现状
- **Git**：按“二进制不用提交” → 本地提交 `86e17bd`（226 文件，+12616/−6900，二进制不进仓库，并删除历史上被跟踪的 `cboard.bak.*`）；**未 push**
- 验证：convert 404、路由/API/订阅/资产/CF 缓存全部正常、0 error；详见 `review/43-deploy-round13.md`

## 二、上线记录（最近在上）

| 轮次 | 内容 | 记录 |
|---|---|---|
| 13 | 移除订阅转余额/退款承诺（用户决策）；本地 commit | review/43-deploy-round13.md |
| 12 | 用户端 BatchSelectBar 简写（-80 行）；基线 944 行 | review/42-fixes-batchbar-user.md |
| 11 | admin BatchSelectBar 15/15 简写（-73 行）；基线 952 行 | review/40-fixes-batchbar.md |
| 10 | userLineType/useClientDownloads 等去重；staticcheck；CI + dup gate | review/39-deploy-round10.md |
| 9 | 手机端 37 页回归 + 3 修复；第三轮 admin 去重；`/nodes` 路由修复 | review/37-deploy-round9.md |
| 8 | logs 7 Tab 迁 useTable（-278 行）；subscriptions 数据层迁 useTable | review/33-deploy-round8.md |
| 7 | invites/redeem 迁 useTable；admin 样板去重；请求体 8MiB 上限；安全响应头 | review/30-deploy-round7.md |
| 6 | useScrollSpy/ThemePickerDrawer；orders/tickets 迁 useTable；支付适配器 helper；图标本地化 | review/27-deploy-round6.md |
| 5 | 盲盒并发、余额流水事务、订阅缓存 key、VerifyCode/Register 修复 | review/23-deploy-round5.md |
| 4 | 跨标签页旁观隔离；ListPagination 26 处；handlers 去重 | review/22-deploy-round4.md |
| 1–3 | P0 事故修复（证书/回调/白屏/支付返回）、余额事务、支付流程 composable、后台双拉、手机端、去重与提速 | review/09、14、18 |

## 三、已完成（主题汇总）

- **P0**：证书续期坏（renew_hook 位置）、dy 支付宝回调串站、前端白屏兜底、支付结果误判
- **资金/安全**：余额事务+幂等、订单过期退款、回调竞态、禁用用户缓存、refresh 吊销、worker panic、SSRF、盲盒并发、请求体上限、订阅缓存串味、VerifyCode/Register 冲突
- **前端/手机端**：支付流程收口（usePaymentFlow/usePolling/3 支付抽屉/支付方式图标/返回页）、后台 useTable（15 页）+ListPagination（27 处）+usePageLoad、跨标签页旁观隔离、手机端 8 项+37 页回归、外部 CDN 图标本地化
- **去重**：支付/法律页/epay-codepay/github_nodes/config_update/CSS/后端 handlers/支付适配器/订阅编解码/下载候选 URL 等；重复基线 1064→944 行
- **提速**：CF 边缘缓存（HTML/深链/公共 API 60s）+自动 purge、安全头、nginx keepalive/gzip_static、HTTP/3；首页热连接 TTFB p50 **1.24s → 0.22–0.66s**；dist 64MB/8106 → 5.5MB/512
- **工程化**：CI（build/vet/test + vue-tsc/build + 重复门禁）、`deploy_frontend.sh`（原子替换+校验+自动回滚）、`DEPLOY.md`/`README.md`、重复检测基线

## 四、剩余可做（不依赖用户）

1. **人工验收**：按 `review/42-manual-checklist.md` 做真机（393×852、844×390）与真实支付抽查（自动化无法覆盖的部分）
2. 可选重构（已评估、低收益中风险）：`AdminTableCard/AdminFormDrawer`（-100~200 行）、logs 7 Tab 简写（-7 行）
3. **Git**：push 与 `.git` 瘦身（当前历史约 302MB，含旧二进制；瘦身需 filter-repo + 强推，待你确认）

## 五、用户决策记录

| 事项 | 决定 | 落地 |
|---|---|---|
| UA 伪装浏览器绕过设备限制 | 先不动 | 维持现状 |
| 退款口径 | 网站没有退款服务 | 移除商城退款承诺文案 |
| 订阅转余额 | 没有此服务 | 已移除功能（API+UI） |
| Git / 二进制 | 二进制不用提交 | 本地 commit，不含二进制，未 push |

## 六、风险与回滚

- 每轮上线保留：后端 `cboard.bak-*`、前端 `dist.bak-*.tar.gz`、nginx `*.bak-*`（各最近 3 份）；CF 规则可 API 回改
- 本轮「订阅转余额」移除可用 `git revert 86e17bd` 或单独恢复该功能代码回滚
- 数据库未做 schema 迁移，所有代码改动可单文件回滚
