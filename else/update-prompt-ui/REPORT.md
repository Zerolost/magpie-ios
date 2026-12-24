# 自动更新弹窗确定性 UI 集成覆盖

## 静态结论

已按真实调用链补上离线 fixture、真实 prompt/detail 的 UI 测试、夹具与时钟单测，以及 iOS 16 legacy smoke selector。**只完成源码/文本审阅；没有运行测试，不能称为通过。**没有执行 prepare、XCTest、Swift 编译、构建或 CI，也没有提交/推送。

原生 Native 工程 `project-full.yml` 已设 iOS deployment target 16.0，本次未改 project/version。测试 fixture 编译条件限定 `DEBUG && targetEnvironment(simulator)`；运行时还必须同时满足 `MAGPIE_UI_TEST=1` 和唯一、完整、可解析的 fixture 参数。普通 UI-test 仍通过原构造器得到 `isUITest=true`，继续禁用更新检查与网络。

## 真实生产链路与边界

`NativeRootView` 持有一个 `NativeUpdateCenter`，scene 初始 active 或重新 active 时调用 `checkIfNeeded()`。中心继续执行原有自动开关、15 分钟 attempt 和 6 小时 success 冷却，再走原生 `NativeUpdateClient` 的 release 解码、正式版筛选、跳过版本过滤及 prompt 状态。`nativeUpdatePrompt` 监听该状态，并保留 scene/window 可用检查、已有 presentation 阻塞及真实 `.sheet`。呈现内容仍是生产 `NavigationStack` / `NativeUpdateDetail`，包含现有 detents、拖动指示器和关闭 toolbar；没有用测试页替换 prompt。详情页按钮仍调用 `dismiss(_:choice:)`：关闭只清 prompt；忽略本次写入所选 release tag；忽略以后关闭自动检查。测试分别验证这些 UI 路径与后续结果。

测试 transport 完全本地构造与校验一个 GitHub-shaped `URLRequest`/HTTP response；它不调用 URLSession、不连接 GitHub。测试使用 UUID 隔离的 UserDefaults suite 与注入时钟；前台场景开始时将既有两个 throttle 时间设为“最近”，经真正 scene background/active 生命周期推进测试时钟，避开等待真实 6 小时。生产默认时钟仍是 `Date()`，正常 client 和业务语义不变。

## 修改文件

- `Native/NativeUpdateUITestFixture.swift`（新增）：严格 DEBUG/模拟器/既有 UI-test marker/专用参数门禁；本地 fake release transport；隔离偏好与时钟；root 工厂只在 fixture 全部有效时注入，否则走原构造器。
- `Native/NativeUpdateCenter.swift`：增加默认 `Date()` 的主线程时钟依赖，attempt/success/cooldown 都读同一时钟，供确定性 fixture 驱动；阈值与判断未改。
- `Native/NativeRootView.swift`：只将 center 创建改为 fixture-aware factory，并在模拟器 DEBUG 中转发 scene 变化给测试时钟；生产 active 自动检查与 blockers 保持不变。
- `Native/NativeUpdatePrompt.swift`：为真实关闭按钮增加稳定 accessibility identifier。
- `Native/NativeUpdatesView.swift`：为真实完整 notes Text 增加 accessibility identifier。文件中的外观/Reduce Motion 变化在任务开始前已存在，本次没有调整或回退。
- `Tests/UI/NativeUpdatePromptTests.swift`（新增）：6 个 UI 用例：root 自动发现并到达真实详情；foreground 在 cooldown 过后自动发现；真实 Magpie alert 阻塞并在解除后呈现；关闭；忽略当前版后下次启动呈现新版本；忽略以后后自动关闭但手动检查仍可用。复用生产 prompt/detail 与已有设置导航。
- `Tests/Unit/NativeUpdateUITestFixtureTests.swift`（新增）：验证隔离模式、完整且唯一的参数、场景/release 白名单，以及注入时钟维持 attempt 15 分钟和 success 6 小时边界。
- `ci/test-ios.sh`：iOS 16 legacy smoke 加入确实存在的三个 prompt 生命周期/详情用例、外观设置和诊断 overlay 用例；原 smoke 仍保留。
- `else/update-prompt-ui/REPORT.md`：本报告。

任务开始时工作树已有多处用户改动（包括 NativeRootView、NativeUpdateCenter、NativeUpdatesView 和 CI 外的 CoreBridge/workflows 等）。本次保留其既有内容；没有修改 CoreBridge、`bun_compat.js`、project/version、workflows 或其他无关路径。

## 覆盖与未覆盖

新增 UI 断言覆盖：弹窗的 release tag/完整说明可见；LCSign action 与两个 ignore actions 可达；prompt 关闭后自动检查仍开启；跳过的 v2.0.17 不挡住下一次 v2.0.18；关闭自动检查跨启动保留且手动检查仍可触发同一详情；存在真实 alert 时 prompt 不抢占，alert 解除后再出现。普通 UI-test 网络禁用行为由原分支保留，新增参数单测验证 fixture 不会在缺标记、标记错误、缺参数、重复参数或未知值时启用。

未逐个通过实际 UI 操作验证 import/share/browser/incoming sheet 阻塞（它们仍共享生产 `blocked` 状态）；没有点击或启动外部 LCSign；没有验证远端 GitHub、实时节流、图像快照、动态字体/VoiceOver/动画时序或真机行为。目标设置为 iOS 16.0+，且没有新增需 iOS 17 的 API；但本次没有编译或运行任何 iOS 16 runtime，尤其**不能宣称 16.0 实机/模拟器已验证**。实际 UI assertion、fixture 运行及 Swift 类型兼容均待主对话执行命令。

## 审阅证据与主线程命令

静态审阅确认 CI 引用的 selector 与源文件中的测试名一致；新增代码没有注释。对已跟踪的本任务改动运行了 `git diff --check -- <相关文件>`，未见 whitespace 输出；未对未跟踪文件执行编译或测试。

主对话完整验证命令（此处仅提供命令，**本子任务没有运行**）：

```sh
cd /var/minis/workspace/magpie-ios && bash ci/test-ios.sh
```

该脚本会先在主模拟器执行完整 `MagpieFull` XCTest，然后在可用 legacy runtime 跑 iOS 16 smoke；若没有 iOS 16.0 runtime，它会按脚本既有行为标明较高 minor/未覆盖，不应据此宣称 16.0 已实测。
