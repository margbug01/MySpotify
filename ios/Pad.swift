// A pad's screens, built out of the system's own pieces so that they look and behave as an iPad app
// does: a split view with its side bar (beside the page from 1000pt, sliding over it below that), the
// system's navigation bar and back button, and the phone's mini player floating on glass.
import UIKit

extension Notification.Name {
    /// The song, whether it plays, or one of its switches changed.
    static let playback = Notification.Name("playback")
}

/// A page of the pad.
enum Route: Equatable {
    case home, search, recent
    case list(String, [Item])
    case item(Item)
}

// MARK: - Made-up data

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

final class Desk: UIViewController {
    let player: Player
    let mini = MiniPlayer()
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

    init(_ player: Player) {
        self.player = player
        super.init(nibName: nil, bundle: nil)
    }
    required init?(coder: NSCoder) { fatalError() }

    var route: Route {
        if let album = pages.topViewController as? Album { return .item(album.item) }
        return (pages.topViewController as? Leaf)?.route ?? .home
    }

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

    private func page(_ route: Route) -> UIViewController {
        let page: UIViewController = if case .item(let item) = route { Album(item, on: self) } else { Leaf(route, self) }
        // Room to scroll the last row out from under the mini player.
        page.additionalSafeAreaInsets.bottom = 72
        return page
    }

    /// A page picked in the side bar replaces what was there.
    private func start(_ route: Route) {
        pages.setViewControllers([page(route)], animated: false)
        side.mark(route)
        if tiled == false { split.hide(.primary) }
    }

    /// Something picked on a page opens over it.
    func go(_ new: Route) {
        loadViewIfNeeded()
        guard new != route else { return }
        pages.pushViewController(page(new), animated: true)
    }

    /// What the phone's tabs showed, when the window widens.
    func show(_ new: Route) {
        loadViewIfNeeded()
        guard new != route else { return }
        if side.has(new) { start(new) } else { start(.home); go(new) }
    }

    func account() {
        let sheet = UINavigationController(rootViewController: Settings(style: .insetGrouped))
        sheet.modalPresentationStyle = .formSheet
        present(sheet, animated: true)
    }

    /// The shelf under an album or an artist.
    func more(_ title: String) -> UIView {
        section(title, [saved[2], saved[3], played[4], played[5], saved[0]], self)
    }

    /// `-screen` on a pad.
    func open(screen: String) {
        switch screen {
        case "recent": start(.recent)
        case "search": start(.search)
        case "results":
            start(.search)
            after(0.5) { (self.pages.topViewController as? Leaf)?.type("陈奕迅") }
        case "playlist": start(.item(mine[1]))
        case "liked": start(.item(likedItem))
        case "album": go(.item(thisAlbum))
        case "artist": go(.item(followed[0]))
        case "drawer": split.show(.primary)
        default: break
        }
    }
}

// MARK: - Side bar

private final class SideBar: UICollectionViewController {
    var pick: ((Route) -> Void)?
    private struct Row { let name: String, symbol: String?, cover: String?, route: Route }
    private let groups: [(title: String?, rows: [Row])] = [
        (nil, [Row(name: "首页", symbol: "house", cover: nil, route: .home), Row(name: "搜索", symbol: "magnifyingglass", cover: nil, route: .search)]),
        ("资料库", [
            Row(name: "最近播放", symbol: "clock", cover: nil, route: .recent),
            Row(name: "专辑", symbol: "square.stack", cover: nil, route: .list("专辑", saved)),
            Row(name: "艺人", symbol: "music.mic", cover: nil, route: .list("艺人", followed)),
        ]),
        ("歌单", mine.map { Row(name: $0.name, symbol: nil, cover: $0.cover, route: .item($0)) }),
    ]
    private var cell: UICollectionView.CellRegistration<UICollectionViewListCell, Row>!
    private var header: UICollectionView.SupplementaryRegistration<UICollectionViewListCell>!

    init() {
        super.init(collectionViewLayout: UICollectionViewCompositionalLayout { section, environment in
            var list = UICollectionLayoutListConfiguration(appearance: .sidebar)
            list.headerMode = section == 0 ? .none : .supplementary
            return .list(using: list, layoutEnvironment: environment)
        })
        clearsSelectionOnViewWillAppear = false
    }
    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        cell = .init { cell, _, row in
            var c = cell.defaultContentConfiguration()
            c.text = row.name
            c.image = row.symbol.flatMap { UIImage(systemName: $0) } ?? row.cover.flatMap(art)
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
        header = .init(elementKind: UICollectionView.elementKindSectionHeader) { [groups] view, _, at in
            var c = view.defaultContentConfiguration()
            c.text = groups[at.section].title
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
    override func collectionView(_: UICollectionView, didSelectItemAt at: IndexPath) { pick?(groups[at.section].rows[at.item].route) }

    private func path(_ route: Route) -> IndexPath? {
        for (s, group) in groups.enumerated() {
            if let i = group.rows.firstIndex(where: { $0.route == route }) { return IndexPath(item: i, section: s) }
        }
        return nil
    }
    func has(_ route: Route) -> Bool { path(route) != nil }
    func mark(_ route: Route) {
        loadViewIfNeeded()
        collectionView.selectItem(at: path(route), animated: false, scrollPosition: [])
    }
}

// MARK: - Settings (made up)

private final class Settings: UITableViewController {
    private let rows = [("person", "账户"), ("play.circle", "播放"), ("circle.lefthalf.filled", "外观"), ("globe", "语言"), ("info.circle", "关于")]
    override func viewDidLoad() {
        super.viewDidLoad()
        title = "设置"
        navigationItem.rightBarButtonItem = UIBarButtonItem(systemItem: .done, primaryAction: UIAction { [weak self] _ in self?.dismiss(animated: true) })
    }
    override func tableView(_: UITableView, numberOfRowsInSection: Int) -> Int { rows.count }
    override func tableView(_: UITableView, cellForRowAt at: IndexPath) -> UITableViewCell {
        let cell = UITableViewCell()
        var c = cell.defaultContentConfiguration()
        c.image = UIImage(systemName: rows[at.row].0)
        c.text = rows[at.row].1
        cell.contentConfiguration = c
        cell.accessoryType = .disclosureIndicator
        return cell
    }
}

// MARK: - Pages

/// Every page but an album's: the system's large title over grids and shelves.
final class Leaf: UIViewController, UISearchResultsUpdating {
    let route: Route
    private weak var desk: Desk!
    private let scroll = Scroll()
    private let content = stack(.vertical, 0, [])
    private let finder = UISearchController(searchResultsController: nil)
    private var facet = 0, query = ""

    init(_ route: Route, _ desk: Desk) {
        self.route = route; self.desk = desk
        super.init(nibName: nil, bundle: nil)
        title = switch route {
        case .home: "晚上好"
        case .search: "搜索"
        case .recent: "最近播放"
        case .list(let name, _): name
        case .item: nil
        }
        navigationItem.largeTitleDisplayMode = .always
        solidWhenScrolled(navigationItem)
        if route == .search {
            finder.searchResultsUpdater = self
            finder.obscuresBackgroundDuringPresentation = false
            finder.searchBar.placeholder = "歌曲、艺人、专辑、播客"
            navigationItem.searchController = finder
            navigationItem.hidesSearchBarWhenScrolling = false
        }
    }
    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        scroll.frame = view.bounds
        scroll.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        scroll.alwaysBounceVertical = true
        scroll.keyboardDismissMode = .onDrag
        view.addSubview(scroll)
        content.translatesAutoresizingMaskIntoConstraints = false
        content.isLayoutMarginsRelativeArrangement = true
        content.directionalLayoutMargins = .init(top: 0, leading: 20, bottom: 0, trailing: 20)
        scroll.addSubview(content)
        let safe = view.safeAreaLayoutGuide
        NSLayoutConstraint.activate([
            content.topAnchor.constraint(equalTo: scroll.contentLayoutGuide.topAnchor, constant: 8),
            content.bottomAnchor.constraint(equalTo: scroll.contentLayoutGuide.bottomAnchor, constant: -16),
            content.leadingAnchor.constraint(equalTo: safe.leadingAnchor), content.trailingAnchor.constraint(equalTo: safe.trailingAnchor),
            scroll.contentLayoutGuide.widthAnchor.constraint(equalTo: scroll.frameLayoutGuide.widthAnchor),
        ])
        setContentScrollView(scroll)
        // No haze where the page slides under the bars.
        if #available(iOS 26.0, *) {
            scroll.topEdgeEffect.isHidden = true
            scroll.bottomEdgeEffect.isHidden = true
        }
        build()
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        // The account is reached from the pages the side bar leads to.
        guard navigationController?.viewControllers.first === self else { return }
        let account = UIBarButtonItem(image: UIImage(systemName: "person.crop.circle"), primaryAction: UIAction { [weak desk] _ in desk?.account() })
        account.accessibilityLabel = "账户设置"
        navigationItem.rightBarButtonItem = account
    }

    func updateSearchResults(for search: UISearchController) {
        // Pinyin not yet picked into characters is not a query.
        guard search.searchBar.searchTextField.markedTextRange == nil else { return }
        let new = search.searchBar.text ?? ""
        guard new != query else { return }
        query = new
        rebuild()
    }

    /// `-screen results`.
    func type(_ text: String) {
        finder.searchBar.text = text
        query = text
        rebuild()
    }

    private func rebuild() {
        content.arrangedSubviews.forEach { $0.removeFromSuperview() }
        build()
    }

    private func add(_ v: UIView...) { v.forEach(content.addArrangedSubview) }

    private func cards(_ items: [Item]) -> UIView {
        Grid(items.map { card($0, desk) }, gapX: 20, gapY: 28) { max(2, Int(($0 + 20) / 170)) }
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
        case .search:
            if query.isEmpty {
                add(pad(label("浏览全部", 22, .bold), 0, 4, 14))
                add(Grid(categories.map { category($0) }, gapX: 16, gapY: 16) { max(2, Int(($0 + 16) / 196)) })
            } else {
                found()
            }
        case .recent:
            add(cards(played + mixes.prefix(4)))
        case .list(_, let items):
            add(cards(items))
        case .item:
            break
        }
    }

    private func found() {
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
        if artists.isEmpty, lists.isEmpty, songs.isEmpty {
            add(label("没有找到相关内容", 15, .regular, .secondaryLabel))
            return
        }
        if !artists.isEmpty { add(section("艺人", artists, desk)) }
        if !lists.isEmpty { add(section("专辑和歌单", lists, desk)) }
        if !songs.isEmpty {
            add(pad(label("歌曲", 22, .bold), 0, 26, 6))
            for song in songs.prefix(6) {
                let row = trackRow(song, current: song.title == playing.title)
                (row as? UIStackView)?.directionalLayoutMargins = .zero
                let p = Press(row)
                p.depth = 0.98
                add(p)
            }
        }
    }

    /// All, music or podcasts: the phone's chips.
    private func chips() -> UIView {
        let buttons = ["全部", "音乐", "播客"].enumerated().map { i, title in
            var c: UIButton.Configuration = i == facet ? .filled() : .gray()
            c.cornerStyle = .capsule
            c.buttonSize = .small
            c.contentInsets = .init(top: 7, leading: 16, bottom: 7, trailing: 16)
            c.baseForegroundColor = i == facet ? onAccent : .label
            let b = button(c, title)
            b.addAction(UIAction { [weak self] _ in
                guard let self, self.facet != i else { return }
                self.facet = i
                UIView.transition(with: self.view, duration: 0.2, options: [.transitionCrossDissolve, .allowUserInteraction]) {
                    self.rebuild()
                    self.view.layoutIfNeeded()
                }
            }, for: .touchUpInside)
            return b
        }
        return pad(stack(.horizontal, 8, buttons + [UIView()]), 0, 0, 16)
    }

    private func category(_ c: (name: String, color: Int, cover: String)) -> UIView {
        let box = UIView()
        box.backgroundColor = UIColor(rgb: c.color)
        box.layer.cornerRadius = 12
        box.layer.cornerCurve = .continuous
        box.clipsToBounds = true
        let art = cover(c.cover, 76, radius: 6)
        art.transform = CGAffineTransform(rotationAngle: 0.44)
        let name = label(c.name, 17, .bold, .white)
        for v in [art, name] as [UIView] { v.translatesAutoresizingMaskIntoConstraints = false; box.addSubview(v) }
        NSLayoutConstraint.activate([
            box.widthAnchor.constraint(equalTo: box.heightAnchor, multiplier: 1.6),
            name.topAnchor.constraint(equalTo: box.topAnchor, constant: 14), name.leadingAnchor.constraint(equalTo: box.leadingAnchor, constant: 14),
            art.trailingAnchor.constraint(equalTo: box.trailingAnchor, constant: 12), art.bottomAnchor.constraint(equalTo: box.bottomAnchor, constant: 4),
        ])
        return Press(box) { [weak self] in self?.desk.go(.list(c.name, c.name == "排行榜" ? charts : mixes + hot)) }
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

/// A shelf under its title; the title leads to all of it when it does not fit.
private func section(_ title: String, _ items: [Item], _ desk: Desk) -> UIView {
    let chevron = symbol("chevron.right", 14, .secondaryLabel, .bold)
    let head = stack(.horizontal, 6, [label(title, 22, .bold), chevron, UIView()], align: .center)
    fix(head, nil, 30)
    let all = Press(head) { [weak desk] in desk?.go(.list(title, items)) }
    all.accessibilityLabel = title
    let strip = Strip(items.map { card($0, desk) })
    strip.columns = { [weak chevron, weak all] n in
        chevron?.alpha = items.count > n ? 1 : 0
        all?.isUserInteractionEnabled = items.count > n
    }
    return stack(.vertical, 0, [pad(all, 0, 26, 14), strip])
}

/// A cover over its name.
private func card(_ item: Item, _ desk: Desk) -> UIView {
    let art = cover(item.cover, nil, radius: 10)
    // An artist's picture is a circle.
    if item.kind == .artist { art.layer.cornerRadius = 0 }
    let holder = item.kind == .artist ? Round(art) : art
    let name = label(item.name, 14, .semibold, lines: 2)
    var views: [UIView] = [holder, name]
    if !item.note.isEmpty { views.append(label(item.note, 12, .regular, .secondaryLabel, lines: 2)) }
    if item.kind == .artist { views.forEach { ($0 as? UILabel)?.textAlignment = .center } }
    let column = stack(.vertical, 3, views)
    column.setCustomSpacing(9, after: holder)
    let press = Press(column) { [weak desk] in desk?.go(.item(item)) }
    press.isAccessibilityElement = true
    press.accessibilityLabel = item.name
    return press
}

/// A shortcut at the top of home: the cover the height of the tile, the name beside it.
private func tile(_ item: Item, _ desk: Desk) -> UIView {
    var views: [UIView] = [cover(item.cover, 60, radius: 0), label(item.name, 14, .semibold, lines: 2)]
    if item == thisAlbum { views.append(Bars(desk.player)) }
    let row = stack(.horizontal, 12, views, align: .center)
    row.isLayoutMarginsRelativeArrangement = true
    row.directionalLayoutMargins = .init(top: 0, leading: 0, bottom: 0, trailing: 10)
    row.backgroundColor = .secondarySystemBackground
    row.layer.cornerRadius = 10
    row.layer.cornerCurve = .continuous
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
