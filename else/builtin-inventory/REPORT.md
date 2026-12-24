# Node 22 builtin inventory：主运行时 / Worker 差分测试

## 范围与限制

本次只新增：

- `CoreBridge/overlay/mobile_builtin_inventory_test.go`
- `else/builtin-inventory/REPORT.md`

未修改 `bun_compat.js`、`mobile_node.go`、Worker / Native / CI、工程文件或其他测试文件；未运行测试、构建、推送、发布。工作区本来就有其他未提交改动，本报告只描述本次新增文件。

## 测试设计

`TestIOSNode22BuiltinInventoryMainWorkerDifferential` 在测试运行时通过已有 `iosNode22` helper 调用本机 Node 22：

1. 从 `require('node:module').builtinModules` 取得 Node 22 参考集合，拒绝带 `node:` 前缀的清单项，并确认参考集合包含 `child_process`、不包含宿主专属的 `bun`。
2. 在主插件 runtime 与 Worker 各执行同一段 probe。probe 读取 `module.builtinModules`，对每个 Node 22 名称分别检查裸名和 `node:` 前缀的 `module.isBuiltin` 及 `require`，并记录 `require('bun') === Bun` 与 `module.isBuiltin('bun')`。
3. 主 runtime 的 probe 通过 `mobileLoad` / `mobileVM.call` 运行；Worker probe 通过现有 `iosWorkerFixture`、`startWorker("run", ...)` 运行，避免把主 runtime 的结果误当作 Worker 结果。
4. 将 JS inventory 与当前 Go allowlist `iosWorkerNodeModules` 对照：Worker 必须逐项一致，主 runtime 必须逐项一致并只多 `child_process`；两边不得出现 Node 22 清单之外的名称或重复项。
5. 断言每个 inventory 中的裸名与 `node:` alias 都被 `isBuiltin` 和 `require` 接受；`bun` 不属于 builtin inventory，但 `require('bun')` 仍返回宿主 `Bun`。最后显式断言 main-only 差分恰好是 `child_process`，Worker 不得反向多出模块。

当前源码 allowlist 的预期形状是 Worker 33 项、主 runtime 34 项（主 runtime 仅比 Worker 多 `child_process`）。数量不是硬编码基线，实际断言以 Go allowlist 和 Node 22 参考集合的逐项差分为准，因此后续意外增删会在测试中给出 missing / extra 名称。

## 失败信号

- Node 版本不是 `v22.*`：已有 `iosNode22` helper 跳过该差分测试。
- JS `builtinModules` 与 Go allowlist 不一致：报告缺失和额外名称。
- 任何非 Node 22 名称、重复项、`node:` 清单项或错误的 main/Worker 差分：测试失败。
- `bun` 被错误地列为 builtin，或宿主 `bun` 入口消失：测试失败。

## 验证状态

按委托约束，本次没有执行 Go test、构建、CI、模拟器或真机验证。主对话负责统一运行测试并记录实际结果；本报告不把静态新增文件当作已通过的运行时验证。
