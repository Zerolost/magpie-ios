# console / constants / sys / punycode 接入说明

当前模块已串行接入生产运行时：片段插在 `bun_compat.js` 的 `mobileFSConstants` 后；builtin 表使用现有 `console`、`mobileUtil` 单例；`mobile_node.go` 的 worker 白名单也已登记四个名字。未改 CI selector 或既有测试文件；按主线程验收约定，本子任务不运行 Go 集成测试。

## 支持边界

- `console`：复用现有 `console` 对象与全局对象同一实例，仅暴露现有 `log`、`info`、`debug`、`warn`、`error`。worker 写入既有 stdout/stderr 通道；插件主运行时的现有 console 实现不输出。没有 Node `Console` 构造器、任意 Writable 绑定或完整格式化语义。
- `constants`：导出冻结的平面子集，字段来自现有 iOS 系统 errno、signals 和 fs 常量：`ENOENT`、`EACCES`、`EEXIST`、`ENOTDIR`、`EISDIR`、`EINVAL`、`EROFS`、`ENOTSUP`、`SIGINT`、`SIGTERM`、`SIGKILL`、`F_OK`、`R_OK`、`W_OK`、`X_OK`。不暴露未建模的 Darwin/Linux 特定 flags、OpenSSL、zlib、DNS 等常量，也不宣称等同 Node `constants` 全表。
- `sys`：直接复用 `mobileUtil` 对象，保持与 `util` 相同的对象身份；这是 Node 旧 `sys` 别名的低成本子集，不另建一份 API。
- `punycode`：片段实现 Node punycode 2.1.0 的 `version`、`ucs2.decode/encode`、`decode`、`encode`、`toASCII`、`toUnicode`，包含 RFC 3492 整数溢出检查。域名点号映射遵循旧 punycode 行为；它不是完整 IDNA/UTS #46 校验器，不负责域名合法性、DNS 或网络请求。

## 已完成接线点

1. `runtime-fragment.js` 已插在 `bun_compat.js` 的 `mobileFSConstants` 声明之后、`mobileFS` 对象之前。
2. `builtins` 已加入 `console`、`constants:mobileNodeConstants`、`punycode:mobilePunycode` 和 `sys:mobileUtil`；原有全局 `console`/`mobileUtil` 实例未复制或替换。
3. `iosWorkerNodeModules` 已加入 `console`、`constants`、`punycode`、`sys`。既有 `iosWorkerBuiltin` 继续统一处理裸名及单层 `node:` 前缀。
4. 保留独立差分夹具，没有改 CI selector。Go 集成与全量回归留给主线程验收。

## 当前证据

- `runtime-fragment.js`：`node --check` 通过；独立 Node 22 差分覆盖 1,000 组确定性 Unicode 输入（含 U+10FFFF）通过。审查发现并修正了编码到 U+10FFFF 后计数器递增至 U+110000 被误判溢出的问题；Go/iOS 集成测试仍未运行。
- `mobile_lowcost_node_test.go`：`gofmt` 通过；夹具尚未运行。它通过现有 `iosNode22` helper 与 Node 22 对照，覆盖模块名/`node:` alias 身份、console 五个方法、跨 Linux/iOS 都相同的常见常量、`sys === util`，以及 punycode 编码/解码/Unicode 分隔符/代理对/孤立 surrogate/U+10FFFF。
- 生产接线完成，`node --check CoreBridge/overlay/bun_compat.js` 与片段语法检查通过，`git diff --check` 无输出。按约定未运行 Go tests、构建或设备测试；这些由主线程验收。
