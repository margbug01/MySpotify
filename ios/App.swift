// The app: Go and the audio session set up before anything shows, then the window.
import UIKit

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(_ app: UIApplication, didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        Vinyl.shared.start()
        Audio.shared.start()
        #if DEBUG
        Mock.start()
        #endif
        Updates.shared.start()
        return true
    }
    func application(_ app: UIApplication, configurationForConnecting session: UISceneSession, options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let c = UISceneConfiguration(name: nil, sessionRole: session.role)
        c.delegateClass = SceneDelegate.self
        return c
    }
    // It may still be playing as the listener throws it away.
    func applicationWillTerminate(_ app: UIApplication) { Vinyl.shared.saveSession() }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        guard let scene = scene as? UIWindowScene else { return }
        let window = UIWindow(windowScene: scene)
        window.tintColor = accent
        let tabs = Tabs()
        tabs.setPages(UINavigationController(rootViewController: page(.home, wide: false)),
                      UINavigationController(rootViewController: page(.library, wide: false)),
                      UINavigationController(rootViewController: page(.search, wide: false)))
        let root = Root(tabs)
        window.rootViewController = root
        window.makeKeyAndVisible()
        self.window = window
        #if DEBUG
        Mock.open(root)
        #endif
        self.scene(scene, openURLContexts: options.urlContexts)
    }

    func scene(_ scene: UIScene, openURLContexts contexts: Set<UIOpenURLContext>) {
        if let url = contexts.first?.url { SpotifyLink.open(url.absoluteString) }
    }
}
