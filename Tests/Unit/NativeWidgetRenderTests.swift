import XCTest
import SwiftUI
import WidgetKit
@testable import Magpie

final class NativeWidgetRenderTests: XCTestCase {
  @MainActor func testPanelRendering() throws {
    let now: Date = Date(timeIntervalSince1970: 1798554600)
    let entry: NativeWidgetEntry = .sample(at: now)
    var count: Int = 0
    for panel in NativeWidgetPanel.allCases {
      for family in panel.families {
        for mode in [ColorScheme.light, .dark] {
          let width: CGFloat = family == .systemSmall ? 158 : 338
          let height: CGFloat = family == .systemLarge ? 354 : 158
          let view: NativeWidgetCard = .init(panel: panel, entry: entry, family: family)
          let renderer = ImageRenderer(content: view.padding(14)
            .frame(width: width, height: height)
            .background(view.backdrop)
            .clipShape(RoundedRectangle(cornerRadius: 23, style: .continuous))
            .environment(\.locale, Locale(identifier: "zh_CN"))
            .environment(\.colorScheme, mode))
          renderer.scale = 2
          let image: UIImage = try XCTUnwrap(renderer.uiImage)
          XCTAssertEqual(image.size, CGSize(width: width, height: height))
          let data: Data = try XCTUnwrap(image.pngData())
          XCTAssertGreaterThan(data.count, 1000)
          let attachment: XCTAttachment = XCTAttachment(data: data, uniformTypeIdentifier: "public.png")
          attachment.name = "MagpieWidget-\(panel.rawValue)-\(family.rawValue)-\(mode == .dark ? "dark" : "light")"
          attachment.lifetime = .keepAlways
          add(attachment)
          count += 1
        }
      }
    }
    XCTAssertEqual(count, 18)
  }

  func testUnavailableSelectionCannotLeakAggregate() {
    let now: Date = Date()
    let example: NativeWidgetEntry = .sample(at: now)
    let empty: NativeWidgetEntry = .init(date: now, snapshot: .init(updatedAt: now, rows: [], selected: "missing"), stats: example.stats)
    XCTAssertNil(empty.item)
    XCTAssertNil(empty.counts)
    XCTAssertEqual(example.counts?.calls, example.counts?.buckets.reduce(0, +))
  }
}
