// The one kind of page there is: blocks under each other in a collection view, on the phone and the pad,
// with what they say while they load, or fail to.
import UIKit

/// What a card, a tile or a row of the side bar opens.
struct Item: Hashable {
    let uri: String
    var name: String, cover: String, note = ""
    /// An episode plays rather than opens.
    var episode: Track?
    var isArtist: Bool { kind(of: uri) == "artist" }
    var isAlbum: Bool { kind(of: uri) == "album" }

    static func == (a: Item, b: Item) -> Bool { a.uri == b.uri }
    func hash(into h: inout Hasher) { h.combine(uri) }

    init(uri: String, name: String, cover: String, note: String = "") { self.uri = uri; self.name = name; self.cover = cover; self.note = note }
    init(_ p: Playlist) {
        let said = plain(p.about).replacingOccurrences(of: "\n", with: " ")
        let bySpotify = p.byline.isEmpty || p.byline == "Spotify"
        self.init(uri: p.uri, name: p.uri == likedURI ? likedName : p.name, cover: p.uri == likedURI ? likedURI : p.cover, note: bySpotify && !said.isEmpty ? said : p.byline)
    }
    init(_ a: ArtistCard) { self.init(uri: a.uri, name: a.name, cover: a.avatar, note: String(localized: "艺人")) }
    init(_ a: Artist) { self.init(uri: a.uri, name: a.name, cover: "") }
    init(_ a: AlbumRef) { self.init(uri: a.id, name: a.name, cover: a.picUrl) }
    init(_ t: Track) { self.init(uri: t.uri, name: t.name, cover: t.album.picUrl, note: t.by); episode = t }
    init?(_ h: HomeItem) {
        if let p = h.list { self.init(p) } else if let a = h.artist { self.init(a) } else if let e = h.episode { self.init(e) } else { return nil }
    }
}

enum Shelved {
    case playlists, albums, artists, podcasts

    var title: String {
        switch self {
        case .playlists: String(localized: "全部歌单")
        case .albums: String(localized: "全部专辑")
        case .artists: String(localized: "全部艺人")
        case .podcasts: String(localized: "播客")
        }
    }
}

/// A page.
enum Route: Equatable {
    case home, library, search, recent, charts
    case listening(ListeningScreen)
    case shelf(Shelved)
    case item(Item)
    case song(String), profile(String), episode(String)
    case section(String, String)  // its URI and title
    case category(String, String)
    case releases(Item, ReleaseKind)
}

@MainActor func page(_ route: Route, wide: Bool) -> Feed {
    switch route {
    case .home: HomePage(route, wide)
    case .library: LibraryPage(route, wide)
    case .search: SearchPage(route, wide)
    case .item(let item): Album(item, wide)
    case .song(let id): SongPage(id, wide)
    case .episode(let id): EpisodePage(id, wide)
    case .profile(let username): ProfilePage(username, wide)
    case .listening: ListeningPage(route, wide)
    default: ListPage(route, wide)
    }
}

/// How the songs of a block look, and what they play from.
struct SongStyle {
    var numbers = false, covers = true
    /// The page they play from, and all of its songs, those here beginning at first; or these alone.
    var from = "", whole: [Track]?, first = 0
    /// The album they are listed on: its own artists go without saying, and so does the concert it is of.
    var album: Playlist?
    /// On a page of a cover's own colours: brighter small text, and a line between songs.
    var deep = false
    /// The title is a disc's, not a shelf's.
    var disc = false
    var sourceNumbers: [Int]?

    /// Who t is by, as its row says.
    func by(_ t: Track) -> String {
        if t.episode, !covers { return [t.releaseDate, clock(Double(t.duration) / 1000)].filter { !$0.isEmpty }.joined(separator: " · ") }
        if let album, !t.artists.isEmpty, Set(t.artists.map(\.name)) == Set(album.artists.map(\.name)) { return "" }
        return t.by
    }
    func height(_ t: Track) -> CGFloat { by(t).isEmpty ? 48 : 58 }
}

enum Block {
    case view(UIView)
    case tiles([Item])
    case strip(String, [Item], Route?)
    case grid(String, [Item])
    case categories(String, [Category])
    case songs(String, [Track], SongStyle)

    var title: String {
        switch self {
        case .view, .tiles: ""
        case .strip(let t, _, _), .grid(let t, _), .categories(let t, _), .songs(let t, _, _): t
        }
    }
    var count: Int {
        switch self {
        case .view: 1
        case .tiles(let i), .strip(_, let i, _), .grid(_, let i): i.count
        case .categories(_, let c): c.count
        case .songs(_, let t, _): t.count
        }
    }
    var isEmpty: Bool { count == 0 }
}

class Feed: UIViewController, UICollectionViewDataSource, UICollectionViewDelegate {
    let route: Route
    /// On a pad, under the system's bar with its large title.
    let wide: Bool
    private(set) var list: UICollectionView!
    private var fixed: [Block] = [], body: [Block] = []
    private var blocks: [Block] { fixed + body }
    private(set) var loaded = false
    private(set) var asked = 0
    private var loading: Task<Void, Never>?
    private var marked = ""
    /// A phone's own page draws its title and has no bar; once scrolled, the space above turns solid.
    private let bar = UIView()
    var root: Bool { false }

    init(_ route: Route, _ wide: Bool) {
        self.route = route; self.wide = wide
        super.init(nibName: nil, bundle: nil)
        solidWhenScrolled(navigationItem)
    }
    required init?(coder: NSCoder) { fatalError() }

    // MARK: What a page says of itself

    /// What stands at the top while the rest loads.
    func top() -> [Block] { [] }
    /// The rest, from what is kept or from Spotify.
    func fetch() async throws -> [Block] { [] }
    /// Forgets what is kept, for fetch to ask again.
    func forget() {}
    /// Whether a change of the library changes the page.
    var showsLibrary: Bool { false }
    var refreshes: Bool { true }
    func open(_ route: Route) { Root.current?.open(route) }
    func open(_ item: Item) {
        if let e = item.episode { Vinyl.shared.play([e], at: 0) } else { open(.item(item)) }
    }
    /// The look of what is under the bars at the top, where the page has its own whatever the app's.
    var over: UIUserInterfaceStyle { .unspecified }
    /// Has the bars at the top read on what is under them.
    func dress() {
        if let bar = navigationController?.navigationBar, navigationController?.topViewController === self {
            bar.overrideUserInterfaceStyle = over
            bar.tintColor = over == .unspecified ? nil : .label
        }
        Root.current?.dress()
    }
    /// The playlist whose songs these are, for their menu.
    var playlist: Playlist? { nil }

    // MARK: Building

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        list = UICollectionView(frame: view.bounds, collectionViewLayout: layout())
        list.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        list.backgroundColor = .clear
        list.alwaysBounceVertical = true
        list.keyboardDismissMode = .onDrag
        list.dataSource = self
        list.delegate = self
        list.contentInset.bottom = 20
        for (type, id): (AnyClass, String) in [(HostCell.self, "view"), (CardCell.self, "card"), (TileCell.self, "tile"), (CategoryCell.self, "category"), (SongCell.self, "song")] {
            list.register(type, forCellWithReuseIdentifier: id)
        }
        list.register(HeadView.self, forSupplementaryViewOfKind: UICollectionView.elementKindSectionHeader, withReuseIdentifier: "head")
        view.addSubview(list)
        setContentScrollView(list)
        if #available(iOS 26.0, *) {
            list.topEdgeEffect.isHidden = true
            list.bottomEdgeEffect.isHidden = true
        }
        if refreshes {
            list.refreshControl = UIRefreshControl(frame: .zero, primaryAction: UIAction { [weak self] _ in self?.forget(); self?.load() })
        }
        if root {
            bar.alpha = 0
            bar.backgroundColor = .systemBackground
            bar.translatesAutoresizingMaskIntoConstraints = false
            view.addSubview(bar)
            NSLayoutConstraint.activate([
                bar.topAnchor.constraint(equalTo: view.topAnchor), bar.leadingAnchor.constraint(equalTo: view.leadingAnchor),
                bar.trailingAnchor.constraint(equalTo: view.trailingAnchor), bar.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
            ])
        }
        fixed = top()
        let center = NotificationCenter.default
        center.addObserver(self, selector: #selector(playbackChanged), name: .playback, object: nil)
        center.addObserver(self, selector: #selector(accountChanged), name: .account, object: nil)
        center.addObserver(self, selector: #selector(libraryChanged), name: .library, object: nil)
        load()
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        navigationController?.setNavigationBarHidden(root, animated: animated)
        dress()
        mark()
    }
    override func viewDidAppear(_ animated: Bool) { super.viewDidAppear(animated); dress() }

    override func viewSafeAreaInsetsDidChange() {
        super.viewSafeAreaInsetsDidChange()
        list?.collectionViewLayout.invalidateLayout()
    }

    @objc func accountChanged() { body = []; loaded = false; restart() }
    @objc func libraryChanged(_ note: Notification) { if showsLibrary { load() } }

    /// Builds the page anew, what stands at its top included.
    func restart() {
        fixed = top()
        list.reloadData()
        load()
    }

    /// Asks top again for what stands there, the rest staying.
    func retop() {
        fixed = top()
        list.reloadData()
    }

    func load() {
        asked += 1
        let mine = asked
        if !loaded { put([.view(Waiting())]) }
        loading?.cancel()
        loading = Task {
            guard mine == asked else { return }
            do {
                // Who is signed in decides what there is to see.
                guard !Vinyl.shared.restoring else { return }
                let got = try await fetch()
                guard mine == asked else { return }
                let first = !loaded
                loaded = true
                put(got.filter { !$0.isEmpty })
                if first { arrived() }
            } catch {
                guard mine == asked else { return }
                if loaded { toast(error.localizedDescription) } else {
                    put([.view(problem(error))])
                }
            }
            list.refreshControl?.endRefreshing()
        }
    }
    private func problem(_ error: Error) -> UIView { Notice(error.localizedDescription, String(localized: "重试")) { [weak self] in self?.load() } }
    func arrived() {}

    /// Swaps what is under the top, which stays as it is: a search field in it keeps the keyboard.
    private func put(_ new: [Block]) {
        guard list.window != nil, list.numberOfSections == blocks.count else {
            body = new
            list.reloadData()
            return
        }
        let from = fixed.count
        UIView.performWithoutAnimation {
            list.performBatchUpdates {
                list.deleteSections(IndexSet(from..<from + body.count))
                body = new
                list.insertSections(IndexSet(from..<from + new.count))
            }
        }
    }

    func clearResults() {
        loading?.cancel()
        asked += 1
        put([])
    }

    /// Adds a block at the foot of what is shown.
    func append(_ block: Block) { put(body + [block]) }

    // MARK: Layout

    private func layout() -> UICollectionViewLayout {
        let config = UICollectionViewCompositionalLayoutConfiguration()
        config.contentInsetsReference = .none
        return UICollectionViewCompositionalLayout(sectionProvider: { [weak self] s, around in self?.section(s, around.container.contentSize.width) }, configuration: config)
    }

    private func section(_ s: Int, _ full: CGFloat) -> NSCollectionLayoutSection? {
        guard blocks.indices.contains(s) else { return nil }
        let block = blocks[s], safe = list.safeAreaInsets
        let width = max(100, full - safe.left - safe.right - 40)
        func columns(_ n: Int, _ gapX: CGFloat, _ gapY: CGFloat, _ height: NSCollectionLayoutDimension) -> NSCollectionLayoutSection {
            let side = NSCollectionLayoutDimension.absolute(((width - CGFloat(n - 1) * gapX) / CGFloat(n)).rounded(.down))
            let item = NSCollectionLayoutItem(layoutSize: .init(widthDimension: side, heightDimension: height))
            let row = NSCollectionLayoutGroup.horizontal(layoutSize: .init(widthDimension: .absolute(width), heightDimension: height), subitems: Array(repeating: item, count: n))
            row.interItemSpacing = .fixed(gapX)
            let section = NSCollectionLayoutSection(group: row)
            section.interGroupSpacing = gapY
            return section
        }
        let section: NSCollectionLayoutSection
        switch block {
        case .view: section = columns(1, 0, 0, .estimated(80))
        case .tiles: section = columns(width >= 760 ? 4 : 2, 8, 8, .absolute(wide ? 60 : 52))
        case .grid: section = wide ? columns(max(2, Int((width + 20) / 170)), 20, 28, .estimated(210)) : columns(max(2, Int((width + 14) / 190)), 14, 14, .estimated(210))
        case .categories:
            if wide {
                let n = max(2, Int((width + 16) / 196))
                section = columns(n, 16, 16, .absolute((width - CGFloat(n - 1) * 16) / CGFloat(n) / 1.6))
            } else { section = columns(max(2, Int((width + 12) / 190)), 12, 12, .absolute(100)) }
        case .songs(_, let tracks, let style):
            if style.sourceNumbers != nil, tracks.count > 500 {
                section = columns(1, 0, 0, .absolute(58))
                break
            }
            let heights = tracks.map(style.height)
            if Set(heights).count == 1 { section = columns(1, 0, 0, .absolute(heights[0])) } else {
                // Songs with somebody else on them are taller than the rest.
                let rows = heights.map { NSCollectionLayoutItem(layoutSize: .init(widthDimension: .absolute(width), heightDimension: .absolute($0))) }
                section = NSCollectionLayoutSection(group: .vertical(layoutSize: .init(widthDimension: .absolute(width), heightDimension: .absolute(heights.reduce(0, +))), subitems: rows))
            }
        case .strip:
            // On a pad a strip's cards are as wide as the columns of a grid.
            let n = max(2, Int((width + 20) / 170)), gap: CGFloat = wide ? 24 : 12
            let side = NSCollectionLayoutDimension.absolute(wide ? ((width - CGFloat(n - 1) * gap) / CGFloat(n)).rounded(.down) : 150)
            let size = NSCollectionLayoutSize(widthDimension: side, heightDimension: .estimated(205))
            section = NSCollectionLayoutSection(group: .horizontal(layoutSize: size, subitems: [NSCollectionLayoutItem(layoutSize: size)]))
            section.interGroupSpacing = gap
            section.orthogonalScrollingBehavior = .continuous
        }
        section.contentInsets = .init(top: 0, leading: safe.left + 20, bottom: 14, trailing: safe.right + 20)
        if !block.title.isEmpty {
            let head = NSCollectionLayoutBoundarySupplementaryItem(layoutSize: .init(widthDimension: .fractionalWidth(1), heightDimension: .estimated(wide ? 70 : 42)), elementKind: UICollectionView.elementKindSectionHeader, alignment: .top)
            section.boundarySupplementaryItems = [head]
        }
        return section
    }

    // MARK: Cells

    func numberOfSections(in: UICollectionView) -> Int { blocks.count }
    func collectionView(_: UICollectionView, numberOfItemsInSection s: Int) -> Int { blocks[s].count }

    func collectionView(_ list: UICollectionView, cellForItemAt at: IndexPath) -> UICollectionViewCell {
        func cell<T>(_ id: String) -> T { list.dequeueReusableCell(withReuseIdentifier: id, for: at) as! T }
        switch blocks[at.section] {
        case .view(let v):
            let c: HostCell = cell("view")
            c.host(v)
            return c
        case .tiles(let items):
            let c: TileCell = cell("tile")
            c.show(items[at.item], wide: wide)
            return c
        case .strip(_, let items, _), .grid(_, let items):
            let c: CardCell = cell("card")
            c.show(items[at.item], lines: wide ? 2 : 1, dim: overrideUserInterfaceStyle == .unspecified ? .secondaryLabel : deepDim)
            return c
        case .categories(_, let all):
            let c: CategoryCell = cell("category")
            c.show(all[at.item])
            return c
        case .songs(_, let tracks, let style):
            let c: SongCell = cell("song")
            let t = tracks[at.item]
            c.row.show(t, number: style.numbers ? (style.sourceNumbers?[style.first + at.item] ?? at.item + 1) : nil, style, last: at.item == tracks.count - 1)
            c.more = { [weak self] in TrackMenu.show(t, in: self?.playlist) }
            return c
        }
    }

    func collectionView(_ list: UICollectionView, viewForSupplementaryElementOfKind kind: String, at: IndexPath) -> UICollectionReusableView {
        let head = list.dequeueReusableSupplementaryView(ofKind: kind, withReuseIdentifier: "head", for: at) as! HeadView
        var more: Route?
        if case .strip(_, _, let to) = blocks[at.section] { more = to }
        var disc = false
        if case .songs(_, _, let style) = blocks[at.section] { disc = style.disc }
        head.show(blocks[at.section].title, wide: wide, disc: disc, all: more?.isReleases == true, tap: more.map { to in { [weak self] in self?.open(to) } })
        return head
    }

    func collectionView(_ list: UICollectionView, didSelectItemAt at: IndexPath) {
        list.deselectItem(at: at, animated: false)
        switch blocks[at.section] {
        case .view: break
        case .tiles(let items), .strip(_, let items, _), .grid(_, let items): open(items[at.item])
        case .categories(_, let all): open(all[at.item].uri == chartsURI ? .charts : .category(all[at.item].uri, all[at.item].name))
        case .songs(_, let tracks, let style):
            guard !tracks[at.item].unplayable else { return toast(String(localized: "这首歌在你的地区听不了")) }
            play(style.whole ?? tracks, style.first + at.item, style.from)
        }
    }
    func play(_ tracks: [Track], _ at: Int, _ from: String) { Vinyl.shared.play(tracks, at: at, from: from) }

    func collectionView(_ list: UICollectionView, contextMenuConfigurationForItemsAt at: [IndexPath], point: CGPoint) -> UIContextMenuConfiguration? {
        // Held down, a song opens the menu its three dots do.
        if let at = at.first, case .songs(_, let tracks, _) = blocks[at.section] {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            TrackMenu.show(tracks[at.item], in: playlist)
        }
        return nil
    }

    func scrollViewDidScroll(_ s: UIScrollView) {
        (tabBarController as? Tabs)?.scrolled(s)
        bar.alpha = s.contentOffset.y + s.adjustedContentInset.top > 0 ? 1 : 0
    }

    // MARK: The song playing

    @objc func playbackChanged() { mark() }

    /// Lights the row of the song playing, when that changed.
    private func mark() {
        let p = Vinyl.shared.playback
        let now = "\(p.track?.id ?? "") \(p.playing)"
        guard now != marked, list != nil else { return }
        marked = now
        for case let cell as SongCell in list.visibleCells { cell.row.mark() }
        for case let cell as TileCell in list.visibleCells { cell.mark() }
    }
}

// MARK: - Cells

/// Shows a view that outlives it.
private final class HostCell: UICollectionViewCell {
    func host(_ v: UIView) {
        guard v.superview !== contentView else { return }
        contentView.subviews.forEach { $0.removeFromSuperview() }
        v.translatesAutoresizingMaskIntoConstraints = false
        contentView.addSubview(v)
        let bottom = v.bottomAnchor.constraint(equalTo: contentView.bottomAnchor)
        bottom.priority = .init(999)
        NSLayoutConstraint.activate([
            v.topAnchor.constraint(equalTo: contentView.topAnchor), bottom,
            v.leadingAnchor.constraint(equalTo: contentView.leadingAnchor), v.trailingAnchor.constraint(equalTo: contentView.trailingAnchor),
        ])
    }
}

/// A cell that sinks under the finger and springs back, as Press does.
class PressCell: UICollectionViewCell {
    var depth: CGFloat { 0.95 }
    override var isHighlighted: Bool {
        didSet {
            guard isHighlighted != oldValue else { return }
            let down = isHighlighted
            // Let go of for a scroll, it settles without the bounce that answers a tap.
            let pan = (superview as? UIScrollView)?.panGestureRecognizer.state
            let scrolls = pan == .began || pan == .changed
            spring(down ? 0.22 : 0.5, damping: down || scrolls ? 1 : 0.55) {
                self.contentView.transform = down ? CGAffineTransform(scaleX: self.depth, y: self.depth) : .identity
            }
        }
    }
    func fill(_ v: UIView) {
        v.translatesAutoresizingMaskIntoConstraints = false
        contentView.addSubview(v)
        let bottom = v.bottomAnchor.constraint(equalTo: contentView.bottomAnchor)
        bottom.priority = .init(999)
        NSLayoutConstraint.activate([
            v.topAnchor.constraint(equalTo: contentView.topAnchor), bottom,
            v.leadingAnchor.constraint(equalTo: contentView.leadingAnchor), v.trailingAnchor.constraint(equalTo: contentView.trailingAnchor),
        ])
        isAccessibilityElement = true
        accessibilityTraits = .button
    }
}

/// A cover over its name.
private final class CardCell: PressCell {
    private let art = cover("", nil, radius: 10), name = label("", 14, .semibold), note = label("", 12, .regular, .secondaryLabel)
    override init(frame: CGRect) {
        super.init(frame: frame)
        let column = stack(.vertical, 3, [art, name, note])
        column.setCustomSpacing(9, after: art)
        fill(column)
    }
    required init?(coder: NSCoder) { fatalError() }
    func show(_ item: Item, lines: Int, dim: UIColor) {
        let round = item.isArtist
        note.textColor = dim
        art.round = round
        if !round { art.layer.cornerRadius = 10 }
        art.show(item.cover, points: 180)
        name.text = item.name
        note.text = item.note.isEmpty ? " " : item.note
        for l in [name, note] { l.textAlignment = round ? .center : .natural; l.numberOfLines = lines }
        accessibilityLabel = item.name
    }
}

/// A shortcut at the top of home: the cover the height of the tile, the name beside it.
private final class TileCell: PressCell {
    private let art = cover("", nil, radius: 0), name = label("", 14, .semibold, lines: 2), bars = Bars()
    private var item: Item?
    override var depth: CGFloat { 0.97 }
    override init(frame: CGRect) {
        super.init(frame: frame)
        let row = stack(.horizontal, 10, [art, name, bars], align: .center)
        row.isLayoutMarginsRelativeArrangement = true
        row.directionalLayoutMargins = .init(top: 0, leading: 0, bottom: 0, trailing: 10)
        fill(row)
        art.heightAnchor.constraint(equalTo: row.heightAnchor).isActive = true
        contentView.backgroundColor = .secondarySystemBackground
        contentView.layer.cornerRadius = 10
        contentView.layer.cornerCurve = .continuous
        contentView.clipsToBounds = true
    }
    required init?(coder: NSCoder) { fatalError() }
    func show(_ item: Item, wide: Bool) {
        self.item = item
        art.show(!wide && item.cover == likedURI ? likedGreen : item.cover, points: 60)
        name.text = item.name
        accessibilityLabel = item.name
        mark()
    }
    func mark() {
        let vinyl = Vinyl.shared
        bars.isHidden = item == nil || vinyl.track == nil || vinyl.context != item?.uri
        bars.update()
    }
}

private final class CategoryCell: PressCell {
    private let art = cover("", 70, radius: 6), name = label("", 17, .bold, .white, lines: 0)
    override init(frame: CGRect) {
        super.init(frame: frame)
        let box = UIView()
        fill(box)
        contentView.layer.cornerRadius = 12
        contentView.layer.cornerCurve = .continuous
        contentView.clipsToBounds = true
        art.transform = CGAffineTransform(rotationAngle: 0.43)
        let bottom = art.bottomAnchor.constraint(equalTo: box.bottomAnchor, constant: 7)
        // Let the artwork slide down before compressing a translated title.
        bottom.priority = .defaultLow
        for v in [art, name] as [UIView] { v.translatesAutoresizingMaskIntoConstraints = false; box.addSubview(v) }
        NSLayoutConstraint.activate([
            name.topAnchor.constraint(equalTo: box.topAnchor, constant: 13), name.leadingAnchor.constraint(equalTo: box.leadingAnchor, constant: 13),
            name.trailingAnchor.constraint(equalTo: box.trailingAnchor, constant: -13),
            art.topAnchor.constraint(greaterThanOrEqualTo: name.bottomAnchor, constant: 10),
            art.trailingAnchor.constraint(equalTo: box.trailingAnchor, constant: 10), bottom,
        ])
    }
    required init?(coder: NSCoder) { fatalError() }
    func show(_ c: Category) {
        contentView.backgroundColor = UIColor(rgb: Int(c.color.replacingOccurrences(of: "#", with: ""), radix: 16) ?? 0x3A3A44)
        art.show(c.image, points: 70)
        art.isHidden = c.image.isEmpty
        name.text = c.name
        accessibilityLabel = c.name
    }
}

private final class SongCell: PressCell {
    let row = SongRow()
    var more: (() -> Void)? { get { row.more } set { row.more = newValue } }
    override var depth: CGFloat { 0.97 }
    override init(frame: CGRect) {
        super.init(frame: frame)
        fill(row)
        isAccessibilityElement = false
    }
    required init?(coder: NSCoder) { fatalError() }
}

/// A song in a list: its number or cover, its name and who it is by, and its menu.
final class SongRow: UIView {
    private let number: UILabel, wave = symbol("waveform", 15, accent), art = cover("", 48, radius: 6)
    private let title: UILabel, by: UILabel
    private let video = symbol("play.rectangle.fill", 13)
    private let dots: UIButton
    private let dark: Bool
    private let line = UIView()
    private var height: NSLayoutConstraint!
    private var track: Track?, numbered = false
    private var named = TrackTitle(name: "")
    private var dim: UIColor, lit = accent
    var more: (() -> Void)?

    /// dark is for the player, on a cover's colours; there a list's own handles stand where the dots do.
    init(dark: Bool = false) {
        self.dark = dark
        dim = dark ? deepDim : .secondaryLabel
        number = label("", 15, .regular, dim)
        title = label("", 16)
        by = label("", 13, .regular, dim)
        dots = icon("ellipsis", 15, dim)
        super.init(frame: .zero)
        number.textAlignment = .center
        number.adjustsFontSizeToFitWidth = true
        fix(number, 26)
        fix(wave, 26)
        dots.accessibilityLabel = String(localized: "更多")
        dots.isHidden = dark
        dots.addAction(UIAction { [weak self] _ in self?.more?() }, for: .touchUpInside)
        for l in [title, by] { l.setContentCompressionResistancePriority(.defaultLow, for: .horizontal) }
        let row = stack(.horizontal, 12, [number, wave, art, stack(.vertical, 2, [stack(.horizontal, 6, [video, title], align: .center), by]), dots], align: .center)
        row.translatesAutoresizingMaskIntoConstraints = false
        addSubview(row)
        line.backgroundColor = coverLine
        line.isHidden = true
        fix(line, nil, 1 / UIScreen.main.scale)
        addSubview(line)
        height = heightAnchor.constraint(greaterThanOrEqualToConstant: 58)
        NSLayoutConstraint.activate([
            row.leadingAnchor.constraint(equalTo: leadingAnchor), row.trailingAnchor.constraint(equalTo: trailingAnchor, constant: dark ? 0 : 10),
            row.centerYAnchor.constraint(equalTo: centerYAnchor), height,
            line.leadingAnchor.constraint(equalTo: title.leadingAnchor), line.trailingAnchor.constraint(equalTo: trailingAnchor), line.bottomAnchor.constraint(equalTo: bottomAnchor),
        ])
    }
    required init?(coder: NSCoder) { fatalError() }

    func show(_ t: Track, number n: Int?, _ style: SongStyle = SongStyle(), last: Bool = false) {
        track = t
        numbered = n != nil
        number.text = n.map { $0.formatted(.number.locale(appLocale)) }
        art.isHidden = !style.covers
        if style.covers { art.show(t.album.picUrl, points: 48) }
        named = style.album.map { displayTrackTitle(trackName: t.name, albumName: $0.name) } ?? TrackTitle(name: t.name)
        by.text = style.by(t)
        by.isHidden = by.text?.isEmpty != false
        height.constant = style.height(t)
        line.isHidden = !style.deep || last
        if !dark {
            dim = style.deep ? deepDim : .secondaryLabel
            for l in [number, by] { l.textColor = dim }
            dots.configuration?.baseForegroundColor = dim
            lit = style.deep ? backdropAccent : accent
            wave.tintColor = lit
        }
        alpha = t.unplayable ? 0.4 : 1
        mark()
    }

    /// The song playing is green, a wave in place of its number.
    func mark() {
        let now = !dark && track != nil && Vinyl.shared.track?.id == track?.id
        number.isHidden = !numbered || now
        wave.isHidden = !numbered || !now
        func font(_ weight: UIFont.Weight) -> UIFont { UIFontMetrics.default.scaledFont(for: .systemFont(ofSize: 16, weight: weight)) }
        let words = NSMutableAttributedString(string: named.name, attributes: [.font: font(now ? .semibold : .regular), .foregroundColor: now ? lit : UIColor.label])
        if named.live { words.append(NSAttributedString(string: " (Live)", attributes: [.font: font(.regular), .foregroundColor: dim])) }
        video.isHidden = track?.video != true
        video.tintColor = dim
        title.attributedText = words
        title.lineBreakMode = .byTruncatingTail
    }
}

/// A shelf's title; it leads to all of it where there is more.
private final class HeadView: UICollectionReusableView {
    private let title = label("", 22, .bold, lines: 0), chevron = symbol("chevron.right", 14, .secondaryLabel, .bold)
    private let allLabel = label(String(localized: "显示全部"), 14, .semibold, .secondaryLabel)
    private var press: Press!, above: NSLayoutConstraint!, below: NSLayoutConstraint!
    override init(frame: CGRect) {
        super.init(frame: frame)
        press = Press(stack(.horizontal, 6, [title, chevron, UIView(), allLabel], align: .center))
        press.depth = 0.98
        press.translatesAutoresizingMaskIntoConstraints = false
        addSubview(press)
        above = press.topAnchor.constraint(equalTo: topAnchor)
        below = press.bottomAnchor.constraint(equalTo: bottomAnchor)
        below.priority = .init(999)
        NSLayoutConstraint.activate([above, below, press.leadingAnchor.constraint(equalTo: leadingAnchor), press.trailingAnchor.constraint(equalTo: trailingAnchor)])
    }
    required init?(coder: NSCoder) { fatalError() }
    func show(_ text: String, wide: Bool, disc: Bool, all: Bool, tap: (() -> Void)?) {
        allLabel.isHidden = !all
        title.text = text
        title.font = UIFontMetrics.default.scaledFont(for: .systemFont(ofSize: disc ? 15 : 22, weight: disc ? .semibold : .bold))
        title.textColor = disc ? deepDim : .label
        chevron.isHidden = tap == nil
        press.tap = tap
        press.isUserInteractionEnabled = tap != nil
        press.isAccessibilityElement = true
        press.accessibilityLabel = all ? text + " " + (allLabel.text ?? "") : text
        press.accessibilityTraits = tap == nil ? .header : .button
        above.constant = disc ? 6 : wide ? 12 : 4
        below.constant = disc ? -4 : wide ? -14 : -12
    }
}

/// Four little bars, moving while the music does.
private final class Bars: UIView {
    private let bars = (0..<4).map { _ in CALayer() }
    init() {
        super.init(frame: .zero)
        NotificationCenter.default.addObserver(self, selector: #selector(update), name: .accentChanged, object: nil)
        fix(self, 18, 14)
        for (i, bar) in bars.enumerated() {
            bar.anchorPoint = CGPoint(x: 0.5, y: 1)
            bar.frame = CGRect(x: CGFloat(i) * 5, y: 0, width: 3, height: 14)
            bar.cornerRadius = 1
            layer.addSublayer(bar)
        }
    }
    required init?(coder: NSCoder) { fatalError() }
    // A layer drops its animations when its view leaves the window.
    override func didMoveToWindow() { super.didMoveToWindow(); update() }
    @objc func update() {
        let moving = Vinyl.shared.isPlaying && !isHidden && !UIAccessibility.isReduceMotionEnabled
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

// MARK: - Loading, empty, failed

final class Waiting: UIView {
    init() {
        super.init(frame: .zero)
        let spin = UIActivityIndicatorView(style: .medium)
        spin.startAnimating()
        spin.translatesAutoresizingMaskIntoConstraints = false
        addSubview(spin)
        fix(self, nil, 160)
        spin.centerXAnchor.constraint(equalTo: centerXAnchor).isActive = true
        spin.centerYAnchor.constraint(equalTo: centerYAnchor).isActive = true
        accessibilityLabel = String(localized: "正在加载")
    }
    required init?(coder: NSCoder) { fatalError() }
}

/// A line where a page's things would be, with what to do about it.
final class Notice: UIView {
    init(_ text: String, _ action: String? = nil, _ act: (() -> Void)? = nil) {
        super.init(frame: .zero)
        let words = label(text, 15, .regular, .secondaryLabel, lines: 0)
        words.textAlignment = .center
        var views: [UIView] = [words]
        if let action {
            var c = UIButton.Configuration.filled()
            c.cornerStyle = .capsule
            c.baseBackgroundColor = accent
            c.baseForegroundColor = onAccent
            c.contentInsets = .init(top: 9, leading: 26, bottom: 9, trailing: 26)
            let b = button(c, action)
            b.addAction(UIAction { _ in act?() }, for: .touchUpInside)
            views.append(b)
        }
        let column = stack(.vertical, 16, views, align: .center)
        column.translatesAutoresizingMaskIntoConstraints = false
        addSubview(column)
        NSLayoutConstraint.activate([
            column.topAnchor.constraint(equalTo: topAnchor, constant: 56), column.bottomAnchor.constraint(equalTo: bottomAnchor, constant: -40),
            column.centerXAnchor.constraint(equalTo: centerXAnchor), column.widthAnchor.constraint(lessThanOrEqualTo: widthAnchor),
        ])
    }
    required init?(coder: NSCoder) { fatalError() }
}
