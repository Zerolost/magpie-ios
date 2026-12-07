import SwiftUI
import UIKit
import WebKit

@MainActor
struct WebConsoleView: UIViewControllerRepresentable {
    @ObservedObject var runtime: MagpieAppModel

    func makeCoordinator() -> Coordinator {
        Coordinator(runtime: runtime)
    }

    func makeUIViewController(context: Context) -> WebConsoleViewController {
        let controller = WebConsoleViewController(runtime: runtime)
        controller.delegate = context.coordinator
        return controller
    }

    func updateUIViewController(_ controller: WebConsoleViewController, context: Context) {
        controller.runtime = runtime
        controller.pushSnapshot()
    }

    @MainActor
    final class Coordinator: NSObject, WebConsoleViewControllerDelegate {
        private let runtime: MagpieAppModel

        init(runtime: MagpieAppModel) {
            self.runtime = runtime
        }

        func webConsoleDidRequestToggle() {
            runtime.toggle()
        }

        func webConsoleDidRequestExport() -> String? {
            runtime.exportConfiguration()?.base64EncodedString()
        }

        func webConsoleDidRequestImport(_ payload: String) {
            guard let data = Data(base64Encoded: payload, options: [.ignoreUnknownCharacters]) else { return }
            _ = runtime.importConfiguration(data)
        }
    }
}

@MainActor
protocol WebConsoleViewControllerDelegate: AnyObject {
    func webConsoleDidRequestToggle()
    func webConsoleDidRequestExport() -> String?
    func webConsoleDidRequestImport(_ payload: String)
}

final class WebConsoleViewController: UIViewController, WKNavigationDelegate, WKScriptMessageHandler {
    var runtime: MagpieAppModel
    weak var delegate: WebConsoleViewControllerDelegate?
    private let webView: WKWebView

    init(runtime: MagpieAppModel) {
        self.runtime = runtime
        let configuration = WKWebViewConfiguration()
        configuration.userContentController = WKUserContentController()
        webView = WKWebView(frame: .zero, configuration: configuration)
        super.init(nibName: nil, bundle: nil)
        configuration.userContentController.add(self, name: "magpie")
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        webView.navigationDelegate = self
        webView.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(webView)
        NSLayoutConstraint.activate([
            webView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            webView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            webView.topAnchor.constraint(equalTo: view.topAnchor),
            webView.bottomAnchor.constraint(equalTo: view.bottomAnchor)
        ])
        if let url = Bundle.main.url(forResource: "index", withExtension: "html", subdirectory: "WebConsole") {
            webView.loadFileURL(url, allowingReadAccessTo: url.deletingLastPathComponent())
        }
    }

    func pushSnapshot() {
        guard webView.url != nil, let data = try? JSONEncoder.magpie.encode(runtime.snapshot()), let json = String(data: data, encoding: .utf8), let encoded = json.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) else { return }
        webView.evaluateJavaScript("window.magpieReceive(\"\(encoded)\")")
    }

    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        guard let body = message.body as? [String: Any], let action = body["action"] as? String else { return }
        switch action {
        case "toggle":
            delegate?.webConsoleDidRequestToggle()
        case "export":
            guard let payload = delegate?.webConsoleDidRequestExport() else { return }
            send(action: "export", payload: payload)
        case "import":
            guard let payload = body["payload"] as? String else { return }
            delegate?.webConsoleDidRequestImport(payload)
        case "snapshot":
            pushSnapshot()
        default:
            break
        }
    }

    private func send(action: String, payload: String) {
        let value = payload.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? ""
        webView.evaluateJavaScript("window.magpieReceiveAction(\"\(action)\", \"\(value)\")")
    }

    deinit {
        webView.configuration.userContentController.removeScriptMessageHandler(forName: "magpie")
    }
}
