import SwiftUI

struct NativeSettingsAppearanceView: View {
  @AppStorage(NativeInterfacePreferences.appearanceKey)
  private var appearance: NativeInterfaceAppearance = .system
  @AppStorage(NativeInterfacePreferences.accentKey)
  private var accentRawValue: String = NativeAccentChoice.indigo.rawValue
  @AppStorage(NativeInterfacePreferences.motionKey)
  private var motionRawValue: String = NativeMotionStyle.balanced.rawValue
  @Environment(\.nativeMotion) private var motion
  @Environment(\.magpieAccent) private var textAccent: Color
  @State private var previewShifted: Bool = false

  private var accent: NativeAccentChoice {
    NativeAccentChoice(rawValue: accentRawValue) ?? .indigo
  }

  private var previewDisabled: Bool {
    !motion.enabled
  }

  var body: some View {
    Form {
      Group {
        Section {
          Picker("界面外观", selection: $appearance) {
            ForEach(NativeInterfaceAppearance.allCases) { option in
              Text(option.title).tag(option)
            }
          }
          .accessibilityIdentifier("magpie.appearance.scheme")
        } footer: {
          Text("选择应用界面的浅色或深色样式；跟随系统会自动适配设备外观。")
        }

        Section {
          LazyVGrid(columns: [GridItem(.adaptive(minimum: 72), spacing: 12)], spacing: 12) {
            ForEach(NativeAccentChoice.allCases) { option in
              accentButton(option)
            }
          }
          .padding(.vertical, 4)
          .accessibilityIdentifier("magpie.appearance.accentOptions")
        } header: {
          Text("强调色")
        } footer: {
          Text("强调色用于设置入口、操作文字、选中项与控件。正文和状态提示保留原色。")
        }

        Section {
          Picker("动画风格", selection: $motionRawValue) {
            ForEach(NativeMotionStyle.allCases) { option in
              Text(option.title).tag(option.rawValue)
            }
          }
          .accessibilityIdentifier("magpie.appearance.motion")
          Text(motion.style.detail)
            .font(.footnote)
            .foregroundStyle(.secondary)
        } header: {
          Text("动画")
        } footer: {
          Text("系统开启“减少动态效果”时，应用会自动停用动画，以遵循辅助功能偏好。")
        }

        Section("预览") {
          HStack(spacing: 14) {
            ZStack(alignment: .leading) {
              RoundedRectangle(cornerRadius: 12, style: .continuous)
                .fill(accent.color.opacity(0.12))
                .frame(width: 44, height: 44)
              Image(systemName: "sparkles")
                .font(.title2.weight(.semibold))
                .foregroundStyle(accent.color)
                .frame(width: 44, height: 44)
                .offset(x: previewShifted ? 6 : 0)
                .accessibilityHidden(true)
            }
            .frame(width: 50, height: 44)
            VStack(alignment: .leading, spacing: 3) {
              Text("界面预览").foregroundStyle(textAccent)
                .font(.body.weight(.medium))
              Text("外观、强调色与动画设置即时生效")
                .font(.caption)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            }
            Spacer(minLength: 0)
          }
          .frame(minHeight: 52)
          Button(previewDisabled ? "动画预览已停用" : "播放动画预览") {
            motion.perform {
              previewShifted.toggle()
            }
          }
          .disabled(previewDisabled)
          .accessibilityIdentifier("magpie.appearance.preview")
        }

        NativeAppIconSection(accent: textAccent)
      }
      .listRowBackground(NativePalette.card)
    }
    .magpieMotion(value: accentRawValue)
    .tint(textAccent)
    .magpiePage()
    .navigationTitle("外观与动画")
    .navigationBarTitleDisplayMode(.inline)
    .magpieOnChange(of: motionRawValue) { _, _ in
      var transaction = Transaction()
      transaction.disablesAnimations = true
      withTransaction(transaction) { previewShifted = false }
    }
  }

  private func accentButton(_ option: NativeAccentChoice) -> some View {
    let selected = accent == option
    return Button {
      accentRawValue = option.rawValue
    } label: {
      VStack(spacing: 6) {
        ZStack {
          Circle().fill(option.color).frame(width: 30, height: 30)
          if selected {
            Image(systemName: "checkmark")
              .font(.caption.bold())
              .foregroundStyle(.white)
          }
        }
        Text(option.title)
          .font(.caption)
          .foregroundStyle(selected ? textAccent : Color.primary)
          .fontWeight(selected ? .semibold : .regular)
      }
      .frame(maxWidth: .infinity, minHeight: 58)
      .background(selected ? textAccent.opacity(0.09) : Color.clear, in: RoundedRectangle(cornerRadius: 13, style: .continuous))
      .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .accessibilityLabel(option.title + "强调色")
    .accessibilityAddTraits(selected ? .isSelected : [])
    .accessibilityIdentifier("magpie.appearance.accent.\(option.rawValue)")
  }
}
