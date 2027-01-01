import SwiftUI
import UIKit

@MainActor
struct NativeAppIconSection: View {
  private let accent: Color
  @ObservedObject private var icons: NativeAppIconModel = .shared
  @Environment(\.scenePhase) private var scenePhase: ScenePhase
  @Environment(\.dynamicTypeSize) private var textSize: DynamicTypeSize
  @Environment(\.colorScheme) private var scheme: ColorScheme

  init(accent: Color) {
    self.accent = accent
  }

  private var failureMessage: String {
    if icons.writeFailed { return "系统未能更换图标，请稍后重试。" }
    if let target: NativeAppIcon = icons.unverified {
      let title: String = target == .primary ? "衔果" : "经典"
      return "已请求使用“\(title)”，系统暂未确认。请核对主屏幕，或点按要恢复的图标。"
    }
    return "暂时无法确认当前图标，请稍后重试。"
  }

  private var previewScheme: ColorScheme {
    if #available(iOS 18.0, *) { return scheme }
    return .light
  }

  private var layout: AnyLayout {
    textSize.isAccessibilitySize ? AnyLayout(VStackLayout(spacing: 12)) : AnyLayout(HStackLayout(spacing: 12))
  }

  var body: some View {
    Section {
      layout {
        option(.primary, title: "衔果", preview: Image("MagpieIconPreview"))
        option(.classic, title: "经典", preview: Image("MagpieClassicPreview"))
      }
      .padding(.vertical, 6)
      .disabled(!icons.canChange || scenePhase != .active)
      .magpieMotion(value: icons.selection)
      .onAppear { Task { await icons.refreshOnActivation() } }
      .magpieOnChange(of: scenePhase) { _, phase in
        if phase == .active { Task { await icons.refreshOnActivation() } }
      }
      .onReceive(NotificationCenter.default.publisher(for: UIApplication.didBecomeActiveNotification)) { _ in
        Task { await icons.refreshOnActivation() }
      }
      .magpieOnChange(of: icons.phase) { _, phase in
        if phase == .failed && scenePhase == .active {
          UIAccessibility.post(notification: .announcement, argument: failureMessage)
        }
      }
    } header: {
      Text("应用图标")
    } footer: {
      VStack(alignment: .leading, spacing: 6) {
        if icons.isUITest {
          Text("UI 测试模式下仅预览图标。")
        } else if !icons.supported {
          Text("当前设备不支持更换应用图标。")
        } else if icons.phase == .failed {
          Label(failureMessage, systemImage: "exclamationmark.circle").foregroundStyle(.primary)
        }
        if icons.supported && !icons.isUITest {
          Text("若主屏幕仍是经典图标，点按“衔果”可重新应用。")
        }
        if #available(iOS 18.0, *) {
          Text("预览随界面外观变化。实际图标的明暗由主屏幕的图标样式决定。")
        } else {
          Text("此版本的 iOS 仅显示浅色图标，不受应用内界面外观影响。")
        }
      }
      .fixedSize(horizontal: false, vertical: true)
    }
  }

  private func option(_ icon: NativeAppIcon, title: String, preview: Image) -> some View {
    let selected: Bool = icons.selection == icon
    let changing: Bool = icons.phase == .changing(icon)
    let mask: RoundedRectangle = RoundedRectangle(cornerRadius: 16, style: .continuous)
    return Button {
      guard scenePhase == .active else { return }
      Task { await icons.selectFromSettings(icon) }
    } label: {
      VStack(spacing: 10) {
        preview
          .renderingMode(.original)
          .resizable()
          .scaledToFit()
          .frame(maxWidth: 72)
          .environment(\.colorScheme, previewScheme)
          .clipShape(mask)
          .overlay(mask.strokeBorder(Color.primary.opacity(0.12), lineWidth: 0.5))
          .shadow(color: .black.opacity(0.10), radius: 4, y: 2)
        HStack(spacing: 6) {
          if changing {
            ProgressView().controlSize(.small)
          } else {
            Image(systemName: icons.unverified == icon ? "clock" : selected ? "checkmark.circle.fill" : "circle")
              .foregroundStyle(selected ? accent : Color.secondary)
          }
          Text(title).font(.subheadline.weight(.medium))
            .foregroundStyle(selected ? accent : Color.primary)
        }
      }
      .padding(.vertical, 14)
      .frame(maxWidth: .infinity)
      .background(selected ? accent.opacity(0.08) : NativePalette.inset, in: mask)
      .overlay(mask.strokeBorder(selected ? accent : Color.clear, lineWidth: 1.5))
      .contentShape(mask)
    }
    .buttonStyle(.plain)
    .accessibilityLabel(title + (icon == .primary ? "，默认图标" : "，原版图标"))
    .accessibilityValue(changing ? "正在更换" : icons.unverified == icon ? "等待系统确认" : "")
    .accessibilityAddTraits(selected ? .isSelected : [])
    .accessibilityIdentifier("magpie.appearance.icon.\(icon.rawValue)")
  }
}
