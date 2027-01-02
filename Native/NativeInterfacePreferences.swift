import SwiftUI
import UIKit

enum NativeInterfaceAppearance: String, CaseIterable, Identifiable {
  case system
  case light
  case dark

  var id: String { rawValue }

  var title: String {
    switch self {
    case .system: return "跟随系统"
    case .light: return "浅色"
    case .dark: return "深色"
    }
  }

  var interfaceStyle: UIUserInterfaceStyle {
    switch self {
    case .system: return .unspecified
    case .light: return .light
    case .dark: return .dark
    }
  }

  var scheme: ColorScheme? {
    switch self {
    case .system: return nil
    case .light: return .light
    case .dark: return .dark
    }
  }
}

enum NativeAccentChoice: String, CaseIterable, Identifiable {
  case indigo
  case blue
  case teal
  case green
  case orange
  case pink

  var id: String { rawValue }

  var title: String {
    switch self {
    case .indigo: return "靛蓝"
    case .blue: return "蓝色"
    case .teal: return "青绿"
    case .green: return "绿色"
    case .orange: return "橙色"
    case .pink: return "粉色"
    }
  }

  var color: Color {
    switch self {
    case .indigo: return .indigo
    case .blue: return .blue
    case .teal: return .teal
    case .green: return .green
    case .orange: return .orange
    case .pink: return .pink
    }
  }
}

extension NativeAccentChoice {
  func readable(dark: Bool) -> Color {
    let rgb: Int = readableRGB(dark: dark)
    return Color(.sRGB, red: Double(rgb >> 16) / 255, green: Double((rgb >> 8) & 255) / 255, blue: Double(rgb & 255) / 255)
  }

  func readableRGB(dark: Bool) -> Int {
    let rgb: Int
    switch self {
    case .indigo: rgb = dark ? 0xAFAEFF : 0x5146BF
    case .blue: rgb = dark ? 0x79BCFF : 0x095FB9
    case .teal: rgb = dark ? 0x52D7CD : 0x006D69
    case .green: rgb = dark ? 0x73D896 : 0x14703C
    case .orange: rgb = dark ? 0xFFB36A : 0xA64A05
    case .pink: rgb = dark ? 0xFF91AD : 0xBB245A
    }
    return rgb
  }
}

private struct NativeAccentKey: EnvironmentKey {
  static let defaultValue: Color = .indigo
}

extension EnvironmentValues {
  var magpieAccent: Color {
    get { self[NativeAccentKey.self] }
    set { self[NativeAccentKey.self] = newValue }
  }
}

struct NativeAccentScope: ViewModifier {
  @AppStorage(NativeInterfacePreferences.accentKey) private var choice: NativeAccentChoice = .indigo
  @Environment(\.colorScheme) private var scheme: ColorScheme
  let updatesWindow: Bool

  init(updatesWindow: Bool = false) {
    self.updatesWindow = updatesWindow
  }

  func body(content: Content) -> some View {
    let accent: Color = choice.readable(dark: scheme == .dark)
    content
      .environment(\.magpieAccent, accent)
      .tint(accent)
      .background {
        if updatesWindow {
          NativeWindowAccent(accent: accent).frame(width: 0, height: 0).allowsHitTesting(false)
        }
      }
  }
}

private struct NativeWindowAccent: UIViewRepresentable {
  let accent: Color

  final class Anchor: UIView {
    var color: UIColor? {
      didSet { apply() }
    }

    override func didMoveToWindow() {
      super.didMoveToWindow()
      apply()
    }

    private func apply() {
      guard let color, window?.tintColor != color else { return }
      window?.tintColor = color
    }
  }

  func makeUIView(context: Context) -> Anchor { Anchor() }

  func updateUIView(_ view: Anchor, context: Context) {
    view.color = UIColor(accent)
  }
}

enum NativeMotionStyle: String, CaseIterable, Identifiable {
  case balanced
  case gentle
  case lively
  case off

  var id: String { rawValue }

  var title: String {
    switch self {
    case .balanced: return "自然"
    case .gentle: return "轻柔"
    case .lively: return "灵动"
    case .off: return "关闭动画"
    }
  }

  var detail: String {
    switch self {
    case .balanced: return "使用系统默认动画"
    case .gentle: return "节奏舒缓，弱化移动感"
    case .lively: return "带有轻微弹性"
    case .off: return "立即切换，不播放界面动画"
    }
  }

  func animation(reducedMotion: Bool) -> Animation? {
    guard !reducedMotion else { return nil }
    switch self {
    case .balanced: return .default
    case .gentle: return .easeInOut
    case .lively: return .spring()
    case .off: return nil
    }
  }
}

enum NativeInterfacePreferences {
  static let appearanceKey = "magpie.interface.appearance"
  static let accentKey = "magpie.interface.accent"
  static let motionKey = "magpie.interface.motion"

  static var accent: NativeAccentChoice {
    guard let rawValue: String = UserDefaults.standard.string(forKey: accentKey) else { return .indigo }
    return NativeAccentChoice(rawValue: rawValue) ?? .indigo
  }

  static var appearance: NativeInterfaceAppearance {
    guard let rawValue = UserDefaults.standard.string(forKey: appearanceKey),
          let value = NativeInterfaceAppearance(rawValue: rawValue) else { return .system }
    return value
  }

  static func motionStyle(for rawValue: String?) -> NativeMotionStyle {
    guard let rawValue, let style = NativeMotionStyle(rawValue: rawValue) else { return .balanced }
    return style
  }

  static var motionStyle: NativeMotionStyle {
    motionStyle(for: UserDefaults.standard.string(forKey: motionKey))
  }
}
