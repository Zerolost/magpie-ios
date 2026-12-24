# Native iOS 16 与更新弹窗最终审阅报告

审阅对象：`/var/minis/workspace/magpie-ios` 当前工作树。范围为 `project-full.yml` 的 Native iOS 16 目标、Native 更新检查/提示弹层、运行日志与诊断、根视图/工具栏/外观设置及相关测试入口。按要求只读；未修改源码或测试，也未执行构建/XCTest（由主对话统一验证）。工作树原本有未提交变更，本报告针对审阅时文件状态，不推断这些变更的归属。

## 结论

- **Native iOS 16 的目标配置与所查兼容分支形状合理，静态审阅未发现已确认的 iOS 16 不可用 API。**`project-full.yml` 的工程 deployment target 与 `IPHONEOS_DEPLOYMENT_TARGET` 都为 16.0；`project.yml` 是另一套基于 `MagpieApp/UI` 的 iOS 17 目标，不应拿它代替 Native 目标判断。
- **目前不能给 iOS 16 兼容性签“已验证通过”。**工作树内最近可见的独立 Swift typecheck 记录以 `arm64-apple-ios16.0` 为目标、使用 iOS 27.1 SDK，但在 901.197 秒后以 exit code 124 超时；它没有给出编译通过/失败结论。此审阅没有重跑测试。
- **更新业务逻辑的单元覆盖较完整，但自动更新弹窗没有 UI 集成覆盖。**现有 UI 更新测试只验证 UI-test 模式下网络入口被禁用；因此没有证据证明真实 prompt 从 root 生命周期触发、等待/避让其他系统弹层、在 iOS 16 成功呈现，以及关闭/忽略按钮的 UI 路径工作。

## 发现与建议

### 1. P1（发布验证门槛）：iOS 16 编译/运行证据尚未闭环

`project-full.yml:3-10` 将 Native 工程 deployment target 设为 iOS 16.0；`project-full.yml:83-120` 定义 unit/UI test targets 和 scheme。相比之下，`project.yml:3-10` 为 17.0，并包含 `MagpieApp/UI` 与 `MagpieApp/Core`，不是本审阅的 Native 构建目标。

兼容层明确把 iOS 17 的 API 限在可用性分支内：`Native/NativeCompatibility.swift:4-18` 对 `.smooth` 与 `onChange(of:initial:)` 提供 iOS 16 fallback；`Native/NativeCompatibility.swift:61-98` 对 `ContentUnavailableView` 提供 fallback。`Native/NativePalette.swift:53-87` 对 Liquid Glass/tab bar minimize 仅在 iOS 26 使用，并对 presentation background 使用 iOS 16.4 guard。所查更新弹层的 `NavigationStack`、`presentationDetents`、`presentationDragIndicator`、`ShareLink`、`LabeledContent` 都处于 iOS 16 支持范围；工具栏使用的 `.topBarLeading/.topBarTrailing` 在项目现有 SDK 审阅记录中标记为早于 iOS 16 可用，不应因名称误判而降级。

**阻塞证据**：`else/main-validation/ios16-native-typecheck.json:70-77` 记录目标 `arm64-apple-ios16.0`、46 个 Native 文件、耗时 901.197 秒、`exit_code: 124` 和 `typecheck timeout`。这是超时，不是源码编译失败，也不是通过。

`ci/test-ios.sh:39-59` 先在主 runtime 上执行完整 `xcodebuild test`；`ci/test-ios.sh:74-125` 再对 iOS 18/17/16 可用模拟器执行 `test-without-building` 的旧系统 smoke。iOS 16 smoke 选有的基础 Native 用例外，还加入 `NativeSmokeTests/testLocalCoreStartsAndRealWebUIResponds` 和 `NativeSmokeTests/testPageMenuWebNavigationBackAndReload`（`ci/test-ios.sh:76-88`）。该脚本具备有价值的 iOS 16 运行时入口，但本次未执行，且已记录的 typecheck 未完成。

**建议**：由主对话运行既定 `ci/test-ios.sh` 并保留 iOS 16 runtime 的实际结果；若 full target typecheck/build 仍超时，单独记录环境/资源限制，不要把 timeout 当作兼容性通过。只有可用 runtime 高于 16.0 时，CI 本身也会明确提示 16.0 未实测（`ci/test-ios.sh:100-103`）。

### 2. P2（覆盖缺口）：自动更新弹窗没有确定性 UI 测试

更新链路静态上可追通：`Native/NativeRootView.swift:4` 创建并持有 `NativeUpdateCenter`；`NativeRootView.swift:53-64` 在 scene 进入 active 时调用 `checkIfNeeded()`，并把导入、分享、浏览器、notice 等活动态作为 prompt 的 `blocked` 条件。`Native/NativeUpdateCenter.swift:58-130` 管理自动/手动检查、节流、取消、版本跳过、失败和 prompt 状态；`Native/NativeUpdateClient.swift` 负责 GitHub Release 分页/响应处理；`Native/NativeUpdatePrompt.swift:42-106` 检查 scene/window 可呈现状态、等待 root 可用后，通过 `.sheet(item:)` 呈现详情；`Native/NativeUpdatesView.swift:91-182` 提供版本详情、LCSign 导入和忽略选项。

`Tests/Unit/NativeUpdateTests.swift:27-253` 与 `Tests/Unit/NativeUpdateDiscoveryTests.swift:81-250` 覆盖 SemVer/asset 校验、分页/错误、自动检查节流、偏好恢复、取消重试、stable/prerelease 选择和跳过版本，证明的是状态/数据逻辑，不是 SwiftUI sheet 的呈现与交互。

现有 UI 更新相关覆盖都只验证 UI-test 模式下网络入口被禁用：`Tests/UI/NativeSettingsNavigationTests.swift:79-101` 检查自动检查开关和手动检查按钮，`Tests/UI/NativeSmokeTests.swift:594-612` 只断言设置页可进入及检查按钮不可用。该模式为隔离远程网络而设计，不能走到真实 prompt。没有 UI 测试命中 `NativeUpdatePrompt`、详情页的 `magpie.updates.ignoreOnce` / `ignoreFuture` / LCSign 按钮或 `.sheet` 的阻塞/恢复路径。`ci/test-ios.sh:76-88` 的 iOS 16 旧系统用例列表也没有更新/设置导航 UI 测试。

**建议**：增加不依赖实时 GitHub/当前线上 release 的测试注入方式（临时 `UserDefaults` 加 fixture `NativeUpdateClient` 或等价 debug-test fixture），并补一条 UI 测试覆盖：foreground 自动检查后呈现、已有导入/分享/alert 时延迟再呈现、关闭/忽略本次/忽略以后、详情页可达；将这条测试纳入 iOS 16 legacy smoke。现有生产网络入口仍应保持 UI-test 默认关闭。

### 3. P2（次要覆盖差异）：外观/诊断 UI 用例未进入 iOS 16 legacy smoke

根视图的偏好和效果路径有清楚所有权：`Native/NativeRootView.swift:8-10, 20-31, 64-65` 从 `AppStorage` 读取外观、强调色、动画风格并应用到 root；tab 变更驱动 `NativeToolbarMotionRegistry`。`Native/NativeSettingsView.swift:57-62` 将设置导航到更新、外观和诊断页；`Native/NativeSettingsAppearanceView.swift` 提供偏好控件；`Native/NativeInterfacePreferences.swift` 定义稳定存储值和 Reduce Motion 行为。`NativeToolbarMotion`/偏好单测检查动画类型、Reduced Motion 和关闭动画。

诊断链也能追通：诊断开关调用 `NativeRuntimeLog.setEnabled` 并重置采样；`NativeDiagnosticsRecorder` 只在 active、enabled 且未暂停时启用 CADisplayLink/Timer；`NativeRuntimeLog` 缓存有限的结构化事件，通过 `MagpieDrainDiagnostics` 取出 Core 事件；CoreBridge 的 `IOSSetRuntimeDiagnostics(false)` 会切换 generation 并清空队列。日志导出字段限于时间、level、stage、outcome、状态码、时长，界面声明不包含请求正文、地址、路径或令牌。`Tests/UI/NativeDiagnosticsNavigationTests.swift:4-79` 覆盖悬浮面板、tab 切换、暂停和清空；`Tests/Unit/NativeDiagnosticsTests.swift` 覆盖采样统计；`NativeRuntimeLogTests.swift:7-21` 覆盖已知 Core stage/outcome 解码。

但 `ci/test-ios.sh:76-88` 的旧 runtime 用例没有 `NativeSettingsNavigationTests` 或 `NativeDiagnosticsNavigationTests`；外观 UI 测试 `Tests/UI/NativeSettingsNavigationTests.swift:54-77` 目前证明控件可达，而没有断言设置真正改变 root scheme/accent、重启后保留，诊断 UI 测试也没有在 iOS 16 runtime 执行证据。

**建议**：在更新 prompt 用例之外，至少将外观设置导航与诊断日志/overlay 的代表性用例加入 iOS 16 smoke；若要宣称实际呈现与持久化正确，再补断言颜色 scheme、accent/motion 保存恢复，而不是只断言控件存在。

## 证据边界

- **静态已读**：`project-full.yml`、`project.yml`、`ci/test-ios.sh`；Native 更新/兼容/根视图/工具栏/外观/诊断/日志相关源码；对应 unit/UI tests；已有 `ios16-native-typecheck.json`。
- **本次未执行**：`xcodebuild`、`ci/test-ios.sh`、XCTest、iOS 16 模拟器或真机。父层统一测试尚未回传结果。
- **审阅判断**：当前未确认 Native iOS 16 源码缺陷；但 iOS 16 验证结果仍未闭环，且更新弹窗 UI 覆盖是确定的测试空白。以上两项不能被“单元状态机测试通过”替代。
