# process / path / os 高频模块兼容缺口审计

## 审计结论

模块**名称**已经纳入 worker allowlist，并通过 `node:` / bare ID 映射：`mobile_node.go:8-15`；`bun_compat.js:3762-3771` 将 `process`、`path` / `path/posix` / `path/win32`、`os` 指向兼容对象。当前短板主要是**模块内行为完整度**，不是 `require()` 是否能找到模块：`process` 是极薄且冻结的 facade；`os` 有多项显式 `ENOTSUP` 和未实现成员；`path` 的常见 POSIX/Win32 API 覆盖最完整，明确缺少 Node 22 的 `matchesGlob()`。

## 缺口与优先级

### 1. process：常用 API 面与 Node 语义不匹配（高）

`bun_compat.js:1822` 的 `process` 仅提供 `platform`、`arch`、`cwd()`、空且冻结的 `env`、`execPath`、`argv`；仅 worker 分支提供 `stdout` / `stderr`。流对象见 `bun_compat.js:989`，只有 `write(value)`。因此 Node 常见的 `process.nextTick()`、`process.exitCode`、`process.version` / `versions`、`process.on()` / `once()`、`stdin`、`hrtime()`、`uptime()` 等都不存在。`Object.freeze(process)` 也使 `process.exitCode = ...` 无法保存（严格模式会抛错，非严格模式会被忽略），与 Node 中可写的 `exitCode` 不同。`env` 不只是暂时为空，而是冻结对象；写入、删除环境变量均不兼容。worker 的 `argv` 来自 worker 参数，main runtime 则固定为 `[execPath]`。

现有 `mobile_node_test.go:253-270` 的 `assert-os-path` 只核对 `platform`、`env` 为空、可用的 cwd/路径组合，并明确验证若干 `os` 方法抛 `ENOTSUP`；没有对 process API 做 Node 22 差分。`mobile_builtin_inventory_test.go:88-184` 只验证内建模块名、`isBuiltin` 与 require 入口，不证明 `process` 导出面完整。

**建议：**优先补齐最常触发依赖分支的 `process.nextTick` 与可写 `exitCode`，并加小型 Node 22 行为探针。`env`、事件监听、stdin/stdout 等涉及隔离与宿主生命周期的差异应明确为 sandbox 契约；不要为了表面兼容暴露宿主环境变量或伪造 IO。

### 2. os：多个常用宿主查询被硬拒绝，且常量面偏窄（中）

`bun_compat.js:1511-1519` 明确将 `tmpdir()`、`hostname()`、`release()`、`version()`、`cpus()`、`totalmem()`、`freemem()`、`uptime()`、`networkInterfaces()`、`userInfo()` 设为统一抛 `ENOTSUP`。可用的主要是 `homedir()`、`platform()`、`arch()`、`type()`、`machine()`、`endianness()` 与 `EOL`。`os.constants` 只列少量 errno（`ENOENT`、`EACCES`、`EEXIST`、`ENOTDIR`、`EISDIR`、`EINVAL`、`EROFS`、`ENOTSUP`）和 `SIGINT` / `SIGTERM` / `SIGKILL`；Node 22 其余常见信号/错误常量及 `availableParallelism()`、`devNull`、`loadavg()`、`getPriority()` / `setPriority()` 等成员也没有出现在对象上。

`os.tmpdir()` 是高频依赖入口，但目前明确不可用；如果后续开放，必须与真实可写的 sandbox 临时目录配套，不能只返回一个看似有效、实际无法写入的路径。CPU、内存、网络和用户信息可能是有意的隐私/平台限制，不宜简单仿造。现有测试覆盖的是“所列查询拒绝”而非 Node 22 API 差分；`mobile_lowcost_node_test.go:9-35` 的差分仅涉及 `console`、`constants`、`sys`、`punycode`，不能视为 `os` 覆盖。

**建议：**先把安全、确定性可提供的 os 成员与受限的宿主信息分组；为 `ENOTSUP` 边界和 `os.constants` 建契约测试。`tmpdir` 只有在确认 sandbox 临时存储语义后再决定支持，不要以固定伪值掩盖缺失。

### 3. path：主体覆盖较广，Node 22 `matchesGlob()` 是已知缺口（低 / 有意边界）

`bun_compat.js:1228-1504` 实现 POSIX 与 Win32 的 `normalize`、`isAbsolute`、`join`、`resolve`、`relative`、`dirname`、`basename`、`extname`、`parse`、`format` 和 namespaced-path 方法；默认 `path` 指向 POSIX（`1504`），并暴露 `posix` / `win32`。但三个对象都没有 Node 22 的 `matchesGlob()`。`mobile_path_win32_node22_evidence.md:1-40` 已把它列作明确不实现的边界；此处是功能差异，不是误报。Win32 解析是词法操作，并不表示存在 Windows 文件系统。drive-relative `resolve()` 使用 sandbox cwd（`/data` 或 `/package`），与桌面 Node 的宿主 cwd 差异也是已记录的有意行为（证据文件 `:33`）。

测试方面，`mobile_path_win32_test.go:22-109` 有较丰富的 POSIX/Win32 固定向量与 alias 断言；`mobile_module_diff_test.go:102-139` 的 Node 22 runtime 差分只覆盖 POSIX `normalize`、`relative`、`basename` 等少数操作，并未覆盖整个 path API 或 `matchesGlob()`。

**建议：**现有核心 path 可视为覆盖较好；若目标是 Node 22 公共 API 兼容，单独决策是否实现 `matchesGlob()`，并对 POSIX/Win32 的 pattern、转义和边界做 Node 22 差分。不要把这一项与 path 核心路径运算的正确性混为一谈。

## 测试审计建议

- 当前 Node 22 builtin inventory 证明的是模块 ID / allowlist 一致性，不是 process/path/os 的 API 完整度。
- process 与 os 缺少直接 Node 22 differential；但 host 信息、`process.env` 等应按产品 sandbox 契约断言，不能盲目要求宿主值完全一致。
- path 已有强于 smoke test 的固定向量；补测试应集中在 `matchesGlob()`（若纳入范围）及 Node 22 当前差异，而非重复已有的 normalize/join/parse 基础样例。
- **未运行测试**：按主对话统一测试要求，本审计只静态读取源码、测试与 Node 22 path 证据记录。

## 证据与边界

- 静态实现：`CoreBridge/overlay/mobile_node.go:8-15`；`CoreBridge/overlay/bun_compat.js:989, 1228-1504, 1510-1519, 1822, 3762-3771`。
- 现有测试：`CoreBridge/overlay/mobile_node_test.go:253-270`；`mobile_module_diff_test.go:102-139`；`mobile_path_win32_test.go:22-109`；`mobile_builtin_inventory_test.go:88-184`；`mobile_lowcost_node_test.go:9-35`。
- Node 22 path 证据记录标明参考版本为 22.23.4，并明确注明 `matchesGlob()` 未实现及 cwd 差异：`CoreBridge/overlay/mobile_path_win32_node22_evidence.md:1-40`。
- 仓库审计开始时已有未提交改动；`bun_compat.js` 正由其他代理唯一写入。本报告只读，未触碰生产源码、测试、Native 或 CI。文件有并发改动风险，集成前应按最终合并版本复核上述 API 清单与定位行号。