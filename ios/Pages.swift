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
        if !home.greeting.isEmpty { heading.text = home.greeting; if wide { navigationItem.title = home.greeting } }
        var blocks: [Block] = []
        var seen: Set<String> = []
        let mixed = (made?.shelves ?? []).flatMap(\.lists).filter { !$0.uri.isEmpty && seen.insert($0.uri).inserted }
        if facet.isEmpty {
            let daily = home.daily.isEmpty ? mixed.first?.uri ?? "" : home.daily
            if !wide, !daily.isEmpty { blocks.append(.view(Hero(daily))) }
            blocks.append(.tiles((home.shortcuts ?? []).compactMap(Item.init)))
            if !mixed.isEmpty { blocks.append(.strip(String(localized: "为你打造"), mixed.map(Item.init), .category(madeForYou, String(localized: "为你打造")))) }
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

/// The day's mix, at the top of a phone's home.
private final class Hero: UIView {
    private let uri: String
    private let title = label(String(localized: "每日推荐"), 24, .bold, .white), by = label(" ", 13, .regular, UIColor(white: 1, alpha: 0.7), lines: 2)
    private let art = cover("", 132, radius: 10)

    init(_ uri: String) {
        self.uri = uri
        super.init(frame: .zero)
        let box = UIView()
        box.backgroundColor = UIColor(rgb: 0x1B242C)
        box.layer.cornerRadius = 18
        box.layer.cornerCurve = .continuous
        box.clipsToBounds = true
        var play = UIButton.Configuration.filled()
        play.cornerStyle = .capsule
        play.baseBackgroundColor = accent
        play.baseForegroundColor = onAccent
        let start = button(play, String(localized: "播放"), "play.fill", pt: 12)
        start.addAction(UIAction { [weak self] _ in self?.play() }, for: .touchUpInside)
        title.adjustsFontSizeToFitWidth = true
        title.minimumScaleFactor = 0.65
        let info = stack(.vertical, 4, [title, by, UIView(), stack(.horizontal, 0, [start, UIView()])])
        art.transform = CGAffineTransform(rotationAngle: 0.07)
        let row = stack(.horizontal, 12, [info, art])
        row.translatesAutoresizingMaskIntoConstraints = false
        box.addSubview(row)
        box.addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(tapped)))
        box.translatesAutoresizingMaskIntoConstraints = false
        addSubview(box)
        NSLayoutConstraint.activate([
            box.topAnchor.constraint(equalTo: topAnchor), box.bottomAnchor.constraint(equalTo: bottomAnchor),
            box.leadingAnchor.constraint(equalTo: leadingAnchor), box.trailingAnchor.constraint(equalTo: trailingAnchor),
            row.topAnchor.constraint(equalTo: box.topAnchor, constant: 18), row.bottomAnchor.constraint(equalTo: box.bottomAnchor, constant: -18),
            row.leadingAnchor.constraint(equalTo: box.leadingAnchor, constant: 18), row.trailingAnchor.constraint(equalTo: box.trailingAnchor, constant: -14),
        ])
        Task { [weak self] in
            guard let got = try? await Album.detail(uri), let self else { return }
            self.title.text = got.name
            self.by.text = Item(got).note
            self.art.show(got.cover, points: 132)
        }
    }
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

    override func viewDidLoad() {
        title = String(localized: "搜索")
        navigationItem.largeTitleDisplayMode = .always
        if wide {
            finder.searchResultsUpdater = self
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
    func searchBarSearchButtonClicked(_ bar: UISearchBar) { bar.resignFirstResponder() }

    private func typed(_ bar: UISearchBar) {
        // Pinyin not yet picked into characters is not a query.
        guard bar.searchTextField.markedTextRange == nil else { return }
        let new = (bar.text ?? "").trimmingCharacters(in: .whitespaces)
        guard new != query else { return }
        query = new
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
            var all: [Category] = try await Vinyl.shared.page("categories") { try await ask(MobileCategories) }
            // Spotify's own tile for the charts leads to the app's page of them.
            if !all.contains(where: { $0.uri == chartsURI }) {
                all.insert(Category(uri: chartsURI, name: String(localized: "排行榜"), color: "#8D67AB"), at: 0)
            }
            return [.categories(String(localized: "浏览全部"), all)]
        }
        let found: Found = try await Vinyl.shared.page("search:" + query) { try await ask { MobileSearch(query, $0) } }
        let blocks: [Block] = [
            .songs(String(localized: "歌曲"), Array(found.tracks.prefix(wide ? 8 : 6)), numbers: false, covers: true, from: ""),
            .strip(String(localized: "全部艺人"), found.artists.map(Item.init), nil), .strip(String(localized: "全部专辑"), found.albums.map(Item.init), nil),
            .strip(String(localized: "全部歌单"), found.playlists.map(Item.init), nil), .strip(String(localized: "播客"), found.podcasts.map(Item.init), nil),
            .songs(String(localized: "更多歌曲"), Array(found.tracks.dropFirst(wide ? 8 : 6)), numbers: false, covers: true, from: ""),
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
    private lazy var art = cover(item.cover, nil, radius: 12)
    private var artSide: NSLayoutConstraint!
    private lazy var head = buildHead()
    private lazy var name = label(item.name, 23, .bold, lines: 3)
    private let by = label("", 19, .medium, accent, lines: 2), what = label("", 12, .medium, .secondaryLabel, lines: 0), about = label("", 13, .regular, .secondaryLabel, lines: 3)
    private var beside = false, placed = false
    private lazy var aside = head.widthAnchor.constraint(equalToConstant: 300)
    private let dock = playButton(54), play = playButton(68)
    private var docked = false
    private let shuffle = Toggle("shuffle", 24, idle: .secondaryLabel)
    private let keep = Toggle("checkmark.circle.fill", 26, off: "plus.circle", dot: false, idle: .secondaryLabel)
    private lazy var barTitle = label(item.name, 16, .semibold)
    private var key: String { "list:" + item.uri }

    init(_ item: Item, _ wide: Bool) {
        self.item = item
        super.init(.item(item), wide)
    }
    required init?(coder: NSCoder) { fatalError() }

    static func detail(_ uri: String) async throws -> Playlist {
        try await Vinyl.shared.page("list:" + uri) { try await ask { MobileDetail(uri, $0) } }
    }
    private static func artist(_ uri: String) async throws -> ArtistPage {
        try await Vinyl.shared.page("list:" + uri) { try await ask { MobileArtist(uri, $0) } }
    }

    override var playlist: Playlist? { got }
    override func forget() { Vinyl.shared.drop(key) }
    override func top() -> [Block] { beside ? [] : [.view(head)] }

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
            var blocks: [Block] = [.songs(String(localized: "热门歌曲"), songs, numbers: true, covers: true, from: item.uri)]
            if a.topTracks.count > 5 { blocks.append(.view(moreSongs)) }
            blocks += [(String(localized: "热门作品"), a.popular), (String(localized: "全部专辑"), a.albums?.items ?? []), (String(localized: "单曲和 EP"), a.singles?.items ?? []), (String(localized: "全部合辑"), a.compilations?.items ?? [])]
                .map { .strip($0.0, $0.1.map { p in Item(uri: p.uri, name: p.name, cover: p.cover, note: p.note) }, nil) }
            blocks.append(.strip(String(localized: "相似艺人"), a.related.map(Item.init), nil))
            let bio = plain(a.bio)
            if !bio.isEmpty { blocks.append(.view(stack(.vertical, 10, [label(String(localized: "艺人简介"), 22, .bold), label(bio, 14, .regular, .secondaryLabel, lines: 0)]))) }
            return blocks
        }
        if item.uri == likedURI, Vinyl.shared.profile == nil { fill(); return [signInFirst] }
        let p = try await Album.detail(item.uri)
        got = p
        tracks = p.tracks
        if item.uri != likedURI { item.name = p.name; if !p.cover.isEmpty { item.cover = p.cover } }
        fill()
        guard !p.tracks.isEmpty else { return [.view(Notice(String(localized: "这里还没有歌曲")))] }
        return [.songs("", p.tracks, numbers: item.isAlbum, covers: !item.isAlbum && kind(of: item.uri) != "show", from: item.uri)]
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
            if !others.isEmpty { append(.strip(String(localized: "\(a.name)的更多专辑"), others.map { Item(uri: $0.uri, name: $0.name, cover: $0.cover, note: $0.note) }, .item(Item(by)))) }
        }
    }

    /// Where the songs play from: a list of its own, or the artist's whole top songs.
    override func play(_ songs: [Track], _ at: Int, _ from: String) {
        super.play(from == item.uri ? tracks : songs, at, from)
    }

    private func fill() {
        art.show(item.cover, points: 280)
        name.text = item.name
        barTitle.text = item.name
        let k = kind(of: item.uri)
        if let artist {
            by.text = String(localized: "艺人")
            let listeners = artist.monthlyListeners
            let count = listeners.formatted(.number.notation(.compactName).locale(appLocale))
            what.text = listeners > 0 ? (listeners == 1 ? String(localized: "1 位月听众") : String(localized: "\(count) 位月听众")) : ""
        } else if let got {
            by.text = item.uri == likedURI ? String(localized: "音乐库") : got.byline
            let count = max(got.tracks.count, got.trackCount)
            let total = k == "show" ? String(localized: "\(count) 集") : String(localized: "\(count) 首歌曲")
            what.text = [["album": String(localized: "专辑"), "show": String(localized: "播客节目")][k] ?? String(localized: "歌单"), item.isAlbum && !got.byline.contains(got.note) ? got.note : "", total].filter { !$0.isEmpty }.joined(separator: " · ")
            about.text = plain(got.about)
        }
        by.isHidden = (by.text ?? "").isEmpty
        what.isHidden = (what.text ?? "").isEmpty
        about.isHidden = (about.text ?? "").isEmpty
        sync()
        menu()
    }

    private func buildHead() -> UIView {
        artSide = art.widthAnchor.constraint(equalToConstant: 232)
        artSide.isActive = true
        art.round = item.isArtist
        art.isAccessibilityElement = false
        for l in [name, by, about] { l.textAlignment = .center }
        by.isUserInteractionEnabled = true
        by.addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(openArtist)))
        let info = stack(.vertical, 4, [art, name, by, what, about], align: .center)
        info.setCustomSpacing(18, after: art)
        info.setCustomSpacing(8, after: what)
        // Icons alone: keep, play, shuffle.
        keep.accessibilityLabel = String(localized: "收藏")
        keep.tap = { [weak self] in self?.toggleKept() }
        shuffle.accessibilityLabel = String(localized: "随机播放")
        shuffle.tap = { Vinyl.shared.toggleShuffle() }
        for b in [play, dock] { b.addAction(UIAction { [weak self] _ in self?.start() }, for: .touchUpInside) }
        let buttons = stack(.horizontal, 36, [keep, play, shuffle], align: .center)
        return stack(.vertical, 14, [info, stack(.vertical, 0, [buttons], align: .center)])
    }

    @objc private func openArtist() {
        guard artist == nil, let a = got?.artists.first(where: { !$0.id.isEmpty }) else { return }
        open(.item(Item(a)))
    }

    // MARK: What its buttons do

    private var isPlayingThis: Bool { Vinyl.shared.context == item.uri && Vinyl.shared.track != nil }

    private func start() {
        if isPlayingThis { return Vinyl.shared.togglePlay() }
        let ready = tracks.indices.filter { !tracks[$0].unplayable }
        guard let first = Vinyl.shared.playback.shuffle ? ready.randomElement() : ready.first else {
            if !tracks.isEmpty { toast(String(localized: "这里的歌在你的地区都听不了")) }
            return
        }
        Vinyl.shared.play(tracks, at: first, from: item.uri)
    }

    private func toggleKept() {
        Vinyl.shared.signedIn {
            let on = !keep.on, item = item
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
        navigationItem.rightBarButtonItem = actions.isEmpty ? nil : more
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
        if note.object as? String == item.uri { load() }
    }

    /// The buttons say what the player is doing.
    private func sync() {
        let vinyl = Vinyl.shared
        shuffle.set(vinyl.playback.shuffle)
        keep.set(vinyl.isSaved(item.uri))
        keep.isHidden = item.uri == likedURI || got.map(vinyl.isMine) == true
        shuffle.isHidden = false
        let playing = isPlayingThis && vinyl.isPlaying
        for (button, pt) in [(play, 26.0), (dock, 20.0)] {
            button.configuration?.image = UIImage(systemName: playing ? "pause.fill" : "play.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: pt, weight: .bold))
            button.accessibilityLabel = playing ? String(localized: "暂停") : String(localized: "播放")
        }
    }

    // MARK: How it moves

    override func viewDidLoad() {
        // The bar resets the alpha of its title view, so the label that fades sits inside one.
        barTitle.alpha = 0
        navigationItem.titleView = UIStackView(arrangedSubviews: [barTitle])
        navigationItem.largeTitleDisplayMode = .never
        // On a phone the cover sits between the bar's two buttons instead of under them.
        if !wide { additionalSafeAreaInsets.top = -(navigationController?.navigationBar.frame.height ?? 44) }
        super.viewDidLoad()
        // A pad's frame is set by hand, to leave the left column free.
        if wide { list.autoresizingMask = [] }
        fill()
        dock.alpha = 0
        dock.transform = CGAffineTransform(scaleX: 0.4, y: 0.4)
        dock.layer.shadowOpacity = 0.25
        dock.layer.shadowRadius = 10
        dock.layer.shadowOffset = CGSize(width: 0, height: 4)
        dock.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(dock)
        NSLayoutConstraint.activate([
            dock.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -16),
            // Just under the bar. A phone's safe area was pulled up beneath it, hence the offset.
            dock.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor, constant: wide ? 8 : 62),
        ])
    }

    private func float(_ show: Bool) {
        guard show != docked else { return }
        docked = show
        spring(0.45, damping: 0.65) {
            self.dock.alpha = show ? 1 : 0
            self.dock.transform = show ? .identity : CGAffineTransform(translationX: 0, y: 14).scaledBy(x: 0.4, y: 0.4)
        }
    }

    override func scrollViewDidScroll(_ s: UIScrollView) {
        super.scrollViewDidScroll(s)
        // Beside the tracks the cover and buttons never leave, so nothing has to stand in for them.
        let y = beside ? 0 : s.contentOffset.y + s.adjustedContentInset.top
        let p = min(1, max(0, y / 232))
        let scale = y < 0 ? 1 - y / 460 : 1 - 0.4 * p
        art.transform = CGAffineTransform(translationX: 0, y: y < 0 ? y / 2 : 116 * (1 - scale)).scaledBy(x: scale, y: scale)
        art.alpha = 1 - p
        barTitle.alpha = min(1, max(0, (y - 230) / 40))
        // Once the big button has gone under the bar, a small one takes its place.
        float(!beside && loaded && y > max(head.bounds.height, 330) - 20)
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let safe = view.safeAreaInsets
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
