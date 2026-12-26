import XCTest
@testable import Magpie

final class NativeSettingsCatalogTests: XCTestCase {
  private func entries(_ text: String) -> [NativeSettingsEntry] {
    NativeSettingsGroup.matching(text).flatMap(\.entries)
  }

  func testClearSearchRestoresEveryDestinationAndSyncActionOnce() {
    let items: [NativeSettingsEntry] = entries(" \n\t ")
    let pages: [NativeSettingsPage] = items.compactMap { item in
      guard case .push(let page) = item.action else { return nil }
      return page
    }
    XCTAssertEqual(Set(pages), Set(NativeSettingsPage.allCases))
    XCTAssertEqual(pages.count, NativeSettingsPage.allCases.count)
    XCTAssertEqual(items.filter { $0.action == .sync }.map(\.id), ["magpie.settings.sync"])
    XCTAssertEqual(Set(items.map(\.id)).count, items.count)
    XCTAssertEqual(items.map(\.id), entries("").map(\.id))
    for group in NativeSettingsGroup.all {
      XCTAssertEqual(entries(group.id).map(\.id), group.entries.map(\.id))
      for item in group.entries {
        XCTAssertTrue(entries(item.action.title).contains { $0.id == item.id })
      }
    }
  }

  func testGroupNameDoesNotSwallowSpecificControlQueries() {
    XCTAssertEqual(NativeSettingsGroup.matching("　应用 ").map(\.id), ["应用"])
    XCTAssertEqual(entries("应用地址和端口").map(\.action), [.push(.gateway)])
    XCTAssertEqual(entries("应用 端口").map(\.action), [.push(.gateway)])
    XCTAssertEqual(entries("应用更新").map(\.action), [.push(.updates)])
  }

  func testSearchReachesNestedControlsAndExistingActions() {
    let queries: [(String, String)] = [
      ("亮屏", "service"), ("静音循环播放", "service"), ("定位", "service"),
      ("停止本地服务", "service"), ("锁屏", "service"),
      ("api密钥", "gateway"), ("局域网 端口 api", "gateway"),
      ("个人热点", "webShare"), ("网页密钥", "webShare"),
      ("选择文件", "files"), ("清理插件数据", "storage"), ("存储空间", "storage"), ("webdav", "sync"), ("悬浮窗", "diagnostics"),
      ("悬浮窗内显示曲线", "diagnostics"), ("运行日志", "diagnostics"), ("事件详情", "diagnostics"),
      ("粉色", "appearance"), ("自然", "appearance"), ("fps", "diagnostics"), ("lcsign", "updates"), ("隐私", "about")
    ]
    for (query, key) in queries {
      XCTAssertEqual(entries(query).map(\.id), ["magpie.settings." + key], query)
    }
  }

  func testMatchingSubtitlesNameTheControlWithoutChangingTheCatalog() {
    XCTAssertEqual(entries("静音").first?.detail, "音频与定位选项 › 静音循环播放")
    XCTAssertEqual(entries("网关 端口").first?.action, .push(.gateway))
    XCTAssertEqual(entries("重新生成").first?.detail, "重新生成 API 密钥")
    XCTAssertEqual(entries("证书").map(\.detail), ["HTTPS 证书", "浏览器证书"])
    XCTAssertEqual(entries("").first?.detail, "服务状态、保持亮屏、音频与定位")
    let continuation: [NativeSettingsEntry] = entries("允许按需创建系统锁屏任务")
    if #available(iOS 26.0, *) {
      XCTAssertEqual(continuation.map(\.action), [.push(.service)])
    } else {
      XCTAssertTrue(continuation.isEmpty)
    }
  }

  func testTailscaleSearchFindsInAppNetworkingAndSettings() {
    for query in ["Ｔａｉｌｓｃａｌｅ", "tailnet", "MagicDNS", "退出节点", "子网路由", "控制服务器", "分享本机 API", "ping"] {
      XCTAssertEqual(entries(query).map(\.id), ["magpie.settings.tailscale"], query)
    }
    XCTAssertEqual(entries("自动连接").first?.detail, "启动时自动连接")
    XCTAssertEqual(entries("授权密钥").map(\.action), [.push(.tailscale)])
  }

  func testSharedTermsKeepNetworkPagesInOrderWithoutDuplicates() {
    XCTAssertEqual(entries(" ＡＰＩ  密钥 ").map(\.action), [.push(.gateway), .push(.tailscale)])
    for query in ["端口", "密钥"] {
      XCTAssertEqual(entries(query).map(\.action), [.push(.gateway), .push(.webShare), .push(.tailscale)], query)
    }
    for query in ["证书", "wi-fi", "WIFI", "SHA-256 指纹"] {
      XCTAssertEqual(entries(query).map(\.action), [.push(.gateway), .push(.webShare)], query)
    }
    XCTAssertTrue(NativeSettingsGroup.matching("网页密钥 亮屏").isEmpty)
    XCTAssertTrue(NativeSettingsGroup.matching("unknown-setting").isEmpty)
  }
}
