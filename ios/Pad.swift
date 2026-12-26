// A pad's screens, laid out as the desktop app is: a side bar (a drawer under 1000pt), back and
// forward over the page, and the player along the foot. The numbers and colors are the desktop's
// (internal/app: ui_kit.go, ui_main.go, ui_home.go, ui_player.go), its accent swapped for Spotify's green.
import UIKit

/// The desktop's palette, light and dark.
enum Ink {
    private static func pair(_ light: Int, _ a: CGFloat, _ dark: Int, _ b: CGFloat) -> UIColor {
        UIColor { $0.userInterfaceStyle == .dark ? UIColor(rgb: dark, b) : UIColor(rgb: light, a) }
    }
    static let bg = pair(0xFFFFFF, 1, 0x141416, 1)
    static let side = pair(0xF4F4F6, 1, 0x1C1C1F, 1)
    static let text = pair(0x1D1D1F, 1, 0xF5F5F7, 1)
    static let muted = pair(0x3C3C43, 0.62, 0xEBEBF5, 0.56)
    static let faint = pair(0x3C3C43, 0.32, 0xEBEBF5, 0.30)
    static let hairline = pair(0x000000, 0.07, 0xFFFFFF, 0.07)
    static let hover = pair(0x000000, 0.04, 0xFFFFFF, 0.06)
    static let press = pair(0x000000, 0.08, 0xFFFFFF, 0.10)
}

extension Notification.Name {
    /// The song, whether it plays, where it is or one of its switches changed.
    static let playback = Notification.Name("playback")
}

/// A page of the pad.
enum Route: Equatable {
    case home, daily, charts, browse, recent
    case search(String)
    case list(String, [Item])
    case item(Item)
}

// MARK: - Made-up data

let dailyItem = Item(name: "每日推荐", cover: "hits")
private let likedItem = Item(name: "我喜欢的音乐", cover: "liked", kind: .liked)
private func albumItem(_ name: String, _ cover: String) -> Item { Item(name: name, cover: cover, note: "陳奕迅", kind: .album) }
private func list(_ name: String, _ cover: String, _ note: String = "") -> Item { Item(name: name, cover: cover, note: note) }
private func artist(_ name: String, _ cover: String) -> Item { Item(name: name, cover: cover, note: "艺人", kind: .artist) }

private let mine = [likedItem, list("通勤路上", "replay"), list("睡前", "rnb"), list("K 歌金曲", "frontline")]
private let saved = [albumItem("廣東精選", "canto"), thisAlbum, albumItem("認了吧", "admit"), albumItem("Stranger Under My Skin", "stranger")]
private let followed = [artist("陳奕迅", "eason"), artist("孫燕姿", "sun"), artist("陶喆", "tao"), artist("方大同", "khalil"), artist("林俊傑", "jj")]
private let shortcuts = [likedItem, thisAlbum, list("每日推荐 1", "hits"), saved[2], artist("陳奕迅", "easonsq"), saved[3], mine[1], saved[0]]
private let mixes = [
    ("每日推荐 1", "hits", "陳奕迅、孫燕姿、陶喆 等更多曲风"), ("每日推荐 2", "rnb", "方大同、盧廣仲 等更多曲风"), ("每日推荐 3", "top", "林俊傑、蔡健雅 等更多曲风"),
    ("每日推荐 4", "mint", "王菲、楊千嬅 等更多曲风"), ("每日推荐 5", "friday", "張敬軒、容祖兒 等更多曲风"), ("每日推荐 6", "replay", "五月天、周杰倫 等更多曲风"),
    ("每周新发现", "next", "精选小众宝藏音乐和未来金曲，每周一更新"),
].map { list($0.0, $0.1, $0.2) }
private let hot = [
    ("陳奕迅 精选合辑", "rock", "陳奕迅"), ("华语流行合辑", "frontline", "方大同、陶喆 等"), ("R&B 合辑", "rnb", "盧廣仲、A-Lin 等"),
    ("00 年代合辑", "friday", "孫燕姿、蔡健雅 等"), ("放松合辑", "mint", "林宥嘉、韋禮安 等"), ("合辑 6", "top", "王力宏、蕭敬騰 等"),
].map { list($0.0, $0.1, $0.2) }
private let played = [thisAlbum, saved[2], saved[0], saved[3], albumItem("?", "question"), albumItem("DUO 演唱会", "duo")]
private let podcasts = [("声音漫游", "rock", "播客 · 每周三"), ("城市夜话", "next", "播客 · 每周五"), ("一张唱片", "replay", "播客 · 双周"), ("通勤电台", "frontline", "播客 · 每天")].map { list($0.0, $0.1, $0.2) }
private let charts = [
    ("Top 50 全球", "top"), ("Top 50 香港", "hits"), ("Viral 50 全球", "replay"), ("新歌热播", "friday"), ("Top 50 台灣", "next"),
    ("摇滚新声", "rock"), ("嘻哈热门", "frontline"), ("R&B 热门", "rnb"), ("薄荷电音", "mint"),
].map { list($0.0, $0.1, "Spotify 官方榜单") }

// MARK: - The shell

final class Desk: UIViewController, UINavigationControllerDelegate, UIGestureRecognizerDelegate {
    let player: Player
    let bar = PlayBar()
    private let pages = UINavigationController()
    private let side = SideBar()
    private let scrim = UIControl()
    private let roof = UIView()
    private var backButton = UIButton(), aheadButton = UIButton(), menuButton = UIButton()
    /// The pages as last seen, and those gone back from, the next one last.
    private var trail: [UIViewController] = [], ahead: [UIViewController] = []
    private var drawn = false
    private var fixed: Bool { view.bounds.width >= 1000 }

    init(_ player: Player) {
        self.player = player
        super.init(nibName: nil, bundle: nil)
    }
    required init?(coder: NSCoder) { fatalError() }

    var route: Route { route(of: pages.topViewController) }
    private func route(of page: UIViewController?) -> Route {
        if let album = page as? Album { return album.item == dailyItem ? .daily : .item(album.item) }
        return (page as? Leaf)?.route ?? .home
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = Ink.bg
        addChild(pages)
        view.addSubview(pages.view)
        pages.didMove(toParent: self)
        pages.setNavigationBarHidden(true, animated: false)
        pages.delegate = self
        // Without its bar the system would not let a swipe from the edge go back.
        pages.interactivePopGestureRecognizer?.delegate = self
        pages.setViewControllers([page(.home)], animated: false)

        roof.backgroundColor = Ink.bg
        func arrow(_ name: String, _ title: String, _ tap: @escaping () -> Void) -> UIButton {
            var c = UIButton.Configuration.plain()
            c.image = UIImage(systemName: name, withConfiguration: UIImage.SymbolConfiguration(pointSize: 17, weight: .semibold))
            c.baseForegroundColor = Ink.muted
            c.contentInsets = .zero
            let b = UIButton(configuration: c, primaryAction: UIAction { _ in tap() })
            b.accessibilityLabel = title
            roof.addSubview(b)
            return b
        }
        menuButton = arrow("sidebar.left", "侧边栏") { [weak self] in self?.setDrawer(true) }
        backButton = arrow("chevron.left", "后退") { [weak self] in self?.back() }
        aheadButton = arrow("chevron.right", "前进") { [weak self] in self?.forward() }

        bar.player = player
        bar.open = { [weak self] in self?.player.show(as: $0) }
        side.go = { [weak self] in self?.go($0) }
        side.search = { [weak self] in self?.search($0) }
        side.done = { [weak self] in self?.setDrawer(false) }
        side.account = { [weak self] in self?.account() }
        scrim.backgroundColor = UIColor(white: 0, alpha: 0.28)
        scrim.accessibilityLabel = "关闭侧边栏"
        scrim.addAction(UIAction { [weak self] _ in self?.setDrawer(false) }, for: .touchUpInside)
        side.layer.shadowColor = UIColor.black.cgColor
        side.layer.shadowRadius = 24
        for v in [bar, roof, scrim, side] { view.addSubview(v) }
        for v in [scrim, side] as [UIView] { v.addGestureRecognizer(UIPanGestureRecognizer(target: self, action: #selector(pull))) }
        mark()
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let size = view.bounds.size, inset = view.safeAreaInsets
        let top = inset.top + view.windowControls
        let x: CGFloat = fixed ? 232 : 0, foot = 84 + inset.bottom
        if fixed { drawn = false }
        side.inset(top: top, bottom: inset.bottom)
        placeSide()
        scrim.frame = view.bounds
        roof.frame = CGRect(x: x, y: 0, width: size.width - x, height: top + 48)
        pages.view.frame = CGRect(x: x, y: top + 48, width: size.width - x, height: max(0, size.height - top - 48 - foot))
        bar.frame = CGRect(x: x, y: size.height - foot, width: size.width - x, height: foot)
        menuButton.isHidden = fixed
        var left: CGFloat = fixed ? 24 : 16
        for b in [menuButton, backButton, aheadButton] where !b.isHidden {
            b.frame = CGRect(x: left, y: top + 4, width: 40, height: 40)
            left += 40
        }
    }

    // MARK: Drawer

    private func placeSide() {
        side.frame = CGRect(x: fixed || drawn ? 0 : -232, y: 0, width: 232, height: view.bounds.height)
        side.layer.shadowOpacity = drawn ? 0.3 : 0
        scrim.alpha = drawn ? 1 : 0
        scrim.isUserInteractionEnabled = drawn
    }

    func setDrawer(_ open: Bool) {
        if !open { side.endEditing(true) }
        guard !fixed, open != drawn else { return }
        drawn = open
        spring(0.45, damping: 0.9) { self.placeSide() }
    }

    /// The drawer follows the finger out, and goes if let go far or fast enough.
    @objc private func pull(_ g: UIPanGestureRecognizer) {
        guard drawn else { return }
        let x = min(0, g.translation(in: view).x)
        switch g.state {
        case .changed:
            side.frame.origin.x = x
            scrim.alpha = 1 + x / 232
        case .ended, .cancelled:
            if x + g.velocity(in: view).x * 0.15 < -90 { setDrawer(false) } else { spring(0.45, damping: 0.9) { self.placeSide() } }
        default: break
        }
    }

    // MARK: Pages

    private func page(_ route: Route) -> UIViewController {
        switch route {
        case .daily: Album(dailyItem, on: self)
        case .item(let item): Album(item, on: self)
        default: Leaf(route, self)
        }
    }

    private func fade(_ change: @escaping () -> Void) {
        UIView.transition(with: pages.view, duration: 0.2, options: [.transitionCrossDissolve, .allowUserInteraction], animations: change)
        mark()
    }

    private func push(_ new: Route) {
        guard new != route else { return }
        ahead = []
        fade { self.pages.pushViewController(self.page(new), animated: false) }
    }

    func go(_ new: Route) {
        loadViewIfNeeded()
        setDrawer(false)
        push(new)
    }

    /// What is typed shows as it is typed, in one page however long the word grows.
    private func search(_ query: String) {
        guard !query.isEmpty else { return }
        if case .search = route {
            pages.setViewControllers(pages.viewControllers.dropLast() + [page(.search(query))], animated: false)
        } else {
            push(.search(query))
        }
    }

    private func back() {
        side.endEditing(true)
        pages.popViewController(animated: true)
    }
    private func forward() {
        side.endEditing(true)
        guard let next = ahead.popLast() else { return }
        pages.pushViewController(next, animated: true)
    }

    // Buttons and swipes both end here.
    func navigationController(_ nav: UINavigationController, didShow page: UIViewController, animated: Bool) {
        let now = nav.viewControllers
        if now.count < trail.count { ahead += trail[now.count...].reversed() }
        trail = now
        mark()
    }

    func gestureRecognizerShouldBegin(_ g: UIGestureRecognizer) -> Bool { pages.viewControllers.count > 1 }

    private func mark() {
        side.mark(route)
        backButton.isEnabled = pages.viewControllers.count > 1
        aheadButton.isEnabled = !ahead.isEmpty
    }

    private func account() {
        setDrawer(false)
        let sheet = UIViewController()
        sheet.view.backgroundColor = Ink.bg
        sheet.preferredContentSize = CGSize(width: 420, height: 380)
        sheet.modalPresentationStyle = .formSheet
        let close = UIButton(type: .close, primaryAction: UIAction { [weak sheet] _ in sheet?.dismiss(animated: true) })
        let rows = [("person", "账户"), ("play.circle", "播放"), ("circle.lefthalf.filled", "外观"), ("globe", "语言"), ("info.circle", "关于")].map { name, title in
            let mark = symbol(name, 17, Ink.muted); fix(mark, 28)
            let row = stack(.horizontal, 12, [mark, label(title, 15, .regular, Ink.text), UIView(), symbol("chevron.right", 12, Ink.faint)], align: .center)
            fix(row, nil, 50)
            return row
        }
        let all = stack(.vertical, 4, [stack(.horizontal, 0, [label("设置", 22, .bold, Ink.text), UIView(), close], align: .center)] + rows)
        all.translatesAutoresizingMaskIntoConstraints = false
        sheet.view.addSubview(all)
        NSLayoutConstraint.activate([
            all.topAnchor.constraint(equalTo: sheet.view.topAnchor, constant: 24),
            all.leadingAnchor.constraint(equalTo: sheet.view.leadingAnchor, constant: 28),
            all.trailingAnchor.constraint(equalTo: sheet.view.trailingAnchor, constant: -28),
        ])
        present(sheet, animated: true)
    }

    /// The shelf under an album or an artist.
    func more(_ title: String) -> UIView {
        section(title, [saved[2], saved[3], played[4], played[5], saved[0]], self)
    }

    /// `-screen` on a pad.
    func open(screen: String) {
        switch screen {
        case "daily": go(.daily)
        case "charts": go(.charts)
        case "browse": go(.browse)
        case "recent": go(.recent)
        case "search": side.field.text = "陈奕迅"; search("陈奕迅")
        case "playlist": go(.item(mine[1]))
        case "liked": go(.item(likedItem))
        case "artist": go(.item(followed[0]))
        case "drawer": setDrawer(true)
        default: break
        }
    }
}

// MARK: - Side bar

final class SideBar: UIView, UITextFieldDelegate {
    var go: ((Route) -> Void)?, search: ((String) -> Void)?, done: (() -> Void)?, account: (() -> Void)?
    let field = UITextField()
    private var rows: [(route: Route, row: UIView, icon: UIImageView?)] = []
    private var top: NSLayoutConstraint!, bottom: NSLayoutConstraint!

    init() {
        super.init(frame: .zero)
        backgroundColor = Ink.side

        let box = UIView()
        box.backgroundColor = Ink.hover
        box.layer.cornerRadius = 9
        box.layer.borderWidth = 1 / 2
        fix(box, nil, 36)
        field.placeholder = "搜索歌曲、歌手"
        field.font = .systemFont(ofSize: 14)
        field.textColor = Ink.text
        field.returnKeyType = .search
        field.clearButtonMode = .whileEditing
        field.delegate = self
        field.addAction(UIAction { [weak self] _ in
            guard let self, self.field.markedTextRange == nil else { return }
            self.search?(self.field.text ?? "")
        }, for: .editingChanged)
        let inside = stack(.horizontal, 7, [symbol("magnifyingglass", 14, Ink.muted), field], align: .center)
        inside.translatesAutoresizingMaskIntoConstraints = false
        box.addSubview(inside)

        let nav = [("为你推荐", "house", Route.home), ("每日推荐", "calendar", .daily), ("排行榜", "chart.bar", .charts), ("浏览", "square.grid.2x2", .browse), ("最近播放", "clock", .recent)].map { title, image, route in
            let mark = symbol(image, 17, Ink.text, .medium)
            fix(mark, 22)
            let line = stack(.horizontal, 10, [mark, label(title, 14, .medium, Ink.text), UIView()], align: .center)
            return row(pad(line, 10), title, route, height: 40, icon: mark)
        }

        func heading(_ title: String) -> UIView { pad(label(title, 12, .semibold, Ink.muted), 10, 18, 4) }
        func grid(_ items: [Item]) -> UIView {
            Grid(items.map { item in
                let name = label(item.name, 12.5, .regular, Ink.text)
                let cell = stack(.vertical, 6, [cover(item.cover, nil, radius: 6), name])
                return row(pad(cell, 6, 6, 6), item.name, .item(item))
            }, gapX: 6, gapY: 6) { _ in 2 }
        }
        let artists = followed.map { item in
            let line = stack(.horizontal, 10, [cover(item.cover, 28, radius: 14), label(item.name, 13, .regular, Ink.text), UIView()], align: .center)
            return row(pad(line, 8), item.name, .item(item), height: 40)
        }
        let column = stack(.vertical, 2, nav + [heading("我的歌单"), grid(mine), heading("我的收藏"), grid(saved), heading("关注的艺人")] + artists)

        let face = label("A", 13, .bold, onAccent)
        face.textAlignment = .center
        face.backgroundColor = accent
        face.layer.cornerRadius = 14
        face.clipsToBounds = true
        fix(face, 28, 28)
        let me = Press(pad(stack(.horizontal, 10, [face, label("Alex", 13, .semibold, Ink.text), UIView(), symbol("chevron.up.chevron.down", 11, Ink.faint)], align: .center), 8)) { [weak self] in self?.account?() }
        me.isAccessibilityElement = true
        me.accessibilityLabel = "账户设置"
        fix(me, nil, 48)

        let scroll = Scroll()
        scroll.showsVerticalScrollIndicator = false
        scroll.keyboardDismissMode = .onDrag
        for v in [box, scroll, me, column] as [UIView] { v.translatesAutoresizingMaskIntoConstraints = false }
        scroll.addSubview(column)
        for v in [box, scroll, me] as [UIView] { addSubview(v) }
        top = box.topAnchor.constraint(equalTo: topAnchor)
        bottom = me.bottomAnchor.constraint(equalTo: bottomAnchor)
        NSLayoutConstraint.activate([
            top, bottom,
            box.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 14), box.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -14),
            inside.leadingAnchor.constraint(equalTo: box.leadingAnchor, constant: 10), inside.trailingAnchor.constraint(equalTo: box.trailingAnchor, constant: -6),
            inside.topAnchor.constraint(equalTo: box.topAnchor), inside.bottomAnchor.constraint(equalTo: box.bottomAnchor),
            scroll.topAnchor.constraint(equalTo: box.bottomAnchor, constant: 14), scroll.bottomAnchor.constraint(equalTo: me.topAnchor, constant: -4),
            scroll.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 8), scroll.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -8),
            column.topAnchor.constraint(equalTo: scroll.contentLayoutGuide.topAnchor), column.bottomAnchor.constraint(equalTo: scroll.contentLayoutGuide.bottomAnchor, constant: -8),
            column.leadingAnchor.constraint(equalTo: scroll.contentLayoutGuide.leadingAnchor), column.trailingAnchor.constraint(equalTo: scroll.contentLayoutGuide.trailingAnchor),
            column.widthAnchor.constraint(equalTo: scroll.frameLayoutGuide.widthAnchor),
            me.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 8), me.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -8),
        ])
    }
    required init?(coder: NSCoder) { fatalError() }

    private func row(_ content: UIView, _ name: String, _ route: Route, height: CGFloat? = nil, icon: UIImageView? = nil) -> UIView {
        let p = Press(content) { [weak self] in self?.field.resignFirstResponder(); self?.go?(route) }
        p.depth = 0.97
        p.layer.cornerRadius = 8
        p.isAccessibilityElement = true
        p.accessibilityLabel = name
        p.accessibilityTraits = .button
        if let height { fix(p, nil, height) }
        rows.append((route, p, icon))
        return p
    }

    func inset(top above: CGFloat, bottom below: CGFloat) {
        top.constant = above + 12
        bottom.constant = -below - 8
    }

    /// Lights the row of the page that shows.
    func mark(_ route: Route) {
        for (i, entry) in rows.enumerated() {
            // An album both saved and elsewhere lights once.
            let on = entry.route == route && rows.firstIndex { $0.route == route } == i
            entry.row.backgroundColor = on ? Ink.press : .clear
            entry.icon?.tintColor = on ? accent : Ink.text
        }
        if case .search = route {} else if !field.isFirstResponder { field.text = "" }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        subviews.first?.layer.borderColor = Ink.hairline.resolvedColor(with: traitCollection).cgColor
    }

    func textFieldShouldReturn(_ f: UITextField) -> Bool {
        f.resignFirstResponder()
        search?(f.text ?? "")
        done?()
        return true
    }
}

// MARK: - Play bar

/// The player along the foot of the pad: what plays, the controls over the progress, lyrics and queue.
final class PlayBar: UIView {
    var player: Player! { didSet { update() } }
    var open: ((Player.Mode?) -> Void)?
    let art = cover(playing.cover, nil, radius: 8)
    private let title = label("", 13.5, .semibold, Ink.text), artist = label("", 12, .regular, Ink.muted)
    private let elapsed = label("", 10.5, .regular, Ink.faint), total = label("", 10.5, .regular, Ink.faint)
    private let slider = UISlider()
    private let line = UIView()
    private var info = UIControl()
    private var like = UIButton(), shuffle = UIButton(), previous = UIButton(), play = UIButton(), forward = UIButton(), repeats = UIButton(), lyrics = UIButton(), queueButton = UIButton()

    init() {
        super.init(frame: .zero)
        backgroundColor = Ink.bg
        line.backgroundColor = Ink.hairline
        func control(_ name: String, _ title: String, _ tap: @escaping () -> Void) -> UIButton {
            var c = UIButton.Configuration.plain()
            c.contentInsets = .zero
            let b = UIButton(configuration: c, primaryAction: UIAction { _ in tap() })
            b.accessibilityLabel = title
            addSubview(b)
            return b
        }
        info = Press(UIView()) { [weak self] in self?.open?(nil) }
        info.isAccessibilityElement = true
        info.accessibilityLabel = "打开正在播放"
        for v in [line, art, title, artist, info, elapsed, total, slider] as [UIView] { addSubview(v) }
        art.translatesAutoresizingMaskIntoConstraints = true
        for c in art.constraints { art.removeConstraint(c) }
        like = control("heart", "喜欢") { [weak self] in self?.player.like() }
        shuffle = control("shuffle", "随机播放") { [weak self] in self?.player.flip("shuffle") }
        previous = control("backward.fill", "上一首") { [weak self] in self?.player.skip(-1) }
        play = control("pause.fill", "播放/暂停") { [weak self] in self?.player.togglePlay() }
        forward = control("forward.fill", "下一首") { [weak self] in self?.player.skip(1) }
        repeats = control("repeat", "循环") { [weak self] in self?.player.flip("repeat") }
        lyrics = control("quote.bubble", "歌词") { [weak self] in self?.open?(.lyrics) }
        queueButton = control("list.bullet", "播放清单") { [weak self] in self?.open?(.queue) }
        for l in [elapsed, total] { l.font = .monospacedDigitSystemFont(ofSize: 10.5, weight: .regular) }
        elapsed.textAlignment = .right
        slider.minimumTrackTintColor = Ink.text.withAlphaComponent(0.75)
        slider.maximumTrackTintColor = Ink.press
        if #available(iOS 26.0, *) { slider.sliderStyle = .thumbless } else { slider.setThumbImage(UIImage(), for: .normal) }
        slider.accessibilityLabel = "进度"
        slider.addAction(UIAction { [weak self] _ in
            guard let self else { return }
            self.player.seek(to: CGFloat(self.slider.value))
        }, for: .valueChanged)
        NotificationCenter.default.addObserver(self, selector: #selector(update), name: .playback, object: nil)
    }
    required init?(coder: NSCoder) { fatalError() }

    private func icon(_ b: UIButton, _ name: String, _ pt: CGFloat, _ color: UIColor) {
        b.configuration?.image = UIImage(systemName: name, withConfiguration: UIImage.SymbolConfiguration(pointSize: pt, weight: .semibold))
        b.configuration?.baseForegroundColor = color
    }

    @objc private func update() {
        guard let player else { return }
        let song = player.song
        art.image = UIImage(named: song.cover)
        if title.text != song.title { title.text = song.title; artist.text = song.artist; setNeedsLayout() }
        icon(like, player.liked ? "heart.fill" : "heart", 16, player.liked ? accent : Ink.muted)
        icon(shuffle, "shuffle", 13, player.shuffle ? accent : Ink.muted)
        icon(previous, "backward.fill", 17, Ink.text)
        icon(play, player.isPlaying ? "pause.fill" : "play.fill", 24, Ink.text)
        icon(forward, "forward.fill", 17, Ink.text)
        icon(repeats, "repeat", 13, player.repeating ? accent : Ink.muted)
        icon(lyrics, "quote.bubble", 16, Ink.muted)
        icon(queueButton, "list.bullet", 16, Ink.muted)
        func clock(_ s: CGFloat) -> String { String(format: "%d:%02d", Int(s) / 60, Int(s) % 60) }
        elapsed.text = clock(player.seconds)
        total.text = clock(player.length)
        if !slider.isTracking { slider.value = Float(player.seconds / player.length) }
    }

    // The sides share what the middle leaves; a narrow page drops the right one, then shrinks the middle.
    override func layoutSubviews() {
        super.layoutSubviews()
        let w = bounds.width
        line.frame = CGRect(x: 0, y: 0, width: w, height: 1 / 2)
        let right = w - 80 - 360 >= 300
        let edge = right ? max(180, (w - 80 - 440) / 2) : 180
        let middle = right ? min(440, w - 80 - 2 * edge) : min(440, w - 60 - edge)
        let x = right ? (w - middle) / 2 : w - 20 - middle
        art.frame = CGRect(x: 20, y: 18, width: 48, height: 48)
        let room = x - 80 - 44
        let text = min(room, max(title.intrinsicContentSize.width, artist.intrinsicContentSize.width).rounded(.up))
        title.frame = CGRect(x: 80, y: 24, width: text, height: 18)
        artist.frame = CGRect(x: 80, y: 45, width: text, height: 16)
        info.frame = CGRect(x: 20, y: 14, width: 60 + text, height: 56)
        like.frame = CGRect(x: 84 + text, y: 24, width: 36, height: 36)
        let start = x + (middle - 232) / 2
        for (i, b) in [shuffle, previous, play, forward, repeats].enumerated() {
            b.frame = CGRect(x: start + CGFloat(i) * 47, y: 10, width: 44, height: 40)
        }
        elapsed.frame = CGRect(x: x, y: 53, width: 34, height: 18)
        slider.frame = CGRect(x: x + 44, y: 50, width: middle - 88, height: 24)
        total.frame = CGRect(x: x + middle - 34, y: 53, width: 34, height: 18)
        for b in [lyrics, queueButton] { b.isHidden = !right }
        queueButton.frame = CGRect(x: w - 56, y: 22, width: 40, height: 40)
        lyrics.frame = CGRect(x: w - 98, y: 22, width: 40, height: 40)
    }
}

// MARK: - Pages

/// Every page but an album's: a heading, grids and shelves on the desktop's margins.
final class Leaf: UIViewController {
    let route: Route
    private weak var desk: Desk!
    private let scroll = Scroll()
    private let content = stack(.vertical, 0, [])
    private var facet = 0

    init(_ route: Route, _ desk: Desk) {
        self.route = route; self.desk = desk
        super.init(nibName: nil, bundle: nil)
    }
    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = Ink.bg
        scroll.frame = view.bounds
        scroll.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        scroll.alwaysBounceVertical = true
        scroll.keyboardDismissMode = .onDrag
        view.addSubview(scroll)
        content.translatesAutoresizingMaskIntoConstraints = false
        content.isLayoutMarginsRelativeArrangement = true
        scroll.addSubview(content)
        NSLayoutConstraint.activate([
            content.topAnchor.constraint(equalTo: scroll.contentLayoutGuide.topAnchor, constant: 8),
            content.bottomAnchor.constraint(equalTo: scroll.contentLayoutGuide.bottomAnchor, constant: -32),
            content.leadingAnchor.constraint(equalTo: scroll.contentLayoutGuide.leadingAnchor),
            content.trailingAnchor.constraint(equalTo: scroll.contentLayoutGuide.trailingAnchor),
            content.widthAnchor.constraint(equalTo: scroll.frameLayoutGuide.widthAnchor),
        ])
        build()
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let edge: CGFloat = view.bounds.width >= 900 ? 40 : 28
        if content.directionalLayoutMargins.leading != edge {
            content.directionalLayoutMargins = .init(top: 0, leading: edge, bottom: 0, trailing: edge)
        }
    }

    private func add(_ v: UIView...) { v.forEach(content.addArrangedSubview) }

    private func heading(_ title: String, _ sub: String? = nil) {
        var views = [label(title, 30, .bold, Ink.text)]
        if let sub { views.insert(label(sub, 12, .semibold, Ink.muted), at: 0) }
        add(pad(stack(.vertical, 4, views), 0, 0, 18))
    }

    private func cards(_ items: [Item], min: CGFloat = 150) -> UIView {
        Grid(items.map { card($0, desk) }, gapX: 20, gapY: 28) { max(2, Int(($0 + 20) / (min + 20))) }
    }

    private func build() {
        switch route {
        case .home:
            add(chips())
            if facet == 0 {
                add(Grid(shortcuts.map { tile($0, desk) }, gapX: 8, gapY: 8) { $0 >= 760 ? 4 : 2 })
            }
            if facet == 2 {
                add(section("播客", podcasts, desk))
            } else {
                add(section("根据 Alex 的喜好推荐", mixes, desk), section("你的热门合辑", hot, desk), section("最近播放", played, desk))
            }
        case .charts:
            heading("排行榜", "Spotify 官方榜单")
            add(cards(charts, min: 180))
        case .browse:
            heading("浏览全部")
            add(Grid(categories.map { category($0) }, gapX: 20, gapY: 20) { max(2, Int(($0 + 20) / 200)) })
        case .recent:
            heading("最近播放")
            add(cards(played + mixes.prefix(4)))
            add(pad(label("艺人", 22, .bold, Ink.text), 0, 30, 14))
            add(cards(followed))
        case .list(let title, let items):
            heading(title)
            add(cards(items))
        case .search(let query):
            found(query)
        case .daily, .item:
            break
        }
    }

    private func found(_ query: String) {
        // Typed in either script, a name is found.
        func plain(_ s: String) -> String { (s.applyingTransform(StringTransform("Hant-Hans"), reverse: false) ?? s).lowercased() }
        func matches(_ s: String) -> Bool { plain(s).contains(plain(query)) }
        let artists = followed.filter { matches($0.name) }
        var seen: [String] = []
        let lists = (saved + mine + played + mixes + hot + charts).filter { item in
            guard matches(item.name) || matches(item.note), !seen.contains(item.name) else { return false }
            seen.append(item.name)
            return true
        }
        let songs = album.filter { matches($0.title) || matches($0.artist) }
        heading("“\(query)”", "搜索")
        if artists.isEmpty, lists.isEmpty, songs.isEmpty {
            add(label("没有找到相关内容", 13, .regular, Ink.muted))
            return
        }
        if !artists.isEmpty { add(section("艺人", artists, desk)) }
        if !lists.isEmpty { add(section("专辑和歌单", lists, desk)) }
        if !songs.isEmpty {
            add(pad(label("歌曲", 22, .bold, Ink.text), 0, 26, 6))
            for song in songs.prefix(6) {
                let row = trackRow(song, current: song.title == playing.title, pad: true)
                (row as? UIStackView)?.directionalLayoutMargins = .zero
                let p = Press(row)
                p.depth = 0.98
                add(p)
            }
        }
    }

    /// The chip picked is inverted; it narrows the page to music or to podcasts.
    private func chips() -> UIView {
        let buttons = ["全部", "音乐", "播客"].enumerated().map { i, title in
            var c = UIButton.Configuration.filled()
            c.cornerStyle = .capsule
            c.contentInsets = .init(top: 7, leading: 14, bottom: 7, trailing: 14)
            c.baseBackgroundColor = i == facet ? Ink.text : Ink.text.withAlphaComponent(0.07)
            c.baseForegroundColor = i == facet ? Ink.bg : Ink.text
            c.attributedTitle = AttributedString(title, attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 13, weight: .medium)]))
            return UIButton(configuration: c, primaryAction: UIAction { [weak self] _ in
                guard let self, self.facet != i else { return }
                self.facet = i
                UIView.transition(with: self.view, duration: 0.2, options: [.transitionCrossDissolve, .allowUserInteraction]) {
                    self.content.arrangedSubviews.forEach { $0.removeFromSuperview() }
                    self.build()
                    self.view.layoutIfNeeded()
                }
            })
        }
        return pad(stack(.horizontal, 8, buttons + [UIView()]), 0, 4, 22)
    }

    private func category(_ c: (name: String, color: Int, cover: String)) -> UIView {
        let box = UIView()
        box.backgroundColor = UIColor(rgb: c.color)
        box.layer.cornerRadius = 10
        box.clipsToBounds = true
        let art = cover(c.cover, 76, radius: 6)
        art.transform = CGAffineTransform(rotationAngle: 0.44)
        let name = label(c.name, 17, .heavy, .white)
        for v in [art, name] as [UIView] { v.translatesAutoresizingMaskIntoConstraints = false; box.addSubview(v) }
        NSLayoutConstraint.activate([
            box.widthAnchor.constraint(equalTo: box.heightAnchor, multiplier: 1.6),
            name.topAnchor.constraint(equalTo: box.topAnchor, constant: 14), name.leadingAnchor.constraint(equalTo: box.leadingAnchor, constant: 14),
            art.trailingAnchor.constraint(equalTo: box.trailingAnchor, constant: 12), art.bottomAnchor.constraint(equalTo: box.bottomAnchor, constant: 4),
        ])
        return Press(box) { [weak self] in self?.desk.go(.list(c.name, mixes + hot)) }
    }
}

// MARK: - Cards

/// Cells in equal columns, as many as `columns` says for the width.
final class Grid: UIStackView {
    private let cells: [UIView]
    private let gapX: CGFloat
    private let fit: (CGFloat) -> Int
    private var count = 0

    init(_ cells: [UIView], gapX: CGFloat, gapY: CGFloat, columns: @escaping (CGFloat) -> Int) {
        self.cells = cells; self.gapX = gapX; fit = columns
        super.init(frame: .zero)
        axis = .vertical
        spacing = gapY
        arrange(2)
    }
    required init(coder: NSCoder) { fatalError() }

    private func arrange(_ n: Int) {
        guard n != count else { return }
        count = n
        arrangedSubviews.forEach { $0.removeFromSuperview() }
        for i in stride(from: 0, to: cells.count, by: n) {
            let row = stack(.horizontal, gapX, (i..<i + n).map { $0 < cells.count ? cells[$0] : UIView() }, align: .top)
            row.distribution = .fillEqually
            addArrangedSubview(row)
        }
    }

    override func layoutSubviews() {
        if bounds.width > 0 { arrange(fit(bounds.width)) }
        super.layoutSubviews()
    }
}

/// A row of cards to swipe along, as wide as the columns of a grid.
final class Strip: Scroll {
    private var widths: [NSLayoutConstraint] = []
    var columns: ((Int) -> Void)?

    init(_ cards: [UIView]) {
        super.init(frame: .zero)
        clipsToBounds = false
        showsHorizontalScrollIndicator = false
        let row = stack(.horizontal, 24, cards, align: .top)
        widths = cards.map { $0.widthAnchor.constraint(equalToConstant: 160) }
        row.translatesAutoresizingMaskIntoConstraints = false
        addSubview(row)
        NSLayoutConstraint.activate(widths + [
            row.topAnchor.constraint(equalTo: contentLayoutGuide.topAnchor), row.bottomAnchor.constraint(equalTo: contentLayoutGuide.bottomAnchor),
            row.leadingAnchor.constraint(equalTo: contentLayoutGuide.leadingAnchor), row.trailingAnchor.constraint(equalTo: contentLayoutGuide.trailingAnchor),
            row.heightAnchor.constraint(equalTo: frameLayoutGuide.heightAnchor),
        ])
    }
    required init?(coder: NSCoder) { fatalError() }

    override func layoutSubviews() {
        if bounds.width > 0 {
            let n = max(2, Int((bounds.width + 20) / 170))
            let side = ((bounds.width - CGFloat(n - 1) * 24) / CGFloat(n)).rounded(.down)
            if widths.first?.constant != side { widths.forEach { $0.constant = side } }
            columns?(n)
        }
        super.layoutSubviews()
    }
}

/// A shelf under its title, with a way to all of it when it does not fit.
private func section(_ title: String, _ items: [Item], _ desk: Desk) -> UIView {
    var c = UIButton.Configuration.plain()
    c.contentInsets = .init(top: 6, leading: 8, bottom: 6, trailing: 0)
    c.baseForegroundColor = Ink.muted
    c.attributedTitle = AttributedString("显示全部", attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 13, weight: .medium)]))
    let all = UIButton(configuration: c, primaryAction: UIAction { [weak desk] _ in desk?.go(.list(title, items)) })
    let head = stack(.horizontal, 10, [label(title, 22, .bold, Ink.text), UIView(), all], align: .center)
    fix(head, nil, 30)
    let strip = Strip(items.map { card($0, desk) })
    strip.columns = { [weak all] n in all?.alpha = items.count > n ? 1 : 0 }
    return stack(.vertical, 0, [pad(head, 0, 26, 14), strip])
}

/// A cover over its name; the one playing wears the button that pauses it.
private func card(_ item: Item, _ desk: Desk) -> UIView {
    let art = cover(item.cover, nil, radius: 10)
    // An artist's picture is a circle.
    if item.kind == .artist { art.layer.cornerRadius = 0 }
    let holder = item.kind == .artist ? Round(art) : art
    let name = label(item.name, 13, .semibold, Ink.text, lines: 2)
    var views: [UIView] = [holder, name]
    if !item.note.isEmpty { views.append(label(item.note, 12, .regular, Ink.muted, lines: 2)) }
    if item.kind == .artist { views.forEach { ($0 as? UILabel)?.textAlignment = .center } }
    let column = stack(.vertical, 3, views)
    column.setCustomSpacing(9, after: holder)
    let press = Press(column) { [weak desk] in desk?.go(.item(item)) }
    press.isAccessibilityElement = true
    press.accessibilityLabel = item.name
    guard item == thisAlbum else { return press }
    let box = UIView()
    let mark = PlayMark(desk.player)
    for v in [press, mark] { v.translatesAutoresizingMaskIntoConstraints = false; box.addSubview(v) }
    NSLayoutConstraint.activate([
        press.topAnchor.constraint(equalTo: box.topAnchor), press.bottomAnchor.constraint(equalTo: box.bottomAnchor),
        press.leadingAnchor.constraint(equalTo: box.leadingAnchor), press.trailingAnchor.constraint(equalTo: box.trailingAnchor),
        mark.trailingAnchor.constraint(equalTo: art.trailingAnchor, constant: -8), mark.bottomAnchor.constraint(equalTo: art.bottomAnchor, constant: -8),
    ])
    return box
}

/// A shortcut at the top of home: the cover the height of the tile, the name beside it.
private func tile(_ item: Item, _ desk: Desk) -> UIView {
    var views: [UIView] = [cover(item.cover, 60, radius: 0), label(item.name, 14, .bold, Ink.text, lines: 2)]
    if item == thisAlbum { views.append(Bars(desk.player)) }
    let row = stack(.horizontal, 12, views, align: .center)
    row.isLayoutMarginsRelativeArrangement = true
    row.directionalLayoutMargins = .init(top: 0, leading: 0, bottom: 0, trailing: 10)
    row.backgroundColor = Ink.text.withAlphaComponent(0.06)
    row.layer.cornerRadius = 6
    row.clipsToBounds = true
    let press = Press(row) { [weak desk] in desk?.go(.item(item)) }
    press.depth = 0.97
    press.isAccessibilityElement = true
    press.accessibilityLabel = item.name
    return press
}

/// Keeps what it holds a circle, whatever its size.
private final class Round: UIView {
    init(_ art: UIView) {
        super.init(frame: .zero)
        clipsToBounds = true
        art.translatesAutoresizingMaskIntoConstraints = false
        addSubview(art)
        NSLayoutConstraint.activate([
            art.topAnchor.constraint(equalTo: topAnchor), art.bottomAnchor.constraint(equalTo: bottomAnchor),
            art.leadingAnchor.constraint(equalTo: leadingAnchor), art.trailingAnchor.constraint(equalTo: trailingAnchor),
        ])
    }
    required init?(coder: NSCoder) { fatalError() }
    override func layoutSubviews() {
        super.layoutSubviews()
        layer.cornerRadius = bounds.width / 2
    }
}

/// The green button on the card playing.
private final class PlayMark: UIButton {
    private weak var player: Player?
    init(_ player: Player) {
        self.player = player
        super.init(frame: .zero)
        var c = UIButton.Configuration.filled()
        c.cornerStyle = .capsule
        c.baseForegroundColor = onAccent
        c.contentInsets = .zero
        configuration = c
        fix(self, 46, 46)
        layer.shadowOpacity = 0.35
        layer.shadowRadius = 8
        layer.shadowOffset = CGSize(width: 0, height: 6)
        addAction(UIAction { [weak self] _ in self?.player?.togglePlay() }, for: .touchUpInside)
        NotificationCenter.default.addObserver(self, selector: #selector(update), name: .playback, object: nil)
        update()
    }
    required init?(coder: NSCoder) { fatalError() }
    @objc private func update() {
        let playing = player?.isPlaying ?? false
        configuration?.image = UIImage(systemName: playing ? "pause.fill" : "play.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 18, weight: .bold))
        accessibilityLabel = playing ? "暂停" : "播放"
    }
}

/// Four little bars, moving while the music does.
private final class Bars: UIView {
    private let bars = (0..<4).map { _ in CALayer() }
    private weak var player: Player?
    init(_ player: Player) {
        self.player = player
        super.init(frame: .zero)
        fix(self, 18, 14)
        for (i, bar) in bars.enumerated() {
            bar.anchorPoint = CGPoint(x: 0.5, y: 1)
            bar.frame = CGRect(x: CGFloat(i) * 5, y: 0, width: 3, height: 14)
            bar.cornerRadius = 1
            layer.addSublayer(bar)
        }
        NotificationCenter.default.addObserver(self, selector: #selector(update), name: .playback, object: nil)
    }
    required init?(coder: NSCoder) { fatalError() }
    // A layer drops its animations when its view leaves the window.
    override func didMoveToWindow() { super.didMoveToWindow(); update() }
    @objc private func update() {
        let moving = player?.isPlaying == true && !UIAccessibility.isReduceMotionEnabled
        for (i, bar) in bars.enumerated() {
            bar.backgroundColor = accent.resolvedColor(with: traitCollection).cgColor
            if !moving {
                bar.removeAllAnimations()
                bar.transform = CATransform3DMakeScale(1, 0.35, 1)
            } else if bar.animation(forKey: "beat") == nil {
                let beat = CABasicAnimation(keyPath: "transform.scale.y")
                beat.fromValue = 0.25
                beat.toValue = 1
                beat.duration = [0.42, 0.31, 0.5, 0.36][i]
                beat.autoreverses = true
                beat.repeatCount = .infinity
                bar.add(beat, forKey: "beat")
            }
        }
    }
}
