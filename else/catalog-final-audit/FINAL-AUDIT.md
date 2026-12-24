# Catalog 最终生产性能测量口径审阅

## 结论

**当前口径不能支持“catalog 生产调用已提速”或生产性能门禁通过。** 可把 `catalog-paired.json` 保留为历史 host-side `IOSWindowPackages` helper 诊断，但它不是 `mobilePlugins` / `mobileRunTool` 的生产调用测量；当前生产 resolver 的隔离 baseline、实际测量驱动与 D4 gate 均未就绪。未运行 benchmark，也未运行 Go/production check。

## 生产调用边界（源码静态审阅）

- `CoreBridge/overlay/mobile_host.go:984-1024`：`mobilePlugins` 读取 `IOSActiveCatalog`，建立一个 `newIOSCatalogResolver`，遍历 entries 并逐项 `resolver.resolve`；之后还可能调用 `mobileTools`/provider runtime。Catalog-resolution-only 区间与整个 plugin enumeration/load endpoint 应分开命名和计时。
- `CoreBridge/overlay/mobile_host.go:1029-1078`：`mobileRunTool` 读取 catalog、扫描匹配 entry，再 resolve 该 entry，然后可能启动/调用 runtime。该路径单次只 resolve 选中的 entry；它不等同于 list/batch resolver。完整 `mobileRunTool` 时间会包括 runtime/tool execution，不能混写成 catalog resolve 时间。
- `newIOSCatalogResolver` 的 registry/root 复用是 resolver 对象生命周期内的；两个生产入口各自建立 resolver。不得把跨 `mobilePlugins`、`mobileRunTool` 或不同调用间的缓存收益计入。
- 另有生产路径仍直接调用 `catalog.Resolve`：`mobile_hooks.go:101,216`、`mobile_provider.go:367`、`ios_usage_host.go:37`。当前 PLAN 仅把 `mobilePlugins` 与 `mobileRunTool` 列为目标调用者；若它们不在此优化范围，应在报告中明确排除。若声称覆盖“所有 CoreBridge catalog 生产调用”，则目前调用者清单不完整。
- `IOSWindowPackages` (`mobile_catalog.go:538`) 当前不在 `mobilePlugins` / `mobileRunTool` 调用链中。它只能作为 legacy-helper diagnostic，不能命名为 production endpoint、host E2E 或 App E2E。

## 测量口径建议

1. 分开报告两个层级：
   - **resolver-only / production-call-shaped**：分别测 list 型遍历解析和单 spec 选择解析；使用与真实入口一致的 entry 过滤、spec 命中位置、off/path 条目和 context。明确是否把 `IOSActiveCatalog` 的读取/JSON decode 纳入区间。
   - **完整 endpoint（可选）**：分别测完整 `mobilePlugins` 与 `mobileRunTool`，包含其真实后续 runtime 行为；不得把这类结果归因成 resolver 自身优化。若没有确定性 runtime fixture，就不要把它当作 resolver gate。
2. 主指标使用 `latency_decrease_percent = 100 * (baseline_p50 - candidate_p50) / baseline_p50`；正数才代表延迟下降。另列 p95 回归和每调用 allocation 回归。速度比 `baseline/candidate` 不等于延迟下降百分比。
3. 每个基线/候选必须使用同一 Go 版本、build flags、fixture 与样本规则；保留每个 raw sample、源 revision、生成源 closure hashes、OS/架构、运行命令和 fixture manifest/hash。基线与候选应在**各自隔离的完整 materialized source tree**运行；不能只从 HEAD 抽一个 wrapper 再放入候选依赖中。
4. 用 T2 生产形状作为主门槛；T0/T1 只诊断，T3 先做正确性/混合边界验证，T4 仅做伸缩与 allocation stress，不推导正常用户收益。12 个样本可做探索性 p50，但不足以稳定支撑 p95 gate；正式 p95 门槛应增加样本/重复块并报告方差，或暂不以小样本 p95 作通过条件。
5. 结果必须注明 host-only / resolver-only / endpoint / device E2E。合成 fixture 没有真实设备 catalog 快照，Linux host 时间不证明 iPhone 绝对时延。

## 当前材料中的阻断项

### 1. 实际生产 resolver runner 与 source preparer 不存在

`PLAN.md` 提到 `check-catalog-production.py` 与 `prepare-catalog-sources.py`，并列出主对话命令；但当前 `else/shared-backend-perf/` 只有 `PLAN.md`、`catalog-workloads.json`、`bench-catalog-paired.py`、`catalog-paired.json`，未找到上述两个脚本。因此计划所述 production resolver 契约/取消/list/single 测量和隔离 baseline source 都不能按文档命令执行。

### 2. D4 生产 gate 尚未进入 workload matrix

`catalog-workloads.json` 定义了 D4 目标 p50 下降 5%（第 44 行附近），但 profile 中没有任何 D4 case。唯一 `performance_gate: true` 的 `production-typical` 是 T2/D2（目标 15%）；T0、T1、T3、T4 都不是 performance gate。因而当前 matrix 没有评估计划声称的 D4 production-context/cancellation gate，不能用 T2/D2 helper 数字替代。

### 3. 当前 paired script 的 baseline 仍会被 candidate 依赖污染

`bench-catalog-paired.py` 将 baseline source 参数读入并检查（约 116-155 行），但实际 benchmark 在 `build/core/source` 中执行（约 470-473 行），且 overlay 明确把当前工作树的 `mobile_catalog.go` 覆盖进去。baseline 只是从 revision 提取 `IOSWindowPackages` 函数体，再插入测试；该函数调用的 `IOSCatalog.ResolveEntries`、registry、manifest/path 等依赖仍来自候选 source。`baseline_source` 没有成为编译/运行 baseline 的 cwd 或 import source，也没有 baseline/candidate 两棵 source 分别运行。因此即使提供 `--baseline-source`，当前实现仍不能证明完整 closure 隔离；`dependency_audit` 的“baseline 文件等于 revision overlay”检查不等于实际运行使用 baseline closure。

### 4. benchmark 结束摘要会引用不存在的字段

生成的 case 字段包括 `baseline_p50_ns`、`candidate_p95_ns`、`latency_decrease_percent_p50`、`allocation_regression_percent` 等（约 540-553 行）；脚本最后的打印却读取 `speedup_baseline_over_candidate_p50`、`candidate_p95_ratio`、`allocation_reduction_percent_p50`（第 586 行），这些 key 未写入 case。若 Go 测量成功，脚本会在报告 JSON 已写出后因缺 key 抛 `KeyError`，使命令仍以失败结束。该静态缺陷应在下一次获准修改脚本时修正并做不运行 benchmark 的静态/单元校验。

### 5. 历史 JSON 仅可作为 helper 诊断

`catalog-paired.json` 是旧 package-count 结果，样本数每档 12，host 为 Linux/aarch64；无当前 T0–T4/D0–D4 workload manifest 归属，也没有 production resolver 或 endpoint 计时。历史 p50（ns/调用）按字段重新表述为延迟下降百分比如下（正数为下降）：

| helper target 数 | baseline → candidate | 延迟下降 |
|---:|---:|---:|
| 1 | 1.198 → 1.237 ms | -3.26%（回退） |
| 2 | 2.359 → 1.584 ms | 32.85% |
| 4 | 4.614 → 2.228 ms | 51.70% |
| 8 | 9.238 → 3.634 ms | 60.66% |
| 16 | 18.320 → 6.184 ms | 66.24% |
| 128 | 199.639 → 44.421 ms | 77.75% |
| 512 | 795.737 → 178.828 ms | 77.53% |
| 1024 | 1755.688 → 392.372 ms | 77.65% |

这些数字不能被称为生产 resolver 收益；大目标数是 stress，且历史 JSON 的 `candidate_source_sha256`（`f27687…`）不同于当前 `CoreBridge/overlay/mobile_catalog.go`（`775862…`），所以也不能视为当前候选 source 的结果。单项 helper 旧结果本身是约 3.26% 回退。

## 本次修复与验证状态

- 修复前：`bench-catalog-paired.py` 的 `profile_literal` 在 line 209 的 f-string 未正确闭合（调用方报告为 unterminated f-string；源代码确认末尾缺少字符串闭合），导致 `py_compile` 无法解析。
- 修复：仅把生成 Go struct 字面量末尾改成合法 f-string 加 `"}"`，未改 production、Native 或 CI。
- 修复后：`PYTHONPYCACHEPREFIX=/tmp/catalog-final-audit-pycache python3 -m py_compile else/shared-backend-perf/bench-catalog-paired.py` **通过**；另用一条 synthetic profile 静态调用 `profile_literal`，得到闭合的 Go struct 字面量。
- benchmark、Go tests、production check、设备测试：**未运行**。当前没有性能新结果，也没有生产性能门禁通过/失败结论。

## 建议的完成顺序

1. 先实现/恢复 source preparer 与生产 resolver runner：对 baseline 和 candidate 分开 materialize、分开编译/运行；保存两侧 closure hashes，并校验关键 caller 形状。
2. 定义 D4 T2 的 list 与 single 两个 production-call-shaped case，提供相同的合成 fixture 与完整 raw samples；明确列入/排除 `IOSActiveCatalog` 读取和 JS/runtime 阶段。
3. 修正摘要字段与 schema 一致性；将每个 case 的 gate 结果建立在明确的实际值、目标、p95 与 allocation 上，禁止以 helper/stress 结果代替 D4。
4. 扩大完整基线/候选静态契约覆盖并保留未运行状态；决定 hooks/provider/usage 这些 `catalog.Resolve` 路径是否属于此优化声明。
5. 新口径实际运行并复核前，只发布“历史 helper diagnostic / host-only / 非生产 gate”；不得写“catalog 生产性能已提升”。
