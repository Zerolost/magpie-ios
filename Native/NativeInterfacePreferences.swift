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
    case .balanced: return "短促平滑，适合日常使用"
    case .gentle: return "节奏舒缓，弱化移动感"
    case .lively: return "带有轻微弹性"
    case .off: return "立即切换，不播放界面动画"
    }
  }

  func animation(reducedMotion: Bool) -> Animation? {
    guard !reducedMotion else { return nil }
    switch self {
    case .balanced: return .magpieNavigation
    case .gentle: return .easeInOut(duration: 0.34)
    case .lively: return .spring(response: 0.38, dampingFraction: 0.78)
    case .off: return nil
    }
  }
}

enum NativeInterfacePreferences {
  static let appearanceKey = "magpie.interface.appearance"
  static let accentKey = "magpie.interface.accent"
  static let motionKey = "magpie.interface.motion"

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
