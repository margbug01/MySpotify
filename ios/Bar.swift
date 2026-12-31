// The bottom bar. Scrolled down it folds into one row: the current tab, the mini player, search.
// From iOS 26 that is the system's own behaviour; before it, FloatingBar does the same.
import UIKit

final class Tabs: UITabBarController {
    let mini = MiniPlayer()
    private var floating: FloatingBar?
    private(set) var pages: [UINavigationController] = []
    // `-legacy 1` shows the pre-26 bar on a newer system.
    private var system: Bool {
        if #available(iOS 26.0, *) {
            #if DEBUG
            return !UserDefaults.standard.bool(forKey: "legacy")
            #else
            return true
            #endif
        }
        return false
    }

    func setPages(_ home: UINavigationController, _ library: UINavigationController, _ search: UINavigationController) {
        pages = [home, library, search]
        if #available(iOS 26.0, *), system {
            let searchTab = UISearchTab { _ in search }
            searchTab.title = String(localized: "搜索")
            tabs = [
                UITab(title: String(localized: "首页"), image: UIImage(systemName: "house.fill"), identifier: "home") { _ in home },
                UITab(title: String(localized: "音乐库"), image: UIImage(systemName: "square.stack.fill"), identifier: "library") { _ in library },
                searchTab,
            ]
            // iOS 27 only sets search apart, as its own round button, when it is asked to.
            if #available(iOS 27.0, *) { prominentTabIdentifier = searchTab.identifier }
            tabBarMinimizeBehavior = .onScrollDown
            bottomAccessory = UITabAccessory(contentView: mini)
        } else {
            for (page, item) in zip(pages, [(String(localized: "首页"), "house.fill"), (String(localized: "音乐库"), "square.stack.fill"), (String(localized: "搜索"), "magnifyingglass")]) {
                page.tabBarItem = UITabBarItem(title: item.0, image: UIImage(systemName: item.1), tag: 0)
            }
            viewControllers = pages
        }
    }

    /// Gives the bars style. The system's glass goes by this controller's own, so the pages, which would
    /// follow it too, are held to around, the look of the app.
    func dress(_ style: UIUserInterfaceStyle, around: UIUserInterfaceStyle) {
        for page in pages { page.overrideUserInterfaceStyle = style == .unspecified ? .unspecified : around }
        overrideUserInterfaceStyle = style
    }

    func select(_ i: Int) {
        // The tab shown, tapped again, goes back to its own page.
        if selectedIndex == i, floating != nil { pages[i].popToRootViewController(animated: true) }
        selectedIndex = i
        floating?.selected = i
        floating?.collapsed = false
    }

    // Not in viewDidLoad: that runs inside init, before the tab bar is in the view.
    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        guard !system, floating == nil else { return }
        tabBar.isHidden = true
        let bar = FloatingBar(mini: mini)
        bar.select = { [weak self] in self?.select($0) }
        bar.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(bar)
        NSLayoutConstraint.activate([
            bar.leadingAnchor.constraint(equalTo: view.leadingAnchor), bar.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            bar.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.bottomAnchor), bar.heightAnchor.constraint(equalToConstant: 118),
        ])
        floating = bar
        pages.forEach { $0.additionalSafeAreaInsets.bottom = 122 }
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
        for (i, title) in [String(localized: "首页"), String(localized: "音乐库"), String(localized: "搜索")].enumerated() {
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
        NotificationCenter.default.addObserver(self, selector: #selector(paint), name: .accentChanged, object: nil)
        paint()
    }
    required init?(coder: NSCoder) { fatalError() }

    @objc private func paint() {
        currentIcon.tintColor = accent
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
