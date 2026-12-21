import Combine
import WebKit
import XCTest
@testable import Magpie

final class NativeScrollTests: XCTestCase {
  @MainActor
  private func fixture(remote: Bool = false, observer: NativeScrollReceiver? = nil) async throws -> WKWebView {
    let configuration: WKWebViewConfiguration = WKWebViewConfiguration()
    configuration.websiteDataStore = .nonPersistent()
    let scripts: WKUserContentController = configuration.userContentController
    let navigation: String = remote ? NativePageControls.navigationScript : NativePageControls.localNavigationScript
    let receiver: NativeScrollReceiver = observer ?? NativeScrollReceiver()
    for name: String in [NativePageControls.channel, NativePageControls.pluginPagesChannel] {
      scripts.add(receiver, contentWorld: .defaultClient, name: name)
    }
    scripts.addUserScript(WKUserScript(source: NativePageControls.shellScript, injectionTime: .atDocumentStart, forMainFrameOnly: true, in: .defaultClient))
    scripts.addUserScript(WKUserScript(source: navigation, injectionTime: .atDocumentEnd, forMainFrameOnly: true, in: .defaultClient))
    let web: WKWebView = WKWebView(frame: CGRect(x: 0, y: 0, width: 390, height: 780), configuration: configuration)
    let page: String = """
    <!doctype html><meta name="viewport" content="width=device-width,initial-scale=1">
    <style>
      html,body{height:100%;margin:0}body{display:flex;flex-direction:column;overflow:hidden}
      [hidden]{display:none!important}.view{flex:1;min-height:0;overflow-y:scroll}
      :where(.holds){overscroll-behavior-y:contain}
      .list,.mchips,.mnames,.ebody{height:110px;overflow:auto}
      .list{overscroll-behavior-x:contain}.tall{height:1800px}
      .modal,.pop{position:fixed;inset:0;z-index:20;background:white}
      .out,.leaving{opacity:0;pointer-events:none}.layer-button{pointer-events:auto;width:100%;height:55px}
      .msheet>.mnames,.ebody,.pop{overscroll-behavior:contain}
      .grip{touch-action:none}
    </style><body class="web window">
    <header class="top"><button id="navBack" hidden></button><nav id="nav"></nav></header>
    <main class="view" id="view-providers">
      <div class="list holds"><button id="row">供应商</button><div class="tall"></div></div>
      <textarea class="holds"></textarea><button class="grip">移动</button><div class="tall"></div>
    </main>
    <main class="view" id="view-plugins" hidden></main>
    <div class="modal" id="modal" hidden><div class="dialog"><div class="editor framed">
      <button class="layer-button">确认</button>
      <div class="ebody holds"><div class="mchips holds"><div class="tall"></div></div>
      <div class="msheet"><div class="mnames holds"><div class="tall"></div></div></div><div class="tall"></div></div>
    </div></div></div>
    <div class="pop" hidden><button class="layer-button">菜单</button></div>
    </body>
    """
    try await web.loadLayoutFixture(page, verifying: "!!document.getElementById('magpie-ios-native-shell')")
    return web
  }

  @MainActor
  func testNestedScrollKeepsHorizontalAndModalBoundaries() async throws {
    let web: WKWebView = try await fixture()
    let result: Any? = try await web.magpieScript("""
    const style = selector => getComputedStyle(document.querySelector(selector))
    const view = document.querySelector('main'), list = view.querySelector('.list')
    if (style('.list').overscrollBehaviorX !== 'contain' || style('.list').overscrollBehaviorY !== 'auto') return false
    if (style('textarea').overscrollBehaviorY !== 'contain' || style('.grip').touchAction !== 'none') return false
    list.scrollTop = list.scrollHeight
    if (!list.scrollTop || view.scrollTop) return false
    view.scrollTop = 80
    if (view.scrollTop !== 80) return false
    document.getElementById('modal').hidden = false
    return style('.mchips').overscrollBehaviorY === 'auto' && style('.mnames').overscrollBehaviorY === 'contain' &&
      style('.ebody').overscrollBehaviorY === 'contain' && style('.ebody').overflowY === 'auto'
    """)
    XCTAssertEqual(result as? Bool, true)
  }

  @MainActor
  func testClosingLayersReleaseHitTestingWithoutDisablingOpenMenus() async throws {
    let web: WKWebView = try await fixture()
    let result: Any? = try await web.magpieScript("""
    const view = document.querySelector('main')
    const hit = () => document.elementFromPoint(80, 22)
    for (const [selector, exit] of [['#modal','out'], ['.pop','leaving']]) {
      const box = document.querySelector(selector)
      box.hidden = false
      if (hit() !== box.querySelector('button')) return false
      box.classList.add(exit)
      if (!view.contains(hit())) return false
      box.classList.remove(exit)
      if (hit() !== box.querySelector('button')) return false
      box.hidden = true
    }
    return true
    """)
    XCTAssertEqual(result as? Bool, true)
  }

  @MainActor
  func testFloatingChromeOnlyTargetsButtonsAndKeepsWarningsSelectable() async throws {
    let web: WKWebView = try await fixture()
    let result: Any? = try await web.magpieScript("""
    document.body.insertAdjacentHTML('beforeend', `
      <div class="view-ends on" style="position:fixed;top:120px;left:12px;padding:12px">
        <button>回到顶部</button><div class="ve-sep"></div><button>到底部</button>
      </div>
      <footer class="foot"><span id="status" class="status ok">完成 <button class="status-act">详情</button></span></footer>
    `)
    const hit = node => {
      const rect = node.getBoundingClientRect()
      return document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2)
    }
    const view = document.querySelector('main'), note = document.getElementById('status')
    const ends = document.querySelector('.view-ends')
    if (![...document.querySelectorAll('.view-ends button,.status-act')].every(button => hit(button) === button)) return false
    if (!view.contains(document.elementFromPoint(15, 125))) return false
    ends.classList.remove('on')
    if (!view.contains(hit(ends.firstElementChild))) return false
    if (getComputedStyle(note).pointerEvents !== 'none') return false
    note.className = 'status warn'
    return getComputedStyle(note).pointerEvents === 'auto'
    """)
    XCTAssertEqual(result as? Bool, true)
  }

  @MainActor
  func testViewportRecoveryOnlyApprovesUncoveredShellAndPreservesOffsets() async throws {
    let web: WKWebView = try await fixture()
    let result: Any? = try await web.magpieScript("""
    const recover = () => {
      \(NativePageControls.restoreViewportScript)
    }
    let resized = false
    window.addEventListener('resize', () => resized = true, {once:true})
    const view = document.querySelector('main'), list = view.querySelector('.list')
    view.scrollTop = 140
    list.scrollTop = 60
    if (!recover() || resized || view.scrollTop !== 140 || list.scrollTop !== 60) return false
    for (const layer of document.querySelectorAll('#modal,.pop')) {
      layer.hidden = false
      if (recover()) return false
      layer.hidden = true
    }
    view.inert = true
    if (recover()) return false
    view.inert = false
    view.hidden = true
    const plugins = document.getElementById('view-plugins')
    plugins.hidden = false
    if (!recover()) return false
    plugins.classList.add('plugin-page')
    return !recover() && !resized
    """)
    XCTAssertEqual(result as? Bool, true)
  }

  @MainActor
  func testFormDiscoveryFollowsMarketReplacementOnlyInLocalDocument() async throws {
    for remote: Bool in [false, true] {
      let web: WKWebView = try await fixture(remote: remote)
      let result: Any? = try await web.magpieScript("""
      const page = document.getElementById('view-plugins')
      const body = document.createElement('div')
      body.className = 'pm-body'
      page.append(body)
      await Promise.resolve()
      for (const label of ['插件','Plugin']) {
        const form = document.createElement('form'), field = document.createElement('input')
        form.className = 'pm-manual'
        field.className = 'pm-minput'
        field.setAttribute('aria-label', label)
        form.append(field)
        body.replaceChildren(form)
        await Promise.resolve()
        if (field.getAttribute('aria-label') !== label) return false
        if (remote ? field.id || form.id : field.id !== 'magpie-plugins-manual' || form.id !== 'magpie-plugins-manual-form') return false
        field.removeAttribute('id')
        document.querySelector('.list').append(document.createElement('div'))
        await Promise.resolve()
        if (field.id) return false
      }
      const chain = getComputedStyle(document.querySelector('.list')).overscrollBehaviorY
      return chain === (remote ? 'contain' : 'auto')
      """, arguments: ["remote": remote])
      XCTAssertEqual(result as? Bool, true)
    }
  }

  @MainActor
  func testRemoteMenuTracksPluginLabelsAndSkipsDuplicateBackState() async throws {
    let receiver: NativeScrollReceiver = NativeScrollReceiver()
    let finished: XCTestExpectation = expectation(description: "目录变更消息")
    receiver.finished = finished
    let web: WKWebView = try await fixture(remote: true, observer: receiver)
    _ = try await web.magpieScript("""
    const nav = document.getElementById('nav'), back = document.getElementById('navBack')
    back.hidden = true
    back.disabled = true
    nav.innerHTML = '<div><button data-plugin-page data-view="plugin-test"><span>初始</span></button></div>'
    await Promise.resolve()
    back.hidden = false
    nav.querySelector('span').firstChild.data = '新名称'
    await Promise.resolve()
    back.disabled = false
    nav.replaceChildren()
    await Promise.resolve()
    window.dispatchEvent(new Event('magpie-plugin-change'))
    return true
    """)
    await fulfillment(of: [finished], timeout: 5)
    XCTAssertEqual(receiver.catalogs, [[], ["初始"], ["新名称"], []])
    XCTAssertEqual(receiver.backStates, ["back-off", "back-on"])
  }

  @MainActor
  func testDisplayPublishesOncePerPageOrInstanceChangeAndSkipsEmptyReset() throws {
    let session: NativePageSession = NativePageSession(plugins: false)
    let controls: NativePageControls = session.controls
    controls.session = session
    var changes: Int = 0
    let subscription: AnyCancellable = controls.objectWillChange.sink { changes += 1 }
    defer { subscription.cancel() }
    controls.reset()
    XCTAssertEqual(changes, 0)
    controls.display("providers")
    controls.display("providers")
    XCTAssertEqual(changes, 1)
    let url: URL = try XCTUnwrap(URL(string: "https://fixture.invalid/"))
    session.begin(url, store: UUID(), message: "远程")
    controls.display("providers")
    XCTAssertEqual(changes, 2)
    XCTAssertEqual(controls.current, .providers)
    controls.display("plugin-one")
    controls.display("plugin-one")
    XCTAssertEqual(changes, 3)
    controls.reset()
    controls.reset()
    XCTAssertEqual(changes, 4)
  }
}

@MainActor
private final class NativeScrollReceiver: NSObject, WKScriptMessageHandler {
  var finished: XCTestExpectation?
  private(set) var catalogs: [[String]] = []
  private(set) var backStates: [String] = []

  func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
    XCTAssertTrue(message.frameInfo.isMainFrame)
    guard let body: String = message.body as? String else { return XCTFail("网页消息类型错误") }
    if message.name == NativePageControls.pluginPagesChannel {
      if body == "catalog-changed" {
        finished?.fulfill()
      } else if let pages: [NativePluginPage] = try? JSONDecoder().decode([NativePluginPage].self, from: Data(body.utf8)) {
        catalogs.append(pages.map(\.title))
      } else {
        XCTFail("目录格式错误")
      }
    } else if body.hasPrefix("back-") {
      backStates.append(body)
    }
  }
}
