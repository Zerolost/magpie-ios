import SwiftUI

struct NativeRootView: View {
  @StateObject private var model = NativeHostModel()
  @Environment(\.scenePhase) private var scenePhase
  @State private var selectedTab = 0
  @State private var showingImport = false
  @State private var showingRemoteLink = false
  @State private var showingNotice = false
  @State private var shareItem: NativeShareItem?

  var body: some View {
    TabView(selection: $selectedTab) {
      NativeWebScreen(model: model)
        .tabItem { Label("Magpie", systemImage: "bird") }
        .tag(0)
        .accessibilityIdentifier("magpie.web")
      NativeConnectionsScreen(model: model) { connection in
        model.openRemote(connection)
        selectedTab = 0
      }
      .tabItem { Label("Connections", systemImage: "network") }
      .tag(1)
      .accessibilityIdentifier("magpie.connections")
      NativeSettingsScreen(model: model) { url in
        shareItem = NativeShareItem(url: url)
      }
      .tabItem { Label("Settings", systemImage: "gearshape") }
      .tag(2)
      .accessibilityIdentifier("magpie.settings")
    }
    .tint(.indigo)
    .onAppear {
      model.startLocalIfNeeded()
    }
    .onOpenURL { url in
      model.handleIncomingURL(url)
    }
    .onChange(of: scenePhase) { _, phase in
      model.updateActivity(phase)
    }
    .onChange(of: model.pendingImport?.id) { _, value in
      showingImport = value != nil
    }
    .onChange(of: model.pendingRemoteLink?.id) { _, value in
      showingRemoteLink = value != nil
    }
    .onChange(of: model.notice) { _, value in
      showingNotice = value != nil
    }
    .onChange(of: model.selectedDocumentURL) { _, value in
      if let value {
        shareItem = NativeShareItem(url: value)
      }
    }
    .sheet(isPresented: $showingImport, onDismiss: model.cancelImport) {
      if let preview = model.pendingImport {
        NativeImportConfirmation(preview: preview, onConfirm: {
          model.confirmImport(preview)
        }, onCancel: {
          model.cancelImport()
        })
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
      }
    }
    .sheet(isPresented: $showingRemoteLink, onDismiss: model.cancelRemoteSignInLink) {
      if let preview = model.pendingRemoteLink {
        NativeRemoteSignInConfirmation(preview: preview) {
          model.confirmRemoteSignInLink(preview)
        } onCancel: {
          model.cancelRemoteSignInLink()
        }
        .presentationDetents([.medium])
        .presentationDragIndicator(.visible)
      }
    }
    .sheet(item: $shareItem) { item in
      NativeActivitySheet(items: [item.url])
        .presentationDetents([.medium, .large])
    }
    .confirmationDialog(externalTitle, isPresented: externalDialogBinding, titleVisibility: .visible) {
      Button("Open in another app") {
        model.confirmExternalURL()
      }
      Button("Cancel", role: .cancel) {
        model.cancelExternalURL()
      }
    } message: {
      Text("This link leaves Magpie. Confirm that you trust the destination. The link query is not shown here.")
    }
    .alert("Magpie", isPresented: $showingNotice) {
      Button("OK") { model.clearNotice() }
    } message: {
      Text(model.notice ?? "")
    }
  }

  private var externalTitle: String {
    guard let host = model.pendingExternalURL?.host, !host.isEmpty else {
      return "Open external link?"
    }
    return "Open \(host)?"
  }

  private var externalDialogBinding: Binding<Bool> {
    Binding(get: { model.pendingExternalURL != nil }, set: { isPresented in
      if !isPresented { model.cancelExternalURL() }
    })
  }
}

private struct NativeRemoteSignInConfirmation: View {
  var preview: NativeRemoteSignInPreview
  var onConfirm: () -> Void
  var onCancel: () -> Void

  var body: some View {
    NavigationStack {
      List {
        Section("Remote Web UI") {
          LabeledContent("Host", value: preview.host)
          Label("A Web UI key is present. Its value is hidden and will be stored in Keychain.", systemImage: "key.fill")
          Text("After confirmation, the key is sent only to this origin in the initial ?k= request. The Magpie page can exchange it for its HttpOnly session cookie. No privileged JavaScript bridge is enabled.")
            .font(.footnote)
            .foregroundStyle(.secondary)
        }
        Section {
          Text("The sign-in URL is not saved with its key. The endpoint is stored without query parameters.")
            .foregroundStyle(.secondary)
        }
      }
      .navigationTitle("Connect to Magpie?")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("Cancel", action: onCancel)
        }
        ToolbarItem(placement: .confirmationAction) {
          Button("Connect", action: onConfirm)
        }
      }
    }
  }
}

private struct NativeImportConfirmation: View {
  var preview: NativeImportPreview
  var onConfirm: () -> Void
  var onCancel: () -> Void

  var body: some View {
    NavigationStack {
      List {
        Section("Provider") {
          LabeledContent("Name", value: preview.name)
          if let preset = preview.preset, !preset.isEmpty {
            LabeledContent("Preset", value: preset)
          }
          if !preview.modelNames.isEmpty {
            LabeledContent("Models", value: preview.modelNames.joined(separator: ", "))
          }
          if preview.containsCredential {
            Label("The link includes an API key. Its value is hidden.", systemImage: "key.fill")
          }
        }
        Section("Destinations") {
          if preview.endpoints.isEmpty {
            Text("No endpoint is supplied.")
              .foregroundStyle(.secondary)
          }
          ForEach(Array(preview.endpoints.enumerated()), id: \.offset) { _, endpoint in
            Text(Self.safeEndpointLabel(endpoint))
              .font(.footnote.monospaced())
              .textSelection(.enabled)
          }
        }
        if let rejection = preview.rejection {
          Section("Cannot import") {
            Text(rejection)
              .foregroundStyle(.red)
          }
        } else {
          Section {
            Text("Nothing is saved until you confirm. The current Go bridge does not expose the upstream import operation, so confirming will not add a provider.")
              .foregroundStyle(.secondary)
          }
        }
      }
      .navigationTitle("Review import link")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("Cancel", action: onCancel)
        }
        ToolbarItem(placement: .confirmationAction) {
          Button("Confirm") { onConfirm() }
            .disabled(preview.rejection != nil)
        }
      }
    }
  }

  private static func safeEndpointLabel(_ rawValue: String) -> String {
    guard let components = URLComponents(string: rawValue),
          let scheme = components.scheme,
          let host = components.host else {
      return "Invalid endpoint"
    }
    let path = components.path.isEmpty ? "" : components.path
    return "\(scheme)://\(host)\(path)"
  }
}

struct NativeShareItem: Identifiable {
  var id = UUID()
  var url: URL
}
