# 共享网络与 HTTPS 模块后端只读审计

## 结论

**有共享的 Go HTTP/HTTPS 出站底座，但没有完整的 Node.js `http`/`https`/`tls`/`dns` 网络模块后端。** iOS 上主要出口为 Go `net/http` + Magpie `internal/netproxy`；本机 JS 的 `globalThis.fetch` 会通过 `mobileIO` 转交给这一 Go 客户端。可发 HTTPS 请求并使用 Go TLS 校验；但 JS 侧的 `https`、`tls`、`dns` builtin 未实现，`http` 只提供本机回环服务端，`net` 只提供受限的回环 socket 兼容层。普通主 runtime 的 fetch 也不是流式网络响应，而是先完整缓冲再构造 `Response`。

因此建议对产品/兼容声明使用：**“本机插件可通过有限 Fetch API 发 HTTP(S) 请求；Node 原始 socket/TLS/DNS 与完整 Node HTTP(S) API 不支持；需要不受限网络模块的插件运行于远程实例。”** 不要把“HTTPS 可以 fetch”写成“支持 `node:https`/`node:tls`”。

## 范围与证据口径

本次只读检查 Magpie Go core、`CoreBridge` overlay 和插件 JS wrapper；未改生产/测试文件，未执行 Go/Node 测试、构建或设备验证。当前工作树并非干净状态：HEAD 为 `4505253`，`CoreBridge/overlay/bun_compat.js`、`mobile_host.go`、`mobile_worker.go` 等有并行任务改动；本报告描述的是审阅时工作树，不代表已冻结合并版本。`CoreBridge/prepare.py` 从 `UPSTREAM_SHA` 物化 pinned Go source，再应用 overlay；`mobile_plugins.py` 将 `mobile_host.go`、`bun_compat.js` 和 mobile Go 文件接入 generated plugin package。`build/core/source` 是生成树，不应作为独立产品源修改。

## 实际调用路径

1. **Go core 及普通 Go provider 请求**：启动路径在 `CoreBridge/startup.go:22-26` 调用 `netproxy.Install()`。准备后的 `internal/netproxy/netproxy.go:37-44` 配置默认 `http.Transport` 的 Proxy/HTTP2 health，并把默认客户端接入 `Dispatch`。Go `net/http` 对 `https://` 目标使用 Go TLS；证书校验缺省仍由 Go TLS 执行。
2. **插件 provider 的 Go `Fetch`**：overlay 在 `CoreBridge/mobile_plugins.py` 将 upstream `plugin.Fetch` 接到 `mobileFetch`。`CoreBridge/overlay/mobile_provider.go:882-987` 使用 `mobileProviderClient`，其 transport 是 `netproxy.Dispatch(&http.Transport{Proxy: netproxy.Func})`；这个 Go API 返回真实 `*http.Response`，响应 body 可以由 Go 调用方继续读，不必先整体读入。
3. **插件 JS 的 `globalThis.fetch`**：`bun_compat.js:157-199` 提取 method/headers/body/timeout/proxy，经 `mobileIO('fetch', …)` 进入 `mobile_host.go:534-553`，最后由 `mobileProviderFetchRequest`（`mobile_provider.go:1050-1114`）通过同一 `mobileProviderClient` 发请求。因此**代理/TLS 出站策略有共享实现**，但有独立 `http.Client`/Transport 实例；它不是所有 Swift、Go、JS 流量共用一个连接池。
4. **本机 Node-style server/socket**：`http.createServer`（`bun_compat.js:945+`）及 worker 的 `Bun.serve` 通过 Go `mobileHTTPListen`（`mobile_host.go:682+`）监听 `127.0.0.1`。`net` wrapper（`bun_compat.js:2575+`）与 `mobile_socket.go` 只建立受限 loopback socket pair。它们不是任意公网 TCP/TLS 客户端。
5. 原生 Swift 的 `URLSession`（例如更新客户端）属于另一层；本审计不把它算入一个统一 Node/Go 共享 transport。

## 模块能力矩阵

| 面 | 当前静态可确认能力 | 明确边界 |
|---|---|---|
| HTTPS 出站 | Go `net/http`、插件 JS `fetch` 接收 `http`/`https` URL；默认 Go TLS 校验证书。 | 不是 Node `https` builtin；没有 JS 原始 TLS/socket 握手能力。没有在本轮做真机 TLS 证书验收。 |
| `fetch`（主插件 runtime） | method、headers、常见 string/bytes/URLSearchParams/ReadableStream request body、proxy、带 deadline 的 timeout；Go client 默认 follow redirect。 | 只对 `mobileProviderEntry` 识别的 bundled provider 放行（`mobile_host.go:534-539`）。返回内容整体缓冲；不是可边收边读的网络流。JS `RequestInit` 只读取 method/headers/body/signal，其余 `redirect`、`credentials`、`cache`、`mode`、`integrity` 等没有相应处理。 |
| Node `http` | 导出 `STATUS_CODES`、`createServer`；server 仅 loopback。可用作有限本机 callback/service。 | 没有 `http.request()`/`http.get()` 以及完整 Node `IncomingMessage`/`ServerResponse` 语义；不是远程 HTTP client API。 |
| Node `net` | 仅 `localhost`/`127.0.0.1`；有限 Server/Socket，数据与事件经 bridge 转发。 | 不能连任意主机，不能进行 DNS 解析或 TCP 隧道。Go 侧限制含最多 4 个 server、8 个 socket pair、单块 16 KiB、总传输预算 512 KiB；每次 VM call 结束会关闭 socket 状态（`mobile_host.go:642-646`）。 |
| Node `https`、`tls` | 未列入 JS `require` builtin map（`bun_compat.js:3153-3158`）；Go HTTP client 可请求 HTTPS。 | Node 模块 API 不存在；`node:https` 的 `request/get/Agent`、`tls.connect`、证书/SNI/ALPN 操作不可依赖。`isBuiltin` 不应把 “HTTPS fetch 可用” 映射成模块受支持。 |
| Node `dns` / `dns/promises` | Go transport 在直接联网时由 Go/系统解析器解析主机；netproxy 另有 Go 侧 resolve route。 | JS `dns` 模块不在 builtin map；插件不能通过该 API 做自定义查询/解析策略。 |
| `http2`/WebSocket | Go transport 内部可协商 HTTP/2；模块名不在 JS builtin map。 | 不等于 Node `http2` API；`Bun.serve` 明确拒绝 TLS、Unix socket、WebSocket 配置（`bun_compat.js:217`）。 |
| worker 子进程 | worker 能运行受限 JS/TS、stdio 与受限 loopback HTTP service。 | worker 的 `mobileIO` allowlist 不含 `fetch` 或 socket 操作（`mobile_host.go:249-274`）；`mobileNet` 也在 `workerArgs` 时不可用（`bun_compat.js:2599`）。不要期待 worker 与主 runtime 有相同外网 fetch 能力。 |

## 共享代理/TLS 后端细节

- iOS policy 在生成后的 `netproxy.go:113-129` 识别 `runtime.GOOS == "ios"` 或 `MAGPIE_IOS_GATEWAY=1`。iOS 路径不沿用一般桌面“环境变量 → 系统代理 → 登录 shell”发现链；无显式 App/请求代理时通常 direct。`ios_network_test.go` 的 `TestIOSProxyNoDiscovery`、`TestIOSProxyExplicit` 可见预期：清除 inherited proxy vars、只按已配置 global/provider/download proxy 路由；loopback 不走代理，错误 proxy 不应退回 direct。
- `Dispatch`（`netproxy.go:268-350,402+`）根据 route context 选择 transport，处理 provider proxy、HTTP/1、证书/客户端身份、resolve 等路由差异。iOS overlay 还按 provider/account/认证头计算 pool owner digest（`ios_network_pool.go:17-56`），限制 transport route pool 到 32 并做 idle eviction（生成 `netproxy.go:402+`），目标是避免不同账户的认证流量共用连接；proxy route handshake 变化也单独检查。应视为 core Go 网络策略，不是可供 JS import 的 `tls` API。
- iOS 的网络默认策略值得明确暴露给用户：不自动继承 `HTTP_PROXY`/`HTTPS_PROXY` 或桌面系统代理，网络受限环境需在 Magpie proxy 设置或 provider/account proxy 中明确配置。`IOSProxyRoute` 在无配置时可给出 `direct`；显式坏代理则报错，不该静默泄漏到直连。

## 主要风险 / 缺口

1. **取消语义不完整（中高优先级）**：JS `fetch` 只在发请求前和返回后检查 `signal.aborted`；传给 Go 的 `TimeoutMS` 取自有限 `signal.deadline`。`AbortController.abort()` 没有把 abort 事件连接到 Go 请求 context，所以正在执行的 `mobileProviderFetchRequest` 不会因普通 AbortController 被立即取消。父调用 `vm.ctx` 取消和 `AbortSignal.timeout()` deadline 则能影响 Go 请求。建议补充 per-request cancel bridge，并测试 abort 前/中/后及 timeout 的区别。
2. **桥接 fetch 非流式且内存放大**：Go 端 `io.ReadAll(LimitReader(..., 30 MiB+1))`；响应返回同时携带 `body` 与 base64 `bodyBase64`，JS 再从 base64 建 `Response`（`mobile_provider.go:1092-1112`、`bun_compat.js:363-371`）。响应上限名义 30 MiB，但双份编码、JS 32 MiB buffer/runtime 限制和 VM JSON 限制会降低可用空间。对 SSE/长响应不能及时消费首块，也会产生复制与峰值内存压力。特别是 custom provider loader 的 `providerFetch` 回传还经过 `mobileVM.call` 的 8 MiB JSON 输出门槛（`mobile_host.go:673`，JS 序列化处 `bun_compat.js:3429-3443`），不能把 Go fetch 的 30 MiB 上限当作 loader response 实际可用上限。
3. **Node 兼容边界易被误读**：`http`、`net` 模块名字可 import，但表面形状远小于 Node；`https`/`tls`/`dns` 缺失。worker 又有不同网络 allowlist。即使 bundled plugin 的标准 fetch 能访问 HTTPS，也不能运行任意依赖 `https.Agent`、`tls`、DNS lookup、远端 socket 的 npm 插件。
4. **Fetch 不是完整 Web Fetch**：目前只把部分 init 字段传入 Go，headers 被压成单值 map；没有显式对多个同名 header、流式 response、credentials/cookie jar、redirect mode 等做标准兼容。应该把“常见 HTTP 请求子集”当契约，而非通用 Fetch polyfill。
5. **证据仍是静态**：已有网络代理、账户连接池、路由变化、socket isolation、provider fetch、worker loopback 测试源，但本次没有运行；现有 `TestMobileProviderFetchRequestUsesGoHTTP` 是 HTTP fixture，不能替代 HTTPS CA/SNI/证书失败/代理 CONNECT/实际 iOS 网络验证。

## 建议的后续验收（仍由主线程统一运行）

1. 在冻结最终源码后，先做 builtin inventory 检查：Node 22 与 JS main/worker 对 `http`、`https`、`tls`、`dns`、`http2`、`net` 的 `require`、`node:` alias、`builtinModules`、`isBuiltin` 和错误行为；明确哪些是“有名但受限”的 facade，哪些明确 unsupported。
2. 用本地 TLS fixture 覆盖受信/不受信 CA、hostname mismatch、TLS 最低版本、HTTP proxy CONNECT/SOCKS proxy、direct 与显式 proxy、redirect、请求头/请求体/HTTP 状态、DNS 失败、超时与 context cancel；验证默认拒绝不受信证书，不以关闭校验解决兼容问题。测试只验证 Go HTTPS，不冒称 Node `https` API。
3. 给主 runtime JS fetch 加 AbortController 真正中断、响应流式读取和预算测试；覆盖 binary body、HEAD/204、30 MiB 近限、超限、loader 8 MiB 输出边界与内存峰值。若暂不实现，应在 UI/README/模块审计清楚标注限制。
4. 对 worker 单独验证其 fetch/TCP 受限的可观测失败及 loopback server 的生命周期/认证；检查 iOS 代理路由、账户 pool 隔离和 diagnostic log 不泄露 URL、query、认证头或正文。
5. 只在 Go 测试环境恢复后执行上述目标测试与完整回归；本轮未通过任何测试/构建门槛。

**审计判定：Go HTTP/HTTPS + proxy policy 可作为本机共享出站后端；Node `https`/`tls`/`dns` 与完整 `http`/`net` 不受支持。主插件 fetch 可访问 HTTPS，但当前是受限、缓冲式 bridge；worker 不等同主 runtime。**
