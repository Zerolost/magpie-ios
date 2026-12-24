# WebKit 纯 JS 桥复测（初次）

以 [webkit.html](./webkit.html) 和 [checks.js](./checks.js) 执行 `CoreBridge/overlay/bun_compat.js`（当时源码长度 133663 个 JS 字符）。每项使用独立 WebKit 上下文；注入与宿主一致的插件入口并调用 `mobile('onRequest', {})`。`workerArgv` 为空、进程信息为测试值、套接字不可用；其他 Go 调用一律报 NO_GO，不替代宿主。是 WebKit 本机边界复测，不是 Go/moejs 或 Node 22 对照。

11 个定向断言中 9 个符合预期，2 个不符。

- `arraybuffer-view`：切片范围与共享语义错误，预期 `[7,6,2,1]`，实际 `[1,4,2,0]`。修改底层数据时 Buffer 看不到更改，反向修改也不可见。
- `typedarray-copy`：`Uint16Array([0x1234,0x1ff])` 转成 Buffer 预期 `[52,255]`，实际 `[52,18,255,1]`，把原始内存作为字节输入，长度翻倍。
- `binary-offset`、`hex-prefix`、`query-duplicates`、`events-error-cleanup`、`events-cancel`、`consumers-cancel-limit`、`decoder-split`、`posix-relative`、`module-aliases` 符合断言。

另读取 `mobile_module_diff_test.go` 的六个输入：四个能在本机 WebKit 环境跑完 JS 端，`crypto-pure` 和 `zlib-roundtrip` 分别明确报告 `NO_GO:hash`、`NO_GO:zlib`；没有把它们记为差分通过。
- WebKit 生产源按 UTF-8 字节的 SHA-256：`fd60cf5668fb720819c527a61aefe0600e8fac18aa0105419209e170c004db2a`；这是源快照指纹，不声称为 Git 工作树当前最新哈希。
- 页面实际运行来自 `minis://workspace/magpie-ios/else/backend-verification/webkit.html`；可重复读取输出 `minis://workspace/magpie-ios/else/backend-verification/checks.js` 的各测试项。