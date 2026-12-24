# `diagnostics_channel` / `perf_hooks` Node 22 差分夹具

## 范围与限制

本子任务只修改：

- `CoreBridge/overlay/mobile_diagnostics_perf_node_test.go`
- `else/diagnostics-perf/REPORT.md`

`CoreBridge/overlay/bun_compat.js` 的三处生产语义修复是前序/主线程改动，本子任务不修改该文件。复用现有差分夹具，没有扩大测试范围；未修改 `mobile_node.go`、Native、catalog、CI、工程文件或其他生产/测试文件。工作区原有的其他未提交改动保持不动。按委托约束，未运行 Go 测试、构建、CI、模拟器/真机验证，也未提交、推送或发布。

夹具遵循当前的有限兼容边界：覆盖 `diagnostics_channel` 的纯 JS channel 基础契约，以及 `perf_hooks` 可移植的 user-timing / observer 子集；不把 Node 核心网络、HTTP、GC、事件循环或资源监控事件的生成能力当成已支持。

## 差分策略

`TestIOSNode22DiagnosticsChannelPerfHooksDifferential` 在运行时：

1. 通过 Node 22 子进程执行一份参考 probe。Node 版本不是 `v22.*` 时按现有差分测试约定跳过。
2. 将同一 probe 放入插件主 runtime 的 `mobileLoad` VM 执行。
3. 再通过现有 `iosWorkerFixture` / `mobileRunTool` 放入 Worker 执行。
4. 将主 runtime 和 Worker 的 JSON 结果分别与 Node 22 参考结果做精确比较。因此这组夹具同时检查模块在主 runtime、Worker 中的实际行为，而不只检查 builtin 名称是否能被 `require`。
5. 计时相关字段只比较类型、非负性和固定的显式时间；`mark` / `measure` 使用 `startTime`、`start`、`end`、`duration` 的确定性值。Observer 的记录在 mark/measure 后立即通过 `observer.takeRecords().map(entry)` 保存为 `takenNow`；不再用 `setTimeout(..., 0)` 或 callback 后队列长度作为严格差分字段，避免 Node 事件循环调度抖动造成假失败。

## 覆盖矩阵

### `diagnostics_channel`

- `require('node:diagnostics_channel')` 与裸模块的对象身份。
- `channel(name)` 的缓存身份、字符串名称、Symbol 名称及 `Channel` 构造器名称。
- `hasSubscribers`、`publish`、重复订阅按次数保留、`unsubscribe` 的逐次返回值与最终状态。
- 顶层 `subscribe` / `hasSubscribers` / `unsubscribe` 对同名 channel 的转发。
- 无效 channel 名、无效订阅者以及无效 tracing channel 参数的错误码。

probe 只验证 channel 自身的发布/订阅行为；不要求 iOS shim 像完整 Node 核心一样自动发布 HTTP、网络或其他内部诊断事件。

### `perf_hooks`

- `require('node:perf_hooks')` 与裸模块的对象身份，以及模块 `performance` 与全局 `performance` 的身份。
- `performance.mark` 的显式 `startTime` / `detail`，`performance.measure` 的显式 `start` + `end`、`duration`、mark 名称引用和 `detail`。
- `PerformanceMark` / `PerformanceMeasure` 实例关系；`getEntries`、`getEntriesByName`、`getEntriesByType` 返回的名称、类型、起始时间、时长和 detail。
- `PerformanceObserver` 的 `mark` / `measure` entryTypes、`PerformanceObserverEntryList.getEntries` 和同步 `takeRecords()` 结果；异步 callback 收集数组及 callback 后队列长度不作为严格比较字段，以免把 timer 时序当成 API 差异。
- `supportedEntryTypes` 对 `mark` / `measure` 的支持，`mark` 对非字符串名称的字符串转换，以及引用不存在 mark 的 `SyntaxError` / `error.code === 12`。

当前夹具没有把 `tracingChannel`、`Channel.bindStore`、`timerify`、histogram、`monitorEventLoopDelay` 或 Node 生成的资源/GC/事件循环条目纳入“已验证等价”范围；这些 API 的宿主语义和计时抖动应另行定义契约后再测。

## 本次修复

- `Channel` 订阅由 `Set` 改为有序数组：同一回调重复 `subscribe` 会保留多个订阅，`unsubscribe` 每次只移除一个并返回是否移除；`publish` 仍遍历发布时的快照。
- `performance.mark` 先按 Node 的 DOMString 语义将名称转换为字符串，因此 `mark(1)` 成功并产生名称 `"1"`。
- `performance.measure` 引用不存在的 mark 时改为抛出 `SyntaxError`，并设置数值 `error.code = 12`，与 Node 22 差分结果一致。
- 差分夹具移除 `setTimeout(..., 0)` 的 observer 时序屏障；mark/measure 后立即读取 `takenNow`，并移除 `observed` / `observerTakenAfterCallback` 这两个异步调度字段的严格比较。

## 主线程验收命令

```sh
cd /var/minis/workspace/magpie-ios
python3 CoreBridge/prepare.py
cd build/core/source
go test -tags=nogui ./internal/plugin \
  -run '^TestIOSNode22DiagnosticsChannelPerfHooksDifferential$' -count=1
```

验收时应把 Node 22 参考子进程、主 runtime、Worker 三者分别记录为通过或失败；本报告不把静态新增文件视为运行时通过证据。

## 当前验证状态

本次未运行上述 Go 测试、`prepare.py` 或任何构建流程，亦未运行 CI、iOS SDK/XCTest、模拟器或真机测试；这是遵循委托方“不要自行运行测试或构建”的约束。已完成源文件差异审阅，实际 Node 22 参考子进程、主 runtime、Worker 结果仍需主线程按上方命令统一记录。
