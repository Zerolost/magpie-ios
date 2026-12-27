import SwiftUI
import UIKit
import WebKit

@MainActor
final class NativeFirstFrame {
  private weak var view: WKWebView?
  private var cover: UIView?
  private var generation: Int = 0
  private var fallback: Task<Void, Never>?
  private weak var surface: NativeWebSurface?
  private var ready: Bool = false
  private var visible: Bool = false
  private var painting: Bool = false
  private var active: Bool = true
  private var attempts: Int = 0

  func setActive(_ value: Bool) {
    guard active != value else { return }
    active = value
    if active { startIfNeeded() }
    else if !shown { invalidate() }
  }
  var stalled: (() -> Void)?
  private(set) var shown: Bool = false

  func attach(_ webView: WKWebView) {
    view = webView
    protect()
  }

  func mount(_ host: NativeWebSurface) {
    guard host.webView === view else { return }
    let needsPaint: Bool = ready || shown
    surface = host
    visible = false
    protect()
    ready = needsPaint
    visibilityChanged(in: host)
  }

  func visibilityChanged(in host: NativeWebSurface) {
    guard host === surface, let view, view.superview === host else { return }
    cover?.frame = host.bounds
    let live: Bool = host.window != nil && !host.bounds.isEmpty && view.window === host.window
    guard live != visible else { return }
    visible = live
    if live {
      startIfNeeded()
    } else if !shown {
      invalidate()
    }
  }

  private func invalidate() {
    generation += 1
    fallback?.cancel()
    fallback = nil
    painting = false
    attempts = 0
  }

  func protect() {
    invalidate()
    ready = false
    shown = false
    guard let surface else { return }
    cover?.removeFromSuperview()
    let underlay: UIView = UIView(frame: surface.bounds)
    underlay.autoresizingMask = [.flexibleWidth, .flexibleHeight]
    underlay.backgroundColor = NativePalette.uiBackground
    underlay.isUserInteractionEnabled = true
    underlay.accessibilityIdentifier = "magpie.web.preparing"
    let spinner: UIActivityIndicatorView = UIActivityIndicatorView(style: .medium)
    spinner.center = CGPoint(x: underlay.bounds.midX, y: underlay.bounds.midY)
    spinner.autoresizingMask = [.flexibleLeftMargin, .flexibleRightMargin, .flexibleTopMargin, .flexibleBottomMargin]
    spinner.startAnimating()
    underlay.addSubview(spinner)
    surface.addSubview(underlay)
    cover = underlay
  }

  func beginNavigation() {
    if shown { protect() }
    else {
      invalidate()
      ready = false
    }
  }

  func revealWhenPainted() {
    ready = true
    startIfNeeded()
  }

  private func startIfNeeded() {
    guard active, ready, visible, !shown, !painting, let view, view.window != nil, cover != nil else { return }
    painting = true
    let next: Int = generation
    fallback = Task { @MainActor [weak self] in
      try? await Task.sleep(nanoseconds: 900_000_000)
      guard !Task.isCancelled, self?.generation == next else { return }
      self?.verifySurface(next)
      try? await Task.sleep(nanoseconds: 11_100_000_000)
      guard !Task.isCancelled, let self, self.generation == next, !self.shown else { return }
      self.invalidate()
      self.stalled?()
    }
    waitForPaint(next)
  }

  var checkCanvas: Bool = false

  static func hasCanvas(_ image: UIImage) -> Bool {
    guard let source: CGImage = image.cgImage else { return false }
    let edge: Int = 8
    let bitmap: UInt32 = CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue
    guard let context: CGContext = CGContext(data: nil, width: edge, height: edge, bitsPerComponent: 8,
      bytesPerRow: edge * 4, space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: bitmap),
      let buffer: UnsafeMutableRawPointer = context.data else { return false }
    context.interpolationQuality = .low
    context.draw(source, in: CGRect(x: 0, y: 0, width: edge, height: edge))
    let pixels: UnsafeMutablePointer<UInt8> = buffer.assumingMemoryBound(to: UInt8.self)
    return withExtendedLifetime(context) {
      var colored: Int = 0
      for i: Int in stride(from: 0, to: edge * edge * 4, by: 4) {
        if pixels[i + 3] > 0 && max(pixels[i], pixels[i + 1], pixels[i + 2]) >= 8 { colored += 1 }
      }
      return colored >= 4
    }
  }

  private func verifySurface(_ next: Int) {
    guard generation == next, painting, active, visible, let view, view.window != nil,
          !view.bounds.isEmpty, !view.isLoading else { return }
    let configuration: WKSnapshotConfiguration = WKSnapshotConfiguration()
    configuration.afterScreenUpdates = false
    configuration.rect = view.bounds
    configuration.snapshotWidth = 24
    view.takeSnapshot(with: configuration) { [weak self, weak view] image, _ in
      guard let self, self.generation == next, self.painting, self.ready, self.active,
            let view, self.view === view, !view.isLoading, let image, Self.hasCanvas(image) else { return }
      self.reveal(generation: next)
    }
  }

  private func waitForPaint(_ next: Int) {
    guard generation == next, painting, visible, let view, view.window != nil else { return }
    view.magpieScript(Self.paintScript) { [weak self, weak view] result in
      guard let self, self.generation == next, self.painting, self.visible, let view, view.window != nil else { return }
      guard case .success(let value) = result, value as? Bool == true else {
        self.retry(next)
        return
      }
      let configuration: WKSnapshotConfiguration = WKSnapshotConfiguration()
      configuration.afterScreenUpdates = true
      if self.checkCanvas {
        configuration.rect = view.bounds
        configuration.snapshotWidth = 24
      } else {
        configuration.rect = CGRect(x: 0, y: 0, width: 2, height: 2)
      }
      view.takeSnapshot(with: configuration) { [weak self] image, _ in
        guard let self, self.generation == next, self.painting else { return }
        if let image, !self.checkCanvas || Self.hasCanvas(image) { self.reveal(generation: next) }
        else { self.retry(next) }
      }
    }
  }

  private func retry(_ next: Int) {
    attempts += 1
    let wait: UInt64 = UInt64(min(250, 40 * attempts)) * 1_000_000
    Task { @MainActor [weak self] in
      try? await Task.sleep(nanoseconds: wait)
      self?.waitForPaint(next)
    }
  }

  private func reveal(generation next: Int) {
    guard generation == next, visible, view?.window != nil, !shown, let cover else { return }
    invalidate()
    shown = true
    self.cover = nil
    cover.isUserInteractionEnabled = false
    let motion = NativeMotionPolicy.current
    if !motion.enabled {
      cover.removeFromSuperview()
    } else {
      let curve: UIView.AnimationOptions = motion.style == .gentle ? .curveEaseInOut : .curveEaseOut
      UIView.animate(withDuration: motion.revealDuration, delay: 0, options: [.beginFromCurrentState, curve, .allowUserInteraction]) {
        cover.alpha = 0
      } completion: { _ in
        cover.removeFromSuperview()
      }
    }
  }

  func detach() {
    invalidate()
    ready = false
    visible = false
    shown = false
    surface = nil
    stalled = nil
    cover?.removeFromSuperview()
    cover = nil
    view = nil
  }

  static let paintScript: String = """
  const painted = () => !!document.body && !document.hidden && innerWidth > 0 && innerHeight > 0 &&
    !document.documentElement.classList.contains('magpie-asleep') &&
    getComputedStyle(document.body).visibility !== 'hidden' && document.body.getClientRects().length > 0
  if (!painted()) return false
  await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve(true))))
  return painted()
  """
}
