import SwiftUI
import UniformTypeIdentifiers

struct SettingsView: View {
    @ObservedObject var runtime: MagpieAppModel
    @State private var showingExport = false
    @State private var exportData: Data?
    @State private var importError = false

    var body: some View {
        NavigationStack {
            Form {
                Section("Runtime") {
                    HStack {
                        Label("Status", systemImage: runtime.isRunning ? "bolt.fill" : "pause.fill")
                        Spacer()
                        Text(runtime.isRunning ? "Running" : "Stopped")
                            .foregroundStyle(.secondary)
                    }
                    Button(runtime.isRunning ? "Stop runtime" : "Start runtime") {
                        runtime.toggle()
                    }
                }
                Section("Configuration") {
                    Button {
                        exportData = runtime.exportConfiguration()
                        showingExport = exportData != nil
                    } label: {
                        Label("Export configuration", systemImage: "square.and.arrow.up")
                    }
                    ShareLink(item: exportData ?? Data(), preview: SharePreview("Magpie configuration", image: Image(systemName: "gearshape"))) {
                        Label("Share last export", systemImage: "arrow.up.forward.square")
                    }
                    .disabled(exportData == nil)
                    Button {
                        importError = true
                    } label: {
                        Label("Import via deep link", systemImage: "arrow.down.doc")
                    }
                }
                Section("App Group") {
                    LabeledContent("Shared inbox", value: "\(runtime.inboxCount) files")
                    Text("magpie://import?payload=...")
                        .font(.caption.monospaced())
                        .foregroundStyle(.secondary)
                }
                Section("About") {
                    LabeledContent("Version", value: "1.0")
                    LabeledContent("Minimum iOS", value: "17.0")
                }
            }
            .navigationTitle("Settings")
            .fileExporter(isPresented: $showingExport, document: MagpieExportDocument(data: exportData ?? Data()), contentType: .json, defaultFilename: "magpie-config.json") { _ in }
            .alert("Import configuration", isPresented: $importError) {
                Button("OK", role: .cancel) {}
            } message: {
                Text("Open a magpie://import deep link with a base64 encoded JSON payload.")
            }
        }
    }
}

struct MagpieExportDocument: FileDocument {
    static var readableContentTypes: [UTType] { [.json] }
    var data: Data

    init(data: Data) {
        self.data = data
    }

    init(configuration: ReadConfiguration) throws {
        data = configuration.file.regularFileContents ?? Data()
    }

    func fileWrapper(configuration: WriteConfiguration) throws -> FileWrapper {
        FileWrapper(regularFileWithContents: data)
    }
}
