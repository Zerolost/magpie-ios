import AVFoundation
import SwiftUI
import UniformTypeIdentifiers
import WebKit

struct NativeWebScreen: View {
  @ObservedObject var model: NativeHostModel

  var body: some View {
    NavigationStack {
      VStack(spacing: 0) {
        NativeStatusCard(model: model)
        if model.pageURL != nil {
          NativeMagpieWebView(model: model)
            .id(model.pageDataStoreIdentifier)
            .accessibilityIdentifier("magpie.web")
        } else {
          ContentUnavailableView {
            Label("Magpie", systemImage: "bird")
          } description: {
            Text(model.pageMessage)
          } actions: {
            if model.localState == .stopped {
              Button("Start local Magpie") { model.startLocal() }
                .buttonStyle(.borderedProminent)
                .disabled(model.isUITest && model.localState != .stopped)
            }
            if case .failed = model.localState {
              Text("The local core did not start. No working server is assumed.")
                .font(.footnote)
                .foregroundStyle(.secondary)
            }
          }
          .frame(maxWidth: .infinity, maxHeight: .infinity)
          .accessibilityIdentifier("magpie.web")
        }
      }
      .navigationTitle("Magpie")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .topBarTrailing) {
          Button {
            model.reloadPage()
          } label: {
            Label("Reload", systemImage: "arrow.clockwise")
          }
          .disabled(model.pageURL == nil)
        }
      }
    }
    .accessibilityIdentifier("magpie.web")
  }
}

private struct NativeStatusCard: View {
  @ObservedObject var model: NativeHostModel

  var body: some View {
    VStack(alignment: .leading, spacing: 7) {
      HStack(spacing: 8) {
        Circle()
          .fill(statusColor)
          .frame(width: 9, height: 9)
        Text(model.localState.title)
          .font(.subheadline.weight(.semibold))
        Spacer()
        if model.pageIsLoading {
          ProgressView(value: model.pageProgress)
            .frame(width: 72)
        }
      }
      Text(model.foregroundNotice ?? model.pageMessage)
        .font(.footnote)
        .foregroundStyle(.secondary)
        .lineLimit(2)
    }
    .padding(.horizontal, 16)
    .padding(.vertical, 11)
    .modifier(NativeGlassSurface())
    .padding(.horizontal)
    .padding(.top, 8)
    .accessibilityElement(children: .combine)
    .accessibilityIdentifier("magpie.status")
  }

  private var statusColor: Color {
    switch model.localState {
    case .running:
      return .green
    case .starting, .stopping:
      return .orange
    case .stopped:
      return .secondary
    case .failed:
      return .red
    }
  }
}

struct NativeGlassSurface: ViewModifier {
  func body(content: Content) -> some View {
    if #available(iOS 26.0, *) {
      content.glassEffect(.regular, in: RoundedRectangle(cornerRadius: 20, style: .continuous))
    } else {
      content.background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 20, style: .continuous))
    }
  }
}

private struct NativeMagpieWebView: UIViewRepresentable {
  @ObservedObject var model: NativeHostModel

  func makeCoordinator() -> Coordinator {
    Coordinator(model: model)
  }

  func makeUIView(context: Context) -> WKWebView {
    let configuration = WKWebViewConfiguration()
    if #available(iOS 17.0, *), let identifier = model.pageDataStoreIdentifier {
      configuration.websiteDataStore = WKWebsiteDataStore(forIdentifier: identifier)
    } else {
      configuration.websiteDataStore = .default()
    }
    configuration.allowsInlineMediaPlayback = true
    configuration.mediaTypesRequiringUserActionForPlayback = .all
    let webView = WKWebView(frame: .zero, configuration: configuration)
    webView.navigationDelegate = context.coordinator
    webView.uiDelegate = context.coordinator
    webView.allowsBackForwardNavigationGestures = true
    webView.scrollView.contentInsetAdjustmentBehavior = .automatic
    webView.isOpaque = false
    webView.backgroundColor = .systemBackground
    context.coordinator.attach(webView)
    return webView
  }

  func updateUIView(_ webView: WKWebView, context: Context) {
    context.coordinator.update(url: model.pageURL, reloadRevision: model.pageReloadRevision)
  }

  @MainActor
  final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate, UIDocumentPickerDelegate, UINavigationControllerDelegate {
    private weak var model: NativeHostModel?
    private weak var webView: WKWebView?
    private var progressObservation: NSKeyValueObservation?
    private var lastRequestedURL: URL?
    private var lastReloadRevision = -1
    private var pendingOpenPanel: (([URL]?) -> Void)?
    private var activeDownloadURLs: Set<URL> = []

    init(model: NativeHostModel) {
      self.model = model
    }

    func attach(_ webView: WKWebView) {
      self.webView = webView
      progressObservation = webView.observe(\.estimatedProgress, options: [.initial, .new]) { [weak self] view, _ in
        Task { @MainActor [weak self] in
          self?.model?.pageProgressDidChange(view.estimatedProgress)
        }
      }
    }

    func update(url: URL?, reloadRevision: Int) {
      guard let webView else { return }
      guard let url else { return }
      if lastRequestedURL != url || lastReloadRevision != reloadRevision {
        lastRequestedURL = url
        lastReloadRevision = reloadRevision
        model?.pageDidStart()
        webView.load(URLRequest(url: url, cachePolicy: .useProtocolCachePolicy, timeoutInterval: 45))
      }
    }

    func webView(_ webView: WKWebView, didStartProvisionalNavigation navigation: WKNavigation!) {
      model?.pageDidStart()
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
      model?.pageDidFinish()
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
      model?.pageDidFail(error)
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
      model?.pageDidFail(error)
    }

    func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
      guard let url = navigationAction.request.url else {
        decisionHandler(.cancel)
        return
      }
      if url.scheme?.lowercased() == "magpie" {
        model?.handleIncomingURL(url)
        decisionHandler(.cancel)
        return
      }
      if isTrustedOrigin(url) {
        decisionHandler(.allow)
        return
      }
      if navigationAction.targetFrame?.isMainFrame == false {
        if url.scheme?.lowercased() == "https" {
          decisionHandler(.allow)
        } else {
          decisionHandler(.cancel)
        }
        return
      }
      model?.requestExternalURL(url)
      decisionHandler(.cancel)
    }

    func webView(_ webView: WKWebView, decidePolicyFor navigationResponse: WKNavigationResponse, decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
      if navigationResponse.canShowMIMEType {
        decisionHandler(.allow)
      } else if #available(iOS 14.5, *) {
        decisionHandler(.download)
      } else {
        decisionHandler(.cancel)
      }
    }

    func webView(_ webView: WKWebView, navigationAction: WKNavigationAction, didBecome download: WKDownload) {
      download.delegate = self
    }

    func webView(_ webView: WKWebView, navigationResponse: WKNavigationResponse, didBecome download: WKDownload) {
      download.delegate = self
    }

    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration, for navigationAction: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
      if let url = navigationAction.request.url {
        if url.scheme?.lowercased() == "magpie" {
          model?.handleIncomingURL(url)
        } else {
          model?.requestExternalURL(url)
        }
      }
      return nil
    }

    func webView(_ webView: WKWebView, runJavaScriptAlertPanelWithMessage message: String, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping () -> Void) {
      presentMessage(title: "Magpie page", message: Self.safeScriptMessage(message), buttons: [("OK", .default)], completion: { _ in completionHandler() })
    }

    func webView(_ webView: WKWebView, runJavaScriptConfirmPanelWithMessage message: String, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
      presentMessage(title: "Confirm", message: Self.safeScriptMessage(message), buttons: [("Cancel", .cancel), ("OK", .default)], completion: { index in completionHandler(index == 1) })
    }

    func webView(_ webView: WKWebView, runJavaScriptTextInputPanelWithPrompt prompt: String, defaultText: String?, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (String?) -> Void) {
      let alert = UIAlertController(title: "Magpie page", message: Self.safeScriptMessage(prompt), preferredStyle: .alert)
      alert.addTextField { field in
        field.text = defaultText
        field.clearButtonMode = .whileEditing
      }
      alert.addAction(UIAlertAction(title: "Cancel", style: .cancel) { _ in completionHandler(nil) })
      alert.addAction(UIAlertAction(title: "OK", style: .default) { _ in completionHandler(alert.textFields?.first?.text) })
      topViewController()?.present(alert, animated: true)
    }

    @available(iOS 15.0, *)
    func webView(_ webView: WKWebView, requestMediaCapturePermissionFor origin: WKSecurityOrigin, initiatedByFrame frame: WKFrameInfo, type: WKMediaCaptureType, decisionHandler: @escaping (WKPermissionDecision) -> Void) {
      let host = origin.host.isEmpty ? "this page" : origin.host
      let title: String
      switch type {
      case .camera:
        title = "Allow camera for \(host)?"
      case .microphone:
        title = "Allow microphone for \(host)?"
      case .cameraAndMicrophone:
        title = "Allow camera and microphone for \(host)?"
      @unknown default:
        decisionHandler(.deny)
        return
      }
      let alert = UIAlertController(title: title, message: "The request is handled only after you confirm and iOS grants access.", preferredStyle: .alert)
      alert.addAction(UIAlertAction(title: "Deny", style: .cancel) { _ in decisionHandler(.deny) })
      alert.addAction(UIAlertAction(title: "Allow", style: .default) { _ in
        self.requestCapturePermission(type: type) { granted in
          decisionHandler(granted ? .grant : .deny)
        }
      })
      topViewController()?.present(alert, animated: true)
    }

    @available(iOS 18.4, *)
    func webView(_ webView: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
      guard isTrustedOrigin(frame.securityOrigin) else {
        completionHandler(nil)
        return
      }
      pendingOpenPanel = completionHandler
      let picker = UIDocumentPickerViewController(forOpeningContentTypes: [.item], asCopy: true)
      picker.allowsMultipleSelection = parameters.allowsMultipleSelection
      picker.delegate = self
      topViewController()?.present(picker, animated: true)
    }

    func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
      let completion = pendingOpenPanel
      pendingOpenPanel = nil
      completion?(urls)
      if let url = urls.first {
        model?.selectDocument(.success([url]))
      }
    }

    func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
      let completion = pendingOpenPanel
      pendingOpenPanel = nil
      completion?(nil)
    }

    func download(_ download: WKDownload, decideDestinationUsing response: URLResponse, suggestedFilename: String, completionHandler: @escaping (URL?) -> Void) {
      let safeName = Self.safeFilename(suggestedFilename)
      let downloads = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0].appendingPathComponent("MagpieDownloads", isDirectory: true)
      do {
        try FileManager.default.createDirectory(at: downloads, withIntermediateDirectories: true)
        var destination = downloads.appendingPathComponent(safeName, isDirectory: false)
        if FileManager.default.fileExists(atPath: destination.path) {
          destination = downloads.appendingPathComponent(UUID().uuidString + "-" + safeName, isDirectory: false)
        }
        activeDownloadURLs.insert(destination)
        completionHandler(destination)
      } catch {
        completionHandler(nil)
        model?.setNotice("The download destination could not be prepared.")
      }
    }

    func downloadDidFinish(_ download: WKDownload) {
      guard let destination = activeDownloadURLs.first(where: { FileManager.default.fileExists(atPath: $0.path) }) else {
        model?.setNotice("The download finished, but its file could not be found.")
        return
      }
      activeDownloadURLs.remove(destination)
      model?.shareDownloadedFile(destination)
    }

    func download(_ download: WKDownload, didFailWithError error: Error, resumeData: Data?) {
      model?.setNotice("The download failed. No file was shared.")
    }

    private func isTrustedOrigin(_ url: URL) -> Bool {
      guard let current = model?.pageURL,
            let lhs = URLComponents(url: current, resolvingAgainstBaseURL: false),
            let rhs = URLComponents(url: url, resolvingAgainstBaseURL: false) else {
        return false
      }
      return lhs.scheme?.lowercased() == rhs.scheme?.lowercased()
        && lhs.host?.lowercased() == rhs.host?.lowercased()
        && effectivePort(lhs) == effectivePort(rhs)
    }

    private func isTrustedOrigin(_ origin: WKSecurityOrigin) -> Bool {
      guard let current = model?.pageURL else { return false }
      let currentPort = current.port ?? (current.scheme?.lowercased() == "https" ? 443 : 80)
      return origin.host.lowercased() == current.host?.lowercased() && origin.port == currentPort
    }

    private func effectivePort(_ components: URLComponents) -> Int? {
      if let port = components.port { return port }
      return components.scheme?.lowercased() == "https" ? 443 : 80
    }

    private func presentMessage(title: String, message: String, buttons: [(String, UIAlertAction.Style)], completion: @escaping (Int) -> Void) {
      let alert = UIAlertController(title: title, message: message, preferredStyle: .alert)
      for (index, item) in buttons.enumerated() {
        alert.addAction(UIAlertAction(title: item.0, style: item.1) { _ in completion(index) })
      }
      topViewController()?.present(alert, animated: true)
    }

    private func requestCapturePermission(type: WKMediaCaptureType, completion: @escaping (Bool) -> Void) {
      let types: [AVMediaType]
      switch type {
      case .camera:
        types = [.video]
      case .microphone:
        types = [.audio]
      case .cameraAndMicrophone:
        types = [.video, .audio]
      @unknown default:
        completion(false)
        return
      }
      requestCapturePermission(types: types, index: 0, granted: true, completion: completion)
    }

    private func requestCapturePermission(types: [AVMediaType], index: Int, granted: Bool, completion: @escaping (Bool) -> Void) {
      guard index < types.count else {
        completion(granted)
        return
      }
      let type = types[index]
      switch AVCaptureDevice.authorizationStatus(for: type) {
      case .authorized:
        requestCapturePermission(types: types, index: index + 1, granted: granted, completion: completion)
      case .notDetermined:
        AVCaptureDevice.requestAccess(for: type) { allowed in
          Task { @MainActor in
            self.requestCapturePermission(types: types, index: index + 1, granted: granted && allowed, completion: completion)
          }
        }
      case .denied, .restricted:
        completion(false)
      @unknown default:
        completion(false)
      }
    }

    private func topViewController() -> UIViewController? {
      let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
      let root = scenes.flatMap(\.windows).first(where: \.isKeyWindow)?.rootViewController
      var current = root
      while let presented = current?.presentedViewController {
        current = presented
      }
      return current
    }

    private static func safeScriptMessage(_ value: String) -> String {
      let clipped = String(value.prefix(1000))
      guard let expression = try? NSRegularExpression(pattern: "(?i)([?&]k=)[^&#\\s]+") else { return clipped }
      let range = NSRange(clipped.startIndex..<clipped.endIndex, in: clipped)
      return expression.stringByReplacingMatches(in: clipped, range: range, withTemplate: "$1[redacted]")
    }

    private static func safeFilename(_ value: String) -> String {
      let allowed = CharacterSet.alphanumerics.union(CharacterSet(charactersIn: "-_. "))
      let cleaned = String(value.unicodeScalars.map { allowed.contains($0) ? Character($0) : "_" })
        .trimmingCharacters(in: CharacterSet(charactersIn: ". "))
      return cleaned.isEmpty ? "magpie-download" : String(cleaned.prefix(120))
    }
  }
}
