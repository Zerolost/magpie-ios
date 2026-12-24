# Issue #1 空响应回归修复

## 当前目标

在 iOS bundled provider 的 `plugin.Fetch` POST 请求中，若首个上游响应为 2xx 且响应体实际为空，最多重新发送一次同一请求；非空响应不重试，第二次仍空则按原响应返回。这样避免一次瞬时空响应直接落入 gateway 的 `notAnAPIReply` 502。

## 复现 / 验收

- 用 `httptest.Server`：第一次请求回 200 且空 body，第二次回有效 JSON。
- 通过插件安装、认证和公开 `Fetch` 调用完整覆盖 `mobileFetch` 默认 Go HTTP 分支。
- 修复前应观察到只发出一次请求且返回空 body；修复后应两次请求并收到第二个 JSON body。
- 另验证：首次空响应后第二次 JSON 成功、`/responses` 路径、非空响应不重试、非 2xx 不重试、GET 和无关 POST 不重试、204/205 不重试、第二次仍空时止于两次请求、取消后不发送第二次请求；默认 HTTP 路径还验证重试时请求体和 Authorization 头保持一致。

## 边界

实现范围限于 provider Fetch、双边界诊断桥接、Native 运行日志字段和对应回归测试；保留当前工作树所有其他修改。未改生成构建目录、不构建 IPA、不提交或推送。真实 issue provider 线路与 iOS 设备仍需分别说明是否可测。

## 已实现的诊断边界

- `provider_transport / upstream_transport`：`mobileProviderFetchRequest` 在 Go HTTP `Do` 后完整读取并统计上游响应字节；这是插件 custom loader 的内层传输边界。
- `provider_fetch / plugin_loader`：`mobileFetch` 收到 JS loader 的 `Response` 后，对交给 gateway 的响应流做读取字节统计；空响应探测、首次空响应和最多一次重试也在这一层完成。
- 诊断事件只含固定 stage/source/outcome、HTTP 状态、尝试次数、请求字节数、响应字节数和耗时，不记录 URL、body、token 或 headers；GUI 队列仍为 300 条并由既有 drain 导出，Native 日志已解码、显示和导出这些字段。
- 对诊断的解释边界：`provider_transport/upstream_transport` 是插件 loader 内部 custom-fetch 所用 HTTP client 的真实响应字节；`provider_fetch/plugin_loader` 是 JS loader 交给 Go gateway 的 Response 字节。若内层 >0、外层 0，可定位在 loader 输出边界；若内层 0 且外层 0，可确认内层 transport 返回空。
- 网关 `NotAnAPIReply` 另记录固定解析分类：`provider_parser/gateway_not_api_reply` 的 `empty_response`、`html_response`、`invalid_json`、`compressed_stream`。这些事件只含 stage/source/outcome/status，不包含响应正文、URL、headers、Token 或原始错误。结合两层字节数，可以区分传输为空、loader输出为空，或网关收到内容后判定为 HTML/无效JSON/压缩流未检查；它仍不能解释上游服务为何返回空，也不记录完整 SSE 事件解析结果。

## 重试安全边界

- 仅对 `POST` 且路径以 `/chat/completions` 或 `/responses` 结尾的模型 API，在 2xx 且不为 204/205 时探测空 body，最多重试一次。
- 非模型 POST、GET、204、205、非 2xx 和第二次仍空均不继续重试；取消/超时在第二次请求前检查。

## 验证状态

- 修复前重点回归曾按预期失败：第一次 200 空 body 只发出 1 次请求并返回空 body。
- 早期无诊断版本的重点 provider 回归曾通过；之后为加入来源枚举、双边界字节统计和 204/205 负向覆盖又修改了实现，当前会话未重新运行生成 Core 的最终 Go 测试，也未运行 Swift/XCTest、模拟器、设备或真实 raccoon 线路。
- 已静态执行 `gofmt`、Go 目标文件 `git diff --check`、`node --check` 和相关 Swift `swiftc -frontend -parse`，均通过。
- 由于工作树/生成规模，主线程冻结时在 `CoreBridge/prepare.py` 的 Python `mobile_copy.py` 阶段遇到 `MemoryError`；最终 Go/mobileVM 回归尚未运行。没有运行 Swift/XCTest、模拟器、设备或真实 raccoon 线路。
