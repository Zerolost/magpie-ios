# Gateway 响应解析分类诊断

## 实现

- 在生成器中为上游 `internal/provider/notapi.go` 注入 iOS-only 诊断调用；未让 `provider` 或 `plugin` 导入 `gui`。
- `provider.NotAnAPIReply` 对 2xx（排除 204）响应在四个现有判定分支记录固定枚举：
  - `empty_response`：nil body 或首字节探测到 EOF；
  - `html_response`：HTML Content-Type 或 HTML 起始 body；
  - `invalid_json`：JSON Content-Type 且首个非空白字节不是对象/数组/SSE；
  - `compressed_stream`：非 identity Content-Encoding，保持原流交给后续解析。
- 事件固定为 `stage=provider_parser`、`source=gateway_not_api_reply`，仅带 HTTP status；不记录 URL、body、headers、token、原始错误或压缩内容。
- `CoreBridge/main.go` 从主包注册 provider hook 到 GUI recorder；GUI 只接受固定 stage/source/outcome，解析事件不携带 transport-only 的 attempt/request_bytes/response_bytes 字段。
- Native 运行日志新增解析阶段、来源与三个新 outcome（`html_response`、`invalid_json`、`compressed_stream`）；压缩流按 info 记录，HTML/invalid JSON 按 error 记录。导出仍只走既有白名单。
- provider 分类回归和 GUI 隐私/白名单回归加入；`ci/full/test-plugins.sh` 将 provider 分类用例列为 required。

## 依赖边界

`provider -> 标准库`；`CoreBridge main -> provider/gui/plugin`。GUI 不导入 plugin，provider 不导入 GUI，避免 `gui -> plugin -> ... -> ios_usage_host` import cycle。

## 静态检查

- `gofmt`：通过（新增/修改 Go 文件）。
- `python3 -m py_compile CoreBridge/prepare.py`：通过。
- `node --check CoreBridge/overlay/bun_compat.js`：通过。
- `bash -n ci/full/test-plugins.sh`：通过。
- `swiftc -frontend -parse Native/NativeRuntimeLog.swift Native/NativeRuntimeLogView.swift Native/NativeDiagnosticsView.swift Tests/Unit/NativeRuntimeLogTests.swift Tests/UI/NativeDiagnosticsNavigationTests.swift`：通过。
- 生成器三处上游 `notapi.go` anchor 均各匹配一次；未运行完整 `prepare.py`，因为现有工程在 `mobile_copy.py` 阶段有已知 MemoryError 风险。

## 未通过/限制

- iSH 当前 `go1.23.9` 不满足模块要求 `go1.26.8`；`GOTOOLCHAIN=auto` 下载的 Go 1.26.8 在本环境执行 Go 测试时触发 `runtime: epollwait on fd 4 failed with 9`。因此 provider/gateway Go 回归未能实际运行，不能宣称 Go runtime 通过。
- Swift XCTest、iOS SDK typecheck、模拟器/真机和真实上游线路未运行；只确认 Swift frontend parse。CI/macOS 上应运行 required provider 分类测试和现有 gateway/provider 门禁。
