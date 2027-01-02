import XCTest
import SwiftUI
import WidgetKit
@testable import Magpie

final class NativeWidgetRenderTests: XCTestCase {
  func testPreviewAccentKeepsErrorStateColors() {
    for dark: Bool in [false, true] {
      for choice: NativeAccentChoice in NativeAccentChoice.allCases {
        let accent: Color = choice.readable(dark: dark)
        for panel: NativeWidgetPanel in NativeWidgetPanel.allCases {
          let color: Color = panel.accent(dark: dark, errors: 1, preview: accent)
          XCTAssertEqual(color, panel == .errors ? NativeWidgetPanel.rust(dark) : accent)
        }
        XCTAssertEqual(NativeWidgetPanel.errors.accent(dark: dark, errors: 0, preview: accent), NativeWidgetPanel.jade(dark))
      }
    }
  }

  @MainActor
  func testPreviewChangesWithEnvironmentAccentWithoutResizing() throws {
    let entry: NativeWidgetEntry = .sample(at: Date(timeIntervalSince1970: 1798554600))
    let selection: NativeWidgetPreviewSelection = .init()
    let preview: NativeWidgetPreviewCard = .init(selection: selection, entry: entry)
    @MainActor func render<Content: View>(_ content: Content) throws -> Data {
      let renderer: ImageRenderer<Content> = ImageRenderer(content: content)
      renderer.proposedSize = ProposedViewSize(width: 376, height: nil)
      let image: UIImage = try XCTUnwrap(renderer.uiImage)
      XCTAssertEqual(image.size, selection.size)
      return try XCTUnwrap(image.pngData())
    }
    let first: Data = try render(preview.environment(\.magpieAccent, Color.pink))
    let second: Data = try render(preview.environment(\.magpieAccent, Color.green))
    XCTAssertNotEqual(first, second)
  }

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

  func testTrendPointsAlignWithSixBucketTops() {
    let size: CGSize = .init(width: 138, height: 43)
    let chart: NativeWidgetTrendLayout = .init(values: [0, 2, 4, 8, 6, 0, 999], size: size)
    XCTAssertEqual(chart.peak, 8)
    XCTAssertEqual(chart.barWidth, 18)
    XCTAssertEqual(chart.points.map(\.x), [9, 33, 57, 81, 105, 129])
    XCTAssertEqual(chart.points.map(\.y), [40, 30.75, 21.5, 3, 12.25, 40])
    XCTAssertEqual(chart.points, chart.buckets.map(\.top))

    let partial: NativeWidgetTrendLayout = .init(values: [4, -1, 2], size: size)
    XCTAssertEqual(partial.buckets.map(\.value), [4, 0, 2, nil, nil, nil])
    XCTAssertEqual(partial.points.map(\.y), [3, 40, 21.5])
    let emptySeries: [[Int]] = [[], [0, 0, 0, 0, 0, 0]]
    for values in emptySeries {
      let empty: NativeWidgetTrendLayout = .init(values: values, size: size)
      XCTAssertEqual(empty.peak, 0)
      XCTAssertTrue(empty.points.isEmpty)
      XCTAssertEqual(empty.buckets.map(\.top.y), [40, 40, 40, 40, 40, 40])
    }
  }

  func testOverviewAndFleetShareNearlySquareBars() {
    let chart: NativeWidgetTrendLayout = .init(values: [72, 166, 113, 361, 243, 331], size: CGSize(width: 138, height: 43))
    for bucket: NativeWidgetTrendLayout.Bucket in chart.buckets {
      let rect: CGRect = .init(x: 0, y: 0, width: chart.barWidth, height: bucket.height)
      let path: Path = bucket.bar.path(in: rect)
      for x: CGFloat in [1, chart.barWidth - 1] {
        for y: CGFloat in [1, bucket.height - 1] {
          XCTAssertTrue(path.contains(CGPoint(x: x, y: y)))
        }
      }
      XCTAssertEqual(path.boundingRect, rect)
    }
  }

  func testOverviewBarsKeepStraightEdgesAndBaseline() {
    for width: CGFloat in [0, 24, 138] {
      let chart: NativeWidgetTrendLayout = .init(values: [0, 1, 100], size: CGSize(width: width, height: 43))
      for bucket in chart.buckets {
        XCTAssertEqual(bucket.top.y + bucket.height, 43, accuracy: 0.001)
        XCTAssertLessThanOrEqual(bucket.cornerRadius, 1.5)
        XCTAssertLessThanOrEqual(bucket.cornerRadius, min(bucket.height, chart.barWidth) / 4)
      }
      if width == 138 {
        XCTAssertEqual(chart.buckets[0].cornerRadius, 0.75)
        XCTAssertEqual(chart.buckets[2].cornerRadius, 1.5)
      }
    }
  }

  func testPreviewMotionRespectsDirectionSizeAndAccessibility() {
    let motion: NativeMotionPolicy = .init(style: .balanced, reduced: false)
    var selection: NativeWidgetPreviewSelection = .init()
    selection.select(panel: .usage)
    let offset: CGFloat = selection.insertionOffset(direction: .leftToRight, motion: motion)
    XCTAssertLessThan(offset, 0)
    XCTAssertEqual(selection.insertionOffset(direction: .rightToLeft, motion: motion), -offset)
    selection.select(panel: .errors)
    XCTAssertEqual(selection.insertionOffset(direction: .leftToRight, motion: motion), -offset)
    XCTAssertEqual(selection.insertionOffset(direction: .leftToRight, motion: .init(style: .off, reduced: false)), 0)
    XCTAssertEqual(selection.insertionOffset(direction: .leftToRight, motion: .init(style: .lively, reduced: true)), 0)
    selection.select(family: .systemSmall)
    XCTAssertEqual(selection.insertionOffset(direction: .leftToRight, motion: motion), 0)
    selection.select(panel: .overview)
    XCTAssertEqual(selection.family, .systemMedium)
    XCTAssertEqual(selection.insertionOffset(direction: .leftToRight, motion: motion), 0)
    let overview: NativeWidgetPreviewSelection = selection
    selection.select(family: .systemLarge)
    XCTAssertEqual(selection, overview)
    selection.select(panel: .fleet)
    XCTAssertGreaterThan(selection.insertionOffset(direction: .leftToRight, motion: motion), 0)
  }

  @MainActor func testNarrowPreviewWithLargeTextRespectsAvailableSizes() throws {
    let entry: NativeWidgetEntry = .sample(at: Date(timeIntervalSince1970: 1798554600))
    var selection: NativeWidgetPreviewSelection = .init()
    for panel in NativeWidgetPanel.allCases {
      selection.select(panel: panel)
      for family in NativeWidgetPreviewSelection.sizes {
        let previous: NativeWidgetPreviewSelection = selection
        selection.select(family: family)
        guard panel.families.contains(family) else {
          XCTAssertEqual(selection, previous)
          continue
        }
        XCTAssertEqual(selection.family, family)
        let renderer = ImageRenderer(content: NativeWidgetPreviewCard(selection: selection, entry: entry)
          .environment(\.dynamicTypeSize, .accessibility3)
          .environment(\.nativeMotion, NativeMotionPolicy(style: .balanced, reduced: true)))
        renderer.proposedSize = ProposedViewSize(width: 278, height: nil)
        let image: UIImage = try XCTUnwrap(renderer.uiImage)
        XCTAssertEqual(image.size, CGSize(width: min(278, selection.size.width), height: selection.size.height))
      }
    }
  }

  @MainActor func testPreviewSwitchingPreservesOrResetsSize() throws {
    var selection: NativeWidgetPreviewSelection = .init()
    XCTAssertEqual(selection.panel, .overview)
    XCTAssertEqual(selection.family, .systemMedium)
    XCTAssertEqual(selection.radius, 21)
    try renderPreview(selection, mode: .light, name: "MagpiePreview-overview-medium-light", size: CGSize(width: 352, height: 162))
    let initial: NativeWidgetPreviewSelection = selection
    selection.select(family: .systemSmall)
    XCTAssertEqual(selection, initial)

    selection.select(panel: .usage)
    XCTAssertFalse(selection.forward)
    selection.select(family: .systemSmall)
    XCTAssertFalse(selection.forward)
    selection.select(panel: .errors)
    XCTAssertTrue(selection.forward)
    XCTAssertEqual(selection.family, .systemSmall)
    XCTAssertEqual(selection.radius, 20)
    try renderPreview(selection, mode: .light, name: "MagpiePreview-errors-small-light", size: CGSize(width: 162, height: 162))

    selection.select(panel: .fleet)
    XCTAssertEqual(selection.family, .systemMedium)
    selection.select(family: .systemLarge)
    XCTAssertTrue(selection.forward)
    XCTAssertEqual(selection.radius, 22)
    try renderPreview(selection, mode: .dark, name: "MagpiePreview-fleet-large-dark", size: CGSize(width: 352, height: 348))
    selection.select(panel: .status)
    XCTAssertFalse(selection.forward)
    XCTAssertEqual(selection.family, .systemMedium)
    selection.select(panel: .fleet)
    XCTAssertEqual(selection.family, .systemMedium)
    selection.select(panel: .overview)
    XCTAssertEqual(selection.family, .systemMedium)
  }

  @MainActor private func renderPreview(_ selection: NativeWidgetPreviewSelection, mode: ColorScheme, name: String, size: CGSize) throws {
    let entry: NativeWidgetEntry = .sample(at: Date(timeIntervalSince1970: 1798554600))
    let renderer = ImageRenderer(content: NativeWidgetPreviewCard(selection: selection, entry: entry)
      .padding(12)
      .background(NativePalette.background)
      .environment(\.locale, Locale(identifier: "zh_CN"))
      .environment(\.colorScheme, mode))
    renderer.proposedSize = ProposedViewSize(width: 376, height: nil)
    renderer.scale = 2
    let image: UIImage = try XCTUnwrap(renderer.uiImage)
    XCTAssertEqual(image.size, CGSize(width: size.width + 24, height: size.height + 24))
    let data: Data = try XCTUnwrap(image.pngData())
    XCTAssertGreaterThan(data.count, 1000)
    let attachment: XCTAttachment = .init(data: data, uniformTypeIdentifier: "public.png")
    attachment.name = name
    attachment.lifetime = .keepAlways
    add(attachment)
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
