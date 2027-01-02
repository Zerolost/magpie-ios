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

  private func title(for name: String?) -> String {
    guard let name else { return "默认图标（衔果）" }
    if name == NativeAppIcon.classicName { return "经典（\(name)）" }
    if name == NativeAppIcon.fruitName { return "衔果（\(name)）" }
    return name
  }

  private var failureMessage: String {
    let target: String = title(for: icons.requestedName)
    if let error: NSError = icons.writeError {
      return "系统未能应用\(target)。\(error.localizedDescription)（\(error.domain) \(error.code)）"
    }
    let reported: String = title(for: icons.reportedName)
    if icons.requestedName == icons.reportedName {
      return "系统仍返回\(reported)，无法确认图标是否已更换。请核对主屏幕。"
    }
    return "上次记录为\(target)，系统当前返回\(reported)。请核对主屏幕。"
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
          .disabled(!icons.hasClassic)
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
      if icons.supported && !icons.isUITest {
        Button {
          guard scenePhase == .active else { return }
          Task { await icons.restoreDefault() }
        } label: {
          Label("恢复默认图标（衔果）", systemImage: "arrow.counterclockwise")
        }
        .disabled(!icons.canChange || scenePhase != .active)
        .accessibilityIdentifier("magpie.appearance.icon.restore")
      }
    } header: {
      Text("应用图标")
    } footer: {
      VStack(alignment: .leading, spacing: 6) {
        if icons.isUITest {
          Text("UI 测试模式下仅预览图标。")
        } else {
          if icons.phase == .failed {
            Label(failureMessage, systemImage: "exclamationmark.circle").foregroundStyle(.primary)
          }
          if !icons.hasClassic || !icons.hasFruit {
            let missing: String = [NativeAppIcon.classicName, NativeAppIcon.fruitName]
              .filter { !icons.declarations.contains($0) }.joined(separator: "、")
            Text("安装包缺少有效的 \(missing) 声明。若重新签名，请保留原始图标配置和资源。")
          }
          if !icons.supported {
            Text("系统未允许此安装包更换应用图标。")
          } else if icons.hasFruit {
            Text("主屏幕仍是经典图标时，可直接恢复默认图标。若未生效，再点按“衔果”尝试备用图标。")
          }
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
    let unresolved: Bool = icons.phase == .failed && icons.unverified == icon
    let rejected: Bool = unresolved && icons.writeFailed
    let indicator: String = rejected ? "exclamationmark.circle" : unresolved ? "clock" : selected ? "checkmark.circle.fill" : "circle"
    let status: String = changing ? "正在更换" : rejected ? "系统未能更换" : unresolved ? "等待系统确认" : ""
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
            Image(systemName: indicator)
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
    .accessibilityValue(status)
    .accessibilityAddTraits(selected ? .isSelected : [])
    .accessibilityIdentifier("magpie.appearance.icon.\(icon.rawValue)")
  }
}
