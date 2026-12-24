# package exports 数组回退与包自引用

## 修复范围与根因

只涉及 `CoreBridge/overlay/mobile_worker.go`、现有 `CoreBridge/overlay/mobile_worker_imports_test.go` 回归夹具，以及本报告。保留既有 `imports` resolver。

旧 target 选择器把 `null` 当成数组的最终匹配项，并把 `../outside...` 这类无效 package target 当成已选结果，后续路径校验直接失败；Node 22 对 exports/imports target 数组会跳过 `null` 与 `ERR_INVALID_PACKAGE_TARGET` 项，继续尝试后续项。另一个缺口是 bare package specifier 只查找 `node_modules`，没有先用最近 package scope 的 `name` + `exports` 做 package self-reference。

当前实现让数组项在选择前按 exports/imports target 规则校验：合法项按序选中，`null`、无匹配条件及无效 target 继续回退；选中的合法相对路径若文件不存在仍会报错，不错误地回退到后续项。导入 alias 保留合法外部包、builtin 与 `#` 目标。普通 package specifier 先检查 importer 最近 package scope；名称相同且声明了 `exports` 时，按该 scope 的 exports 解析自引用。

## Node 22 baseline 与宿主预期

测试夹具要求 `node --version` 为 v22，并通过 Node 22 直接执行同一组文件作为 baseline：`iosNode22Strict` 的结果与 worker stdout 逐字比较。

`TestIOSNode22PackageTargetArrayDifferential` 的 fixture 含 exports 根路径和 wildcard 数组，以及 imports 根路径和 wildcard 数组；各数组从 `null`、非法 `../outside...` 继续到有效相对 target。条件分支同时覆盖 `ios`、`browser` 与 ESM/CJS 的 import/require 条件。Node 22 baseline 与 worker 预期为：

- `src/main.mjs`：`{"root":"export-root","feature":"export-feature","alias":"alias-root","aliasFeature":"alias-feature","condition":"ios-import"}`
- `src/main.cjs`：`{"root":"export-root","feature":"export-feature","alias":"alias-root","aliasFeature":"alias-feature","condition":"ios-require"}`

`TestIOSNode22PackageSelfReferenceDifferential` 以 `src/package.json` 中的 `name: self-fixture` 和 exports 解析自身包名：

- `src/main.mjs` 的 Node 22 baseline 与 worker 预期：`esm-self`
- `src/main.cjs` 的 Node 22 baseline 与 worker 预期：`cjs-self`

另外，已在 Node v22.23.4 上实际检查数组语义：`["./missing.cjs","../outside.cjs","./ok.cjs"]` 命中第一个语法有效 target 后报 `MODULE_NOT_FOUND`（不会因文件缺失回退）；`[null,"../outside.cjs","./ok.cjs"]` 输出 `ok`。这与本实现只跳过 null/无效 target、而不对已选中的缺失文件做 fallback 一致。

## 验证记录

- 修复前真实 Node 22 差分运行中，Node reference 成功执行；数组与自引用四个宿主子用例均在 worker 启动阶段失败（`iPhone runtime failed ...`），记录了回归红灯。
- 修复后曾启动同一差分测试，但 Node 22 reference 子进程在 `TestIOSNode22PackageTargetArrayDifferential/src/main.mjs` 被系统终止（`signal: killed`），因此本次没有修复后宿主对照结果，**不声称 Go/Node 差分通过**。
- 静态检查：`gofmt -d CoreBridge/overlay/mobile_worker.go` 无差异；目标文件 `git diff --check` 无 whitespace 错误。
- 默认系统 Go 为 1.23.9，而 staging module 声明 Go 1.26.8；复测应使用可用的 Go 1.26.8 toolchain。没有构建 iOS 产品、推送或出包。

## 主对话复测命令

在仓库根目录准备 staging 后运行。准备仅生成测试所需的 Go 源树，不是 iOS 产品构建：

```sh
python3 CoreBridge/prepare.py
cd build/core/source
go version
go test -tags nogui ./internal/plugin -run 'TestIOSNode22Package(TargetArray|SelfReference)Differential' -count=1
```

同时确认 `node --version` 为 v22。接受条件是以上四个 ESM/CJS 子用例通过，并且输出分别精确匹配本报告中的 Node 22 baseline；在主对话完成该复测前，修复后差分状态仍为未验证。
