// What the listener chose, kept between runs, and the screen it is chosen on.
import CFNetwork
import Mobile
import UIKit

@MainActor final class Settings {
    static let shared = Settings()
    private let kept = UserDefaults.standard
    private init() {
        kept.register(defaults: ["cacheMB": 1024, "rate": 1.0])
    }

    var highQuality: Bool {
        get { kept.bool(forKey: "highQuality") }
        set { kept.set(newValue, forKey: "highQuality"); MobileSetHighQuality(newValue) }
    }
    var cacheMB: Int {
        get { kept.integer(forKey: "cacheMB") }
        set { kept.set(newValue, forKey: "cacheMB"); Vinyl.shared.tell { MobileSetCache(newValue) } }
    }
    var cdnDirect: Bool {
        get { kept.bool(forKey: "cdnDirect") }
        set { kept.set(newValue, forKey: "cdnDirect"); MobileSetCDNDirect(newValue) }
    }
    /// The speed podcasts play at.
    var rate: Double {
        get { kept.double(forKey: "rate") }
        set { kept.set(newValue, forKey: "rate") }
    }
    /// The listener's own proxy, host:port or a URL; "" goes by the system's.
    private(set) var proxy: String {
        get { kept.string(forKey: "proxy") ?? "" }
        set { kept.set(newValue, forKey: "proxy") }
    }

    /// Takes the proxy p, unless Go cannot read it.
    func choose(proxy p: String) -> Bool {
        let p = p.trimmingCharacters(in: .whitespaces)
        guard MobileSetProxy(p, nil) else { applyProxy(); return false }
        proxy = p
        applyProxy()
        return true
    }

    /// Has Go's requests take the listener's proxy, else the system's, which Go cannot read on iOS.
    func applyProxy() {
        let use = proxy.isEmpty ? Settings.systemProxy : proxy
        if !MobileSetProxy(use, nil) { MobileSetProxy("", nil) }
    }

    /// The proxy the network is set to: a configuration file (PAC) is left alone.
    private static var systemProxy: String {
        guard let set = CFNetworkCopySystemProxySettings()?.takeRetainedValue() as? [String: Any] else { return "" }
        for (key, scheme) in [("HTTPS", "http"), ("HTTP", "http"), ("SOCKS", "socks5")] {
            guard set[key + "Enable"] as? Int == 1, let host = set[key + "Proxy"] as? String, let port = set[key + "Port"] as? Int, !host.isEmpty else { continue }
            return "\(scheme)://\(host.contains(":") ? "[\(host)]" : host):\(port)"
        }
        return ""
    }
}

final class SettingsPage: UITableViewController {
    private struct Row {
        let title: String
        var detail = ""
        var view: UIView?
        var color = UIColor.label
        var subtitle = false
        var tap: ((UITableViewCell) -> Void)?
    }
    private var groups: [(title: String, foot: String, rows: [Row])] = []
    private let caches = [(0, String(localized: "不缓存")), (512, "512 MB"), (1024, "1 GB"), (2048, "2 GB"), (4096, "4 GB")]

    /// Shows it over whatever is on the screen: a sheet, on a pad a form.
    static func show(accentPage: Bool = false) {
        guard let top = UIViewController.top else { return }
        let nav = UINavigationController(rootViewController: SettingsPage(style: .insetGrouped))
        if accentPage { nav.pushViewController(AccentPage(style: .insetGrouped), animated: false) }
        nav.modalPresentationStyle = .formSheet
        top.present(nav, animated: true)
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = String(localized: "设置")
        navigationItem.rightBarButtonItem = UIBarButtonItem(systemItem: .done, primaryAction: UIAction { [weak self] _ in self?.dismiss(animated: true) })
        NotificationCenter.default.addObserver(self, selector: #selector(fill), name: .account, object: nil)
        NotificationCenter.default.addObserver(self, selector: #selector(fill), name: .accentChanged, object: nil)
        NotificationCenter.default.addObserver(self, selector: #selector(fill), name: .updateChanged, object: nil)
        fill()
    }

    private func toggle(_ on: Bool, _ name: String, _ change: @escaping (Bool) -> Void) -> UISwitch {
        let s = UISwitch()
        s.isOn = on
        s.onTintColor = accent
        s.accessibilityLabel = name
        s.addAction(UIAction { [unowned s] _ in change(s.isOn) }, for: .valueChanged)
        return s
    }

    @objc private func fill() {
        let set = Settings.shared, vinyl = Vinyl.shared
        let account: [Row] = if let me = vinyl.profile {
            [Row(title: me.name, detail: me.userId == me.name ? "" : me.userId, tap: { [weak self] _ in
                self?.dismiss(animated: true) { Root.current?.open(.profile(me.userId)) }
            }),
             Row(title: String(localized: "退出登录"), color: .systemRed, tap: { [weak self] in self?.leave($0) })]
        } else {
            [Row(title: vinyl.restoring ? String(localized: "正在登录…") : String(localized: "登录 Spotify"), color: accent, tap: { [weak self] _ in self?.dismiss(animated: true) { SignIn.show() } })]
        }
        let size = UIButton(configuration: .plain())
        size.configuration?.title = caches.first { $0.0 == set.cacheMB }?.1 ?? "\(set.cacheMB.formatted(.number.locale(appLocale))) MB"
        size.configuration?.contentInsets = .zero
        size.showsMenuAsPrimaryAction = true
        size.accessibilityLabel = String(localized: "缓存上限")
        size.menu = UIMenu(children: caches.map { mb, name in
            UIAction(title: name, state: mb == set.cacheMB ? .on : .off) { [weak self] _ in set.cacheMB = mb; self?.fill() }
        })
        size.sizeToFit()
        let updates = Updates.shared
        let automatic = String(localized: "自动检查更新")
        var about = [Row(title: "MySpotify", detail: Updates.version)]
        if let release = updates.release {
            about.append(Row(title: String(localized: "新版本 \(release.version)"), detail: release.notes, color: accent, subtitle: true, tap: { _ in
                UIApplication.shared.open(release.url)
            }))
        }
        about.append(Row(title: automatic, view: toggle(updates.automatic, automatic) { updates.automatic = $0 }))
        about.append(Row(title: String(localized: "导出日志"), color: accent, tap: { [weak self] cell in
            guard Vinyl.shared.logReady else { toast(String(localized: "导出失败，请重试")); return }
            self?.share([Vinyl.logFile], from: cell)
        }))
        groups = [
            (String(localized: "账号"), vinyl.profile == nil ? String(localized: "不登录也可以浏览和搜索；播放和自己的音乐库需要登录。") : "", account),
            ("", "", [
                Row(title: String(localized: "强调色"), detail: AccentOption.current.name, tap: { [weak self] _ in
                    self?.navigationController?.pushViewController(AccentPage(style: .insetGrouped), animated: true)
                }),
                Row(title: String(localized: "语言"), detail: appLocale.localizedString(forIdentifier: appLocale.identifier) ?? appLocale.identifier, tap: { _ in
                    if let url = URL(string: UIApplication.openSettingsURLString) { UIApplication.shared.open(url) }
                }),
            ]),
            (String(localized: "播放设置"), String(localized: "高音质需要 Premium，免费账号会自动用普通音质，从下一首歌开始生效。听过的歌存在本机，再听时不用重新下载。"), [
                Row(title: String(localized: "高音质"), view: toggle(set.highQuality, String(localized: "高音质")) { set.highQuality = $0 }),
                Row(title: String(localized: "缓存上限"), view: size),
                Row(title: String(localized: "清除听歌统计"), color: .systemRed, tap: { [weak self] _ in self?.confirmClearListening() }),
            ]),
            (String(localized: "网络"), String(localized: "代理留空则跟随系统；可填 http、https 或 socks5 代理，如 127.0.0.1:7890。\n歌曲、视频和图片直接从 Spotify 的 CDN 下载，省代理流量；登录和其他请求仍走代理。放不出来就关掉。"), [
                Row(title: String(localized: "代理"), detail: set.proxy.isEmpty ? String(localized: "跟随系统") : set.proxy, tap: { [weak self] _ in self?.askProxy() }),
                Row(title: String(localized: "歌曲和图片不走代理"), view: toggle(set.cdnDirect, String(localized: "歌曲和图片不走代理")) { set.cdnDirect = $0 }),
            ]),
            (String(localized: "关于"), "", about),
        ]
        tableView.reloadData()
    }

    private func leave(_ cell: UITableViewCell) {
        let sheet = UIAlertController(title: String(localized: "退出登录？"), message: String(localized: "播放会停下，待播清单也会清空。"), preferredStyle: .actionSheet)
        sheet.addAction(UIAlertAction(title: String(localized: "退出登录"), style: .destructive) { _ in Vinyl.shared.signOut() })
        sheet.addAction(UIAlertAction(title: String(localized: "取消"), style: .cancel))
        sheet.popoverPresentationController?.sourceView = cell
        present(sheet, animated: true)
    }

    private func askProxy() {
        prompt(String(localized: "代理"), placeholder: String(localized: "留空则跟随系统"), text: Settings.shared.proxy, done: String(localized: "保存"), keyboard: .URL, blank: true) { [weak self] text in
            if Settings.shared.choose(proxy: text) { self?.fill() } else { toast(String(localized: "代理格式不对，要有主机和端口")) }
        }
    }

    override func numberOfSections(in: UITableView) -> Int { groups.count }
    override func tableView(_: UITableView, numberOfRowsInSection s: Int) -> Int { groups[s].rows.count }
    override func tableView(_: UITableView, titleForHeaderInSection s: Int) -> String? { groups[s].title }
    override func tableView(_: UITableView, titleForFooterInSection s: Int) -> String? { groups[s].foot.isEmpty ? nil : groups[s].foot }
    override func tableView(_: UITableView, cellForRowAt at: IndexPath) -> UITableViewCell {
        let row = groups[at.section].rows[at.row]
        let cell = UITableViewCell()
        var c = row.subtitle ? UIListContentConfiguration.subtitleCell() : UIListContentConfiguration.valueCell()
        c.text = row.title
        c.textProperties.numberOfLines = 0
        c.secondaryTextProperties.numberOfLines = 0
        c.textProperties.color = row.color
        c.secondaryText = row.detail.isEmpty ? nil : row.detail
        cell.contentConfiguration = c
        if row.subtitle { cell.accessoryType = .disclosureIndicator }
        cell.accessoryView = row.view
        cell.selectionStyle = row.tap == nil ? .none : .default
        return cell
    }
    override func tableView(_ table: UITableView, didSelectRowAt at: IndexPath) {
        table.deselectRow(at: at, animated: true)
        if let cell = table.cellForRow(at: at) { groups[at.section].rows[at.row].tap?(cell) }
    }
}
