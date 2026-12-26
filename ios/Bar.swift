// The bars. In a window narrower than 600pt they are at the bottom: scrolled down, they fold into
// one row (the current tab, the mini player, search). From iOS 26 that is the system's own behaviour;
// before it, FloatingBar does the same. In a wider window the pages have a side bar beside them and a
// play bar under them that stays put.
import UIKit

extension UIView {
    /// The height iPadOS's window controls take at the top of a window that does not fill the screen.
    var windowControls: CGFloat {
        guard #available(iOS 26.0, *), let window else { return 0 }
        return max(0, window.edgeInsets(for: .safeArea(cornerAdaptation: .vertical)).top - window.safeAreaInsets.top)
    }
}

/// What a window of this width navigates with.
enum Layout {
    case phone, rail, sidebar
    init(_ width: CGFloat) { self = width < 600 ? .phone : width < 1000 ? .rail : .sidebar }
    var side: CGFloat { switch self { case .phone: 0; case .rail: 76; case .sidebar: 260 } }
}

final class Tabs: UITabBarController {
    private let folding = MiniPlayer(), docked = MiniPlayer(art: 44)
    var minis: [MiniPlayer] { [folding, docked] }
    /// The mini player on screen.
    var mini: MiniPlayer { wide ? docked : folding }
    private let playBar = capsule()
    private var floating: FloatingBar?
    private(set) var pages: [UINavigationController] = []
    var wide = false { didSet { if wide != oldValue { arrangeBars() } } }
    // `-legacy 1` shows the pre-26 bar on a newer system.
    private var system: Bool {
        if #available(iOS 26.0, *) { return !UserDefaults.standard.bool(forKey: "legacy") }
        return false
    }

    func setPages(_ home: UINavigationController, _ library: UINavigationController, _ search: UINavigationController) {
        pages = [home, library, search]
        if #available(iOS 26.0, *), system {
            let searchTab = UISearchTab { _ in search }
            searchTab.title = "搜索"
            tabs = [
                UITab(title: "首页", image: UIImage(systemName: "house.fill"), identifier: "home") { _ in home },
                UITab(title: "音乐库", image: UIImage(systemName: "square.stack.fill"), identifier: "library") { _ in library },
                searchTab,
            ]
            // iOS 27 only sets search apart, as its own round button, when it is asked to.
            if #available(iOS 27.0, *) { prominentTabIdentifier = searchTab.identifier }
            tabBarMinimizeBehavior = .onScrollDown
            bottomAccessory = UITabAccessory(contentView: folding)
        } else {
            for (page, item) in zip(pages, [("首页", "house.fill"), ("音乐库", "square.stack.fill"), ("搜索", "magnifyingglass")]) {
                page.tabBarItem = UITabBarItem(title: item.0, image: UIImage(systemName: item.1), tag: 0)
            }
            viewControllers = pages
        }
    }

    private func arrangeBars() {
        if wide, playBar.superview == nil {
            playBar.layer.cornerRadius = 26
            docked.translatesAutoresizingMaskIntoConstraints = true
            docked.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            docked.frame = playBar.contentView.bounds
            playBar.contentView.addSubview(docked)
            playBar.translatesAutoresizingMaskIntoConstraints = false
            view.addSubview(playBar)
            NSLayoutConstraint.activate([
                playBar.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: 16),
                playBar.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -16),
                playBar.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.bottomAnchor, constant: -8),
                playBar.heightAnchor.constraint(equalToConstant: 64),
            ])
        }
        playBar.isHidden = !wide
        floating?.isHidden = wide
        // Our own bars stand in for the system's in a wide window, and before iOS 26 everywhere.
        if #available(iOS 18.0, *) { setTabBarHidden(wide || !system, animated: false) }
        if #available(iOS 26.0, *), system { bottomAccessory = wide ? nil : UITabAccessory(contentView: folding) }
        pages.forEach { $0.additionalSafeAreaInsets.bottom = wide ? 80 : floating == nil ? 0 : 122 }
    }

    func show(_ song: Song, playing: Bool) { minis.forEach { $0.show(song, playing: playing) } }

    func select(_ i: Int) {
        selectedIndex = i
        floating?.selected = i
        floating?.collapsed = false
    }

    // Not in viewDidLoad: that runs inside init, before the tab bar is in the view.
    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        guard !system, floating == nil else { return }
        tabBar.isHidden = true
        let bar = FloatingBar(mini: folding)
        bar.select = { [weak self] in self?.select($0) }
        bar.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(bar)
        NSLayoutConstraint.activate([
            bar.leadingAnchor.constraint(equalTo: view.leadingAnchor), bar.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            bar.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.bottomAnchor), bar.heightAnchor.constraint(equalToConstant: 118),
        ])
        floating = bar
        bar.selected = selectedIndex
        arrangeBars()
    }

    /// Pages report their scrolling; only the bar of our own needs it, the system watches by itself.
    func scrolled(_ s: UIScrollView) {
        guard let floating, s.isTracking || s.isDecelerating else { return }
        let dy = s.panGestureRecognizer.translation(in: s).y
        let top = s.contentOffset.y + s.adjustedContentInset.top
        if dy < -20, top > 40 { floating.collapsed = true }
        if dy > 20 || top <= 0 { floating.collapsed = false }
    }
}

// MARK: - Side bar

/// The navigation beside the pages: a rail of icons, or from 1000pt a column with the playlists under them.
final class SideBar: UIView {
    var tab: ((Int) -> Void)?, list: ((Playlist) -> Void)?
    private var items: [(icon: UIImageView, title: UILabel)] = []
    private var names: [UILabel] = []
    private let nav = stack(.vertical, 4, [])
    private let lists = Scroll()
    private let heading = label("歌单", 13, .semibold, .secondaryLabel)
    private var layout = Layout.phone
    private var top: NSLayoutConstraint!

    init() {
        super.init(frame: .zero)
        backgroundColor = .secondarySystemBackground
        clipsToBounds = true
        let rows = stack(.vertical, 2, playlists.map { p in
            let name = label(p.name, 15)
            names.append(name)
            let row = stack(.horizontal, 12, [cover(p.cover, 36, radius: 6), name], align: .center)
            fix(row, nil, 48)
            return item(row, p.name) { [weak self] in self?.list?(p) }
        })
        for v in [nav, heading, lists, rows] as [UIView] { v.translatesAutoresizingMaskIntoConstraints = false }
        lists.addSubview(rows)
        for v in [nav, heading, lists] as [UIView] { addSubview(v) }
        top = nav.topAnchor.constraint(equalTo: safeAreaLayoutGuide.topAnchor, constant: 16)
        NSLayoutConstraint.activate([
            top,
            nav.leadingAnchor.constraint(equalTo: leadingAnchor), nav.trailingAnchor.constraint(equalTo: trailingAnchor),
            heading.topAnchor.constraint(equalTo: nav.bottomAnchor, constant: 20),
            heading.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 20),
            lists.topAnchor.constraint(equalTo: heading.bottomAnchor, constant: 8), lists.bottomAnchor.constraint(equalTo: bottomAnchor),
            lists.leadingAnchor.constraint(equalTo: leadingAnchor), lists.trailingAnchor.constraint(equalTo: trailingAnchor),
            rows.topAnchor.constraint(equalTo: lists.contentLayoutGuide.topAnchor),
            rows.bottomAnchor.constraint(equalTo: lists.contentLayoutGuide.bottomAnchor, constant: -20),
            rows.leadingAnchor.constraint(equalTo: lists.contentLayoutGuide.leadingAnchor, constant: 20),
            rows.trailingAnchor.constraint(equalTo: lists.contentLayoutGuide.trailingAnchor, constant: -12),
            rows.widthAnchor.constraint(equalTo: lists.frameLayoutGuide.widthAnchor, constant: -32),
        ])
    }
    required init?(coder: NSCoder) { fatalError() }

    private func item(_ content: UIView, _ name: String, _ tap: @escaping () -> Void) -> Press {
        let p = Press(content, tap: tap)
        p.isAccessibilityElement = true
        p.accessibilityLabel = name
        p.accessibilityTraits = .button
        return p
    }

    override func layoutSubviews() {
        top.constant = 16 + windowControls
        super.layoutSubviews()
    }

    /// Icons over small titles in the rail, icons beside them in the column.
    func show(_ new: Layout) {
        guard new != .phone, new != layout else { return }
        layout = new
        let rail = new == .rail
        nav.arrangedSubviews.forEach { $0.removeFromSuperview() }
        items = []
        for (i, (name, image)) in [("首页", "house.fill"), ("音乐库", "square.stack.fill"), ("搜索", "magnifyingglass")].enumerated() {
            let icon = symbol(image, 21)
            let title = label(name, rail ? 10 : 17, .semibold)
            items.append((icon, title))
            let content: UIView
            if rail {
                content = pad(stack(.vertical, 4, [icon, title], align: .center), 0, 9, 9)
            } else {
                fix(icon, 28)
                let row = stack(.horizontal, 14, [icon, title, UIView()], align: .center)
                fix(row, nil, 44)
                content = pad(row, 20)
            }
            nav.addArrangedSubview(item(content, name) { [weak self] in self?.tab?(i) })
        }
        heading.isHidden = rail
        lists.isHidden = rail
    }

    /// Lights the open playlist, or else the current tab.
    func mark(_ tab: Int, _ name: String?) {
        let open = layout == .sidebar ? playlists.firstIndex { $0.name == name } : nil
        for (i, item) in items.enumerated() {
            let on = i == tab && open == nil
            item.icon.tintColor = on ? accent : .label
            item.title.textColor = on ? accent : .label
        }
        for (i, label) in names.enumerated() { label.textColor = i == open ? accent : .label }
    }
}

/// A round or capsule piece of blur.
private func capsule() -> UIVisualEffectView {
    let v = UIVisualEffectView(effect: UIBlurEffect(style: .systemThickMaterial))
    v.clipsToBounds = true
    v.layer.cornerCurve = .continuous
    return v
}

final class FloatingBar: UIView {
    var select: ((Int) -> Void)?
    var collapsed = false { didSet { if collapsed != oldValue { spring(0.45, damping: 0.82) { self.arrange() } } } }
    var selected = 0 { didSet { paint() } }
    private let player = capsule(), strip = capsule(), current = capsule(), search = capsule()
    private var items: [UIButton] = []
    private let currentIcon = symbol("house.fill", 20, accent)
    private let icons = ["house.fill", "square.stack.fill", "magnifyingglass"]

    init(mini: UIView) {
        super.init(frame: .zero)
        for v in [strip, current, search, player] { addSubview(v) }
        mini.translatesAutoresizingMaskIntoConstraints = true
        mini.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        mini.frame = player.contentView.bounds
        player.contentView.addSubview(mini)
        for (i, title) in ["首页", "音乐库", "搜索"].enumerated() {
            var c = UIButton.Configuration.plain()
            c.image = UIImage(systemName: icons[i], withConfiguration: UIImage.SymbolConfiguration(pointSize: 19, weight: .semibold))
            c.imagePlacement = .top
            c.imagePadding = 3
            c.attributedTitle = AttributedString(title, attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 10, weight: .semibold)]))
            let b = UIButton(configuration: c, primaryAction: UIAction { [weak self] _ in self?.select?(i) })
            items.append(b)
            strip.contentView.addSubview(b)
        }
        func round(_ host: UIVisualEffectView, _ icon: UIImageView, _ tap: @escaping () -> Void) {
            let p = Press(icon, tap: tap)
            p.depth = 0.85
            p.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            p.frame = host.contentView.bounds
            host.contentView.addSubview(p)
        }
        round(current, currentIcon) { [weak self] in self?.collapsed = false }
        round(search, symbol("magnifyingglass", 21, .label)) { [weak self] in self?.select?(2) }
        paint()
    }
    required init?(coder: NSCoder) { fatalError() }

    private func paint() {
        for (i, b) in items.enumerated() { b.tintColor = i == selected ? accent : .label }
        currentIcon.image = UIImage(systemName: icons[selected], withConfiguration: UIImage.SymbolConfiguration(pointSize: 20, weight: .semibold))
    }

    private func arrange() {
        let w = bounds.width
        let left = CGRect(x: 16, y: 62, width: 52, height: 52)
        let right = CGRect(x: w - 68, y: 62, width: 52, height: 52)
        player.frame = collapsed ? CGRect(x: 76, y: 62, width: w - 152, height: 52) : CGRect(x: 12, y: 0, width: w - 24, height: 54)
        strip.frame = collapsed ? left : CGRect(x: 12, y: 60, width: w - 24, height: 58)
        current.frame = left
        search.frame = right
        strip.alpha = collapsed ? 0 : 1
        current.alpha = collapsed ? 1 : 0
        search.alpha = collapsed ? 1 : 0
        for v in [player, strip, current, search] { v.layer.cornerRadius = v.bounds.height / 2 }
        let each = (w - 24) / 3
        for (i, b) in items.enumerated() { b.frame = CGRect(x: CGFloat(i) * each, y: 0, width: each, height: 58) }
        player.contentView.layoutIfNeeded()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        arrange()
    }

    // The gaps between the pieces belong to the page behind.
    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        subviews.contains { $0.alpha > 0.01 && $0.frame.contains(point) }
    }
}
