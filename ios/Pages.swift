// The pages: home, the library, search, lists of cards, and an album, a playlist or an artist.
import Mobile
import UIKit

let chartsURI = "spotify:page:0JQ5DAudkNjCgYMM0TZXDw"
/// Spotify's page of what it mixes for the listener.
private let madeForYou = "spotify:page:0JQ5DAt0tbjZptfcdMSKl3"

/// Under a phone's own page: its title, and a button.
@MainActor private func header(_ title: UILabel, _ trailing: UIView?) -> UIView {
    let row = stack(.horizontal, 12, [title, UIView()] + (trailing.map { [$0] } ?? []), align: .center)
    row.heightAnchor.constraint(greaterThanOrEqualToConstant: 44).isActive = true
    return row
}

/// The listener's picture, or their initial, or a person nobody is; it opens the settings.
final class AccountButton: UIControl {
    private let badge = UpdateBadge()
    private let art = cover("", 36, radius: 18), letter = label("", 16, .semibold), person = symbol("person.fill", 16)
    init() {
        super.init(frame: .zero)
        fix(self, 36, 36)
        for v in [art, letter, person] as [UIView] {
            v.isUserInteractionEnabled = false
            v.translatesAutoresizingMaskIntoConstraints = false
            addSubview(v)
            v.centerXAnchor.constraint(equalTo: centerXAnchor).isActive = true
            v.centerYAnchor.constraint(equalTo: centerYAnchor).isActive = true
        }
        addSubview(badge)
        badge.topAnchor.constraint(equalTo: topAnchor).isActive = true
        badge.trailingAnchor.constraint(equalTo: trailingAnchor).isActive = true
        isAccessibilityElement = true
        accessibilityTraits = .button
        accessibilityLabel = String(localized: "账户设置")
        addAction(UIAction { _ in SettingsPage.show() }, for: .touchUpInside)
        NotificationCenter.default.addObserver(self, selector: #selector(sync), name: .account, object: nil)
        sync()
    }
    required init?(coder: NSCoder) { fatalError() }
    @objc private func sync() {
        let me = Vinyl.shared.profile
        art.show(me?.avatarUrl ?? "", points: 36)
        letter.text = me.flatMap { $0.avatarUrl.isEmpty ? $0.name.first.map { String($0).uppercased() } : nil }
        person.isHidden = me != nil
    }
}

// MARK: - Home

final class HomePage: Feed {
    override var root: Bool { !wide }
    private let heading = label(String(localized: "首页"), 32, .bold, lines: 0)
    private let facets = [("", String(localized: "全部")), ("music-chip", String(localized: "音乐")), ("podcasts-chip", String(localized: "播客"))]
    private var facet = ""
    private var chips: [UIButton] = []
    private lazy var chipRow: UIView = {
        chips = facets.map { id, name in
            let b = button(.gray(), name)
            b.addAction(UIAction { [weak self] _ in self?.pick(id) }, for: .touchUpInside)
            return b
        }
        paint()
        return stack(.horizontal, 8, chips + [UIView()])
    }()
    private var key: String { "home:" + facet }

    override func viewDidLoad() {
        title = String(localized: "首页")
        navigationItem.largeTitleDisplayMode = .always
        super.viewDidLoad()
        if wide { navigationItem.rightBarButtonItem = UIBarButtonItem(customView: AccountButton()) }
        NotificationCenter.default.addObserver(self, selector: #selector(greet), name: UIApplication.willEnterForegroundNotification, object: nil)
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        greet()
    }

    /// By the clock here: what Spotify said may be hours old.
    @objc private func greet() {
        let words = switch Calendar.current.component(.hour, from: Date()) {
        case 5..<12: String(localized: "早上好")
        case 12..<18: String(localized: "下午好")
        default: String(localized: "晚上好")
        }
        heading.text = words
        if wide { navigationItem.title = words }
    }

    override func top() -> [Block] {
        (wide ? [] : [.view(header(heading, AccountButton()))]) + [.view(chipRow)]
    }

    private func paint() {
        for (b, (id, name)) in zip(chips, facets) {
            var c: UIButton.Configuration = id == facet ? .filled() : .gray()
            c.title = name
            c.titleLineBreakMode = .byClipping
            c.cornerStyle = .capsule
            c.buttonSize = .small
            c.contentInsets = .init(top: 7, leading: 12, bottom: 7, trailing: 12)
            c.baseBackgroundColor = id == facet ? accent : nil
            c.baseForegroundColor = id == facet ? onAccent : .label
            b.configuration = c
        }
    }

    private func pick(_ id: String) {
        guard id != facet else { return }
        facet = id
        paint()
        load()
    }

    override func forget() {
        Vinyl.shared.drop(key)
        Vinyl.shared.drop("category:" + madeForYou)
    }

    override func fetch() async throws -> [Block] {
        let vinyl = Vinyl.shared, facet = facet
        let mine = facet.isEmpty && vinyl.profile != nil && !vinyl.mocked
        async let feed: HomeFeed = vinyl.page(key) { try await ask { MobileHomeFacet(facet, $0) } }
        // Without them home is still home.
        async let mixes: CategoryPage? = mine ? try? vinyl.page("category:" + madeForYou) { try await ask { MobileCategory(madeForYou, $0) } } : nil
        let home = try await feed, made = await mixes
        greet()
        var blocks: [Block] = []
        var seen: Set<String> = []
        let mixed = (made?.shelves ?? []).flatMap(\.lists).filter { !$0.uri.isEmpty && seen.insert($0.uri).inserted }
        if facet.isEmpty {
            let daily = home.daily.isEmpty ? mixed.first?.uri ?? "" : home.daily
            // What the card at the top shows is not shown again under it.
            let hero = wide ? "" : daily
            if !hero.isEmpty { blocks.append(.view(Hero(hero))) }
            blocks.append(.tiles(Array((home.shortcuts ?? []).compactMap(Item.init).filter { $0.uri != hero }.prefix(wide ? 8 : 6))))
            let rest = mixed.filter { $0.uri != hero }
            if !rest.isEmpty { blocks.append(.strip(String(localized: "为你打造"), rest.map(Item.init), .category(madeForYou, String(localized: "为你打造")))) }
        }
        for s in home.sections ?? [] {
            blocks.append(.strip(s.title, (s.items ?? []).compactMap(Item.init), s.uri.isEmpty ? nil : .section(s.uri, s.title)))
        }
        if blocks.allSatisfy(\.isEmpty) { blocks = [.view(Notice(String(localized: "这里暂时没有内容")))] }
        return blocks
    }

    // The first time, everything rises into its place, one after the other.
    override func arrived() {
        guard !UIAccessibility.isReduceMotionEnabled else { return }
        list.layoutIfNeeded()
        let shown = (list.visibleCells + list.visibleSupplementaryViews(ofKind: UICollectionView.elementKindSectionHeader)).sorted { $0.frame.minY < $1.frame.minY }
        for v in shown {
            v.alpha = 0
            v.transform = CGAffineTransform(translationX: 0, y: 34)
            spring(0.65, damping: 0.82, delay: Double(max(0, v.convert(v.bounds, to: view).minY)) / 2600) { v.alpha = 1; v.transform = .identity }
        }
    }
}

/// The day's mix, at the top of a phone's home: a card in its cover's own colour, faint on a light page
/// and deep on a dark one.
private final class Hero: UIView {
    private let uri: String
    private let title = label(String(localized: "每日推荐"), 18, .bold), by = label(" ", 13, .regular, UIColor { $0.userInterfaceStyle == .dark ? deepDim : UIColor(white: 0, alpha: 0.64) }, lines: 2)
    private let art = cover("", 72, radius: 8), wash = Wash()

    init(_ uri: String) {
        self.uri = uri
        super.init(frame: .zero)
        wash.layer.cornerRadius = 16
        wash.layer.cornerCurve = .continuous
        wash.layer.borderWidth = 1 / UIScreen.main.scale
        let start = playButton(44)
        start.setImage(UIImage(systemName: "play.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 17, weight: .bold)), for: .normal)
        start.accessibilityLabel = String(localized: "播放")
        start.addAction(UIAction { [weak self] _ in self?.play() }, for: .touchUpInside)
        for l in [title, by] { l.setContentCompressionResistancePriority(.defaultLow, for: .horizontal) }
        let row = stack(.horizontal, 12, [art, stack(.vertical, 3, [title, by]), start], align: .center)
        for v in [wash, row] as [UIView] { v.translatesAutoresizingMaskIntoConstraints = false; addSubview(v) }
        addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(tapped)))
        fix(self, nil, 100)
        NSLayoutConstraint.activate([
            wash.topAnchor.constraint(equalTo: topAnchor), wash.bottomAnchor.constraint(equalTo: bottomAnchor),
            wash.leadingAnchor.constraint(equalTo: leadingAnchor), wash.trailingAnchor.constraint(equalTo: trailingAnchor),
            row.centerYAnchor.constraint(equalTo: centerYAnchor),
            row.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 14), row.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -14),
        ])
        colour(.plain)
        Task { [weak self] in
            guard let got = try? await Album.detail(uri), let self else { return }
            self.title.text = got.name
            self.by.text = Item(got).note
            self.art.show(got.cover, points: 72)
            Artwork.of(got.cover, points: 72) { [weak self] in self?.colour($0) }
        }
    }
    private var colours = Artwork.plain
    private func colour(_ new: Artwork) {
        colours = new
        let deep = new.deep
        func by(_ light: UIColor, _ dark: UIColor) -> UIColor { UIColor { $0.userInterfaceStyle == .dark ? dark : light } }
        wash.colors = [by(new.tint.withAlphaComponent(0.14), deep.top), by(new.tint.withAlphaComponent(0.1), deep.mid)]
        let edge = by(new.tint.withAlphaComponent(0.22), UIColor(white: 1, alpha: 0.1))
        wash.layer.borderColor = edge.resolvedColor(with: traitCollection).cgColor
    }
    override func traitCollectionDidChange(_ before: UITraitCollection?) { super.traitCollectionDidChange(before); colour(colours) }
    required init?(coder: NSCoder) { fatalError() }
    @objc private func tapped() { Root.current?.open(.item(Item(uri: uri, name: title.text ?? "", cover: ""))) }
    private func play() {
        let uri = uri
        attempt(nil, String(localized: "没能播放")) {
            let got = try await Album.detail(uri)
            if let first = got.tracks.firstIndex(where: { !$0.unplayable }) { Vinyl.shared.play(got.tracks, at: first, from: uri) }
        }
    }
}

// MARK: - Library

final class LibraryPage: Feed {
    override var root: Bool { true }
    override var showsLibrary: Bool { true }
    override var refreshes: Bool { true }

    override func top() -> [Block] {
        let plus = button(.gray(), nil, "plus", pt: 16)
        plus.configuration?.cornerStyle = .capsule
        plus.configuration?.baseForegroundColor = .label
        plus.configuration?.contentInsets = .zero
        plus.accessibilityLabel = String(localized: "新建歌单")
        plus.addAction(UIAction { _ in newPlaylist() }, for: .touchUpInside)
        fix(plus, 36, 36)
        return [.view(header(label(String(localized: "音乐库"), 32, .bold), plus))]
    }

    private var again = false
    override func forget() { again = true }

    override func fetch() async throws -> [Block] {
        let vinyl = Vinyl.shared
        guard vinyl.profile != nil else { return [signInFirst] }
        let fresh = again
        again = false
        let lib = try await vinyl.loadLibrary(again: fresh)
        let lists = lib.lists
        func count(_ of: String) -> Int { lists.filter { kind(of: $0.uri) == of }.count }
        let rows: [(String, String, Int, Route)] = [
            ("music.note.list", String(localized: "全部歌单"), count("playlist"), .shelf(.playlists)), ("music.mic", String(localized: "全部艺人"), lib.artists.count, .shelf(.artists)),
            ("square.stack", String(localized: "全部专辑"), count("album"), .shelf(.albums)), ("heart", likedName, vinyl.liked.count, .item(.liked)),
            ("antenna.radiowaves.left.and.right", String(localized: "播客"), count("show"), .shelf(.podcasts)), ("clock", String(localized: "最近播放"), 0, .recent),
            ("chart.bar", String(localized: "听歌统计"), 0, .listening(.stats)),
        ]
        let entries = stack(.vertical, 0, rows.enumerated().map { i, r in
            let icon = symbol(r.0, 20, accent, .medium); fix(icon, 30)
            let row = stack(.horizontal, 14, [icon, label(r.1, 20, lines: 0), UIView(), label(r.2 > 0 ? r.2.formatted(.number.locale(appLocale)) : "", 15, .regular, .secondaryLabel), symbol("chevron.right", 13, .tertiaryLabel)], align: .center)
            row.heightAnchor.constraint(greaterThanOrEqualToConstant: 52).isActive = true
            let press = Press(row) { [weak self] in self?.open(r.3) }
            press.depth = 0.98
            press.isAccessibilityElement = true
            press.accessibilityLabel = r.1
            press.accessibilityTraits = .button
            let line = UIView(); line.backgroundColor = .separator; fix(line, nil, 1 / 3)
            return i == rows.count - 1 ? press : stack(.vertical, 0, [press, pad(line, 22)])
        })
        return [.view(entries), .grid(String(localized: "最近添加"), lists.map(Item.labelled))]
    }
}

extension Item {
    static let liked = Item(uri: likedURI, name: likedName, cover: likedURI)
    /// Says its kind too, among others of other kinds.
    static func labelled(_ p: Playlist) -> Item {
        var item = Item(p)
        let what = ["album": String(localized: "专辑"), "show": String(localized: "播客节目")][kind(of: p.uri)] ?? String(localized: "歌单")
        item.note = p.byline.isEmpty ? what : "\(what) · \(p.byline)"
        return item
    }
}

@MainActor private var signInFirst: Block { .view(Notice(String(localized: "登录 Spotify 后才能看到自己的音乐库"), String(localized: "登录")) { SignIn.show() }) }

// MARK: - Search

final class SearchPage: Feed, UISearchResultsUpdating, UISearchBarDelegate {
    override var root: Bool { !wide }
    override var refreshes: Bool { false }
    private let finder = UISearchController(searchResultsController: nil)
    private let field = UISearchBar()
    private var query = "", wait: DispatchWorkItem?
    private var focused = false
    private var searchBar: UISearchBar { wide ? finder.searchBar : field }

    override func viewDidLoad() {
        title = String(localized: "搜索")
        navigationItem.largeTitleDisplayMode = .always
        if wide {
            finder.searchResultsUpdater = self
            finder.searchBar.delegate = self
            finder.obscuresBackgroundDuringPresentation = false
            finder.searchBar.placeholder = title
            navigationItem.searchController = finder
            navigationItem.hidesSearchBarWhenScrolling = false
            navigationItem.rightBarButtonItem = UIBarButtonItem(customView: AccountButton())
        } else {
            field.searchBarStyle = .minimal
            field.placeholder = String(localized: "歌曲、艺人、专辑、播客")
            field.delegate = self
        }
        let paste = UIImage(systemName: "doc.on.clipboard")
        paste?.accessibilityLabel = String(localized: "粘贴并打开 Spotify 链接")
        searchBar.setImage(paste, for: .bookmark, state: .normal)
        searchBar.showsBookmarkButton = true
        super.viewDidLoad()
    }

    override func top() -> [Block] {
        guard !wide else { return [] }
        // The field has a margin of its own.
        let holder = UIView()
        field.translatesAutoresizingMaskIntoConstraints = false
        holder.addSubview(field)
        NSLayoutConstraint.activate([
            field.topAnchor.constraint(equalTo: holder.topAnchor), field.bottomAnchor.constraint(equalTo: holder.bottomAnchor),
            field.leadingAnchor.constraint(equalTo: holder.leadingAnchor, constant: -8), field.trailingAnchor.constraint(equalTo: holder.trailingAnchor, constant: 8),
        ])
        return [.view(header(label(String(localized: "搜索"), 32, .bold), AccountButton())), .view(holder)]
    }

    func updateSearchResults(for search: UISearchController) { typed(search.searchBar) }
    func searchBar(_ bar: UISearchBar, textDidChange: String) { typed(bar) }
    func searchBarTextDidBeginEditing(_ bar: UISearchBar) {
        focused = true
        if query.isEmpty { load() }
    }
    func searchBarTextDidEndEditing(_ bar: UISearchBar) {
        focused = false
        if query.isEmpty { load() }
    }
    func searchBarBookmarkButtonClicked(_ bar: UISearchBar) {
        guard bar.text?.isEmpty != false else { return }
        SpotifyLink.open(UIPasteboard.general.string ?? "", fromPaste: true)
    }
    func searchBarSearchButtonClicked(_ bar: UISearchBar) { submit(bar.text ?? "") }

    private func submit(_ text: String) {
        guard searchBar.searchTextField.markedTextRange == nil else { return }
        type(text)
        wait?.cancel()
        if !SpotifyLink.candidate(query) { SearchHistory.note(query) }
        searchBar.resignFirstResponder()
        load()
    }

    override func open(_ item: Item) {
        SearchHistory.note(query)
        super.open(item)
    }
    override func play(_ tracks: [Track], _ at: Int, _ from: String) {
        SearchHistory.note(query)
        super.play(tracks, at, from)
    }
    #if DEBUG
    func focusSearch() {
        if wide { finder.isActive = true }
        DispatchQueue.main.async { self.searchBar.becomeFirstResponder() }
    }
    #endif

    private func typed(_ bar: UISearchBar) {
        // Pinyin not yet picked into characters is not a query.
        guard bar.searchTextField.markedTextRange == nil else { return }
        let empty = bar.text?.isEmpty != false
        if bar.showsBookmarkButton != empty { bar.showsBookmarkButton = empty }
        let new = (bar.text ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard new != query else { return }
        query = new
        // Invalidate pending responses before the debounce, and retire the old tappable rows.
        clearResults()
        wait?.cancel()
        let go = DispatchWorkItem { [weak self] in self?.load() }
        wait = go
        DispatchQueue.main.asyncAfter(deadline: .now() + (new.isEmpty ? 0 : 0.35), execute: go)
    }

    /// Types text, for looking at the results.
    func type(_ text: String) {
        (wide ? finder.searchBar : field).text = text
        typed(wide ? finder.searchBar : field)
    }

    override func fetch() async throws -> [Block] {
        let query = query
        guard !query.isEmpty else {
            if focused {
                let recent = SearchHistory.recent
                if !recent.isEmpty {
                    return SearchHistory.rows(recent, submit: { [weak self] in self?.submit($0) }, refresh: { [weak self] in self?.load() })
                }
            }
            var all: [Category] = try await Vinyl.shared.page("categories") { try await ask(MobileCategories) }
            // Spotify's own tile for the charts leads to the app's page of them.
            if !all.contains(where: { $0.uri == chartsURI }) {
                all.insert(Category(uri: chartsURI, name: String(localized: "排行榜"), color: "#8D67AB"), at: 0)
            }
            return [.categories(String(localized: "浏览全部"), all)]
        }
        if SpotifyLink.candidate(query) {
            guard let route = await SpotifyLink.resolve(query)?.route else { return [] }
            return [SpotifyLink.row(route)]
        }
        let found: Found = try await Vinyl.shared.page("search:" + query) { try await ask { MobileSearch(query, $0) } }
        let blocks: [Block] = [
            .songs(String(localized: "歌曲"), Array(found.tracks.prefix(wide ? 8 : 6)), SongStyle()),
            .strip(String(localized: "全部艺人"), found.artists.map(Item.init), nil), .strip(String(localized: "全部专辑"), found.albums.map(Item.init), nil),
            .strip(String(localized: "全部歌单"), found.playlists.map(Item.init), nil), .strip(String(localized: "播客"), found.podcasts.map(Item.init), nil),
            .songs(String(localized: "更多歌曲"), Array(found.tracks.dropFirst(wide ? 8 : 6)), SongStyle()),
        ]
        return blocks.allSatisfy(\.isEmpty) ? [.view(Notice(String(localized: "没有找到「\(query)」")))] : blocks
    }
}

// MARK: - Lists of cards

/// The charts, what was played, a shelf of the library, all of a section of home, a category.
final class ListPage: Feed {
    override func viewDidLoad() {
        title = switch route {
        case .charts: String(localized: "排行榜")
        case .recent: String(localized: "最近播放")
        case .shelf(let what): what.title
        case .releases(_, let kind): kind.title
        case .section(_, let name), .category(_, let name): name
        default: nil
        }
        navigationController?.navigationBar.prefersLargeTitles = true
        // Played since, there is more to see.
        if route == .recent { forget() }
        navigationItem.largeTitleDisplayMode = .always
        super.viewDidLoad()
        if wide, navigationController?.viewControllers.first === self { navigationItem.rightBarButtonItem = UIBarButtonItem(customView: AccountButton()) }
    }

    override var showsLibrary: Bool { if case .shelf = route { true } else { false } }
    private var again = false
    private var key: String {
        switch route {
        case .releases(let artist, let kind): kind.key(artist)
        case .section(let uri, _): "section:" + uri
        case .category(let uri, _): "category:" + uri
        case .recent: "recent"
        default: "charts"
        }
    }
    override func forget() { again = true; Vinyl.shared.drop(key) }

    override func fetch() async throws -> [Block] {
        let vinyl = Vinyl.shared, key = key
        var blocks: [Block] = []
        var empty = String(localized: "这里还没有内容")
        switch route {
        case .releases(let artist, let kind):
            blocks = [try await kind.grid(artist)]
        case .charts:
            let lists: [Playlist] = try await vinyl.page(key) { try await ask(MobileCharts) }
            blocks = [.grid("", lists.map(Item.init))]
        case .recent:
            guard vinyl.profile != nil else { return [signInFirst] }
            let got: RecentPlays = try await vinyl.page(key) { try await ask(MobileRecent) }
            blocks = [.grid("", got.lists.map(Item.init)), .grid(String(localized: "全部艺人"), got.artists.map(Item.init))]
            empty = String(localized: "还没有播放过内容")
        case .shelf(let what):
            guard vinyl.profile != nil else { return [signInFirst] }
            let fresh = again
            again = false
            let lib = try await vinyl.loadLibrary(again: fresh)
            func of(_ k: String) -> [Item] { lib.lists.filter { kind(of: $0.uri) == k }.map(Item.init) }
            blocks = switch what {
            case .playlists: [.grid("", [.liked] + of("playlist"))]
            case .albums: [.grid("", of("album"))]
            case .podcasts: [.grid("", of("show"))]
            case .artists: [.grid("", lib.artists.map(Item.init))]
            }
            empty = switch what {
            case .playlists: String(localized: "还没有歌单")
            case .artists: String(localized: "还没有关注艺人")
            case .albums: String(localized: "还没有收藏专辑")
            case .podcasts: String(localized: "还没有关注播客")
            }
        case .section(let uri, _):
            let items: [HomeItem] = try await vinyl.page(key) { try await ask { MobileHomeSection(uri, $0) } }
            blocks = [.grid("", items.compactMap(Item.init))]
        case .category(let uri, _):
            let got: CategoryPage = try await vinyl.page(key) { try await ask { MobileCategory(uri, $0) } }
            for shelf in got.shelves {
                blocks.append(got.shelves.count == 1 ? .grid(shelf.title, shelf.lists.map(Item.init)) : .strip(shelf.title, shelf.lists.map(Item.init), nil))
                blocks.append(.categories(shelf.lists.isEmpty ? shelf.title : "", shelf.tiles))
            }
        default: break
        }
        return blocks.allSatisfy(\.isEmpty) ? [.view(Notice(empty))] : blocks
    }
}

// MARK: - Album

/// An album, a playlist, a podcast or an artist, under the system's bar. A pad held sideways keeps the
/// cover and buttons on the left while only the tracks scroll.
final class Album: Feed {
    private(set) var item: Item
    private var got: Playlist?, artist: ArtistPage?
    private var tracks: [Track] = []
    private var allSongs = false
    private lazy var art = cover(item.cover, nil, radius: 10)
    private var artSide: NSLayoutConstraint!
    private lazy var head = overPicture ? buildArtistHead() : buildHead()
    private lazy var name = label(item.name, overPicture ? 34 : 22, overPicture ? .heavy : .bold, overPicture ? .white : .label, lines: overPicture ? 2 : 3)
    private let badge = symbol("checkmark.seal.fill", 20, UIColor(rgb: 0x4CB3FF))
    private let by = label("", 17, .semibold, .label.withAlphaComponent(0.92), lines: 2)
    private lazy var what = label("", 13, .medium, overPicture ? UIColor(white: 1, alpha: 0.88) : dim)
    private lazy var about = label("", 13, .regular, dim, lines: 2)
    /// All but an artist's page are of their cover's colours, top to bottom.
    private var deep: Bool { !item.isArtist }
    private var dim: UIColor { deep ? deepDim : .secondaryLabel }
    private lazy var ground = Wash(Album.ground(.plain), [0, 0.45, 1])
    private var worn = Artwork.plain
    /// On a phone an artist's picture lies behind the bar and their name.
    private var overPicture: Bool { item.isArtist && !wide }
    private lazy var picture = Picture()
    private var pictureRoom: NSLayoutConstraint?
    private var pictureHeight: CGFloat { min(312, view.bounds.height * 0.72) }
    private lazy var veil = Veil(deep ? Artwork.plain.top : .systemBackground)
    private var beside = false, placed = false
    private lazy var aside = head.widthAnchor.constraint(equalToConstant: 300)
    private lazy var play = deep ? pill() : playButton(48)
    /// It takes the big one's place in the bar once that has scrolled away.
    private lazy var small = deep ? UIButton(configuration: Album.solid) : playButton(32)
    private lazy var smallItem: UIBarButtonItem = {
        // The bar resets the alpha of its own views, so what fades sits inside one.
        let holder = UIView()
        fix(holder, 32, 32)
        if deep { fix(small, 32, 32) }
        holder.addSubview(small)
        small.centerXAnchor.constraint(equalTo: holder.centerXAnchor).isActive = true
        small.centerYAnchor.constraint(equalTo: holder.centerYAnchor).isActive = true
        let item = UIBarButtonItem(customView: holder)
        if #available(iOS 26.0, *) { item.hidesSharedBackground = true }
        return item
    }()
    private var docked = false
    private lazy var shuffle = Toggle("shuffle", deep ? 18 : 21, idle: deep ? .label : .secondaryLabel, lit: deep ? backdropAccent : accent)
    private let keep = Toggle("checkmark", 18, off: "plus", dot: false, idle: .label)
    private lazy var keepDisc = disc(keep)
    private let follow = UIButton(configuration: .plain())
    private lazy var barTitle = label(item.name, 16, .semibold)
    private var key: String { "list:" + item.uri }

    init(_ item: Item, _ wide: Bool) {
        self.item = item
        super.init(.item(item), wide)
        if deep { overrideUserInterfaceStyle = .dark }
    }
    required init?(coder: NSCoder) { fatalError() }

    static func detail(_ uri: String) async throws -> Playlist {
        try await Vinyl.shared.page("list:" + uri) { try await ask { MobileDetail(uri, $0) } }
    }
    private static func artist(_ uri: String) async throws -> ArtistPage {
        try await Vinyl.shared.page("list:" + uri) { try await ask { MobileArtist(uri, $0) } }
    }

    override var playlist: Playlist? { indexed && index == nil ? nil : got }
    private var index: SongIndex?
    private var relatedAlbums: Block?
    private var visibleContext: String?
    private var context: String { visibleContext ?? item.uri }
    /// Only what the listener put together is searched and sorted: an album, a daily mix or another's
    /// playlist is there to be played.
    private var searchable: Bool { item.uri == likedURI || got.map(Vinyl.shared.isMine) == true }
    private var indexed: Bool { item.uri == likedURI || kind(of: item.uri) == "playlist" || item.isAlbum }
    private lazy var tools: ListTools = {
        let tools = ListTools()
        tools.changed = { [weak self] in
            guard let self, self.index != nil else { return }
            self.load()
        }
        tools.reorder = { [weak self] in
            guard let self, let got = self.got, self.index != nil, self.tools.selection.original, Vinyl.shared.isMine(got),
                  PlaylistRemoval.canReorder(got.uri) else { return }
            view.endEditing(true)
            present(UINavigationController(rootViewController: PlaylistOrder(got)), animated: true)
        }
        return tools
    }()
    override func forget() {
        index = nil
        if !Vinyl.shared.mocked { Vinyl.shared.drop(key) }
    }
    override func accountChanged() {
        index = nil
        got = nil
        tracks = []
        if searchable { tools.allowEditing(false) }
        super.accountChanged()
    }
    override func top() -> [Block] {
        var blocks: [Block] = beside ? [] : [.view(head)]
        if searchable { blocks.append(.view(tools.view)) }
        return blocks
    }

    // MARK: What it shows

    override func fetch() async throws -> [Block] {
        if item.isArtist {
            let a = try await Album.artist(item.uri)
            artist = a
            tracks = a.topTracks
            item.name = a.name
            item.cover = a.avatar
            fill()
            let songs = allSongs ? a.topTracks : Array(a.topTracks.prefix(5))
            var blocks: [Block] = [.songs(String(localized: "热门歌曲"), songs, SongStyle(numbers: true, from: item.uri, whole: a.topTracks))]
            if a.topTracks.count > 5 { blocks.append(.view(moreSongs)) }
            blocks += a.releaseStrips(item)
            blocks.append(.strip(String(localized: "相似艺人"), a.related.map(Item.init), nil))
            let bio = plain(a.bio)
            if !bio.isEmpty { blocks.append(.view(stack(.vertical, 10, [label(String(localized: "艺人简介"), 22, .bold), label(bio, 14, .regular, .secondaryLabel, lines: 0)]))) }
            return blocks
        }
        if item.uri == likedURI, Vinyl.shared.profile == nil { fill(); return [signInFirst] }
        let request = asked
        if indexed, let index, let got { return try await filtered(got, index, request) }
        let p = try await Album.detail(item.uri)
        guard request == asked else { return [] }
        let searched = searchable
        got = p
        // Whose playlist it is shows only now.
        if searchable != searched { retop() }
        if item.uri != likedURI { item.name = p.name; if !p.cover.isEmpty { item.cover = p.cover } }
        fill()
        if indexed {
            let index = SongIndex(p.tracks, albumName: item.isAlbum ? p.name : "")
            self.index = index
            if searchable { tools.allowEditing(Vinyl.shared.isMine(p) && p.tracks.count > 1 && p.tracks.allSatisfy { !$0.uid.isEmpty }) }
            return try await filtered(p, index, request)
        }
        tracks = p.tracks
        guard !tracks.isEmpty else { return [.view(Notice(String(localized: "这里还没有歌曲")))] }
        return [.songs("", tracks, SongStyle(covers: false, from: item.uri, deep: true))]
    }

    private func filtered(_ p: Playlist, _ index: SongIndex, _ request: Int) async throws -> [Block] {
        let selection = searchable ? tools.selection : SongSelection()
        let rows = try await index.rows(selection)
        guard request == asked else { return [] }
        tracks = rows.tracks
        visibleContext = selection.original ? nil : item.uri + "#" + UUID().uuidString
        sync()
        var blocks = rows.blocks(p, album: item.isAlbum, selection: selection, context: context)
        if let relatedAlbums { blocks.append(relatedAlbums) }
        return blocks
    }

    private var moreSongs: UIView {
        let b = button(.plain(), allSongs ? String(localized: "收起") : String(localized: "显示更多"))
        b.configuration?.baseForegroundColor = accent
        b.configuration?.contentInsets = .init(top: 6, leading: 0, bottom: 6, trailing: 0)
        b.addAction(UIAction { [weak self] _ in self?.allSongs.toggle(); self?.load() }, for: .touchUpInside)
        return stack(.horizontal, 0, [b, UIView()])
    }

    override func arrived() {
        // More by the album's first artist, once the album is there.
        guard item.isAlbum, let by = got?.artists.first, !by.id.isEmpty else { return }
        Task {
            guard let a = try? await Album.artist(by.uri) else { return }
            var seen: Set = [item.uri]
            let others = ((a.albums?.items ?? []) + (a.singles?.items ?? [])).filter { seen.insert($0.uri).inserted }
            if !others.isEmpty {
                let block = Block.strip(String(localized: "\(a.name)的更多专辑"), others.map(Item.release), .item(Item(by)))
                relatedAlbums = block
                append(block)
            }
        }
    }

    private func fill() {
        art.show(item.cover, points: 280)
        if deep, !item.cover.isEmpty {
            let url = item.cover
            Artwork.of(url, points: 280) { [weak self] in
                guard let self, self.item.cover == url else { return }
                self.wear($0)
            }
        }
        name.text = item.name
        barTitle.text = item.name
        let k = kind(of: item.uri)
        if let artist {
            badge.isHidden = !artist.verified
            if overPicture { picture.show(artist); lean(artist.banner.isEmpty, face: !artist.avatar.isEmpty) }
            let listeners = artist.monthlyListeners
            let count = listeners.formatted(.number.notation(.compactName).locale(appLocale))
            what.text = listeners > 0 ? (listeners == 1 ? String(localized: "1 位月听众") : String(localized: "\(count) 位月听众")) : ""
        } else if let got {
            by.text = item.uri == likedURI ? String(localized: "音乐库") : got.byline
            let count = max(got.tracks.count, got.trackCount)
            let total = k == "show" ? String(localized: "\(count) 集") : String(localized: "\(count) 首歌曲")
            what.text = [got.year > 0 ? "\(got.year)" : "", ["album": String(localized: "专辑"), "show": String(localized: "播客节目")][k] ?? String(localized: "歌单"), total].filter { !$0.isEmpty }.joined(separator: " · ")
            about.text = plain(got.about)
        }
        by.isHidden = (by.text ?? "").isEmpty
        what.isHidden = (what.text ?? "").isEmpty
        about.isHidden = (about.text ?? "").isEmpty
        sync()
        menu()
    }

    /// Takes a cover's colours, and the look that reads on them down to the bars.
    private func wear(_ new: Artwork) {
        guard new != worn else { return }
        worn = new
        let change = { [self] in
            veil.tint(new.top)
            ground.colors = Album.ground(new)
            overrideUserInterfaceStyle = new.style
            art.superview?.layer.shadowOpacity = new.isLight ? 0.2 : 0.35
        }
        if view.window == nil { change() } else {
            UIView.transition(with: view, duration: 0.3, options: [.transitionCrossDissolve, .allowUserInteraction], animations: change)
        }
        dress()
    }

    private func buildHead() -> UIView {
        artSide = art.widthAnchor.constraint(equalToConstant: wide ? 232 : headCover(view.bounds.size))
        artSide.isActive = true
        art.round = item.isArtist
        art.isAccessibilityElement = false
        for l in [name, by, about] { l.textAlignment = .center }
        by.isUserInteractionEnabled = true
        by.addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(openArtist)))
        badge.isHidden = true
        let info = stack(.vertical, 4, [shadowed(art), stack(.horizontal, 6, [name, badge], align: .center), by, what, about], align: .center)
        info.setCustomSpacing(18, after: info.arrangedSubviews[0])
        info.setCustomSpacing(8, after: what)
        wire()
        let buttons = stack(.horizontal, 16, deep ? [disc(shuffle), play, keepDisc] : [follow, play, shuffle], align: .center)
        return stack(.vertical, 16, [info, stack(.vertical, 0, [buttons], align: .center)])
    }

    /// On a phone: the name on the foot of the picture, which lies behind the list, and a row of buttons.
    private func buildArtistHead() -> UIView {
        artSide = art.widthAnchor.constraint(equalToConstant: 128)
        artSide.isActive = true
        art.round = true
        art.isHidden = true
        art.isAccessibilityElement = false
        badge.isHidden = true
        name.adjustsFontSizeToFitWidth = true
        name.minimumScaleFactor = 0.6
        for l in [name, what] {
            l.layer.shadowOpacity = 0.35
            l.layer.shadowRadius = 6
            l.layer.shadowOffset = .zero
        }
        let room = UIView()
        names.translatesAutoresizingMaskIntoConstraints = false
        room.addSubview(names)
        pictureRoom = room.heightAnchor.constraint(equalToConstant: 190)
        NSLayoutConstraint.activate([
            pictureRoom!, names.leadingAnchor.constraint(equalTo: room.leadingAnchor), names.trailingAnchor.constraint(equalTo: room.trailingAnchor),
            names.bottomAnchor.constraint(equalTo: room.bottomAnchor, constant: -14),
        ])
        wire()
        let buttons = stack(.horizontal, 14, [follow, shuffle, UIView(), play], align: .center)
        return stack(.vertical, 8, [room, buttons])
    }
    private lazy var names: UIStackView = {
        let names = stack(.vertical, 2, [art, stack(.horizontal, 8, [name, badge], align: .center), what], align: .leading)
        names.setCustomSpacing(8, after: art)
        return names
    }()

    /// Without a wide picture, the artist's own stands in the middle, a circle.
    private func lean(_ round: Bool, face: Bool) {
        art.isHidden = !round || !face
        names.alignment = round ? .center : .leading
        for l in [name, what] { l.textAlignment = round ? .center : .natural }
    }

    private func wire() {
        keep.accessibilityLabel = String(localized: "收藏")
        keep.tap = { [weak self] in self?.toggleKept() }
        follow.addAction(UIAction { [weak self] _ in self?.toggleKept() }, for: .touchUpInside)
        shuffle.accessibilityLabel = String(localized: "随机播放")
        shuffle.tap = { Vinyl.shared.toggleShuffle() }
        for b in [play, small] { b.addAction(UIAction { [weak self] _ in self?.start() }, for: .touchUpInside) }
    }

    static func ground(_ c: Artwork) -> [UIColor] { [c.top, c.mid, c.bottom] }

    /// White, or black on a pale cover's colours: it stands out on either.
    static var solid: UIButton.Configuration {
        var c = UIButton.Configuration.filled()
        c.cornerStyle = .capsule
        c.baseBackgroundColor = coverPill
        c.baseForegroundColor = onCoverPill
        c.contentInsets = .zero
        return c
    }
    private func pill() -> UIButton {
        let b = UIButton(configuration: Album.solid)
        b.configuration?.imagePadding = 7
        fix(b, 156, 44)
        return b
    }
    private func disc(_ t: Toggle) -> UIView {
        let v = UIView()
        v.backgroundColor = coverDisc
        v.layer.cornerRadius = 22
        fix(v, 44, 44)
        v.addSubview(t)
        t.centerXAnchor.constraint(equalTo: v.centerXAnchor).isActive = true
        t.centerYAnchor.constraint(equalTo: v.centerYAnchor).isActive = true
        return v
    }
    private func shadowed(_ v: UIView) -> UIView {
        let box = UIView()
        box.addSubview(v)
        NSLayoutConstraint.activate([v.topAnchor.constraint(equalTo: box.topAnchor), v.bottomAnchor.constraint(equalTo: box.bottomAnchor), v.leadingAnchor.constraint(equalTo: box.leadingAnchor), v.trailingAnchor.constraint(equalTo: box.trailingAnchor)])
        box.layer.shadowOpacity = deep ? 0.35 : 0
        box.layer.shadowRadius = 18
        box.layer.shadowOffset = CGSize(width: 0, height: 8)
        return box
    }

    @objc private func openArtist() {
        guard artist == nil, let got else { return }
        if let a = got.artists.first(where: { !$0.id.isEmpty }) {
            open(.item(Item(a)))
        } else if kind(of: item.uri) == "playlist", got.artists.isEmpty, got.creator?.nickname.isEmpty == false,
                  !got.owner.isEmpty, got.owner != "spotify" {
            open(.profile(got.owner))
        }
    }

    // MARK: What its buttons do

    override func play(_ tracks: [Track], _ at: Int, _ from: String) {
        if visibleContext == from, Vinyl.shared.playback.shuffle { Vinyl.shared.toggleShuffle() }
        super.play(tracks, at, from)
    }

    private var isPlayingThis: Bool { Vinyl.shared.context == context && Vinyl.shared.track != nil }

    private func start() {
        if isPlayingThis { return Vinyl.shared.togglePlay() }
        let ready = tracks.indices.filter { !tracks[$0].unplayable }
        guard let first = Vinyl.shared.playback.shuffle ? ready.randomElement() : ready.first else {
            if !tracks.isEmpty { toast(String(localized: "这里的歌在你的地区都听不了")) }
            return
        }
        Vinyl.shared.play(tracks, at: first, from: context)
    }

    private func toggleKept() {
        Vinyl.shared.signedIn {
            let on = !Vinyl.shared.isSaved(self.item.uri), item = self.item
            let words = item.isArtist ? (String(localized: "已关注"), String(localized: "已取消关注")) : (String(localized: "已加入音乐库"), String(localized: "已从音乐库移除"))
            attempt(on ? words.0 : words.1, String(localized: "没能保存")) { try await Vinyl.shared.save(item, on) }
        }
    }

    private func menu() {
        var actions: [UIMenuElement] = []
        if let got, Vinyl.shared.isMine(got) {
            let uri = item.uri, name = item.name
            actions.append(UIAction(title: String(localized: "重命名"), image: UIImage(systemName: "pencil")) { [weak self] _ in
                self?.prompt(String(localized: "重命名歌单"), placeholder: String(localized: "歌单名称"), text: name, done: String(localized: "保存")) { new in
                    attempt(String(localized: "已重命名"), String(localized: "没能重命名")) {
                        try await Vinyl.shared.rename(uri, new)
                        self?.load()
                    }
                }
            })
            actions.append(UIAction(title: String(localized: "删除歌单"), image: UIImage(systemName: "trash"), attributes: .destructive) { [weak self] _ in
                let ask = UIAlertController(title: String(localized: "删除「\(name)」？"), message: String(localized: "歌单会从你的音乐库里移除。"), preferredStyle: .alert)
                ask.addAction(UIAlertAction(title: String(localized: "取消"), style: .cancel))
                ask.addAction(UIAlertAction(title: String(localized: "删除"), style: .destructive) { _ in
                    attempt(String(localized: "已删除"), String(localized: "没能删除")) {
                        try await Vinyl.shared.delete(uri)
                        self?.leave()
                    }
                })
                self?.present(ask, animated: true)
            })
        }
        if artist != nil {
            let item = item
            actions.append(UIAction(title: String(localized: "艺人电台"), image: UIImage(systemName: "dot.radiowaves.left.and.right")) { _ in
                Vinyl.shared.signedIn { Vinyl.shared.startRadio(item.uri, item.name) }
            })
        }
        if let link = webLink(item.uri), item.uri != likedURI {
            actions.append(UIAction(title: String(localized: "分享"), image: UIImage(systemName: "square.and.arrow.up")) { [weak self] _ in
                guard let self else { return }
                self.share([link], from: self.navigationController?.navigationBar ?? self.view)
            })
        }
        let more = UIBarButtonItem(image: UIImage(systemName: "ellipsis"), menu: UIMenu(children: actions))
        more.accessibilityLabel = String(localized: "更多")
        navigationItem.rightBarButtonItems = (actions.isEmpty ? [] : [more]) + [smallItem]
    }

    /// The page of a playlist deleted closes; the first of a pad's makes way for home.
    private func leave() {
        guard let nav = navigationController else { return }
        if nav.viewControllers.first === self { Root.current?.desk.start(.home) } else { nav.popViewController(animated: true) }
    }

    override func playbackChanged() { super.playbackChanged(); sync() }
    override func libraryChanged(_ note: Notification) {
        sync()
        // A song was taken out of it, or its hearts changed.
        if note.object as? String == item.uri {
            index = nil
            if searchable { tools.allowEditing(false) }
            load()
        }
    }

    /// The buttons say what the player is doing.
    private func sync() {
        let vinyl = Vinyl.shared
        shuffle.set(vinyl.playback.shuffle)
        let saved = vinyl.isSaved(item.uri)
        keep.set(saved)
        keepDisc.isHidden = item.uri == likedURI || got.map(vinyl.isMine) == true
        var c = UIButton.Configuration.plain()
        c.attributedTitle = AttributedString(saved ? String(localized: "已关注") : String(localized: "关注"), attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 14, weight: .semibold)]))
        c.baseForegroundColor = .label
        c.contentInsets = .init(top: 8, leading: 18, bottom: 8, trailing: 18)
        c.background.strokeColor = saved ? accent : .tertiaryLabel
        c.background.strokeWidth = 1
        c.cornerStyle = .capsule
        follow.configuration = c
        let playing = isPlayingThis && vinyl.isPlaying
        for (button, pt) in [(play, deep ? 15.0 : 20.0), (small, 13.0)] {
            button.configuration?.image = UIImage(systemName: playing ? "pause.fill" : "play.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: pt, weight: .bold))
            button.accessibilityLabel = playing ? String(localized: "暂停") : String(localized: "播放")
        }
        if deep {
            play.configuration?.attributedTitle = AttributedString(playing ? String(localized: "暂停") : String(localized: "播放"), attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 16, weight: .semibold)]))
        }
    }

    // MARK: How it moves

    /// As a cover's colours are, or dark while an artist's picture is there.
    override var over: UIUserInterfaceStyle { deep ? overrideUserInterfaceStyle : overPicture && !pastPicture ? .dark : .unspecified }
    private var pastPicture = false { didSet { if pastPicture != oldValue { dress() } } }

    override func viewDidLoad() {
        // The bar resets the alpha of its title view, so the label that fades sits inside one.
        barTitle.alpha = 0
        navigationItem.titleView = UIStackView(arrangedSubviews: [barTitle])
        navigationItem.largeTitleDisplayMode = .never
        // The bar itself stays clear: the veil under it takes the page's colour as it scrolls.
        navigationItem.standardAppearance = navigationItem.scrollEdgeAppearance
        navigationItem.compactAppearance = navigationItem.scrollEdgeAppearance
        super.viewDidLoad()
        if deep || overPicture {
            let back = deep ? ground : picture
            back.frame = view.bounds
            if deep { back.autoresizingMask = [.flexibleWidth, .flexibleHeight] }
            view.insertSubview(back, at: 0)
            list.refreshControl?.tintColor = deep ? .label : .white
        }
        view.insertSubview(veil, aboveSubview: list)
        // A pad's frame is set by hand, to leave the left column free.
        if wide { list.autoresizingMask = [] }
        fill()
        small.alpha = 0
        small.transform = CGAffineTransform(scaleX: 0.5, y: 0.5)
    }

    private func float(_ show: Bool) {
        guard show != docked else { return }
        docked = show
        spring(0.35, damping: 0.8) {
            self.small.alpha = show ? 1 : 0
            self.small.transform = show ? .identity : CGAffineTransform(scaleX: 0.5, y: 0.5)
        }
    }

    override func scrollViewDidScroll(_ s: UIScrollView) {
        super.scrollViewDidScroll(s)
        let scrolled = s.contentOffset.y + s.adjustedContentInset.top
        // Beside the tracks the cover and buttons never leave, so nothing has to stand in for them.
        let y = beside ? 0 : scrolled
        func past(_ v: UIView, _ over: CGFloat) -> CGFloat { y <= 0 ? 0 : min(1, max(0, (y - v.convert(v.bounds, to: head).maxY) / over + 1)) }
        if overPicture {
            let height = pictureHeight, foot = height - s.adjustedContentInset.top
            // Pulled down it grows from the top; pushed up it goes with the list.
            picture.frame = CGRect(x: 0, y: min(0, -y), width: view.bounds.width, height: height + max(0, -y))
            veil.alpha = min(1, max(0, (y - foot + 56) / 40))
            pastPicture = veil.alpha > 0.5
        } else {
            // Pushed up the cover shrinks towards its foot, whole under the bar until it has faded, rather
            // than being cut off by it; only then does the veil come in for what follows.
            let side = max(1, artSide.constant), size = y < 0 ? 1 - y / 460 : max(0.3, 1 - y / side)
            art.superview?.transform = CGAffineTransform(translationX: 0, y: y < 0 ? y / 2 : side / 2 * (1 - size)).scaledBy(x: size, y: size)
            art.superview?.alpha = min(1, max(0, (size - 0.38) / 0.35))
            veil.alpha = min(1, max(0, beside ? scrolled / 40 : (y - side * 0.62) / 40))
        }
        barTitle.alpha = past(name, 16)
        // Once the big button has gone under the bar, a small one takes its place.
        float(!beside && loaded && !tracks.isEmpty && past(play, 1) == 1)
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let safe = view.safeAreaInsets
        defer { veil.frame = CGRect(x: 0, y: 0, width: view.bounds.width, height: safe.top + 14) }
        if overPicture {
            pictureRoom?.constant = max(150, pictureHeight - safe.top)
            scrollViewDidScroll(list)
        } else if !wide {
            let side = headCover(view.bounds.size)
            if side != artSide.constant {
                artSide.constant = side
                list.collectionViewLayout.invalidateLayout()
            }
        }
        guard wide else { return }
        let window = view.window?.bounds.size ?? view.bounds.size
        // The side bar may lie over the page: what is left of it is the safe area.
        let width = view.bounds.width - safe.left - safe.right
        let now = window.width > window.height && width >= 700
        if now != beside || !placed { place(beside: now) }
        artSide.constant = beside ? min(280, max(120, view.bounds.height - 380)) : 232
        let left: CGFloat = beside ? 340 : 0
        list.frame = CGRect(x: safe.left + left, y: 0, width: width - left, height: view.bounds.height)
    }

    private func place(beside new: Bool) {
        let moved = new != beside
        beside = new
        placed = true
        guard moved else { return }
        head.removeFromSuperview()
        aside.isActive = beside
        if beside {
            head.translatesAutoresizingMaskIntoConstraints = false
            view.addSubview(head)
            NSLayoutConstraint.activate([
                head.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor, constant: 8),
                head.leadingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.leadingAnchor, constant: 20),
            ])
        }
        retop()
        scrollViewDidScroll(list)
    }
}

/// An artist's picture, behind the top of their page: the wide one, or their own out of focus.
private final class Picture: UIView {
    private let image = CoverView(frame: .zero), haze = UIVisualEffectView(effect: UIBlurEffect(style: .systemMaterialDark))
    private let top = Wash([UIColor(white: 0, alpha: 0.45), .clear]), foot = Wash([.clear, UIColor(white: 0, alpha: 0.4), UIColor(white: 0, alpha: 0.78)], [0, 0.5, 1])
    init() {
        super.init(frame: .zero)
        backgroundColor = Artwork.plain.mid
        clipsToBounds = true
        isUserInteractionEnabled = false
        image.contentMode = .scaleAspectFill
        haze.isHidden = true
        for v in [image, haze, top, foot] as [UIView] { addSubview(v) }
    }
    required init?(coder: NSCoder) { fatalError() }
    func show(_ a: ArtistPage) {
        haze.isHidden = !a.banner.isEmpty
        // The wide one is over twice as wide as it is tall, and fills the height.
        if a.banner.isEmpty { image.show(a.avatar, points: 160) } else { image.show(a.banner, points: 720) }
    }
    override func layoutSubviews() {
        super.layoutSubviews()
        image.frame = bounds
        haze.frame = bounds
        top.frame = CGRect(x: 0, y: 0, width: bounds.width, height: 130)
        foot.frame = CGRect(x: 0, y: bounds.height * 0.35, width: bounds.width, height: bounds.height * 0.65)
    }
}
