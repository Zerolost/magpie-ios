# Catalog resolver production probe status

本文件由 `IMPLEMENTATION.md` 和已实现工具取代；旧内容中“脚本不存在”、D2 15% 门槛、候选 source 从 `build/core/source` 复制，以及调用 `ResolveEntriesContext`/`ResolveSpecContext` 作为真实 caller 形状的描述均已过时。

## 当前工具口径

- `prepare-catalog-sources.py`：baseline 默认 `HEAD`，从该 revision 的 CoreBridge 与 pinned `UPSTREAM_SHA` 生成完整 baseline materialized source；candidate 从当前工作树 CoreBridge 与相同 pin 独立生成。准备阶段只写新隔离输出目录，不触碰主 `build/core/source`、`current.txt` 或协调表。
- `check-catalog-production.py`：baseline/candidate 各自在自己的完整 generated source closure 执行独立 Go test overlay。probe 分别模拟 list 型 `mobilePlugins` resolver 区间和 single 型 `mobileRunTool` 命中/resolve 区间；`IOSActiveCatalog` read/JSON decode/Off filtering 在计时外，runtime/tool execution 在计时外。
- T2 D4 gate 覆盖 list/single × warm/cold registry。runner 每次测量创建新 catalog/resolver，不做跨调用 resolver 结果缓存。T3 运行 mixed-boundary correctness；T0/T1 是诊断；T4 stress 仅用于伸缩/分配，不作为普通生产收益证据。
- 主指标是 `latency_decrease_percent = 100 * (baseline_p50 - candidate_p50) / baseline_p50`。D1 简单至少 50%；D2 中等 30–50%（门槛 30%）；D3/D4 困难 5–10%（D4 gate 门槛 5%）。旧 D2 15% 对 production gate 不适用，legacy helper 不再带性能 gate。D4 p95 至少 200 samples/side/case；不足时 gate blocked。

## 运行与状态

准确命令、默认开销、source/hash 审计、CLI 与 not-run 状态见 `IMPLEMENTATION.md`。所有普通运行都使用未存在的新 `--out-dir`；旧 `catalog-paired.json` 不覆盖。`--validate-only` 仅校验 revision/source/schema/fixture，不 materialize、不编译、不测量。

工具已编写，但本子任务没有运行 prepare/materialize、大复制、benchmark、Go test、编译或 build。没有新性能数据，没有生产性能 gate 通过结论，也没有 App/device E2E 结论。主对话负责统一执行与动态验收。
