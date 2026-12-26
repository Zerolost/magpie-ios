import UIKit
import WebKit

@MainActor
final class NativeWebSurface: UIView {
  let webView: WKWebView
  private let firstFrame: NativeFirstFrame

  init(webView: WKWebView, firstFrame: NativeFirstFrame) {
    self.webView = webView
    self.firstFrame = firstFrame
    super.init(frame: .zero)
    backgroundColor = NativePalette.uiBackground
    isOpaque = true
    clipsToBounds = true
    addSubview(webView)
    firstFrame.mount(self)
  }

  @available(*, unavailable)
  required init?(coder: NSCoder) { nil }

  override func didMoveToWindow() {
    super.didMoveToWindow()
    firstFrame.visibilityChanged(in: self)
  }

  override func layoutSubviews() {
    super.layoutSubviews()
    if webView.superview === self && webView.frame != bounds { webView.frame = bounds }
    firstFrame.visibilityChanged(in: self)
  }
}
