# nextTick 优先调度实现

- 目标：让 process.nextTick 在 host job checkpoint 中先于 Promise/queueMicrotask 执行；一次 Promise-job drain 内仍按 FIFO 全部排空，保留 Node 22 的 promise 内 tick 延后顺序。
- 约束：MoeJS v0.1.0 没有该边界；通过版本固定的本地源码 patch + `prepare.py` 可重建的 module replacement 接入，不改 Go module cache，不破坏当前工作区其他改动。
- 实现：MoeJS Realm 增加 priority job FIFO；drain 轮次先排空 priority，再排空普通 job，重复至两队列空；覆盖中断/丢弃/内存根清理。process shim 以 native `mobileIO` enqueue JS callback closure。
- 验收：源码 patch 锚点唯一且可重建；Node 22 main + Worker differential、异常隔离测试；gofmt 与 diff 检查。设备构建/测试若环境不可用明确标注。
