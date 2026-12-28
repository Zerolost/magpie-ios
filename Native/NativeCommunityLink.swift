import SwiftUI

struct NativeCommunityLink: View {
  static let destination: URL = URL(string: "https://t.me/+SOe_wqNNiCpjOWJh")!
  @Environment(\.colorScheme) private var scheme
  @Environment(\.dynamicTypeSize) private var textSize
  @Environment(\.accessibilityReduceTransparency) private var opaque
  @ScaledMetric(relativeTo: .body) private var diameter: CGFloat = 46

  private var layout: AnyLayout {
    textSize.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 10)) : AnyLayout(HStackLayout(spacing: 13))
  }

  var body: some View {
    Link(destination: Self.destination) {
      layout {
        Image(systemName: "paperplane.fill")
          .font(.system(size: min(62, diameter) * 0.48, weight: .medium))
          .foregroundStyle(.white)
          .offset(x: -1, y: 1)
          .frame(width: min(62, diameter), height: min(62, diameter))
          .background(LinearGradient(colors: [Color(red: 0.20, green: 0.77, blue: 1), Color(red: 0.02, green: 0.46, blue: 0.91)], startPoint: .topLeading, endPoint: .bottomTrailing), in: Circle())
          .overlay(Circle().strokeBorder(.white.opacity(0.32), lineWidth: 1))
          .shadow(color: .blue.opacity(0.20), radius: 5, y: 3)
        VStack(alignment: .leading, spacing: 4) {
          Text("Telegram 交流群").font(.headline).foregroundStyle(.primary)
          Text("分享用法 · 反馈问题").font(.subheadline).foregroundStyle(.secondary)
        }
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: .infinity, alignment: .leading)
        if !textSize.isAccessibilitySize {
          Image(systemName: "arrow.up.right")
            .font(.system(size: 14, weight: .semibold))
            .foregroundStyle(scheme == .dark ? Color.cyan : Color.blue)
            .frame(width: 32, height: 32)
            .magpieFloatingControl()
        }
      }
      .padding(.horizontal, 16)
      .padding(.vertical, 16)
      .background {
        if !opaque {
          LinearGradient(colors: [.cyan.opacity(0.11), .blue.opacity(0.035), .indigo.opacity(0.12)], startPoint: .topLeading, endPoint: .bottomTrailing)
          if !textSize.isAccessibilitySize {
            FlightTrail().stroke(.blue.opacity(scheme == .dark ? 0.44 : 0.26), style: StrokeStyle(lineWidth: 1.3, lineCap: .round, dash: [2, 5]))
              .frame(width: 92)
              .frame(maxWidth: .infinity, alignment: .trailing)
          }
        }
      }
      .contentShape(Rectangle())
    }
    .buttonStyle(CommunityPress())
    .accessibilityLabel("Magpie iOS Telegram 交流群")
    .accessibilityHint("打开 Telegram 群邀请链接")
    .accessibilityIdentifier("magpie.about.telegram")
    .listRowInsets(EdgeInsets())
  }
}

private struct FlightTrail: Shape {
  func path(in rect: CGRect) -> Path {
    var path = Path()
    path.move(to: CGPoint(x: 0, y: rect.height))
    path.addCurve(to: CGPoint(x: 45, y: rect.midY + 7), control1: CGPoint(x: 19, y: rect.midY + 8), control2: CGPoint(x: 28, y: rect.height - 3))
    path.addCurve(to: CGPoint(x: rect.width, y: 0), control1: CGPoint(x: 64, y: rect.midY - 15), control2: CGPoint(x: 62, y: 8))
    return path
  }
}

private struct CommunityPress: ButtonStyle {
  @Environment(\.nativeMotion) private var motion
  func makeBody(configuration: Configuration) -> some View {
    configuration.label
      .scaleEffect(configuration.isPressed && motion.enabled ? 0.976 : 1)
      .opacity(configuration.isPressed ? 0.78 : 1)
      .magpieMotion(value: configuration.isPressed)
  }
}
