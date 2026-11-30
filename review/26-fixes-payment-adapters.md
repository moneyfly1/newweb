# 支付适配器共享段去重实施报告（task-20）

- 仓库：`/Users/apple/v2`，本轮只改 `internal/services/**`（支付相关 5 个文件 + 新增 2 个），**未动 frontend/生产、未 commit、未部署**；保留前三轮工作区改动。
- 约束：`GOFLAGS=-mod=readonly`，未引入新依赖，`go.mod`/`go.sum` 未变；**验签/签名算法/协议参数/回调语义一律未合并**。
- 验证：`go build ./...` 通过；`go vet ./...` 干净；**`go test -count=1 ./internal/...` 全绿（8 包 ok / 0 FAIL）**，含前两轮已有支付测试（`gateway_compat_test.go` 签名/验签交叉校验、`alipay_failure_test.go`）。

## 一、重复清单（grep/逐段对比确认，仅列实际重复）

| # | 重复段 | 位置（当前行号） | 相似度 | 差异点 | 处理 |
|---|---|---|---|---|---|
| 1 | 惰性配置加载 `if g.config == nil { config, err := GetXxxConfig(); ... }` | alipay.go:590-594、605-609；stripe.go:160-164、175-179、208-212；epay.go:104-108、121-125、141-145、158-162；codepay.go:233-237、254-258、271-275 | 100%（仅 loader 名/错误返回不同） | 仅 `GetAlipayConfig/GetStripeConfig/GetEpayConfig/GetCodepayConfig` 与失败返回不同 | **已抽** `loadGatewayConfig`（12 处） |
| 2 | HTTP client 连接池字面量 | epay.go:14-21；codepay.go:15-22 | 100%（仅 Timeout 10s vs 30s） | 超时不同（协议/网关要求） | **已抽** `newPaymentHTTPClient(timeout)`（2 处，保留各自超时） |
| 3 | 金额格式化 `fmt.Sprintf("%.2f", amount)` | alipay.go:612、epay.go:138/155、codepay.go:271 | 100% | 无差异 | **已抽** `formatPaymentAmount`（4 处） |
| 4 | `ValidateConfig` 结构相似（初始化判断 + 必填字段） | alipay.go:643-655；stripe.go:240-251；epay.go:181-187；codepay.go:294-300 | ~60% 结构 | **必填字段与文案完全不同**：支付宝 AppID/应用私钥；Stripe Secret/Publishable；易支付/码支付 网关/商户/密钥 | **不合并（只报告）** |
| 5 | `IsXxxConfigured` | alipay.go:76-91（含生产环境公网域名校验）、stripe.go:43-50（secret+publishable）、epay.go:113-116、codepay.go:242-245（仅 loader 成功） | 低 | 业务语义不同（支付宝多 production/baseURL 判断） | **不合并** |
| 6 | 响应体读取 `body, _ := io.ReadAll(resp.Body)` | stripe.go:79、epay.go:84、codepay.go:155/207 | 100% 一字 | 均在各自 HTTP 流程内，且错误当前被忽略 | **不合并**（见二、4） |
| 7 | 错误包装文案 | 各网关 `fmt.Errorf("请求 X 失败: %v")` 等 | 结构相似 | 文案与协议绑定（含网关名/HTTP 状态/响应差异） | **不合并** |
| 8 | `NewXxxGateway` 构造器 | 4 个 gateway 文件 | ~90% | 类型不同；抽泛型后仍要写 4 行/个，无净收益 | **不合并** |

> 前一轮已合并的 epay/codepay `gateway_compat.go`（签名/退款参数/退款响应解析/回调参数转换）本轮**不再改动**，其验签差异（`gatewayVerifySignConstantTime` vs `gatewayVerifySignFold`）保持原样。

## 二、已合并项（仅纯 helper，行为等价）

新增 `internal/services/payment_shared.go`（48L，含注释）：

1. `loadGatewayConfig[T any](cached *T, loader func() (*T, error)) (*T, error)`
   - 行为与原内联块逐字等价：`cached != nil` 直接返回同一指针；否则调用 loader 并原样返回/传播错误；缓存写回仍由调用方 `g.config = config` 完成。
   - 覆盖 12 处（alipay 2、stripe 3、epay 4、codepay 3）。语义保留：`GetConfig` 仍返回缓存；`CreatePayment*` 失败仍返回 `(nil, err)`；`VerifyCallback` 加载失败仍返回 `false`（且不再需要 `g.config == nil` 二次判断，等价）。
2. `newPaymentHTTPClient(timeout time.Duration) *http.Client`
   - 连接池参数与原 literals 完全相同（MaxIdleConns=50、MaxIdleConnsPerHost=10、IdleConnTimeout=90s）；超时保留各网关原值（易支付 10s、码支付 30s）；仍分别是 `epayHTTPClient`/`codepayHTTPClient` 包级单例，连接复用行为不变。
3. `formatPaymentAmount(amount float64) string`
   - 与 `fmt.Sprintf("%.2f", amount)` 完全等价（测试锁定 0/9.9/0.1+0.2/负数/1.005/99.999 的舍入结果）。

**未合并原因（按任务白名单外/风险）**
- `ValidateConfig`（#4）：合并需要为 4 个网关传入「字段→专属文案」表，代码量不降反升，且属「配置存在性校验」的边界情况；各自 5-7 行已清晰，保留可读性。
- `IsXxxConfigured`（#5）：支付宝包含生产环境公网基址校验、Stripe 要求两把 key，业务语义不同，合并会隐式统一校验口径 → 风险。
- 响应体读取「限长」（#6，review 建议项）：当前 4 处均为 `io.ReadAll` 且**忽略错误**；若引入 `io.LimitReader` 上限，超限响应会被截断改变退款/建单解析行为，且现有测试没有超大响应覆盖 → 按任务「会改变行为只报告不实施」**不实施**；建议后续统一为 `readPaymentResponse(resp, maxBytes)` 时同时补「超限报错」而不是静默截断。
- 错误包装/构造器：协议相关或零净收益。

## 三、测试

新增 `internal/services/payment_shared_test.go`（178L，9 个测试，全部 PASS）：
- `TestLoadGatewayConfigCachedSkipsLoader`（缓存命中不调 loader、同一指针）
- `TestLoadGatewayConfigLoadsWhenNil`（nil 时加载一次）
- `TestLoadGatewayConfigPropagatesError`（错误原样传播）
- `TestNewPaymentHTTPClientPreservesPoolParams`（连接池参数 + 超时 + 每次独立实例）
- `TestGatewayHTTPClientTimeoutsUnchanged`（epay 10s / codepay 30s 未被统一改掉）
- `TestFormatPaymentAmount`（与 fmt 等价，含浮点边界）
- `TestEpayGatewayVerifyCallbackUsesCachedConfig`（缓存配置 + 独立签名交叉校验；篡改金额必须失败）
- `TestStripeGatewayVerifyCallbackUsesCachedConfig`（HMAC-SHA256 webhook 签名通过；缺 raw_body/空 secret 拒绝）
- `TestGatewayVerifyCallbackWithoutConfigReturnsFalse`（未配置时返回 false 不 panic）

```
$ export GOCACHE=/Users/apple/v2/tmp/gocache GOFLAGS=-mod=readonly
$ go build ./...                     → BUILD_OK
$ go vet ./...                       → 无告警
$ go test -count=1 ./internal/...    → 全绿（8 包 ok / 0 FAIL）
```

## 四、残余风险 / 回滚

- **风险**：
  1. `loadGatewayConfig` 是泛型 helper，编译期类型安全；调用方仍显式写回缓存字段，语义与原代码一致（有 3 个单测覆盖缓存/加载/错误路径）。
  2. HTTP client helper 保留原超时值，仅把 connection pool 字面量集中；包级单例结构未变（无连接复用行为变化）。
  3. `formatPaymentAmount` 仅在 4 处适配器内替换，未触碰支付创建/回调金额校验（`payment.go` 未改）；金额校验口径 `utils.YuanToCents*` 不受影响。
  4. 未合并项（ValidateConfig/IsConfigured/响应读取限长）保持原实现，行为零变化。
  5. 本轮未改验签/签名/协议参数/回调语义：`EpayVerifySign`/`CodepayVerifySign`/`StripeVerifyWebhook`/`AlipayVerifyCallback`、`gateway_compat.go` 与 `handlers/payment.go` 均未修改。
- **回滚**：`git checkout -- internal/services/{alipay,stripe,epay,codepay}.go` 并删除 `payment_shared.go`/`payment_shared_test.go`（无 schema/配置/协议变更，无 DB 迁移）。
- **范围外**：`handlers/payment.go` 的回调/金额校验、支付网关后台配置接口未动（高风险，按任务约束排除）。
