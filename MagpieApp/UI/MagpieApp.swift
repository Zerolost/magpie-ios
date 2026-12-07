import SwiftUI
import UIKit

@main
@MainActor
final class MagpieAppDelegate: UIResponder, UIApplicationDelegate {
    let runtime = MagpieAppModel()

    func application(_ application: UIApplication, configurationForConnecting connectingSceneSession: UISceneSession, options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let configuration = UISceneConfiguration(name: "Default Configuration", sessionRole: connectingSceneSession.role)
        configuration.delegateClass = MagpieSceneDelegate.self
        return configuration
    }

    func application(_ application: UIApplication, didDiscardSceneSessions sceneSessions: Set<UISceneSession>) {
        for session in sceneSessions {
            if let scene = session.scene as? UIWindowScene {
                scene.delegate = nil
            }
        }
    }
}

@MainActor
final class MagpieSceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options connectionOptions: UIScene.ConnectionOptions) {
        guard let windowScene = scene as? UIWindowScene else { return }
        guard let runtime = (UIApplication.shared.delegate as? MagpieAppDelegate)?.runtime else { return }
        let controller = UIHostingController(rootView: RootView(runtime: runtime))
        let window = UIWindow(windowScene: windowScene)
        window.rootViewController = controller
        window.makeKeyAndVisible()
        self.window = window
        connectionOptions.urlContexts.forEach { context in
            runtime.handleImportURL(context.url)
        }
        runtime.refresh()
    }

    func sceneDidBecomeActive(_ scene: UIScene) {
        appRuntime?.refresh()
    }

    func sceneWillEnterForeground(_ scene: UIScene) {
        appRuntime?.refresh()
    }

    func sceneDidEnterBackground(_ scene: UIScene) {
        appRuntime?.saveState()
    }

    func scene(_ scene: UIScene, openURLContexts URLContexts: Set<UIOpenURLContext>) {
        guard let runtime = appRuntime else { return }
        URLContexts.forEach { context in
            runtime.handleImportURL(context.url)
        }
        runtime.refresh()
    }

    private var appRuntime: MagpieAppModel? {
        (UIApplication.shared.delegate as? MagpieAppDelegate)?.runtime
    }
}

struct RootView: View {
    @ObservedObject var runtime: MagpieAppModel
    @State private var selectedTab = 0

    var body: some View {
        TabView(selection: $selectedTab) {
            DashboardView(runtime: runtime)
                .tabItem { Label("Dashboard", systemImage: "rectangle.grid.2x2") }
                .tag(0)
            ProviderView(runtime: runtime)
                .tabItem { Label("Providers", systemImage: "server.rack") }
                .tag(1)
            RoutesView(runtime: runtime)
                .tabItem { Label("Routes", systemImage: "arrow.triangle.branch") }
                .tag(2)
            LogsView(runtime: runtime)
                .tabItem { Label("Logs", systemImage: "list.bullet.rectangle") }
                .tag(3)
            WebConsoleView(runtime: runtime)
                .tabItem { Label("Console", systemImage: "rectangle.and.text.magnifyingglass") }
                .tag(4)
            SettingsView(runtime: runtime)
                .tabItem { Label("Settings", systemImage: "gearshape") }
                .tag(5)
        }
        .tint(.indigo)
    }
}
