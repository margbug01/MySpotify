// A pad's screens, built out of the system's own pieces so that they look and behave as an iPad app
// does: a split view with its side bar (beside the page from 1000pt, sliding over it below that), the
// system's navigation bar and back button, and the phone's mini player floating on glass.
import UIKit

// MARK: - The shell

final class Desk: UIViewController {
    let mini = MiniPlayer(wide: true)
    /// The glass the mini player sits on; the player grows out of it.
    let dock: UIVisualEffectView = {
        guard #available(iOS 26.0, *) else {
            let v = UIVisualEffectView(effect: UIBlurEffect(style: .systemThickMaterial))
            v.layer.cornerRadius = 28
            v.clipsToBounds = true
            return v
        }
        let glass = UIGlassEffect()
        glass.isInteractive = true
        let v = UIVisualEffectView(effect: glass)
        v.cornerConfiguration = .capsule()
        return v
    }()
    private let split = UISplitViewController(style: .doubleColumn)
    private let pages = UINavigationController()
    private let side = SideBar()
    private var tiled: Bool?

    var showing: Feed? { pages.topViewController as? Feed }
    var route: Route { showing?.route ?? .home }

    override func viewDidLoad() {
        super.viewDidLoad()
        side.pick = { [weak self] in self?.start($0) }
        pages.navigationBar.prefersLargeTitles = true
        split.preferredPrimaryColumnWidth = 260
        split.setViewController(side, for: .primary)
        split.setViewController(pages, for: .secondary)
        addChild(split)
        // Narrow as it may be, this is still the pad's layout, not a collapsed one.
        if #available(iOS 17.0, *) { split.traitOverrides.horizontalSizeClass = .regular }
        else { setOverrideTraitCollection(UITraitCollection(horizontalSizeClass: .regular), forChild: split) }
        view.addSubview(split.view)
        split.didMove(toParent: self)

        mini.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        mini.frame = dock.contentView.bounds
        dock.contentView.addSubview(mini)
        dock.translatesAutoresizingMaskIntoConstraints = false
        pages.view.addSubview(dock)
        let area = pages.view.safeAreaLayoutGuide
        let fill = dock.widthAnchor.constraint(equalTo: area.widthAnchor, constant: -40)
        fill.priority = .defaultHigh
        NSLayoutConstraint.activate([
            fill, dock.widthAnchor.constraint(lessThanOrEqualToConstant: 560),
            dock.centerXAnchor.constraint(equalTo: area.centerXAnchor),
            dock.bottomAnchor.constraint(equalTo: area.bottomAnchor, constant: -8),
            dock.heightAnchor.constraint(equalToConstant: 56),
        ])
        start(.home)
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        split.view.frame = view.bounds
        let room = view.bounds.width >= 1000
        guard room != tiled else { return }
        tiled = room
        split.preferredSplitBehavior = room ? .tile : .overlay
        split.preferredDisplayMode = room ? .oneBesideSecondary : .secondaryOnly
    }

    // MARK: Pages

    private func made(_ route: Route) -> UIViewController {
        let made = page(route, wide: true)
        // Room to scroll the last row out from under the mini player.
        made.additionalSafeAreaInsets.bottom = 72
        return made
    }

    /// A page picked in the side bar replaces what was there.
    func start(_ route: Route) {
        pages.setViewControllers([made(route)], animated: false)
        side.mark(route)
        if tiled == false { split.hide(.primary) }
    }

    /// Something picked on a page opens over it.
    func go(_ new: Route) {
        loadViewIfNeeded()
        guard new != route else { return }
        pages.pushViewController(made(new), animated: true)
    }

    /// What the phone's tabs showed, when the window widens.
    func show(_ new: Route) {
        loadViewIfNeeded()
        guard new != route else { return }
        if side.has(new) { start(new) } else { start(.home); go(new) }
    }

    #if DEBUG
    /// `-screen drawer`.
    func openDrawer() { split.show(.primary) }
    #endif
}

// MARK: - Side bar

private final class SideBar: UICollectionViewController {
    var pick: ((Route) -> Void)?
    private struct Row { let name: String, symbol: String?, cover: String?, route: Route? }
    private var groups: [(title: String?, rows: [Row])] = []
    private var marked = Route.home
    private var cell: UICollectionView.CellRegistration<UICollectionViewListCell, Row>!
    private var header: UICollectionView.SupplementaryRegistration<UICollectionViewListCell>!

    init() {
        super.init(collectionViewLayout: UICollectionViewCompositionalLayout { section, environment in
            var list = UICollectionLayoutListConfiguration(appearance: .sidebar)
            list.headerMode = section == 0 ? .none : .supplementary
            return .list(using: list, layoutEnvironment: environment)
        })
        clearsSelectionOnViewWillAppear = false
        fill()
        for name in [Notification.Name.library, .account] {
            NotificationCenter.default.addObserver(self, selector: #selector(changed), name: name, object: nil)
        }
    }
    required init?(coder: NSCoder) { fatalError() }

    /// The listener's playlists come with the library.
    private func fill() {
        let vinyl = Vinyl.shared
        groups = [
            (nil, [Row(name: String(localized: "首页"), symbol: "house", cover: nil, route: .home), Row(name: String(localized: "搜索"), symbol: "magnifyingglass", cover: nil, route: .search),
                   Row(name: String(localized: "排行榜"), symbol: "chart.line.uptrend.xyaxis", cover: nil, route: .charts)]),
            (String(localized: "音乐库"), [
                Row(name: String(localized: "最近播放"), symbol: "clock", cover: nil, route: .recent),
                Row(name: String(localized: "听歌统计"), symbol: "chart.bar", cover: nil, route: .listening(.stats)),
                Row(name: String(localized: "全部专辑"), symbol: "square.stack", cover: nil, route: .shelf(.albums)),
                Row(name: String(localized: "全部艺人"), symbol: "music.mic", cover: nil, route: .shelf(.artists)),
                Row(name: String(localized: "播客"), symbol: "antenna.radiowaves.left.and.right", cover: nil, route: .shelf(.podcasts)),
            ]),
        ]
        guard vinyl.profile != nil else { return }
        let lists = (vinyl.library?.lists ?? []).filter { kind(of: $0.uri) == "playlist" }.map(Item.init)
        groups.append((String(localized: "全部歌单"), ([.liked] + lists).map { Row(name: $0.name, symbol: nil, cover: $0.cover, route: .item($0)) } + [Row(name: String(localized: "新建歌单"), symbol: "plus", cover: nil, route: nil)]))
    }

    @objc private func changed() {
        fill()
        guard isViewLoaded else { return }
        collectionView.reloadData()
        mark(marked)
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        cell = .init { [weak self] cell, _, row in
            var c = cell.defaultContentConfiguration()
            c.text = row.name
            c.textProperties.numberOfLines = 0
            c.image = row.symbol.flatMap { UIImage(systemName: $0) } ?? row.cover.flatMap { $0 == likedURI ? likedArt($0) : Covers.shared.ready($0, 84) }
            if let url = row.cover, url != likedURI, c.image == nil {
                c.image = SideBar.blank
                Covers.shared.load(url, 84) { [weak self, weak cell] image in
                    guard let image, let cell, let self, let at = collectionView.indexPath(for: cell),
                          groups[at.section].rows[at.item].cover == url,
                          var now = cell.contentConfiguration as? UIListContentConfiguration else { return }
                    now.image = image
                    cell.contentConfiguration = now
                }
            }
            c.imageProperties.reservedLayoutSize = CGSize(width: 28, height: 28)
            if row.cover != nil {
                c.imageProperties.maximumSize = CGSize(width: 28, height: 28)
                c.imageProperties.cornerRadius = 6
            }
            cell.contentConfiguration = c
            // The picked row is a soft grey under a green icon, not a solid slab of green.
            cell.configurationUpdateHandler = { cell, state in
                var back = UIBackgroundConfiguration.clear()
                back.backgroundColor = state.isSelected || state.isHighlighted ? .tertiarySystemFill : .clear
                back.cornerRadius = 12
                back.backgroundInsets = .init(top: 0, leading: 8, bottom: 0, trailing: 8)
                cell.backgroundConfiguration = back
                guard var content = cell.contentConfiguration as? UIListContentConfiguration else { return }
                content.textProperties.color = .label
                content.imageProperties.tintColor = accent
                cell.contentConfiguration = content
            }
        }
        header = .init(elementKind: UICollectionView.elementKindSectionHeader) { [weak self] view, _, at in
            var c = view.defaultContentConfiguration()
            c.text = self?.groups[at.section].title
            view.contentConfiguration = c
        }
    }

    override func numberOfSections(in: UICollectionView) -> Int { groups.count }
    override func collectionView(_: UICollectionView, numberOfItemsInSection s: Int) -> Int { groups[s].rows.count }
    override func collectionView(_ list: UICollectionView, cellForItemAt at: IndexPath) -> UICollectionViewCell {
        list.dequeueConfiguredReusableCell(using: cell, for: at, item: groups[at.section].rows[at.item])
    }
    override func collectionView(_ list: UICollectionView, viewForSupplementaryElementOfKind kind: String, at: IndexPath) -> UICollectionReusableView {
        list.dequeueConfiguredReusableSupplementary(using: header, for: at)
    }
    override func collectionView(_: UICollectionView, didSelectItemAt at: IndexPath) {
        guard let route = groups[at.section].rows[at.item].route else { mark(marked); return newPlaylist() }
        pick?(route)
    }
    private static let blank = UIGraphicsImageRenderer(size: CGSize(width: 28, height: 28)).image { c in
        UIColor.tertiarySystemFill.setFill()
        c.fill(CGRect(x: 0, y: 0, width: 28, height: 28))
    }

    private func path(_ route: Route) -> IndexPath? {
        for (s, group) in groups.enumerated() {
            if let i = group.rows.firstIndex(where: { $0.route == route }) { return IndexPath(item: i, section: s) }
        }
        return nil
    }
    func has(_ route: Route) -> Bool { path(route) != nil }
    func mark(_ route: Route) {
        marked = route
        loadViewIfNeeded()
        collectionView.selectItem(at: path(route), animated: false, scrollPosition: [])
    }
}
