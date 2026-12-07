import UIKit
import UniformTypeIdentifiers

final class ShareViewController: UIViewController {
    private let groupIdentifier = "group.com.magpie.client"
    private var didFinish = false

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        guard !didFinish else { return }
        didFinish = true
        Task { await receiveItems() }
    }

    private func receiveItems() async {
        let items = extensionContext?.inputItems.compactMap { $0 as? NSExtensionItem } ?? []
        var received = 0
        for item in items {
            for provider in item.attachments ?? [] {
                if await saveTextOrURL(from: provider) {
                    received += 1
                } else if await saveFile(from: provider) {
                    received += 1
                }
            }
        }
        if received == 0 {
            await saveFallbackText("Magpie Share received no readable item.")
        }
        extensionContext?.completeRequest(returningItems: nil)
    }

    private func saveTextOrURL(from provider: NSItemProvider) async -> Bool {
        let identifiers = [UTType.url.identifier, UTType.text.identifier]
        for identifier in identifiers where provider.hasItemConformingToTypeIdentifier(identifier) {
            do {
                let item = try await provider.loadItem(forTypeIdentifier: identifier, options: nil)
                let value: String?
                if let url = item as? URL {
                    value = url.absoluteString
                } else if let text = item as? String {
                    value = text
                } else if let data = item as? Data {
                    value = String(data: data, encoding: .utf8)
                } else {
                    value = nil
                }
                if let value, !value.isEmpty {
                    return await saveTextOrURL(value)
                }
            } catch {
                continue
            }
        }
        return false
    }

    private func saveTextOrURL(_ value: String) async -> Bool {
        guard let directory = inboxDirectory() else { return false }
        let name = "\(UUID().uuidString).txt"
        do {
            try Data(value.utf8).write(to: directory.appendingPathComponent(name), options: .atomic)
            return true
        } catch {
            return false
        }
    }

    private func saveFile(from provider: NSItemProvider) async -> Bool {
        guard let identifier = provider.registeredTypeIdentifiers.first else { return false }
        do {
            let item = try await provider.loadItem(forTypeIdentifier: identifier, options: nil)
            guard let sourceURL = item as? URL, let directory = inboxDirectory() else { return false }
            let originalName = sourceURL.lastPathComponent.isEmpty ? "shared-file" : sourceURL.lastPathComponent
            let destination = uniqueDestination(directory: directory, preferredName: originalName)
            if sourceURL.startAccessingSecurityScopedResource() {
                defer { sourceURL.stopAccessingSecurityScopedResource() }
                try FileManager.default.copyItem(at: sourceURL, to: destination)
            } else {
                try FileManager.default.copyItem(at: sourceURL, to: destination)
            }
            return true
        } catch {
            return false
        }
    }

    private func saveFallbackText(_ value: String) async {
        _ = await saveTextOrURL(value)
    }

    private func inboxDirectory() -> URL? {
        guard let container = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: groupIdentifier) else { return nil }
        let directory = container.appendingPathComponent("inbox", isDirectory: true)
        do {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            return directory
        } catch {
            return nil
        }
    }

    private func uniqueDestination(directory: URL, preferredName: String) -> URL {
        let base = preferredName as NSString
        let stem = base.deletingPathExtension
        let ext = base.pathExtension
        var candidate = directory.appendingPathComponent(preferredName)
        var index = 2
        while FileManager.default.fileExists(atPath: candidate.path) {
            let name = ext.isEmpty ? "\(stem)-\(index)" : "\(stem)-\(index).\(ext)"
            candidate = directory.appendingPathComponent(name)
            index += 1
        }
        return candidate
    }
}
