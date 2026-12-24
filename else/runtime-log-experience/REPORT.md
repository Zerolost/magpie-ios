# 诊断模式运行日志增强

## 当前实现

- 诊断模式开启且应用前台时立即 drain Core 结构化队列，之后每秒轻量轮询；诊断关闭或进入后台停止。轮询器使用 generation token，已失效的 MainActor task 即使已排队也不能再 drain。
- 诊断页运行日志入口显示实时状态、保留数量和环形覆盖数量；独立 `NativeRuntimeLogView` 新到旧展示，支持级别、阶段、关键词/HTTP/耗时筛选，暂停列表快照（不停止采集）、事件详情、复制脱敏摘要、分享单条、导出全量或筛选结果、清空前确认。
- 仅保留现有结构化白名单：time/level/stage/outcome/status/duration_ms，内存上限300；不接入 `logs/core.log`，不采集请求正文、URL、路径、Token或原始错误。
- `emptyRejected`、`writeRejected`、`rejected`、`cancelled` 显示为 warning；错误类型显示为 error，其余为 info。
- 新增/扩充 `Tests/Unit/NativeRuntimeLogTests.swift` 和 `Tests/UI/NativeDiagnosticsNavigationTests.swift` 覆盖隐私、未知字段 fail-closed、默认关闭/清空、等级、筛选、导出键、ring overwrite、轮询门控和日志 UI 导航。

## 修改文件

- `Native/NativeRuntimeLog.swift`
- `Native/NativeRuntimeLogView.swift`（新增）
- `Native/NativeDiagnosticsView.swift`
- `Tests/Unit/NativeRuntimeLogTests.swift`
- `Tests/UI/NativeDiagnosticsNavigationTests.swift`

- 本次运行日志 UX 先复用既有结构化 schema；随后 issue #1 修复在 Core 诊断队列中新加受限的 provider `source`、`attempt`、`request_bytes`、`response_bytes` 字段，并由 Native enum-only decoder 显示和导出。普通 `core.log` 仍不接入。

## 验证

主线程实际执行：

```sh
cd /var/minis/workspace/magpie-ios
swiftc -frontend -parse \
  Native/NativeRuntimeLog.swift Native/NativeRuntimeLogView.swift Native/NativeDiagnosticsView.swift \
  Tests/Unit/NativeRuntimeLogTests.swift Tests/UI/NativeDiagnosticsNavigationTests.swift
git diff --check -- \
  Native/NativeRuntimeLog.swift Native/NativeRuntimeLogView.swift Native/NativeDiagnosticsView.swift \
  Tests/Unit/NativeRuntimeLogTests.swift Tests/UI/NativeDiagnosticsNavigationTests.swift
```

结果：Swift frontend parse 与 diff-check 均通过。没有运行 XCTest、iOS SDK typecheck、模拟器或设备；本机 iSH/Linux 无 xcodebuild。不能将静态语法检查称为 UI/runtime 通过。

待远程 macOS验收：`xcodebuild test -project MagpieFull.xcodeproj -scheme MagpieFull -configuration Debug -destination 'platform=iOS Simulator,name=iPhone 17,OS=latest' -parallel-testing-enabled NO -only-testing:MagpieTests/NativeRuntimeLogTests -only-testing:MagpieUITests/NativeDiagnosticsNavigationTests CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO`。iOS16.0 仍需真实对应 runtime/设备独立验收。

## 还未覆盖/边界

Core 端仍只记录当前固定阶段，不包括上游 body 内容；本功能实现通用结构化运行日志 UX，并不单独增加 issue #1 三层字节计数。issue #1 是否增加固定的 transport/bridge/parser 诊断事件，应依照 source attribution 设计另行验收；不能把此次 UI 日志直接当作已区分上游空响应与桥接丢失。定时轮询每秒一次只在诊断开启且前台，Core ring 会在 300 条后覆盖最老事件。
