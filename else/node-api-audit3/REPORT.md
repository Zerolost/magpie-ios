# 未实现 Node builtin 的可支持边界审计

## 结论

截至审阅时的工作树，参考基线为本机 Node.js **v22.23.4**（`node:module.builtinModules` 共 68 项）。Magpie 本机 JS shim 明确实现的不是完整 Node builtin 集：主插件 runtime 仅列出 32 项（其中 `child_process` 是受限 facade），worker 列出 31 项；另有非 Node builtin 的 `bun` 宿主入口。主 runtime 清单之外仍有 36 个 Node 22 名称，worker 之外有 37 个（另差 `child_process`）。故“可以 require/名称在 builtinModules 中”至多说明 shim 有该名称入口，不能推导为 Node 语义等价；目前未暴露的名称应继续拒绝，除非逐模块定义并验证一个有限契约。

剩余名单中，最适合按需讨论的纯 JS 小候选是**受限的 `diagnostics_channel`**（只保证模块自身的 channel/pub-sub，不承诺 Node 核心或依赖库会发诊断事件），其次是 `perf_hooks` 的少量可移植 user-timing 子集。它们并非现有能力，也不应先注册成“完整支持”。`domain` 已过时且与 async context 紧耦合；内部 `_http_*`、`_stream_*`、`_tls_*` 是 Node 内部实现面；其余主要绑定到终端、线程/进程、V8、调试器或系统网络，不属于低成本纯 JS shim 范围。

## 证据范围

- 只读审阅 `CoreBridge/overlay/bun_compat.js`、`mobile_node.go`、`mobile_worker.go`、`mobile_host.go`、现有 builtin/平台说明与测试材料；Node builtin 基线通过本机 Node 22 查询。
- 主要实现位置：`bun_compat.js:3315-3348`（`require`、`module`、builtin 表）；`mobile_node.go:8-14`（worker 白名单与 `node:` 处理）；`mobile_worker.go:235,501,585-595`（bundle resolver builtin externalization）；`mobile_host.go:589-595`（实际使用 `moejs.Runtime`，动态代码禁用）。
- 当前工作树有其他并行修改；此结论只针对审阅时文件快照，不代表已冻结/合并版本。没有运行 Go 测试、CI、构建或真机验证。存在的 `mobile_path_win32_test.go`、`mobile_lowcost_node_test.go` 等测试源不是本轮通过证据。

## 当前 builtin 表与 resolver 的实际契约

worker 的 31 项为：`assert`、`assert/strict`、`buffer`、`console`、`constants`、`crypto`、`events`、`fs`、`fs/promises`、`http`、`module`、`net`、`os`、`path`、`path/posix`、`path/win32`、`process`、`punycode`、`querystring`、`stream`、`stream/consumers`、`stream/promises`、`stream/web`、`string_decoder`、`sys`、`timers`、`timers/promises`、`url`、`util`、`util/types`、`zlib`。主 runtime 同表再加 `child_process`。`path/win32`、`console`、`constants`、`punycode`、`sys` 已在当前源码中，不能再列作待实现项；`else/node-module-audit.md` 的早期清单/候选建议比当前工作树旧。

- `module.builtinModules` 直接由当前表的 `Object.keys` 生成；worker 为 31、主 runtime 为 32。它是有意缩窄的列表，不是 Node 22 的 68 项全表；没有 `node:` 前缀项。`bun` 走单独分支，不属于 Node builtin 表。
- `isBuiltin` 与 `require` 对字符串执行一次 `node:` 前缀剥离，再查当前表；裸名和相应 `node:` alias 指向同一对象。不存在的 Node 名称返回 `false`，加载时走通用“本机暂不支持此依赖”错误，不提供完整 Node 错误码/错误消息契约。多重前缀、子路径近似名不会因此自动受支持。
- shim 的 `require.resolve(name)` 实际先尝试 `load(name)`，成功则原样返回输入；它不是 Node 文件/package resolver。`module.createRequire(source)` 校验 source 后返回同一个 `load` 函数，不能据 source 做相对路径或 package 查找。npm bundle 中的静态依赖另由 worker resolver/bundler 解析；不应把那条解析链等同运行时 `createRequire`。
- worker resolver 只将白名单 builtin externalize，其余按 bundle/package 规则处理；`child_process` 在 worker 被拒绝。主 runtime 的 `child_process` 只允许有限 `spawn`/`execFile` 入口：命令限 `node`/`nodejs`/`bun`，运行包内独立脚本，拒绝 `shell`、detached、任意 env/input/cwd 等；不是系统任意 fork/exec，也不能据此宣称 Node 子进程支持。

## Node 22 中尚未暴露的 builtin 名称

主 runtime 未列入的 36 项：

`_http_agent`、`_http_client`、`_http_common`、`_http_incoming`、`_http_outgoing`、`_http_server`、`_stream_duplex`、`_stream_passthrough`、`_stream_readable`、`_stream_transform`、`_stream_wrap`、`_stream_writable`、`_tls_common`、`_tls_wrap`、`async_hooks`、`cluster`、`dgram`、`diagnostics_channel`、`dns`、`dns/promises`、`domain`、`http2`、`https`、`inspector`、`inspector/promises`、`perf_hooks`、`readline`、`readline/promises`、`repl`、`tls`、`trace_events`、`tty`、`v8`、`vm`、`wasi`、`worker_threads`。

worker 也不支持 `child_process`，故为上述 36 项再加它。名称名单由源码表对 Node 22.23.4 基线逐项相减得出；这不是逐项运行行为差分。

## 按可支持边界分类

| 类别 | 未实现名称 | 审计判定 |
|---|---|---|
| Node 私有/内部模块 | `_http_agent`、`_http_client`、`_http_common`、`_http_incoming`、`_http_outgoing`、`_http_server`、`_stream_duplex`、`_stream_passthrough`、`_stream_readable`、`_stream_transform`、`_stream_wrap`、`_stream_writable`、`_tls_common`、`_tls_wrap` | 不作为公共兼容目标。虽然 Node builtinModules 会枚举带下划线项，但 API 与内部对象图耦合、跨版本不稳定；公开 `stream`/`http` facade 的受限实现也不能靠别名冒充这些内部模块。保持拒绝。 |
| 小型纯 JS / 本地数据面候选 | `diagnostics_channel`；有限 `perf_hooks` | 仅在实际 npm 兼容需求明确后考虑。前者可做模块内 pub/sub，但 shim 的 HTTP/网络库不会自然发 Node 核心诊断事件；后者最多先评估可移植计时/mark/measure，事件循环延迟直方图、Node observer/资源监控不应模拟成真。完成单独 API 差分后才可列入有限支持。 |
| 依赖异步运行时/引擎语义 | `async_hooks`、`domain`、`vm`、`v8`、`trace_events` | 不适合加空壳。当前宿主是 `moejs.Runtime`，不是 V8；runtime 设置 `DisableDynamicCode: true`，没有 Node async lifecycle hooks、V8 heap/serialization/debug API 或 Node trace backend。`domain` 依赖 async-context 传播且本身为历史 API。应明确 unsupported。 |
| 线程、进程和 WASI 执行模型 | `cluster`、`worker_threads`、`wasi`（加 worker 中的 `child_process`） | 当前插件 worker 是 Magpie 自己的隔离/受限 JS worker，不等同 `node:worker_threads`；Node cluster/外部进程/任意 WebAssembly WASI 执行需额外调度、权限与生命周期模型。iOS App 生命周期不适合承诺桌面 daemon/cluster 语义。保持拒绝；产品需要时交给远程实例。 |
| OS 网络与协议栈 | `dgram`、`dns`、`dns/promises`、`http2`、`https`、`tls` | 不能从 Go 能力反推 Node builtin 支持。已有 `else/node-api-audit3/network.md` 记录：主 runtime 的有限 `fetch` 可经 Go HTTP client 请求 HTTPS，但响应缓冲且存在插件范围限制；`http` 仅本机 loopback server，`net` 仅受限 loopback socket。Node `https`/`tls` 的 Agent、socket/TLS 控制、`dns` API、UDP 与 Node `http2` 均无相应 JS API。Go transport 内部可能协商 HTTP/2 也不等于 `node:http2`。worker 网络 allowlist 与主 runtime 不同。 |
| 终端交互 / TTY | `readline`、`readline/promises`、`repl`、`tty` | 依赖 stdin、终端模式、交互式 REPL/TTY；本机插件不是带桌面终端的 Node CLI。没有可供这些模块接线的 Node stdin/终端生命周期。应拒绝，不建议为名字兼容提供假终端。 |
| 调试与诊断宿主 | `inspector`、`inspector/promises` | 需要调试协议、调试端点与 VM 暂停/检查能力，涉及暴露攻击面；iOS 不应无明确权限设计开放远程 inspector。当前无 backend，保持拒绝。 |

### 已有 facade 也须按子集宣传

- `http` 有 loopback server，不等同 `http.request/get` 出站客户端；`net` 不是任意 TCP/DNS/TLS 客户端。HTTPS fetch 可用不能写成 `node:https` 可用。
- `fs`/`fs/promises` 是按 iOS 插件包 sandbox/路径策略约束的实现；`os`、`process`、`constants`、`console`、`child_process` 也都是有限值或操作集。`module` 只有上述 builtin helper 子集；`path/win32` 是词法处理，不访问 Windows 文件系统，且 `matchesGlob` 未实现（参见 `mobile_path_win32_node22_evidence.md`）。
- `stream`、`zlib`、`crypto` 已有 shim/Node 对照测试源，但个别 API/参数和资源语义仍需按模块矩阵核实；模块名可加载不等于完整 Node API。

## 建议的公开兼容策略与门禁

1. 保持 builtin allowlist 显式、按主 runtime/worker 分开；不要为“兼容 Node builtinModules”而注册占位模块，也不要把 fetch、Go net/http、Bun worker、浏览器 Web API 重新命名成 Node API。
2. 如果之后采用低成本扩展，优先单独评估 `diagnostics_channel` 的纯 JS channel 基础契约；清楚声明不会产生 Node 核心诊断事件。`perf_hooks` 只在实际消费者需要并能复用已验证的 Web Performance primitives 时做明确有限子集。`domain` 不建议补；其余分类需要 Native/宿主运行时能力，不是补 JS 文件即可。
3. 新增/调整模块必须同时检查 `require`、`node:` alias、ESM import、`module.isBuiltin`、`module.builtinModules`、worker/main 差异、错误/拒绝路径、真实导出行为；按模块选 Node 22.23.4 differential fixture 和 iOS 专属策略断言。仅 import 成功/对象存在不算 API 兼容。
4. 合并前更新陈旧的 `else/node-module-audit.md` 数量与候选清单；本报告只作为当前只读审计结果，不更改它或其他生产/测试材料。

**验证状态：**静态检查与 Node 22 builtin 列表查询已完成；Go/runtime 集成、CI、iPhone 与 iOS 网络/TLS 证书行为未运行，不能记为通过。