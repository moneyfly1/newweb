# 第十三轮（按用户决策调整）上线记录（2026-11-30 01:35）

## 一、用户决策落地

| 决策项 | 用户答复 | 落地动作 |
|---|---|---|
| UA 伪装浏览器绕过设备限制 | 先不动，后续再定 | 保持现状，未改代码 |
| 退款口径 | 网站没有退款服务 | 移除商城页「购买后 7 天内未激活可联系客服申请退款」的退款承诺文案；未新增任何退款策略；管理员端内部退款接口（处理支付异常用）保留 |
| 订阅转余额（折现） | 没有订阅转余额这个服务 | **移除该功能**：删除用户端 API 路由 `POST /api/v1/subscriptions/convert-to-balance`、后端 `ConvertToBalance` handler（87 行）、前端「转换剩余天数为余额」按钮/抽屉/处理函数/API 封装；余额流水历史类型翻译保留（旧记录仍可显示） |
| Git / 二进制 | 二进制不用提交 | 本地 `git commit`（226 文件，+12616/−6900），**不含二进制**；删除仓库中历史跟踪的 `cboard.bak.*` 等二进制；`tmp/`、构建产物按 .gitignore 不入库；**未 push**（历史仍含旧大文件，瘦身+强推需你确认） |

## 二、验证（01:35）
- Go：build/vet OK、`go test ./internal/...` 8 包全绿
- 前端：`vue-tsc` 0 error、`npm run build` 通过
- 生产：服务 active、0 error；首页/登录/管理/支付返回/商城/订阅/节点 200；API/订阅 200；**`POST /api/v1/subscriptions/convert-to-balance` → 404（功能已下线）**；资产抽样 200；CF 缓存 HIT
- 本地 Git：`86e17bd`，工作区干净；远程未推送

## 三、回滚
- 后端 `cboard.bak-round13-*`；前端 `dist.bak-*`（最近 3 份）
- 如需恢复「订阅转余额」：`git revert`/恢复本轮提交即可（代码删除清晰、无 schema 变更）

## 四、剩余
1. 人工验收：按 `review/42-manual-checklist.md` 做真机/真实支付抽查
2. 可选：`AdminTableCard/AdminFormDrawer`、logs 7 Tab 简写（-7 行）
3. Git：push 与 `.git` 瘦身（302MB 历史，含旧二进制）待你确认
