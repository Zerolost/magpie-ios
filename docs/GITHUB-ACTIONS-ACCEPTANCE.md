# GitHub Actions 全量验收

入口为 `.github/workflows/ios-acceptance.yml`。推送和 Pull Request 对项目源、CI 脚本或 catalog 基准工具的改动执行验收；`workflow_dispatch` 可按 suite 选择工作，并可额外请求 Native 模拟器测试。所有 checkout 只读，不写入 token 凭据。

## 工作流任务

| Job | 触发 | 验收内容 |
| --- | --- | --- |
| `modules` | 默认全量；手动可单独选 `modules` | 26 项 Node 22 / iOS module differential contracts（包含 4 项 issue #1 重试回归），要求每个指定顶层测试均通过 |
| `full-tests` | 默认全量；手动可单独选 `full` | 调用仓库原有 `ci/full/test-plugins.sh` 全量包门，涵盖 plugin/runtime、gateway、provider、GUI、library、web share 和 netproxy 等明确列出的测试 |
| `performance` | 默认全量；手动可单独选 `performance` | library 算法样本、isolated production-shaped catalog T2 gate，以及 byte-search workload 证据 |
| `native-static` | push/PR 默认运行；手动选择 `all` / `full` 或勾选模拟器时运行 | 对 `Native`、`MagpieApp`、`MagpieShare` 和 `Tests` 的 Swift 文件运行 `swiftc -parse`；解析并检查 XcodeGen 项目目标、嵌入关系、source paths 和 property lists |
| `native-simulator` | 仅手动运行并勾选 `native_simulator` | 在 macOS 上构建 pinned Go core / `MagpieFull` 项目并调用 `ci/test-ios.sh` 运行 simulator unit/UI gate |

Linux Go jobs 各自使用完整 Git 历史、Node.js `22.23.4`、`UPSTREAM_SHA` 锁定的 Go 工具链，以及 `CoreBridge/prepare.py` 生成的 `build/core/source`。`full-tests` 是原有完整入口，而非只运行模块用例；这些 package gate 不依赖 Native simulator job。

旧 queueMicrotask 版本的 `process.nextTick` 严格 Node22顺序差分曾真实失败。随后新增 MoeJS priority queue patch 和 host hook，但该 patch 尚未由 Go/mobileVM/Worker 重新验证；因此当前模块门禁结果是 **not run/unknown**，不是旧红灯可直接外推，也不是已修复通过。Actions 会保留并运行完整严格断言，报告真实结果。
`ios-full.yml` 出包 workflow 还会在 archive/package 前执行同一 production T2 gate。push 使用 `github.event.before`；手动运行时必须提供 `catalog_baseline`（默认 `HEAD^`），不会拿候选自身作 baseline。只有 plugin、production performance、size、simulator 全部成功才会调用 `ci/full/package.sh unsigned`；该 workflow 只上传 unsigned IPA、SHA256 和 manifest，不签名、不创建 Release。


production-shaped catalog runner 使用 `else/shared-backend-perf/prepare-catalog-sources.py` 和 `check-catalog-production.py`，不再调用 legacy `ci/full/bench-catalog.py`：

- push 使用 `github.event.before`；新分支 push 的全零 before 值回退到 `HEAD^`。
- Pull Request 使用 PR base commit SHA。
- 手动 dispatch 使用 `catalog_baseline` 输入，默认 `HEAD^`；可填本地可解析的 commit、tag 或 ref。
- 基线与候选分别从其 `CoreBridge` / `UPSTREAM_SHA` 版本生成隔离 source tree；两个树使用相同 pinned upstream、Go executable 和测量参数。baseline 与 candidate 不写入主 `build/core/source`。

Catalog gate 运行 T2 production-typical resolver 的 list/single × warm/cold 四种调用形状，每侧每 case 200 个 AB/BA 样本。runner 会检查返回值等价、混合边界、candidate cancellation、延迟目标、p95 与分配回归；验证器还确认 baseline/candidate revision、来源 hash 和每组原始样本完整。输出是 resolver-only host evidence，不代表真实设备/App E2E，也不覆盖其他未列出的直接 catalog caller。

## 其他性能证据

- `ci/full/bench-mobile.py`：以 `UPSTREAM_SHA` 为基线的 library 算法差分，8 个 workload、每项 12 轮原始样本与 parity。
- `ci/full/bench-buffer.mjs`：`repeated-prefix`、`binary` 两种 byte-search workload，固定旧实现 SHA `094453baa896007a377244a54767fe91ba7e768a` 与当前候选各 21 个样本。该基准的固定参考实现与 catalog 的事件基线用途不同。
- 验证器不将 GitHub runner 的绝对 wall-clock 或 buffer 单次 speedup 当作硬门槛；catalog 的指定 production gate 由隔离 runner 按 workload 阈值判定。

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
