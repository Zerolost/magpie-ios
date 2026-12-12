import SwiftUI
import UniformTypeIdentifiers

struct NativeSettingsScreen: View {
  @ObservedObject var model: NativeHostModel
  var onShareFile: (URL) -> Void
  @State private var showingFileImporter = false
  @State private var showingRestartInfo = false

  var body: some View {
    NavigationStack {
      Form {
        Section("Local Magpie core") {
          LabeledContent("Status", value: model.localState.title)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("Status")
            .accessibilityValue(model.localState.title)
            .accessibilityIdentifier("magpie.status")
          if let notice = model.foregroundNotice {
            Label(notice, systemImage: "moon.zzz")
              .font(.footnote)
              .foregroundStyle(.orange)
          }
          if model.localState == .running || model.localState == .starting {
            Button(role: .destructive) {
              model.stopLocal()
            } label: {
              Label("Stop local service", systemImage: "stop.fill")
            }
          } else if model.localState == .stopped {
            Button {
              showingRestartInfo = true
            } label: {
              Label("Restart local service", systemImage: "arrow.clockwise")
            }
            .disabled(true)
          } else {
            Text("If the service failed or was stopped, restart the app before trying again. The Go bridge may support only one start per process.")
              .font(.footnote)
              .foregroundStyle(.secondary)
          }
          Text("iOS may suspend this foreground process after you leave Magpie. The app does not claim that a local gateway remains available in the background.")
            .font(.footnote)
            .foregroundStyle(.secondary)
        }

        Section("Files") {
          Button {
            showingFileImporter = true
          } label: {
            Label("Choose a file", systemImage: "doc.badge.plus")
          }
          .disabled(model.isUITest)
          if let selected = model.selectedDocumentURL {
            HStack {
              Text(selected.lastPathComponent)
                .lineLimit(1)
              Spacer()
              Button("Share") { onShareFile(selected) }
            }
          }
          Text("The document picker uses the iOS Files provider. Selecting a file does not import or modify Magpie configuration; use Share to pass it to another app.")
            .font(.footnote)
            .foregroundStyle(.secondary)
        }

        Section("Privacy and compatibility") {
          Label("Remote pages use WKWebView's persistent cookie store and receive no native JavaScript bridge.", systemImage: "hand.raised")
          Label("Saved endpoints are stored in the app container. Remote keys are stored in Keychain.", systemImage: "lock.shield")
          Label("App is compatible with iOS 17+. iOS 26 uses native Liquid Glass surfaces where available.", systemImage: "sparkles")
        }

        if model.isUITest {
          Section("UI test isolation") {
            Label("MAGPIE_UI_TEST is active. A unique temporary data root is used and remote networking is disabled.", systemImage: "checkmark.shield")
          }
        }
      }
      .navigationTitle("Settings")
      .fileImporter(isPresented: $showingFileImporter, allowedContentTypes: [.item], allowsMultipleSelection: true) { result in
        model.selectDocument(result)
      }
      .alert("Restart required", isPresented: $showingRestartInfo) {
        Button("OK", role: .cancel) { }
      } message: {
        Text("The local Go core is intentionally not restarted in the same process after Stop. Restart Magpie to initialize it again.")
      }
    }
    .accessibilityIdentifier("magpie.settings")
  }
}

struct NativeActivitySheet: UIViewControllerRepresentable {
  var items: [Any]

  func makeUIViewController(context: Context) -> UIActivityViewController {
    UIActivityViewController(activityItems: items, applicationActivities: nil)
  }

  func updateUIViewController(_ controller: UIActivityViewController, context: Context) {
  }
}
