import SwiftUI

struct NativeConnectionsScreen: View {
  @ObservedObject var model: NativeHostModel
  var onOpen: (NativeConnection) -> Void
  @State private var showingEditor = false
  @State private var connectionToDelete: NativeConnection?

  var body: some View {
    NavigationStack {
      List {
        Section {
          if model.remoteConnections.isEmpty {
            ContentUnavailableView("No remote instances", systemImage: "network", description: Text("Add a Magpie Web UI URL. Web UI and Gateway API keys are stored separately."))
          } else {
            ForEach(model.remoteConnections) { connection in
              connectionRow(connection)
                .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                  Button(role: .destructive) {
                    connectionToDelete = connection
                  } label: {
                    Label("Remove", systemImage: "trash")
                  }
                }
            }
          }
        } header: {
          Text("Remote Magpie")
        } footer: {
          Text("Remote Web UI keys are sent only as ?k= to the saved origin. Gateway API keys are separate and are used only for an explicit /v1/models check. No JavaScript bridge is installed in remote pages.")
        }

        Section("Local instance") {
          Label(model.localState.title, systemImage: localStatusSymbol)
            .accessibilityIdentifier("magpie.status")
          Text("The bundled Go core runs only while iOS lets this app execute. For continuous gateway service, use a remote instance.")
            .font(.footnote)
            .foregroundStyle(.secondary)
        }
      }
      .navigationTitle("Connections")
      .toolbar {
        ToolbarItem(placement: .topBarTrailing) {
          Button {
            showingEditor = true
          } label: {
            Label("Add remote", systemImage: "plus")
          }
          .disabled(model.isUITest)
        }
      }
      .sheet(isPresented: $showingEditor) {
        NativeConnectionEditor(model: model)
          .presentationDetents([.medium, .large])
          .presentationDragIndicator(.visible)
      }
      .confirmationDialog("Remove this remote instance?", isPresented: deleteDialogBinding, titleVisibility: .visible) {
        Button("Remove", role: .destructive) {
          if let connectionToDelete {
            model.removeRemoteConnection(connectionToDelete)
          }
          connectionToDelete = nil
        }
        Button("Cancel", role: .cancel) {
          connectionToDelete = nil
        }
      } message: {
        Text("Its saved credentials will also be removed from Keychain.")
      }
    }
    .accessibilityIdentifier("magpie.connections")
  }

  private func connectionRow(_ connection: NativeConnection) -> some View {
    VStack(alignment: .leading, spacing: 10) {
      HStack(alignment: .top) {
        VStack(alignment: .leading, spacing: 4) {
          Text(connection.name)
            .font(.headline)
          Text(Self.endpointLabel(connection.endpoint))
            .font(.caption.monospaced())
            .foregroundStyle(.secondary)
            .lineLimit(2)
            .textSelection(.enabled)
        }
        Spacer(minLength: 8)
        Text((model.remoteStatuses[connection.id] ?? .idle).title)
          .font(.caption)
          .foregroundStyle(statusColor(for: model.remoteStatuses[connection.id] ?? .idle))
          .multilineTextAlignment(.trailing)
      }
      HStack {
        Button {
          onOpen(connection)
        } label: {
          Label("Open Web UI", systemImage: "safari")
        }
        .buttonStyle(.borderedProminent)
        .disabled(model.isUITest)

        Button {
          model.checkRemoteConnection(connection)
        } label: {
          Label("Check API", systemImage: "checkmark.icloud")
        }
        .buttonStyle(.bordered)
        .disabled(model.isUITest || model.remoteStatuses[connection.id] == .connecting)
      }
      .labelStyle(.titleAndIcon)
      .font(.subheadline)
    }
    .padding(.vertical, 5)
  }

  private var localStatusSymbol: String {
    switch model.localState {
    case .stopped:
      return "pause.circle"
    case .starting:
      return "arrow.trianglehead.2.clockwise"
    case .running:
      return "checkmark.circle.fill"
    case .stopping:
      return "stop.circle"
    case .failed:
      return "exclamationmark.triangle"
    }
  }

  private func statusColor(for status: NativeConnectionStatus) -> Color {
    switch status {
    case .connected:
      return .green
    case .failed:
      return .red
    case .connecting:
      return .orange
    case .idle, .needsGatewayCredential:
      return .secondary
    }
  }

  private var deleteDialogBinding: Binding<Bool> {
    Binding(get: { connectionToDelete != nil }, set: { value in
      if !value { connectionToDelete = nil }
    })
  }

  private static func endpointLabel(_ rawValue: String) -> String {
    guard let url = URL(string: rawValue), let host = url.host else { return "Invalid endpoint" }
    let path = url.path.isEmpty ? "" : url.path
    return "\(url.scheme ?? "https")://\(host)\(path)"
  }
}

private struct NativeConnectionEditor: View {
  @ObservedObject var model: NativeHostModel
  @Environment(\.dismiss) private var dismiss
  @State private var name = ""
  @State private var endpoint = "https://"
  @State private var webKey = ""
  @State private var gatewayKey = ""
  @State private var signInLink = ""
  @State private var errorMessage: String?
  @State private var showingError = false

  var body: some View {
    NavigationStack {
      Form {
        Section("Instance") {
          TextField("Connection name", text: $name)
            .textInputAutocapitalization(.words)
            .accessibilityIdentifier("magpie.connection.name")
          TextField("https://magpie.example", text: $endpoint)
            .keyboardType(.URL)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .accessibilityIdentifier("magpie.connection.endpoint")
        }

        Section("Import a Web UI sign-in link") {
          SecureField("Paste full URL containing ?k=…", text: $signInLink)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .accessibilityIdentifier("magpie.connection.signin")
          Button("Extract and validate link") {
            extractSignInLink()
          }
          .disabled(signInLink.isEmpty)
          Text("The key is removed from the saved endpoint and stored in Keychain only after you save.")
            .font(.footnote)
            .foregroundStyle(.secondary)
        }

        Section("Credentials") {
          SecureField("Web UI key (k)", text: $webKey)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .accessibilityIdentifier("magpie.connection.webkey")
          SecureField("Gateway API key (optional)", text: $gatewayKey)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .accessibilityIdentifier("magpie.connection.gatewaykey")
          Text("Web UI authentication and gateway API authentication are distinct. The Web UI key is sent as ?k= during the first page load. The Gateway API key is sent as Authorization: Bearer only when you tap Check API.")
            .font(.footnote)
            .foregroundStyle(.secondary)
        }
      }
      .navigationTitle("Add remote instance")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("Cancel") { dismiss() }
        }
        ToolbarItem(placement: .confirmationAction) {
          Button("Save") { save() }
            .disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || endpoint.isEmpty || model.isUITest)
        }
      }
      .alert("Connection not saved", isPresented: $showingError) {
        Button("OK", role: .cancel) { }
      } message: {
        Text(errorMessage ?? "The connection could not be saved.")
      }
    }
  }

  private func extractSignInLink() {
    do {
      let parsed = try NativeEndpointPolicy.parseRemoteSignInLink(signInLink)
      endpoint = parsed.endpoint.absoluteString
      webKey = parsed.webKey
      if name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
        name = parsed.endpoint.host ?? "Remote Magpie"
      }
      signInLink = ""
    } catch {
      errorMessage = "The sign-in link must contain only a valid k parameter and use HTTPS or private-LAN HTTP."
      showingError = true
    }
  }

  private func save() {
    do {
      try model.saveRemoteConnection(name: name, endpoint: endpoint, webKey: webKey, gatewayKey: gatewayKey)
      dismiss()
    } catch {
      errorMessage = error.localizedDescription
      showingError = true
    }
  }
}
