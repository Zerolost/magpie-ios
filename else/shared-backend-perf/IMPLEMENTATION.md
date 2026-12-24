# Catalog production-shaped resolver 工具

## 产物和口径

- `prepare-catalog-sources.py`：默认 baseline 为本地 `HEAD`（当前审计时为 `4505253`），从所选 revision 的 `CoreBridge` 与 `UPSTREAM_SHA` 快照生成 baseline；从当前工作树快照生成 candidate。两者各自运行其版本的 `CoreBridge/prepare.py`，使用同一个 pinned upstream SHA。所有输入与 materialized source 都在新的隔离目录，绝不写 `build/core/source`、`current.txt` 或协调表。
- `check-catalog-production.py`：在两个完整 materialized tree 中分别 overlay 同一 fixture/probe 模板、用同一 Go executable、build flags 与样本规则运行。T2 默认生产 gate 覆盖 `mobilePlugins` list-shaped 和 `mobileRunTool` single-shaped resolver call，以及 warm/cold registry 两种模式。每次 resolver probe 都新建 catalog/resolver；没有跨调用 resolver 结果缓存。
- 计时排除 `IOSActiveCatalog` 的存储读取、JSON decode 和 Off 过滤；这段由确定性 fixture 在计时区间外提供。计时包括 resolver 内 `readIOSRegistry`（按 warm/cold 模式），包括 resolver close；不包含 provider 分类、HTTP、`mobileTools`、JS/runtime 或 tool execution。未执行真实 production endpoint、App 或设备 E2E；`mobile_hooks.go`、`mobile_provider.go`、`ios_usage_host.go` 的其他直接 catalog caller 不在本 gate 声明中。
- T3 mixed contract 检查 npm/git/path/off、missing spec、registry 失败隔离及 package/path symlink；candidate 另测 list/single cancellation。T0/T1 是诊断，T4 是 stress/伸缩与分配边界，不代表普通生产收益。
- `latency_decrease_percent = 100 * (baseline_p50 - candidate_p50) / baseline_p50`。D1 简单目标至少 50%，D2 中等目标 30–50%（门槛 30%），D3/D4 困难目标 5–10%（T2 D4 门槛 5%）。旧 D2 15% 仅为不适用的 legacy helper 目标；legacy profile 已取消 gate。T2 gate 的 p95 至少需要每侧每 case 200 个样本；较少样本仅可报告探索性 p95，gate 为 blocked，不会冒充稳定。

## 精确使用命令

建议从仓库根目录运行。每次输出都必须是未存在的新目录；不要把 `--out-dir` 指到主 source tree。

```sh
cd /var/minis/workspace/magpie-ios
RUN_ID="$(date -u +%Y%m%dT%H%M%SZ)-$$"
SRC="else/shared-backend-perf/runs/catalog-sources-${RUN_ID}"
OUT="else/shared-backend-perf/runs/catalog-production-${RUN_ID}"

python3 else/shared-backend-perf/prepare-catalog-sources.py \
  --baseline HEAD \
  --out-dir "$SRC"

python3 else/shared-backend-perf/check-catalog-production.py \
  --prepared-dir "$SRC" \
  --validate-only

GOTOOLCHAIN=local python3 else/shared-backend-perf/check-catalog-production.py \
  --prepared-dir "$SRC" \
  --samples 200 \
  --tiers T2 \
  --out-dir "$OUT"
```

`--validate-only` 只验证 baseline/candidate caller 形状、workload schema、fixture 定义、prepared source/hash 与 upstream pin，不 materialize、不编译、不运行 Go test、不测量，也不创建 run 输出目录。可指定 `--baseline <本地 revision>`、`--workloads <json>`、`--go <executable>`。`--samples N` 支持 1–10000；默认 200。`--tiers T0,T1,T2,T3` 可跑诊断/混合档；`T4` 只有显式指定才运行 stress。若省略 `--out-dir`，脚本创建带 UTC 时间戳的新目录；既有目录一律拒绝覆盖。若 baseline 缺少必需 legacy production caller/resolver 形状、pinned upstream 不一致、probe/source closure 不完整或 hash 漂移，脚本返回 blocked/nonzero，不产生 pass。

## 默认开销与隔离审计

准备阶段需一次 shallow pinned upstream fetch/checkout、两个 staged CoreBridge 输入快照、两个完整 materialized source tree；磁盘实际占用取决于 pinned upstream，另有两侧 source hash 扫描。不会复制或改写主 `build/core/source`。Runner 默认 T2 为 list/single × warm/cold × 200 samples/side；按 50 样本块交替 AB/BA，分别运行两棵 source。baseline/candidate 使用独立 `GOCACHE`，相同 Go executable 与 `GOTOOLCHAIN=local`、`GOFLAGS=-mod=readonly`、`-tags=nogui -vet=off -count=1 -timeout=12m`。T4 1024 packages 会显著增加 fixture 建立和 resolver 操作量，应单独运行并只解读为 stress。

每次 prepare 保存 `prepared.json`、baseline/candidate prep logs、两侧 staged input tree hash、完整 materialized closure hash、catalog/caller/go.mod hash、pinned upstream 与 caller contract。Runner 保存 `report.json`、`raw-samples.jsonl`、逐 block 的完整 `go test -json` 日志、命令与 env override。runner 执行前后复核 generated closure hash。所有结果写在新 run dir，不改旧 `catalog-paired.json`。

## 状态

本子任务只编写工具和文档；没有执行 source preparation/materialization、大复制、benchmark、Go test、编译或 build。现有历史 `catalog-paired.json` 不变；legacy helper 末尾摘要改为读取已生成的 `latency_decrease_percent_p50`、`p95_regression_percent`、`allocation_regression_percent`，保留 legacy diagnostic 命名。Go/toolchain、runner 和 source materializer 的动态验证由主对话统一运行。此 host probe 不是 App/device E2E 证据。
