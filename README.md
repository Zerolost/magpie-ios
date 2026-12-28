<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/magpie-dark.png">
    <img src="docs/images/magpie.png" width="96" height="96" alt="Magpie iOS · 喜鹊衔果">
  </picture>
</p>

<h1 align="center">Magpie iOS</h1>

<p align="center">在 iPhone 和 iPad 上运行模型网关，管理远程 Magpie 实例。</p>

<p align="center">
  <a href="https://github.com/Zerolost/magpie-ios/releases/latest"><strong>下载 IPA</strong></a> ·
  <a href="#快速上手">快速上手</a> ·
  <a href="#本地构建">本地构建</a> ·
  <a href="https://github.com/Zerolost/magpie-ios/issues">反馈问题</a> ·
  <a href="https://t.me/+SOe_wqNNiCpjOWJh">Telegram 交流群</a>
</p>

<p align="center">
  <a href="docs/images/gateway.png"><img src="docs/images/gateway.png" width="30%" alt="设置中的本机服务状态、代理地址和端口"></a>&nbsp;&nbsp;
  <a href="docs/images/plugins.png"><img src="docs/images/plugins.png" width="30%" alt="内置插件中的密钥限额、网关和路由组"></a>&nbsp;&nbsp;
  <a href="docs/images/routing.png"><img src="docs/images/routing.png" width="30%" alt="模型路由与备用模型设置"></a>
</p>

Magpie iOS 内置 [Magpie](https://github.com/yetone/magpie) 的 Go 核心和管理界面。你可以直接在手机上接入多家模型供应商，为每个客户端分配独立的网关密钥，分别查看用量、设置限额。

## 快速上手

支持 **iOS 16.0+** 和 **iPadOS 16.0+**。从 [Releases](https://github.com/Zerolost/magpie-ios/releases) 下载未签名的 IPA，自行签名后安装。后续可在「设置 → 版本更新」选择新版，通过 LCSign 下载并导入安装包。

### 在本机调用模型

在「供应商」中登录账号或填写供应商的 API 密钥，再打开「设置 → 本机代理」。在同一设备上使用兼容 OpenAI API 的客户端时，填写以下三项。

| 客户端字段 | 填写内容 |
| --- | --- |
| Base URL | 本机代理地址，默认 `http://127.0.0.1:3425/v1` |
| API Key | 轻点「显示 API 密钥」，复制 Magpie 的网关密钥 |
| Model | 可用的模型 ID 或路由组名称 |

如果客户端会自动补上 `/v1`，地址只填到端口号。

### 后台保活

如需在切换应用或锁屏后继续使用网关，请在「设置」中开启「允许后台完成操作」，再展开「音频与定位选项」，选择「静音循环播放」或「持续低精度定位」。

两项保活功能默认关闭，开启后会增加耗电。iOS 仍可能挂起 Magpie，此时请将 App 切回前台。

### 管理远程实例

在「连接」页轻点 **＋**，粘贴登录链接，或填写远程实例的 Web 管理地址和管理密钥。这里的网关 API 密钥仅用于「检查 API」，可留空。

### 在局域网共享本机网关

将设备接入同一可信网络，在 Magpie 的「设置」中按需开启共享。其他设备请使用对应的 **HTTPS 共享地址**，`127.0.0.1` 仅限本机使用。

| 用途 | 开启选项 | 所需密钥 |
| --- | --- | --- |
| 从其他设备调用模型 | 允许局域网访问 | 网关 API 密钥 |
| [用浏览器管理配置](CoreBridge/WEB-SHARE.md) | 共享管理网页 | 网页密钥 |

首次连接时，请核对 App 显示的 SHA-256 指纹后再信任 CA 证书。重启 Magpie 后，两项共享都会关闭。

## 插件

在「插件 → 发现」浏览并安装插件，也可以直接输入 npm 包名或公开的 GitHub 仓库地址。要从「文件」导入 JS、TS、Bundle 或 ZIP，轻点插件页右上角的导入按钮。

需要完整 Bun 环境、原生 Node 模块或外部程序的插件，可切到「远程实例」在兼容的主机上运行。

## 本地构建

在 Mac 上安装 Xcode 和 iOS SDK。以下命令使用 Homebrew 安装依赖并生成完整工程。已验证的工具版本为 Xcode 26.3、Go 1.26.8 和 XcodeGen 2.44.1。

```sh
brew install go xcodegen python
git clone https://github.com/Zerolost/magpie-ios.git
cd magpie-ios
./CoreBridge/build.sh
xcodegen generate --spec project-full.yml
open MagpieFull.xcodeproj
```

在 Xcode 中选择 **MagpieFull** 方案和目标模拟器，按 **⌘R** 运行。

[构建脚本](CoreBridge/build.sh) 首次运行时会拉取 [UPSTREAM_SHA](UPSTREAM_SHA) 指定的上游源码，生成 `MagpieCore.xcframework`。修改 Go 核心或内嵌网页后，重新执行 `./CoreBridge/build.sh`。

<details>
<summary><strong>真机签名与安装</strong></summary>

1. 在 [project-full.yml](project-full.yml) 中将 `MAGPIE_BUNDLE_ID` 改为自己的应用标识符。分享扩展会追加 `.share`，小组件会追加 `.widgets`。
2. 将以下文件中的 `group.com.magpie.client` 替换为你注册的 App Group。
   - 主应用的 [授权文件](MagpieApp/MagpieApp.entitlements) 和 [NativeIncomingFile.swift](Native/NativeIncomingFile.swift)
   - 分享扩展的 [授权文件](MagpieShare/MagpieShare.entitlements) 和 [ShareViewController.swift](MagpieShare/ShareViewController.swift)
   - 小组件与应用共享的 [实例快照](Native/NativeWidgetSnapshot.swift) 和 [请求统计](Native/NativeRequestStatistics.swift)
3. 重新执行 `xcodegen generate --spec project-full.yml`。在 Xcode 的 **Signing & Capabilities** 中，为 `Magpie`、`MagpieShare` 和 `MagpieWidgets` 选择同一开发团队和 App Group。每个目标都需要对应的描述文件。
4. 选中已连接的 iPhone 或 iPad，按 **⌘R** 安装并运行。

</details>

## 致谢

感谢 [yetone](https://github.com/yetone) 和 [Magpie](https://github.com/yetone/magpie) 社区提供的网关核心、管理界面与插件系统。上游项目采用 [MIT 许可证](Native/Licenses/Magpie-LICENSE.txt)，随 App 分发的第三方声明见 [Native/Licenses](Native/Licenses)。
