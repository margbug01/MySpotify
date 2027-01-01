import Mobile
import UIKit

struct SongDetail: Decodable {
    let track: Track, plays: Int, year: Int, artist: ArtistCard
    @Or var popular: [Playlist] = []
    @Or var recommended: [Track] = []
    enum CodingKeys: String, CodingKey {
        case track = "Track", plays = "Plays", year = "Year", artist = "Artist", popular = "Popular", recommended = "Recommended"
    }
}

struct UserDetail: Decodable {
    let name: String, image: String, color: Int, followers: Int, following: Int
    @Or var playlists: [Playlist] = []
    @Or var total = 0
    enum CodingKeys: String, CodingKey {
        case name = "Name", image = "Image", color = "Color", followers = "Followers", following = "Following", playlists = "Playlists", total = "Total"
    }
}

struct Credits: Decodable {
    struct Group: Codable, Hashable {
        let name: String, people: [Person]
        enum CodingKeys: String, CodingKey { case name = "Name", people = "People" }
    }
    struct Person: Codable, Hashable {
        let name: String, artist: String
        @Or var roles: [String] = []
        enum CodingKeys: String, CodingKey { case name = "Name", artist = "Artist", roles = "Roles" }
    }
    @Or var groups: [Group] = []
    @Or var sources: [String] = []
    enum CodingKeys: String, CodingKey { case groups = "Groups", sources = "Sources" }
}

final class CreditsSheet: UITableViewController {
    private var credits = Credits()

    static func show(_ track: Track) {
        let sheet = CreditsSheet(style: .insetGrouped)
        sheet.title = String(localized: "制作人员")
        sheet.navigationItem.prompt = track.name
        sheet.navigationItem.rightBarButtonItem = UIBarButtonItem(systemItem: .close, primaryAction: UIAction { [weak sheet] _ in sheet?.dismiss(animated: true) })
        let nav = UINavigationController(rootViewController: sheet)
        nav.sheetPresentationController?.prefersGrabberVisible = true
        UIViewController.top?.present(nav, animated: true)
        sheet.load(track.id)
    }

    private func load(_ id: String) {
        let spinner = UIActivityIndicatorView(style: .medium)
        spinner.startAnimating()
        tableView.backgroundView = spinner
        Task { [self] in
            do {
                credits = try await Vinyl.shared.page("credits:" + id) { try await ask { MobileTrackCredits(id, $0) } }
                tableView.backgroundView = credits.groups.isEmpty && credits.sources.isEmpty ? Notice(String(localized: "Spotify 没有这首歌的制作人员信息")) : nil
                tableView.reloadData()
            } catch {
                tableView.backgroundView = Notice(error.localizedDescription, String(localized: "重试")) { [weak self] in self?.load(id) }
            }
        }
    }

    override func numberOfSections(in tableView: UITableView) -> Int { credits.groups.count + (credits.sources.isEmpty ? 0 : 1) }
    override func tableView(_: UITableView, titleForHeaderInSection section: Int) -> String? {
        section == credits.groups.count ? String(localized: "来源") : credits.groups[section].name
    }
    override func tableView(_: UITableView, numberOfRowsInSection section: Int) -> Int {
        section == credits.groups.count ? credits.sources.count : credits.groups[section].people.count
    }
    override func tableView(_: UITableView, cellForRowAt at: IndexPath) -> UITableViewCell {
        let cell = UITableViewCell(style: .subtitle, reuseIdentifier: nil)
        var text = cell.defaultContentConfiguration()
        cell.selectionStyle = .none
        if at.section == credits.groups.count {
            text.text = credits.sources[at.row]
        } else {
            let person = credits.groups[at.section].people[at.row]
            text.text = person.name
            text.secondaryText = person.roles.joined(separator: nameComma)
            if person.artist.hasPrefix("spotify:artist:") {
                cell.accessoryType = .disclosureIndicator
                cell.selectionStyle = .default
            }
        }
        cell.contentConfiguration = text
        return cell
    }
    override func tableView(_: UITableView, didSelectRowAt at: IndexPath) {
        guard at.section < credits.groups.count else { return }
        let person = credits.groups[at.section].people[at.row]
        guard person.artist.hasPrefix("spotify:artist:") else { return }
        dismiss(animated: true) { Root.current?.open(.item(Item(uri: person.artist, name: person.name, cover: ""))) }
    }
}

final class ProfilePage: Feed {
    private let username: String
    init(_ username: String, _ wide: Bool) {
        self.username = username
        super.init(.profile(username), wide)
    }
    required init?(coder: NSCoder) { fatalError() }
    override func forget() { Vinyl.shared.drop("profile:" + username) }
    override func fetch() async throws -> [Block] {
        let id = username
        let user: UserDetail = try await Vinyl.shared.page("profile:" + id) { try await ask { MobileUserProfile(id, $0) } }
        let name = user.name.isEmpty ? id : user.name
        let face: UIView
        if user.image.isEmpty {
            let initial = label(String(name.prefix(1)).uppercased(), 52, .bold)
            initial.textAlignment = .center
            let color = UIColor(rgb: user.color)
            initial.backgroundColor = color
            initial.textColor = contrast(.white, color) > contrast(.black, color) ? .white : .black
            initial.layer.cornerRadius = 60
            initial.clipsToBounds = true
            fix(initial, 120, 120)
            face = initial
        } else {
            let photo = cover(user.image, 120)
            photo.round = true
            face = photo
        }
        let followers = user.followers.formatted(.number.locale(appLocale))
        let following = user.following.formatted(.number.locale(appLocale))
        let stats = String(localized: "\(followers) 位粉丝") + " · " + String(localized: "关注 \(following) 人")
        let head = stack(.vertical, 10, [face, label(name, 26, .bold, lines: 2), label(stats, 15, .medium, .secondaryLabel, lines: 0)], align: .center)
        guard !user.playlists.isEmpty else { return [.view(head), .view(Notice(String(localized: "没有公开歌单")))] }
        var blocks: [Block] = [.view(head), .grid(String(localized: "公开歌单"), user.playlists.map(Item.init))]
        if user.total > user.playlists.count {
            let rest = (user.total - user.playlists.count).formatted(.number.locale(appLocale))
            blocks.append(.view(label(String(localized: "还有 \(rest) 个歌单在 Spotify 上"), 14, .regular, .secondaryLabel, lines: 0)))
        }
        return blocks
    }
}

final class SongPage: Feed {
    private let id: String
    private let wash = Wash(Album.ground(.plain), [0, 0.45, 1])
    private let start = button(Album.solid)
    private let heart = Toggle("heart.fill", 21, off: "heart", dot: false, idle: .label)
    private var queue: [Track] = []

    init(_ id: String, _ wide: Bool) {
        self.id = id
        super.init(.song(id), wide)
        overrideUserInterfaceStyle = .dark
        navigationItem.largeTitleDisplayMode = .never
        fix(start, 156, 44)
        start.addAction(UIAction { [weak self] _ in
            guard let self, let song = self.queue.first else { return }
            let vinyl = Vinyl.shared
            if vinyl.track?.likeID == song.likeID { vinyl.togglePlay() }
            else { vinyl.play(self.queue, at: 0) }
        }, for: .touchUpInside)
    }
    required init?(coder: NSCoder) { fatalError() }
    override var over: UIUserInterfaceStyle { overrideUserInterfaceStyle }
    override func viewDidLoad() {
        super.viewDidLoad()
        wash.frame = view.bounds
        wash.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.insertSubview(wash, at: 0)
    }
    override func forget() {
        Vinyl.shared.drop("track:" + id)
        Vinyl.shared.drop("words:" + id)
    }
    override func playbackChanged() { super.playbackChanged(); sync() }
    override func libraryChanged(_ note: Notification) { sync() }
    private func sync() {
        guard let song = queue.first else { return }
        let vinyl = Vinyl.shared, liked = vinyl.isLiked(song)
        heart.set(liked)
        heart.accessibilityLabel = liked ? String(localized: "取消喜欢") : String(localized: "喜欢")
        let playing = vinyl.track?.likeID == song.likeID && vinyl.isPlaying
        start.configuration?.title = playing ? String(localized: "暂停") : String(localized: "播放")
        start.configuration?.image = UIImage(systemName: playing ? "pause.fill" : "play.fill")
    }

    override func fetch() async throws -> [Block] {
        let id = self.id, vinyl = Vinyl.shared
        let detail: SongDetail = try await vinyl.page("track:" + id) { try await ask { MobileTrackDetail(id, $0) } }
        let t = detail.track
        queue = [t] + detail.recommended
        Artwork.of(t.album.picUrl, points: 280) { [weak self] art in
            guard let self else { return }
            self.wash.colors = Album.ground(art)
            self.overrideUserInterfaceStyle = art.style
            self.dress()
        }
        let art = cover(t.album.picUrl, wide ? 232 : headCover(view.bounds.size), radius: 10)
        let name = label(t.name, 22, .bold, lines: 3)
        name.textAlignment = .center
        let artists = button(.plain(), t.by)
        artists.tintColor = .label
        artists.titleLabel?.numberOfLines = 0
        let links = t.artists.filter { !$0.id.isEmpty }
        if links.count > 1 {
            artists.menu = UIMenu(children: links.map { a in UIAction(title: a.name) { _ in Root.current?.open(.item(Item(a))) } })
            artists.showsMenuAsPrimaryAction = true
        } else if let a = links.first {
            artists.addAction(UIAction { _ in Root.current?.open(.item(Item(a))) }, for: .touchUpInside)
        }
        let album = button(.plain(), t.album.name)
        album.tintColor = deepDim
        album.addAction(UIAction { _ in if !t.album.id.isEmpty { Root.current?.open(.item(Item(t.album))) } }, for: .touchUpInside)
        var meta = detail.year > 0 ? [String(detail.year)] : []
        meta.append(clock(Double(t.duration) / 1000))
        if detail.plays > 0 {
            let count = detail.plays.formatted(.number.locale(appLocale))
            meta.append(String(localized: "\(count) 次播放"))
        }
        let stats = label(meta.joined(separator: " · "), 13, .medium, deepDim, lines: 0)
        let info = stack(.vertical, 1, [name, artists, album, stats], align: .center)
        let more = icon("ellipsis", 20, .label)
        more.accessibilityLabel = String(localized: "更多")
        more.addAction(UIAction { _ in TrackMenu.show(t) }, for: .touchUpInside)
        heart.tap = { vinyl.signedIn { vinyl.like(t, !vinyl.isLiked(t)) } }
        start.isEnabled = !t.unplayable
        sync()
        let controls = stack(.horizontal, 16, [heart, start, more], align: .center)
        let credits = button(.plain(), String(localized: "查看制作人员"), "person.2")
        credits.tintColor = .label
        credits.addAction(UIAction { _ in CreditsSheet.show(t) }, for: .touchUpInside)
        let actions = stack(.vertical, 10, [info, controls, credits], align: .center)
        let head = stack(wide ? .horizontal : .vertical, 18, [art, actions], align: .center)
        let words = stack(.vertical, 10, [])
        Task { [weak self, weak words] in
            let text = try? await vinyl.page("words:" + id) { try await io { _ in MobileTrackLyrics(id) } }
            guard let text, !text.isEmpty, let words else { return }
            words.addArrangedSubview(label(String(localized: "歌词"), 22, .bold))
            let body = label(text, 17, .medium, deepDim, lines: 5)
            words.addArrangedSubview(body)
            if text.split(separator: "\n").count > 5 {
                let expand = button(.plain(), String(localized: "显示更多"))
                expand.tintColor = .label
                expand.addAction(UIAction { [weak self, weak expand] _ in
                    body.numberOfLines = body.numberOfLines == 0 ? 5 : 0
                    expand?.configuration?.title = body.numberOfLines == 0 ? String(localized: "收起") : String(localized: "显示更多")
                    self?.list.collectionViewLayout.invalidateLayout()
                }, for: .touchUpInside)
                words.addArrangedSubview(expand)
            } else { body.numberOfLines = 0 }
            self?.list.collectionViewLayout.invalidateLayout()
        }
        let artist = detail.artist.name
        return [.view(head), .view(words), .songs(String(localized: "相似歌曲"), detail.recommended, SongStyle(deep: true)),
                .strip(String(localized: "\(artist) 的热门作品"), detail.popular.map(Item.init), nil)]
    }
}
