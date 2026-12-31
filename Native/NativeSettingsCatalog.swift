import Foundation

enum NativeSettingsPage: String, CaseIterable, Hashable {
  case service = "服务与后台"
  case gateway = "本机代理与局域网"
  case webShare = "网页共享"
  case tailscale = "Tailscale"
  case files = "文件分享"
  case storage = "缓存与插件数据"
  case fingerprint = "模型指纹检测"
  case diagnostics = "诊断模式"
  case updates = "版本更新"
  case about = "关于 Magpie"
  case appearance = "外观与动画"
}

struct NativeSettingsEntry: Identifiable {
  enum Action: Equatable {
    case push(NativeSettingsPage)
    case sync

    var title: String {
      switch self {
      case .push(let page): return page.rawValue
      case .sync: return "同步与备份"
      }
    }
  }

  let id: String
  let action: Action
  let symbol: String
  private(set) var detail: String
  private let controls: [(label: String, key: String)]
  private let index: String

  init(_ id: String, _ action: Action, _ symbol: String, detail: String, controls labels: [String], keywords: String) {
    self.id = id
    self.action = action
    self.symbol = symbol
    self.detail = detail
    controls = labels.map { ($0, Self.normalize($0).replacingOccurrences(of: " ", with: "")) }
    let header: String = Self.normalize("\(action.title) \(detail)")
    index = ([header, header.filter { !$0.isWhitespace }, Self.normalize(keywords)] + controls.map { $0.key }).joined(separator: " ")
  }

  fileprivate static func normalize(_ text: String) -> String {
    text.folding(options: [.caseInsensitive, .widthInsensitive, .diacriticInsensitive], locale: nil)
      .replacingOccurrences(of: "-", with: "")
  }

  fileprivate func matching(_ terms: [String]) -> Self? {
    guard terms.allSatisfy({ index.contains($0) }) else { return nil }
    var result: Self = self
    let control: (label: String, key: String)? = controls.first { field in
      terms.allSatisfy { field.key.contains($0) }
    }
    result.detail = control?.label ?? detail
    return result
  }
}

struct NativeSettingsGroup: Identifiable {
  let id: String
  let entries: [NativeSettingsEntry]

  private static var continuationControls: [String] {
    if #available(iOS 26.0, *) {
      return ["允许按需创建系统锁屏任务", "让当前模型请求继续运行", "实时活动"]
    }
    return []
  }

  static let all: [Self] = [
    Self(id: "本机服务", entries: [
      NativeSettingsEntry("magpie.settings.service", .push(.service), "server.rack",
        detail: "服务状态、保持亮屏、音频与定位",
        controls: [
          "允许后台完成操作", "本机服务运行时保持亮屏", "音频与定位选项",
          "音频与定位选项 › 静音循环播放", "音频与定位选项 › 持续低精度定位", "停止本地服务"
        ] + continuationControls,
        keywords: "本地 Magpie 核心 本机服务 服务管理 后台保活 常亮 网关 锁屏"),
      NativeSettingsEntry("magpie.settings.gateway", .push(.gateway), "network",
        detail: "监听端口、API 密钥与局域网访问",
        controls: [
          "监听端口", "应用地址和端口", "显示 API 密钥", "复制 API 密钥", "隐藏 API 密钥", "重新生成 API 密钥",
          "允许局域网访问", "共享地址", "刷新地址", "HTTPS 证书", "HTTPS 证书 › 导出 CA 证书"
        ],
        keywords: "本地代理 网关地址 网关密钥 网关API密钥 本机地址 局域网 API 共享 APIKey 指纹 SHA256 Wi-Fi LAN BaseURL OpenAI 3425"),
      NativeSettingsEntry("magpie.settings.webShare", .push(.webShare), "safari",
        detail: "共享管理网页、网页端口与网页密钥",
        controls: [
          "共享管理网页", "监听地址", "网页端口", "刷新网页地址", "浏览器证书", "浏览器证书 › 导出 CA 证书",
          "显示网页密钥", "复制网页密钥", "隐藏网页密钥", "更换网页密钥"
        ],
        keywords: "局域网管理网页 共享地址 HTTPS 指纹 SHA256 Wi-Fi 个人热点 LAN Web Key 3426"),
      NativeSettingsEntry("magpie.settings.tailscale", .push(.tailscale), "link",
        detail: "私网连接、设备、路由与好友密钥",
        controls: [
          "创建与管理好友密钥", "好友网关密钥 › 模型与供应商", "好友网关密钥 › 限额", "好友网关密钥 › 停用与撤销",
          "连接 Tailscale", "启动时自动连接", "前往网页登录", "临时授权密钥", "主机名", "HTTPS 控制服务器",
          "网络状态", "退出节点", "接受子网路由", "分享本机 API", "分享端口", "MagicDNS", "测试延迟", "注销此设备"
        ],
        keywords: "tailnet tsnet headscale authkey ping exit node ACL 断开 重连 VPN 在线 IP 私有网络 朋友 独立密钥 朋友密钥 分享密钥 网关密钥")
    ]),
    Self(id: "数据", entries: [
      NativeSettingsEntry("magpie.settings.fingerprint", .push(.fingerprint), "touchid",
        detail: "下载参考库，批量对比模型指纹",
        controls: ["更新指纹库", "开始检测", "检测历史", "多模型对比", "采样进度", "请求头预设", "候选排名", "导出检测结果"],
        keywords: "lm.ikale.io lmfpd dubias fingerprint 鉴别 参考数据 云端下载"),
      NativeSettingsEntry("magpie.settings.files", .push(.files), "doc.on.doc",
        detail: "选择文件并分享给其他 App",
        controls: ["选择文件", "分享"],
        keywords: "选取文件 共享文件 发送 导出"),
      NativeSettingsEntry("magpie.settings.storage", .push(.storage), "internaldrive",
        detail: "查看缓存和每个插件占用的空间",
        controls: ["清理 Magpie 缓存", "清理插件数据"],
        keywords: "容量 占用 大小 存储空间 下载数据 参考库 cache storage"),
      NativeSettingsEntry("magpie.settings.sync", .sync, "arrow.triangle.2.circlepath.icloud",
        detail: "在网页设置中管理同步与备份",
        controls: ["WebDAV", "GitHub"],
        keywords: "数据同步 数据备份 恢复")
    ]),
    Self(id: "应用", entries: [
      NativeSettingsEntry("magpie.settings.diagnostics", .push(.diagnostics), "waveform.path.ecg",
        detail: "帧率、CPU、内存与悬浮窗",
        controls: [
          "启用诊断模式", "显示悬浮窗", "帧率与帧间隔", "CPU 使用率", "内存与内存警告", "系统热状态",
          "低电量模式", "剩余电量", "显示性能曲线", "曲线指标", "时间范围", "悬浮窗内显示曲线", "允许拖动", "恢复到右上角",
          "诊断信息", "运行日志", "运行日志 › 日志概览", "运行日志 › 事件详情",
          "帧率偏好", "刷新周期", "慢帧统计", "重置统计", "暂停采样", "继续采样", "分享脱敏报告"
        ],
        keywords: "性能诊断 性能监测 性能监控 卡顿 FPS 发热 温度 采样间隔 掉帧 导出 JSON 开发者工具"),
      NativeSettingsEntry("magpie.settings.updates", .push(.updates), "arrow.triangle.2.circlepath",
        detail: "检查更新、自动检查与下载",
        controls: ["检查更新", "自动检查更新", "可用版本", "更新说明", "在 LCSign 中下载并导入"],
        keywords: "应用更新 自动更新 升级 新版本 预发布版 安装 GitHub Releases IPA TIPA"),
      NativeSettingsEntry("magpie.settings.about", .push(.about), "info.circle",
        detail: "当前版本、项目、隐私与兼容性",
        controls: ["项目", "上游致谢", "插件运行", "隐私与兼容性"],
        keywords: "版本号 构建号 开源 GitHub Zerolost yetone npm Bun Node 远程实例 Cookie 钥匙串 iOS"),
      NativeSettingsEntry("magpie.settings.appearance", .push(.appearance), "paintpalette",
        detail: "界面外观、强调色、动画风格与应用图标",
        controls: [
          "界面外观", "浅色", "深色", "跟随系统", "强调色", "蓝色", "靛蓝", "青绿", "绿色", "橙色", "粉色",
          "动画风格", "自然", "轻柔", "灵动", "关闭动画", "应用图标", "应用图标 › 衔果", "应用图标 › 经典"
        ],
        keywords: "显示 外观 主题 颜色 配色 自定义 动态效果 减少动态效果 过渡 转场 图标切换 切换图标 更换图标 更换应用图标 主屏幕图标 桌面图标 默认图标 原版图标 经典图标 深色图标 喜鹊衔苹果 App图标 AppIcon")
    ])
  ]

  static func matching(_ query: String) -> [Self] {
    let terms: [String] = NativeSettingsEntry.normalize(query).split(whereSeparator: \.isWhitespace).map(String.init)
    guard !terms.isEmpty else { return all }
    if terms.count == 1, let exact = all.first(where: { $0.id == terms[0] }) {
      return [exact]
    }
    return all.compactMap { group in
      let matches: [NativeSettingsEntry] = group.entries.compactMap { $0.matching(terms) }
      return matches.isEmpty ? nil : Self(id: group.id, entries: matches)
    }
  }
}
