# Issue #1、诊断运行日志与原生提示优化

## 用户可感知目标

- iOS bundled provider 遇到上游 2xx 空响应时，在请求上下文允许的范围内有限重试，避免一次瞬时空响应直接变成 502；不能无限重试、不能重试非空响应、不能泄露请求内容。
- 诊断模式提供实时结构化运行日志，保持字段白名单，不读取或分享普通 core.log。
- 原生错误提示清除和替换更快，保留可读错误、无障碍与既有动画，不以隐藏错误解决。

## 证据

- GitHub issue #1：商汤小浣熊 DeepSeek V4.1 Flash 经 Magpie iOS 返回 `answered 200 OK with nothing in it, not an API reply (HTTP 502, bad_gateway)`，同机 Minis 直连正常。
- 生产调用：`internal/provider/plugins.go:pluginFetch` → `plugin.Fetch`；iOS overlay 由 `CoreBridge/mobile_plugins.py` 将 `Fetch` 接到 `CoreBridge/overlay/mobile_provider.go:mobileFetch`；generic gateway `gateway.go` 再通过 `notAnAPIReply` 将 2xx 空 body 变成 502。
- 诊断：Core `MagpieDrainDiagnostics` → `NativeRuntimeLog.drainCoreEvents`; 当前主要在 `NativeHostModel.localState` 变化时 drain，诊断页运行日志未按固定节拍实时刷新。
- 错误提示：`NativeHostModel.notice` → `NativeRootPresentationStateModifier` → `NativeRootAlertsModifier` 的 `.alert`，需检查 transaction 与异步重写。

## 验收边界

- Go/mobileVM、Swift parse/typecheck/XCTest、iOS simulator/device、真实 issue 线路分别记录；不把静态代码或 Node 参考当作通过。
- 不构建 IPA，不提交/推送/发布；正式分发前需用户审核完整更新列表和弹窗文案。
