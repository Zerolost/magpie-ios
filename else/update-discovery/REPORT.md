# 旧版更新发现回归测试

## 范围

仅新增 `Tests/Unit/NativeUpdateDiscoveryTests.swift`。测试使用隔离的 `UserDefaults` suite 和注入式 GitHub transport fixture，不访问真实网络，也不修改更新生产代码。

## 覆盖行为

1. 旧版安装中 `magpie.updates.automatic` 尚不存在时，仍默认自动检查。fixture 同时包含较新预发布版和正式版；断言自动弹窗选中正式版，并将弹窗的 release ID、tag、解析版本与列表记录关联，再核对该 tag 对应的已上传 IPA、下载 URL、摘要及 LCSign 导入 URL。
2. 已保存的 `false` 会阻止自动发现，且不发起请求。
3. 忽略一个版本后，该版本后续不再自动弹窗，但自动检查仍开启，之后发布的新版本仍能弹窗。
4. 分别验证 15 分钟请求尝试节流和 6 小时成功检查节流；两个窗口都过期后应能再次检查。
5. 自动 GitHub 请求失败后，立即再次自动检查仍受节流；手动重试不受该节流影响，并能发现 fixture 中的更新。

## 回归信号与验证

预期的修复前回归是偏好 key 缺失路径：若实现直接将 `UserDefaults.bool` 的缺失值当作 `false`，旧安装会停留在 idle，不会请求 release。首个测试要求自动模式、发起请求、完成检查并产生匹配弹窗。未执行修复前 XCTest，因此这是预期失败机制，不是已记录的红测结果。

按任务边界，没有运行 XCTest、构建、模拟器或真机，也没有执行提交、推送或发布。主代理应在 iOS 16+ 的 `MagpieFull` 测试工程中运行 `MagpieTests/NativeUpdateDiscoveryTests`，再执行协调中的 Native 回归门禁。这组测试验证更新中心与注入的 release 数据，不代表已验证真实 GitHub、scene 生命周期、可见 sheet 展示或 LCSign 实际启动。
