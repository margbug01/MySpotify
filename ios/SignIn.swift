// Spotify's own sign-in page, whose cookies sign the app in once it lands on the web player.
import Network
import UIKit
import WebKit

final class SignIn: UIViewController, WKNavigationDelegate, WKUIDelegate {
    private static let first = URL(string: "https://accounts.spotify.com/login?continue=https%3A%2F%2Fopen.spotify.com%2F")!
    private var web: WKWebView!
    private let bar = UIProgressView(progressViewStyle: .bar)
    private let spinner = UIActivityIndicatorView(style: .large)
    private let problem = stack(.vertical, 14, [], align: .center)
    private var handed = false
    private var progress: NSKeyValueObservation?

    static func show() {
        guard let top = UIViewController.top, !(top is SignIn), !((top as? UINavigationController)?.viewControllers.first is SignIn) else { return }
        let nav = UINavigationController(rootViewController: SignIn())
        nav.modalPresentationStyle = .formSheet
        top.present(nav, animated: true)
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = String(localized: "登录 Spotify")
        view.backgroundColor = .systemBackground
        navigationItem.leftBarButtonItem = UIBarButtonItem(systemItem: .cancel, primaryAction: UIAction { [weak self] _ in self?.dismiss(animated: true) })
        navigationItem.rightBarButtonItem = UIBarButtonItem(systemItem: .refresh, primaryAction: UIAction { [weak self] _ in self?.begin() })
        isModalInPresentation = true

        let config = WKWebViewConfiguration()
        // Its cookies are kept by the app alone: signing out, or in as another, starts afresh.
        config.websiteDataStore = .nonPersistent()
        if #available(iOS 17.0, *), let proxy = SignIn.proxy { config.websiteDataStore.proxyConfigurations = [proxy] }
        // As Safari names itself: Google turns away a sign-in from a web view that does not.
        config.applicationNameForUserAgent = "Version/18.0 Mobile/15E148 Safari/604.1"
        web = WKWebView(frame: .zero, configuration: config)
        web.navigationDelegate = self
        web.uiDelegate = self
        web.allowsBackForwardNavigationGestures = true
        for v in [web, bar, spinner, problem] as [UIView] { v.translatesAutoresizingMaskIntoConstraints = false; view.addSubview(v) }
        bar.progressTintColor = accent
        NSLayoutConstraint.activate([
            web.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor), web.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            web.leadingAnchor.constraint(equalTo: view.leadingAnchor), web.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            bar.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor), bar.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            bar.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            spinner.centerXAnchor.constraint(equalTo: view.centerXAnchor), spinner.centerYAnchor.constraint(equalTo: view.centerYAnchor),
            problem.centerXAnchor.constraint(equalTo: view.centerXAnchor), problem.centerYAnchor.constraint(equalTo: view.centerYAnchor),
            problem.widthAnchor.constraint(lessThanOrEqualTo: view.widthAnchor, constant: -64),
        ])
        progress = web.observe(\.estimatedProgress) { [weak self] web, _ in
            DispatchQueue.main.async {
                self?.bar.progress = Float(web.estimatedProgress)
                self?.bar.isHidden = web.estimatedProgress >= 1
            }
        }
        begin()
    }

    /// The listener's own proxy, which a web view takes from iOS 17; before, it goes by the system's.
    @available(iOS 17.0, *) private static var proxy: ProxyConfiguration? {
        let own = Settings.shared.proxy
        guard !own.isEmpty, let url = URLComponents(string: own.contains("://") ? own : "http://" + own),
              let host = url.host, let port = url.port.flatMap({ NWEndpoint.Port(rawValue: UInt16(clamping: $0)) }) else { return nil }
        let end = NWEndpoint.hostPort(host: NWEndpoint.Host(host), port: port)
        let proxy = url.scheme?.hasPrefix("socks") == true ? ProxyConfiguration(socksv5Proxy: end)
            : ProxyConfiguration(httpCONNECTProxy: end, tlsOptions: url.scheme == "https" ? NWProtocolTLS.Options() : nil)
        if let user = url.user { proxy.applyCredential(username: user, password: url.password ?? "") }
        return proxy
    }

    private func begin() {
        handed = false
        say(nil)
        web.load(URLRequest(url: SignIn.first))
    }

    private func say(_ text: String?) {
        problem.arrangedSubviews.forEach { $0.removeFromSuperview() }
        web.isHidden = text != nil
        guard let text else { return }
        let words = label(text, 15, .regular, .secondaryLabel, lines: 0)
        words.textAlignment = .center
        let again = button(.tinted(), String(localized: "重试"))
        again.addAction(UIAction { [weak self] _ in self?.begin() }, for: .touchUpInside)
        problem.addArrangedSubview(words)
        problem.addArrangedSubview(again)
    }

    // MARK: The web view

    func webView(_ web: WKWebView, didCommit: WKNavigation!) { take() }
    func webView(_ web: WKWebView, didFinish: WKNavigation!) { take() }

    private func take() {
        guard !handed, web.url?.host == "open.spotify.com" else { return }
        web.configuration.websiteDataStore.httpCookieStore.getAllCookies { [weak self] cookies in
            guard let self, !self.handed else { return }
            // Those a browser sends the web player.
            let mine = cookies.filter { c in
                let domain = c.domain.hasPrefix(".") ? String(c.domain.dropFirst()) : c.domain
                return domain == "open.spotify.com" || domain == "spotify.com"
            }
            guard mine.contains(where: { $0.name == "sp_dc" }) else { return }
            self.handed = true
            self.web.stopLoading()
            self.web.isHidden = true
            self.spinner.startAnimating()
            Task {
                do {
                    try await Vinyl.shared.signIn(cookies: mine.map { "\($0.name)=\($0.value)" }.joined(separator: "; "))
                    self.dismiss(animated: true)
                    toast(String(localized: "已登录"))
                } catch {
                    self.say(String(localized: "登录没能完成：\(error.localizedDescription)"))
                }
                self.spinner.stopAnimating()
            }
        }
    }

    func webView(_ web: WKWebView, didFailProvisionalNavigation: WKNavigation!, withError error: Error) { failed(error) }
    func webView(_ web: WKWebView, didFail: WKNavigation!, withError error: Error) { failed(error) }
    private func failed(_ error: Error) {
        let e = error as NSError
        // Cancelled by the next page, or handed to an app: not a failure.
        guard !handed, e.code != NSURLErrorCancelled, !(e.domain == "WebKitErrorDomain" && e.code == 102) else { return }
        log("sign-in page: \(e.domain) \(e.code)")
        say(String(localized: "打不开 Spotify 的登录页，检查网络或代理"))
    }

    func webViewWebContentProcessDidTerminate(_ web: WKWebView) { web.reload() }

    // Links and buttons that ask for a window of their own open in this one.
    func webView(_ web: WKWebView, createWebViewWith: WKWebViewConfiguration, for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if action.targetFrame == nil { web.load(action.request) }
        return nil
    }

    // The page's own links to the Spotify app stay here.
    func webView(_ web: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        let scheme = action.request.url?.scheme ?? ""
        decisionHandler(["http", "https", "about", "blob", "data"].contains(scheme) ? .allow : .cancel)
    }
}
