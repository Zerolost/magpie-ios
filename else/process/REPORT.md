# process 高频子集：nextTick、exitCode 与版本边界

## 实现

范围仅包括 `CoreBridge/overlay/bun_compat.js` 和本报告、`mobile_process_node_test.go`。

- `process.nextTick(callback, ...args)` 当前通过宿主 `mobileIO('nextTick', callback)` 入队，MoeJS Realm 使用独立 priority queue；预期在每个 Promise-job checkpoint 开始前 drain 已有 nextTick；若在 Promise reaction 内排入，则先完成当前 FIFO 的 Promise jobs，再 drain priority callbacks，贴近 Node 22 的 observed order。该新实现尚未由 Go/mobileVM 测试确认，不能称 Node-compatible。
- 非函数 callback 同步抛 `TypeError`，`error.code === 'ERR_INVALID_ARG_TYPE'`；这部分已加入严格差分，但尚未由 Go/mobileVM 测试确认。
- nextTick callback 自身抛错时不吞掉异常：清空本批剩余 queue、恢复 scheduler 状态并重新抛出；新增主 VM/Worker 异常边界夹具，但未运行。没有 `process.on('uncaughtException')`，不声称 Node 的 uncaught-exception handler / 进程生命周期语义完整等价。
- `process.exitCode` 是受冻结 process 对象上的 accessor；数字和可解析数字字符串可读写，`null` / `undefined` 清空，非数字类型抛 `ERR_INVALID_ARG_TYPE`，非整数抛 `RangeError` / `ERR_OUT_OF_RANGE`。它只保存当前 JS sandbox 的退出码值，不终止 App/Worker，也不映射为宿主工具或 iOS 进程的真实 exit status。
- `process.version`、`process.versions` 有意不提供，也不创建伪 Node/V8 版本号。当前宿主元数据只真实提供 executable path 与 architecture，没有可供该 API 映射的 Node 或 JavaScript engine version；Node 22 是差分参考基线，不代表本机 runtime 版本。测试将缺省且无 own property 作为稳定 sandbox 契约。
- 保留原本冻结的 process 与空且冻结的 `process.env`；没有增加 pid、stdin、process events、任意进程操作或其他宿主暴露。

## 差分夹具

`TestIOSNode22ProcessNextTickExitCodeDifferential` 将同一确定性行为 probe 分别与 Node 22 参考输出、主 runtime、Worker 比较，覆盖 bare / `node:` process 对象身份、nextTick 参数和返回值、初始/写入/重置 exitCode、属性 descriptor、错误名称与 code，以及完整的同步/嵌套/Promise 内交错顺序。该测试保留完整 Node 22 输出比较，当前候选已知在顺序字段上不等价，预期需要主线程记录红灯；不得更改基线或删减顺序断言来凑通过。版本字段的 sandbox-specific 缺省约束及 `process` / `env` 冻结约束在主 runtime 和 Worker 各自断言，不拿它们冒充 Node 等价。

另有两个异常夹具：主 VM 中 nextTick 回调抛错必须失败当前调用，并允许后续调用成功；Worker 脚本中 nextTick 回调抛错必须使 worker tool call 失败。该断言验证宿主边界上的异常传播，不声称有 Node `uncaughtException` handler 行为。

## MoeJS 调度实现与未验证项

- `CoreBridge/mobile_moejs.py` 针对 pinned `github.com/MoeForge/moejs@v0.1.0` 严格核对 source anchors，在隔离生成树中加入 Realm priority job queue；`engine/jobs.go` 排空已有 Promise FIFO 后再 drain 本批 nextTick priority，并在每个 job 边界检查 interrupt。`drop`/错误清理及 memlive roots 已增加 priority queue 支持。
- `CoreBridge/overlay/mobile_host.go` 的 nextTick host call 调用 `realm.EnqueuePriorityJob`；`bun_compat.js` 已从 queueMicrotask 切到这个 hook。`CoreBridge/prepare.py` 在 overlay 完成后调用 `mobile_moejs.apply`，生成树用本地替换模块，不改外部仓库。
- 设计预期覆盖：脚本同步阶段的 nextTick 优先、nextTick 内嵌套 nextTick、Promise reaction 排入 nextTick 时延后到当前 Promise FIFO 完成后再执行；中断时 queue 由 MoeJS drop 清理。主 runtime 与 Worker 共用同一 Realm hook。异常传播与完整 Node uncaughtException 生命周期仍需测试界定。
- 因 iSH `/tmp/go126` 已丢失且系统 Go 为1.23.9，当前不能以项目要求版本重跑；此前 `freeze.py` 全量生成在 `mobile_copy.py` 遇到 MemoryError。故新 priority implementation 的 Node22/Go差分尚未运行。此前旧 queueMicrotask 实现的 1 fail/2 pass 只代表旧冻结源码，不能当作新代码结果；目前新实现为 not-run/unknown，不称 pass。

## 复测入口

主线程生成集成工程并统一运行：

```sh
cd /var/minis/workspace/magpie-ios
python3 CoreBridge/prepare.py
cd build/core/source
go test -tags nogui ./internal/plugin \
  -run '^TestIOS(Node22ProcessNextTickExitCodeDifferential|ProcessNextTickCallbackExceptionIsolation|ProcessNextTickWorkerCallbackException)$' \
  -count=1
```

## 当前验证状态

- 静态：`mobile_moejs.py` Python 编译、overlay/测试 Go `gofmt`、bun_compat `node --check`、workflow/actionlint 已分别通过（未执行新补丁的MoeJS patch apply）。
- 未运行：新 priority patch materialize/compile、Node22 + main runtime + Worker差分、provider diagnostics Go回归、全量package gate、XCTest/SDK/device。系统 Go1.23.9不满足 pinned Go1.26.8；`/tmp/go126` 已不存在；最近完整 prepare 还在 `mobile_copy.py` 因 MemoryError退出。
- 旧冻结源码 process 真实红灯（1 failed/2 passed）只对应 queueMicrotask 版本；新 priority hook 尚无新 Go/mobileVM结果，因此应标 not-run/unknown，而非继续称旧红灯适用于当前 source，也非声称修复通过。
- 下一步由 GitHub Actions 固定 pinned Go/Node22 运行全模块 required selector，另需确认 catalog isolated T2、full package gates和 native simulator/artifacts。iOS16.0仍交用户独立 tester。
