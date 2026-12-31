// What a song, a playlist and their menus can do, and the small things that say how it went.
import UIKit

extension UIViewController {
    /// The controller on top of everything shown.
    static var top: UIViewController? {
        let scene = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
        var top = scene?.windows.first { $0.isKeyWindow }?.rootViewController ?? scene?.windows.first?.rootViewController
        while let next = top?.presentedViewController, !next.isBeingDismissed { top = next }
        return top
    }

    func share(_ things: [Any], from view: UIView) {
        let sheet = UIActivityViewController(activityItems: things, applicationActivities: nil)
        sheet.popoverPresentationController?.sourceView = view
        sheet.popoverPresentationController?.sourceRect = view.bounds
        present(sheet, animated: true)
    }

    /// Asks for a line of text.
    func prompt(_ title: String, placeholder: String, text: String = "", done: String, keyboard: UIKeyboardType = .default,
                blank: Bool = false, _ got: @escaping (String) -> Void) {
        let ask = UIAlertController(title: title, message: nil, preferredStyle: .alert)
        ask.addTextField { field in
            field.placeholder = placeholder
            field.text = text
            field.keyboardType = keyboard
            field.clearButtonMode = .whileEditing
            if keyboard == .URL { field.autocapitalizationType = .none; field.autocorrectionType = .no }
        }
        ask.addAction(UIAlertAction(title: String(localized: "取消"), style: .cancel))
        ask.addAction(UIAlertAction(title: done, style: .default) { [unowned ask] _ in
            let text = (ask.textFields?.first?.text ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            if blank || !text.isEmpty { got(text) }
        })
        present(ask, animated: true)
    }
}

/// A line that says what was done, at the foot of the screen for a moment.
@MainActor func toast(_ text: String) {
    guard let window = UIApplication.shared.connectedScenes.compactMap({ ($0 as? UIWindowScene)?.windows.first { $0.isKeyWindow } }).first else { return }
    let tag = 7301
    window.viewWithTag(tag)?.removeFromSuperview()
    let words = label(text, 14, .semibold, .white, lines: 0)
    words.textAlignment = .center
    let box = pad(words, 18, 11, 11)
    box.tag = tag
    box.isUserInteractionEnabled = false
    box.backgroundColor = UIColor(white: 0.12, alpha: 0.94)
    box.layer.cornerRadius = 20
    box.layer.cornerCurve = .continuous
    box.translatesAutoresizingMaskIntoConstraints = false
    window.addSubview(box)
    NSLayoutConstraint.activate([
        box.centerXAnchor.constraint(equalTo: window.centerXAnchor), box.widthAnchor.constraint(lessThanOrEqualTo: window.widthAnchor, constant: -48),
        box.bottomAnchor.constraint(equalTo: window.safeAreaLayoutGuide.bottomAnchor, constant: -140),
    ])
    box.alpha = 0
    box.transform = CGAffineTransform(translationX: 0, y: 16)
    spring(0.4) { box.alpha = 1; box.transform = .identity }
    UIAccessibility.post(notification: .announcement, argument: text)
    after(2.2) { UIView.animate(withDuration: 0.25) { box.alpha = 0 } completion: { _ in box.removeFromSuperview() } }
}

/// Does something Spotify is asked for, and says so when it did, or why not.
@MainActor func attempt(_ done: String?, _ failed: String, _ what: @escaping () async throws -> Void) {
    Task {
        do {
            try await what()
            if let done { toast(done) }
        } catch { toast("\(failed)：\(error.localizedDescription)") }
    }
}

/// Where a Spotify URI is on the web, to share.
func webLink(_ uri: String) -> URL? {
    let parts = uri.split(separator: ":")
    return parts.count == 3 ? URL(string: "https://open.spotify.com/\(parts[1])/\(parts[2])") : nil
}

@MainActor func newPlaylist(with t: Track? = nil) {
    Vinyl.shared.signedIn {
        UIViewController.top?.prompt(String(localized: "新建歌单"), placeholder: String(localized: "歌单名称"), done: String(localized: "创建")) { name in
            attempt(t == nil ? String(localized: "已创建「\(name)」") : String(localized: "已添加到「\(name)」"), String(localized: "没能创建")) {
                let list = try await Vinyl.shared.createPlaylist(name)
                if let t { try await Vinyl.shared.add(t, to: list) }
            }
        }
    }
}

// MARK: - Track menu

final class TrackMenu: UIViewController {
    private let track: Track, list: Playlist?

    /// Shows t's menu; list is the page's it was asked on.
    static func show(_ t: Track, in list: Playlist? = nil, more: Bool = false) {
        let menu = TrackMenu(t, list)
        menu.more = more
        menu.loadViewIfNeeded()
        let sheet = menu.sheetPresentationController
        let height = menu.content.systemLayoutSizeFitting(CGSize(width: 327, height: 0), withHorizontalFittingPriority: .required, verticalFittingPriority: .fittingSizeLevel).height + 32
        sheet?.detents = [.custom { min(height, $0.maximumDetentValue) }]
        sheet?.prefersGrabberVisible = true
        UIViewController.top?.present(menu, animated: true)
    }

    private init(_ t: Track, _ list: Playlist?) {
        track = t; self.list = list
        super.init(nibName: nil, bundle: nil)
    }
    required init?(coder: NSCoder) { fatalError() }

    private let scroll = Scroll()
    private var content = UIView()
    private var more = false

    private var items: [(String, String, () -> Void)] {
        let t = track, vinyl = Vinyl.shared
        func mine(_ what: @escaping () -> Void) -> () -> Void { { vinyl.signedIn(what) } }
        var extra: [(String, String, () -> Void)] = []
        var items: [(String, String, () -> Void)] = [
            ("text.line.first.and.arrowtriangle.forward", String(localized: "下一首播放"), mine { vinyl.playNext(t); toast(String(localized: "会在这首之后播放")) }),
            ("text.line.last.and.arrowtriangle.forward", String(localized: "加入待播清单"), mine { vinyl.addToQueue(t); toast(String(localized: "已加入待播清单")) }),
        ]
        if !t.episode {
            let liked = vinyl.isLiked(t)
            items += [
                (liked ? "heart.fill" : "heart", liked ? String(localized: "取消喜欢") : String(localized: "喜欢"), mine { vinyl.like(t, !liked) }),
                ("plus.circle", String(localized: "添加到歌单"), mine { AddToPlaylist.show(t) }),
            ]
            let current = Root.current?.showing?.route
            if current != .song(t.id), current != .song(t.likeID) {
                extra.append(("music.note", String(localized: "查看歌曲"), { Root.current?.open(.song(t.id)) }))
            }
            extra.append(("person.2", String(localized: "查看制作人员"), { CreditsSheet.show(t) }))
            extra.append(("doc.on.doc", String(localized: "复制歌名和歌手"), {
                UIPasteboard.general.string = [t.name, t.by].filter { !$0.isEmpty }.joined(separator: " - ")
                toast(String(localized: "已复制"))
            }))
            extra.append(("dot.radiowaves.left.and.right", String(localized: "开始电台"), mine { vinyl.startRadio(t.uri, t.name) }))
        }
        if let list, vinyl.isMine(list), !t.uid.isEmpty {
            extra.append(("minus.circle", String(localized: "从这张歌单移除"), {
                attempt(String(localized: "已移除"), String(localized: "没能移除")) {
                    try await vinyl.remove(t, from: list.uri)
                    NotificationCenter.default.post(name: .library, object: list.uri)
                }
            }))
        }
        if !t.album.id.isEmpty {
            items.append(("square.stack", t.episode ? String(localized: "查看播客") : String(localized: "查看专辑"), { Root.current?.open(.item(Item(t.album))) }))
        }
        if !t.episode {
            for a in t.artists where !a.id.isEmpty {
                items.append(("music.mic", t.artists.count == 1 ? String(localized: "查看艺人") : String(localized: "查看艺人：\(a.name)"), { Root.current?.open(.item(Item(a))) }))
            }
        }
        items.append(("square.and.arrow.up", String(localized: "分享"), {
            if let link = webLink(t.uri), let top = UIViewController.top { top.share([link], from: top.view) }
        }))
        if more { return extra }
        if !extra.isEmpty {
            let source = list
            items.append(("ellipsis", String(localized: "更多"), { TrackMenu.show(t, in: source, more: true) }))
        }
        return items
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        let about = track.episode || track.album.name.isEmpty ? track.by : "\(track.by) · \(track.album.name)"
        let head = stack(.horizontal, 12, [cover(track.album.picUrl, 56), stack(.vertical, 2, [label(track.name, 17, .semibold), label(about, 13, .regular, .secondaryLabel)])], align: .center)
        let rows = stack(.vertical, 0, items.map { icon, title, act in
            let i = symbol(icon, 19, accent, .medium); fix(i, 30)
            let row = stack(.horizontal, 14, [i, label(title, 17, lines: 0), UIView()], align: .center)
            row.heightAnchor.constraint(greaterThanOrEqualToConstant: 48).isActive = true
            let press = Press(row) { [weak self] in self?.dismiss(animated: true) { act() } }
            press.depth = 0.98
            press.isAccessibilityElement = true
            press.accessibilityLabel = title
            press.accessibilityTraits = .button
            return press
        })
        let all = stack(.vertical, 14, [head, rows])
        content = all
        all.translatesAutoresizingMaskIntoConstraints = false
        scroll.frame = view.bounds
        scroll.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(scroll)
        scroll.addSubview(all)
        let area = scroll.contentLayoutGuide
        NSLayoutConstraint.activate([
            all.topAnchor.constraint(equalTo: area.topAnchor, constant: 28), all.bottomAnchor.constraint(equalTo: area.bottomAnchor, constant: -20),
            all.leadingAnchor.constraint(equalTo: area.leadingAnchor, constant: 24), all.trailingAnchor.constraint(equalTo: area.trailingAnchor, constant: -24),
            all.widthAnchor.constraint(equalTo: scroll.frameLayoutGuide.widthAnchor, constant: -48),
        ])
    }
}

/// Picks one of the listener's own playlists for a song.
final class AddToPlaylist: UITableViewController {
    private let track: Track
    private var lists: [Playlist] = []
    private var note: String? = String(localized: "正在加载…")

    static func show(_ t: Track) {
        let nav = UINavigationController(rootViewController: AddToPlaylist(t))
        nav.sheetPresentationController?.detents = [.medium(), .large()]
        UIViewController.top?.present(nav, animated: true)
    }
    private init(_ t: Track) { track = t; super.init(style: .plain) }
    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = String(localized: "添加到歌单")
        tableView.rowHeight = 64
        navigationItem.leftBarButtonItem = UIBarButtonItem(systemItem: .cancel, primaryAction: UIAction { [weak self] _ in self?.dismiss(animated: true) })
        load()
    }

    private func load() {
        Task {
            do {
                _ = try await Vinyl.shared.loadLibrary()
                lists = Vinyl.shared.ownLists
                note = nil
            } catch { note = String(localized: "\(error.localizedDescription)，点一下重试") }
            tableView.reloadData()
        }
    }

    override func tableView(_: UITableView, numberOfRowsInSection: Int) -> Int { 1 + (note == nil ? lists.count : 1) }
    override func tableView(_ table: UITableView, cellForRowAt at: IndexPath) -> UITableViewCell {
        let cell = UITableViewCell()
        let row: UIView
        if at.row == 0 {
            let plus = symbol("plus", 18, accent); fix(plus, 48, 48)
            plus.backgroundColor = .tertiarySystemFill
            plus.layer.cornerRadius = 6
            row = stack(.horizontal, 12, [plus, label(String(localized: "新建歌单"), 16, .semibold)], align: .center)
        } else if let note {
            row = label(note, 15, .regular, .secondaryLabel, lines: 0)
        } else {
            let list = lists[at.row - 1]
            row = stack(.horizontal, 12, [cover(list.cover, 48, radius: 6), label(list.name, 16)], align: .center)
        }
        row.frame = cell.contentView.bounds.insetBy(dx: 20, dy: 0)
        row.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        cell.contentView.addSubview(row)
        return cell
    }
    override func tableView(_ table: UITableView, didSelectRowAt at: IndexPath) {
        table.deselectRow(at: at, animated: true)
        let track = track
        if at.row == 0 { return dismiss(animated: true) { newPlaylist(with: track) } }
        guard note == nil else { note = String(localized: "正在加载…"); table.reloadData(); return load() }
        let list = lists[at.row - 1]
        dismiss(animated: true) {
            attempt(String(localized: "已添加到「\(list.name)」"), String(localized: "没能添加")) { try await Vinyl.shared.add(track, to: list) }
        }
    }
}
