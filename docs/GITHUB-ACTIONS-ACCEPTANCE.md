# GitHub Actions 全量验收

入口为 `.github/workflows/ios-acceptance.yml`。推送和 Pull Request 对项目源、CI 脚本或 catalog 基准工具的改动执行验收；`workflow_dispatch` 可按 suite 选择工作，并可额外请求 Native 模拟器测试。所有 checkout 只读，不写入 token 凭据。

## 工作流任务

| Job | 触发 | 验收内容 |
| --- | --- | --- |
| `modules` | 默认全量；手动可单独选 `modules` | 按 [模块清单](../ci/acceptance/modules.sh) 比较 Node 22 和 iOS 运行时行为 |
| `full-tests` | 默认全量；手动可单独选 `full` | 调用仓库原有 `ci/full/test-plugins.sh` 全量包门，涵盖 plugin/runtime、gateway、provider、GUI、library、web share 和 netproxy 等明确列出的测试 |
| `performance` | 默认全量；手动可单独选 `performance` | library 算法样本、isolated production-shaped catalog T2 gate，以及 byte-search workload 证据 |
| `native-static` | push/PR 默认运行；手动选择 `all` / `full` 或勾选模拟器时运行 | 对 `Native`、`MagpieApp`、`MagpieShare` 和 `Tests` 的 Swift 文件运行 `swiftc -parse`；解析并检查 XcodeGen 项目目标、嵌入关系、source paths 和 property lists |
| `native-simulator` | 仅手动运行并勾选 `native_simulator` | 在 macOS 上构建 pinned Go core / `MagpieFull` 项目并调用 `ci/test-ios.sh` 运行 simulator unit/UI gate |

Linux Go jobs 各自使用完整 Git 历史、Node.js `22.23.4`、`UPSTREAM_SHA` 锁定的 Go 工具链，以及 `CoreBridge/prepare.py` 生成的 `build/core/source`。`full-tests` 是原有完整入口，而非只运行模块用例；这些 package gate 不依赖 Native simulator job。

## 构建完整 IPA

[完整构建](../.github/workflows/ios-full.yml) 在插件、性能、体积和模拟器检查全部通过后运行 `ci/full/package.sh unsigned`。下载与运行编号和尝试次数对应的 `magpie-full-unsigned-<run_id>-<run_attempt>`，按 [签名指南](../ci/full/SIGNING.md) 安装。该流程不签名，也不创建 Release。

## 性能对照

[性能脚本](../ci/acceptance/performance.sh) 自动选取对照版本：

- push 使用 `github.event.before`；新分支 push 的全零 before 值回退到 `HEAD^`。
- Pull Request 使用 PR base commit SHA。
- 手动 dispatch 使用 `catalog_baseline` 输入，默认 `HEAD^`；可填本地可解析的 commit、tag 或 ref。
- 如果所选基线不兼容旧版调用方式，脚本会检查备用基线。请在产物中对照 `catalog-baseline-requested.txt` 和 `catalog-baseline-source.txt`，以后者为准。

性能结果只反映测试机上的目录解析耗时和内存分配，不能用来推断真机帧率。

## 产物

- `ios-module-acceptance-*`：`build/acceptance/modules` 和 Go JSON 测试日志摘要。
- `ios-full-package-acceptance-*`：`build/full/tests/plugins.jsonl`、`plugin-summary.json` 与准备 manifest。
- `ios-performance-acceptance-*`：library/buffer 原始证据、`build/acceptance/performance`、catalog source preparation manifest/log，以及 catalog runner 的 `report.json`、`raw-samples.jsonl` 与 Go JSON logs。
- `ios-native-simulator-*`：`build/full/tests` 结果和可用截图。

## 本地复现

在有网络、Node 22 和上游声明 Go 版本的环境中，从仓库根目录运行：

```sh
bash ci/full/prepare.sh source
python3 CoreBridge/prepare.py
bash ci/acceptance/modules.sh
bash ci/full/test-plugins.sh
CATALOG_BASELINE=HEAD^ bash ci/acceptance/performance.sh
```

`native-static.sh` 和 `ci/test-ios.sh` 需要 macOS/Xcode；后一项还需先运行 `bash ci/full/prepare.sh build`。本地 performance run 会在 `else/shared-backend-perf/runs/` 创建新的独立目录，重复执行不会覆盖已有 run。
