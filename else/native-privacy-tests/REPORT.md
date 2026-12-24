# 原生诊断白名单隐私回归

## 变更

仅新增/修改以下允许文件；没有改生产代码、CI、bun_compat、host/worker 或生成树：

- `Tests/Unit/NativeRuntimeLogTests.swift`：加入虚构 `FICTIONAL_NATIVE_PRIVACY_` URL/path/token/body/message/error 字段，断言解码后的事件及其 UI 使用的 `message`、导出文本都无标记。常规事件导出键严格为 `time`、`level`、`stage`、`outcome`、`status`、`duration_ms`；issue #1 provider 诊断事件仅额外允许固定的 `source`、`attempt`、`request_bytes`、`response_bytes`。为未知 stage/outcome 和错误必填/可选字段类型逐例断言整批拒收且既有事件、导出、revision 均不变；覆盖默认关闭、启用与关闭后清空、重启不复活、显式清空、容量覆盖后时间顺序。原有合法 stages/outcomes 测试保留。
- `CoreBridge/overlay/mobile_diagnostics_gui_test.go`：强化已有 350 事件/300 容量测试，断言保留的全部 300 个状态值严格递增且 drain 后为空；新增清空后旧 span 不回写、未知 stage/outcome 不入队、无效状态码（-1、99、600）归零和 drain 测试，并验证 provider fetch 固定来源/字节字段安全。
- issue #1 随后增加的生产桥接只扩展这些枚举/数值字段，不添加 URL、请求/响应正文、Token 或 headers。

Native 侧是在既有 `@MainActor` 测试类内，以同一入口 `ingestCoreEvents` 检查事件、`message` 和 `export()`；没有扩展生产注入面或修改 UI/动画。没有把普通自由文本日志纳入 Native 分享测试或出口；`logs/core.log` 与 Native 结构化事件/白名单导出保持分离。本次未读取任何真实凭证或用户内容，敏感样例均为明确虚构标记。

只读核对时未找到 `else/native-privacy-audit/REPORT.md`；白名单与消费路径直接按 `Native/NativeRuntimeLog.swift`、`Native/NativeDiagnosticsView.swift` 现有代码核对。仓库其他路径原有未提交更改保留，未纳入本次文件修改。

## 精确待执行回归命令

XCTest 整个 class selector 会包含原有枚举测试和本次新增测试；类及测试方法声明在 `@MainActor` 上，故测试主体由主 Actor 隔离。以下 iOS 16 iPhone simulator 命令**未执行**，用一个实际可用 iOS 16 simulator UDID 替换占位符：

```sh
xcodebuild test \
  -project MagpieFull.xcodeproj \
  -scheme MagpieFull \
  -configuration Debug \
  -destination 'platform=iOS Simulator,id=<available-iOS-16-iPhone-UUID>' \
  -derivedDataPath build/full/DerivedData-tests \
  -parallel-testing-enabled NO \
  -only-testing:MagpieTests/NativeRuntimeLogTests \
  CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO
```

Core Go 用例须先由获准流程将 overlay 同步至生成工程；那会触及禁止修改的生成树，故本次没有执行 prepare 或在现有生成副本上运行可能测到旧代码的测试。同步完成后在 `CoreBridge/build/core/source` 运行的精确 selector 命令为：

```sh
go test -count=1 -timeout=3m -tags nogui \
  -run '^(TestIOSRuntimeDiagnosticsGenerationAndCapacity|TestMagpiePrivacyDiagnosticClearRejectsOldSpan|TestMagpiePrivacyDiagnosticRejectsUnknownValuesAndZerosInvalidStatuses)$' \
  ./internal/gui
```

## 验证状态

**回归尚未运行；不宣称通过。** 按任务约束没有运行 prepare、test、build 或 Swift 编译。仅做了 `git diff --check`、`gofmt -d` 静态检查；两者无输出。iOS 16 模拟器/XCTest 的实际主 Actor 执行和 overlay 同步后的 Go 测试仍待执行。