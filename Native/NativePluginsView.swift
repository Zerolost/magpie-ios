import SwiftUI

struct NativePluginsScreen: View {
  @ObservedObject var model: NativeHostModel

  var body: some View {
    NativeWebScreen(model: model, requestedView: "plugins")
  }
}
