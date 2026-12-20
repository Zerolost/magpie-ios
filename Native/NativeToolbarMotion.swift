import SwiftUI

enum NativeToolbarMotion {
  static func animation(reduced: Bool) -> Animation? {
    reduced ? nil : .magpieNavigation
  }
}

private struct NativeToolbarEntrance: ViewModifier {
  @Environment(\.accessibilityReduceMotion) private var reduced: Bool
  @State private var appeared: Bool = false

  func body(content: Content) -> some View {
    let settled: Bool = appeared || reduced
    content
      .opacity(settled ? 1 : 0.52)
      .scaleEffect(settled ? 1 : 0.96)
      .offset(y: settled ? 0 : 5)
      .onAppear {
        withAnimation(NativeToolbarMotion.animation(reduced: reduced)) { appeared = true }
      }
      .onDisappear {
        var transaction: Transaction = Transaction()
        transaction.disablesAnimations = true
        withTransaction(transaction) { appeared = false }
      }
  }
}

extension View {
  func magpieToolbarEntrance() -> some View {
    modifier(NativeToolbarEntrance())
  }
}

struct NativeToolbarTitle: View {
  let title: String
  @Environment(\.accessibilityReduceMotion) private var reduced: Bool

  var body: some View {
    ZStack {
      Text(title)
        .font(.headline)
        .lineLimit(1)
        .minimumScaleFactor(0.8)
        .accessibilityIdentifier("magpie.web.pageTitle")
        .accessibilityAddTraits(.isHeader)
        .id(title)
        .transition(reduced ? .identity : .push(from: .bottom))
    }
    .clipped()
    .animation(NativeToolbarMotion.animation(reduced: reduced), value: title)
  }
}
