# Magpie iOS

一个面向 iOS 的 Magpie 网关与控制台实现，包含本地前台网关、Provider 路由、协议转换、Web 控制台和 Share Extension。

## 构建

GitHub Actions 使用 macOS runner 和 XcodeGen 生成工程，执行无签名 archive，并上传 IPA、归档和日志。工作流位于 `.github/workflows/ios.yml`，推送、Pull Request 或手动运行均可触发。

无签名 IPA 不能直接安装。签名构建需要在 Actions Secrets 配置证书、两个 provisioning profile、临时 keychain 密码和 Team ID，具体变量名见工作流文件。

本地构建需要 macOS、Xcode 和 XcodeGen：

```sh
xcodegen generate --spec project.yml
xcodebuild -list -project Magpie.xcodeproj
```

完整归档与签名由 GitHub Actions 执行。
