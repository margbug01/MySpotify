// The app's one Go side, for as long as the process lives: what the screens and the lock screen show,
// read and changed on the main thread. Calls to Go wait on the network, or on its player, off it.
import Mobile
import Network
import UIKit

extension Notification.Name {
    /// The song, whether it plays, where it is, or one of its switches changed.
    static let playback = Notification.Name("playback")
    /// The queue changed, or where in it the song is.
    static let queue = Notification.Name("queue")
    static let lyrics = Notification.Name("lyrics")
    /// Somebody signed in or out.
    static let account = Notification.Name("account")
    /// The library, or the songs liked, changed.
    static let library = Notification.Name("library")
}

/// Why a page did not come, in words for the listener.
struct Failure: LocalizedError {
    let errorDescription: String?
    init(_ error: Error) {
        let raw = error.localizedDescription, said = raw.lowercased()
        func has(_ words: String...) -> Bool { words.contains { said.contains($0) } }
        errorDescription = if error is DecodingError { String(localized: "Spotify 返回的内容看不懂，稍后再试") }
            else if has("signed out") { String(localized: "登录后才能使用") }
            else if has("429", "too many") { String(localized: "Spotify 暂时限流，稍后再试") }
            else if has("404", "not found") { String(localized: "找不到这个内容") }
            else if has("proxy") { String(localized: "代理连不上，检查一下设置") }
            else if has("timeout", "deadline", "no such host", "dial", "connection", "network", "unreachable", "eof", "tls") { String(localized: "连不上 Spotify，检查网络或代理") }
            else if has(" 50", "server") { String(localized: "Spotify 服务异常，稍后再试") }
            else { String(localized: "暂时加载不出来，稍后再试") }
        log("request failed: \((error as NSError).code)")
    }
}

func log(_ line: String) { MobileLog("app: " + line) }

/// Runs a call to Go that waits on the network off the main thread.
func io<T>(_ call: @escaping (NSErrorPointer) -> T) async throws -> T {
    try await withCheckedThrowingContinuation { done in
        DispatchQueue.global(qos: .userInitiated).async {
            var error: NSError?
            let value = call(&error)
            if let error { done.resume(throwing: Failure(error)) } else { done.resume(returning: value) }
        }
    }
}

/// As io, for a call that answers with JSON.
func ask<T: Decodable>(_ call: @escaping (NSErrorPointer) -> String) async throws -> T {
    let json = try await io(call)
    do { return try decode(json) } catch { throw Failure(error) }
}

@MainActor final class Vinyl {
    static let shared = Vinyl()

    private(set) var playback = Playback()
    private(set) var queue = Queue()
    private(set) var lyrics = SongLyrics()
    private(set) var profile: Profile?
    /// Until it is known who is signed in.
    private(set) var restoring = true
    private(set) var liked: Set<String> = []
    private(set) var library: LibraryLists?
    /// When the playback was read, for where the song is by now.
    private var readAt = CACurrentMediaTime()
    private var lyricsOf = ""
    /// Quick calls to Go's player, one at a time, in the order asked for.
    private let player = DispatchQueue(label: "dev.margbug.vinyl.player", qos: .userInitiated)
    private let host = GoHost()
    private let paths = NWPathMonitor()
    private var network = ""
    private var likedAt = 0.0
    /// Pages loaded, so that going back to one shows it at once.
    private var pages: [String: Any] = [:]
    /// Made-up state for looking at screens (Mock.swift): what Go says is passed over.
    var mocked = false

    var track: Track? { playback.track }
    var isPlaying: Bool { playback.playing }
    /// Where the song is now, in seconds.
    var position: Double {
        let p = playback
        var at = Double(p.positionMs) / 1000
        if p.playing, !p.loading { at += (CACurrentMediaTime() - readAt) * (p.track?.episode == true && p.rate > 0 ? p.rate : 1) }
        return min(at, duration > 0 ? duration : at)
    }
    var duration: Double { Double(playback.durationMs > 0 ? playback.durationMs : playback.track?.duration ?? 0) / 1000 }

    // MARK: Starting

    func start() {
        let files = FileManager.default
        let home = files.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("Vinyl")
        try? files.createDirectory(at: home, withIntermediateDirectories: true)
        excludeListeningFromBackup(home)
        logReady = MobileLogTo(Vinyl.logFile.path, nil)
        host.changed = { [weak self] in self?.took($0) }
        MobileSetLanguage(appLocale.identifier)
        MobileStart(home.path, files.urls(for: .cachesDirectory, in: .userDomainMask)[0].path, host)
        let device = UIDevice.current
        MobileConfigureConnect("MySpotify · \(device.model)", device.userInterfaceIdiom == .pad, 0)
        let chosen = Settings.shared
        MobileSetHighQuality(chosen.highQuality)
        MobileSetCDNDirect(chosen.cdnDirect)
        tell { MobileSetCache(chosen.cacheMB); MobileSetRate(chosen.rate) }
        Settings.shared.applyProxy()
        // Another network has another proxy. iOS also reports the path as it was, on starting and on coming
        // back: reconnecting then had Spotify forget this phone plays.
        paths.pathUpdateHandler = { path in
            let now = "\(path.status) \(path.availableInterfaces.map(\.name)) \(path.gateways)"
            DispatchQueue.main.async {
                Settings.shared.applyProxy()
                let before = Vinyl.shared.network
                Vinyl.shared.network = now
                if !before.isEmpty, before != now { Vinyl.shared.tell { MobileNetworkChanged() } }
            }
        }
        paths.start(queue: .global())
        Task { if !mocked { await restore() } }
    }

    private(set) var logReady = false
    static let logFile = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("Vinyl/vinyl.log")

    private func restore() async {
        // The network failing on the first start, with nobody kept from before, is tried again before it
        // counts as signed out.
        for wait in [3.0, 8, 0] {
            do {
                let json = try await io(MobileRestore)
                guard !mocked else { return }
                profile = json.isEmpty ? nil : try decode(json)
                break
            } catch {
                try? await Task.sleep(nanoseconds: UInt64(wait * 1e9))
            }
        }
        guard !mocked else { return }
        restoring = false
        if profile != nil { tell { MobileRestoreSession() } }
        entered()
    }

    private func entered() {
        pages = [:]
        library = nil
        NotificationCenter.default.post(name: .account, object: nil)
        guard profile != nil else { return }
        Task { await loadLiked(); _ = try? await loadLibrary() }
    }

    func signIn(cookies: String) async throws {
        profile = try await ask { MobileSignIn(cookies, $0) }
        log("signed in")
        restoring = false
        entered()
    }

    func signOut() {
        profile = nil
        liked = []
        tell { MobileSignOut() }
        entered()
    }

    /// The app is back: what other devices did meanwhile, and the player's server after a suspension.
    func resumed() {
        Settings.shared.applyProxy()
        tell { MobileWakeConnect(); MobileWake() }
        if profile != nil, CACurrentMediaTime() - likedAt > 60 { Task { await loadLiked() } }
    }

    func saveSession() { player.async { MobileSaveSession() } }

    // MARK: Pages

    /// What fetch returns, once for key while the app runs.
    func page<T>(_ key: String, _ fetch: () async throws -> T) async throws -> T {
        if let kept = pages[key] as? T { return kept }
        let who = profile?.userId
        let got = try await fetch()
        if who == profile?.userId { pages[key] = got }
        return got
    }
    func kept<T>(_ key: String) -> T? { pages[key] as? T }
    func drop(_ key: String) { pages[key] = nil }

    // MARK: Library

    func loadLibrary(again: Bool = false) async throws -> LibraryLists {
        if let library, !again { return library }
        let got: LibraryLists = try await ask(MobileLibrary)
        library = got
        NotificationCenter.default.post(name: .library, object: nil)
        return got
    }

    private func loadLiked() async {
        guard let ids: [String] = try? await ask(MobileLikedIDs), !mocked else { return }
        likedAt = CACurrentMediaTime()
        guard Set(ids) != liked else { return }
        liked = Set(ids)
        NotificationCenter.default.post(name: .library, object: nil)
    }

    func isLiked(_ t: Track) -> Bool { liked.contains(t.likeID) }

    /// Hearts t, or not, at once on the screen: Spotify's answer puts it back if it failed.
    func like(_ t: Track, _ on: Bool) {
        func mark(_ on: Bool) {
            if on { liked.insert(t.likeID) } else { liked.remove(t.likeID) }
            NotificationCenter.default.post(name: .library, object: nil)
        }
        mark(on)
        Task {
            do {
                _ = try await io { MobileLike(t.likeID, on, $0) }
                drop("list:" + likedURI)
            } catch {
                mark(!on)
                toast(on ? String(localized: "没能喜欢这首歌") : String(localized: "没能取消喜欢"))
            }
        }
    }

    func isSaved(_ uri: String) -> Bool {
        guard let library else { return false }
        return library.saved.contains { $0.uri == uri } || library.artists.contains { $0.uri == uri }
    }

    func isMine(_ p: Playlist) -> Bool {
        guard let me = profile?.userId, kind(of: p.uri) == "playlist" else { return false }
        return p.owner == me
    }

    /// The listener's own playlists, which songs can be added to.
    var ownLists: [Playlist] {
        (library?.made ?? []).filter { kind(of: $0.uri) == "playlist" && ($0.owner.isEmpty || $0.owner == profile?.userId) }
    }

    /// Changes the library shown as Spotify just was asked to: its own list lags behind a moment.
    private func shelve(_ change: (inout LibraryLists) -> Void) {
        guard var lists = library else { return }
        change(&lists)
        library = lists
        NotificationCenter.default.post(name: .library, object: nil)
    }

    /// Keeps an album, playlist or podcast, or follows an artist; or not.
    func save(_ item: Item, _ on: Bool) async throws {
        _ = try await io { MobileSave(item.uri, on, $0) }
        shelve { lists in
            lists.saved.removeAll { $0.uri == item.uri }
            lists.artists.removeAll { $0.uri == item.uri }
            guard on else { return }
            if item.isArtist {
                lists.artists.insert(ArtistCard(uri: item.uri, name: item.name, avatar: item.cover), at: 0)
            } else {
                lists.saved.insert(Playlist(uri: item.uri, name: item.name, cover: item.cover, note: item.note), at: 0)
            }
        }
    }

    func createPlaylist(_ name: String) async throws -> Playlist {
        var made: Playlist = try await ask { MobileCreatePlaylist(name, $0) }
        if made.owner.isEmpty { made.owner = profile?.userId ?? "" }
        shelve { lists in lists.made.insert(made, at: lists.made.first?.uri == likedURI ? 1 : 0) }
        return made
    }

    func rename(_ uri: String, _ name: String) async throws {
        _ = try await io { MobileRenamePlaylist(uri, name, $0) }
        drop("list:" + uri)
        shelve { lists in for i in lists.made.indices where lists.made[i].uri == uri { lists.made[i].name = name } }
    }

    func delete(_ uri: String) async throws {
        _ = try await io { MobileDeletePlaylist(uri, $0) }
        shelve { lists in lists.made.removeAll { $0.uri == uri }; lists.saved.removeAll { $0.uri == uri } }
    }

    func add(_ t: Track, to list: Playlist) async throws {
        _ = try await io { MobileAddToPlaylist(list.uri, t.id, $0) }
        drop("list:" + list.uri)
    }

    func playlistChanged(_ list: Playlist, refresh: Bool = false) {
        guard isMine(list) else { return }
        if context == list.uri { context = "" }
        if refresh { drop("list:" + list.uri) } else { pages["list:" + list.uri] = list }
        NotificationCenter.default.post(name: .library, object: list.uri)
    }

    func remove(_ t: Track, from uri: String) async throws {
        if !mocked { _ = try await io { MobileRemoveFromPlaylist(uri, t.uid, $0) } }
        drop("list:" + uri)
    }

    // MARK: Playing

    /// Has Go's player do something, then reads what came of it.
    func tell(_ what: @escaping () -> Void) {
        guard !mocked else { return }
        player.async {
            what()
            let state = MobileState()
            DispatchQueue.main.async { self.took(state) }
        }
    }

    /// Spotify plays nothing signed out: the listener signs in first.
    func signedIn(_ then: () -> Void) {
        #if DEBUG
        if Mock.guest { return then() }
        #endif
        if mocked || profile != nil { then() } else if !restoring { SignIn.show() }
    }

    /// The page the queue was played from, "" for none.
    private(set) var context: String {
        get { UserDefaults.standard.string(forKey: "context") ?? "" }
        set { UserDefaults.standard.set(newValue, forKey: "context") }
    }

    /// Plays tracks, those of the page context, from start.
    func play(_ tracks: [Track], at start: Int, from context: String = "") {
        signedIn {
            self.context = context
            Audio.shared.willPlay()
            let list = encode(tracks)
            tell {
                MobileWake()
                MobilePlay(list, start, nil)
            }
        }
    }

    func setPlaying(_ on: Bool) { if on { Audio.shared.willPlay() }; tell { MobileWake(); MobileSetPlaying(on) } }
    func togglePlay() { setPlaying(!isPlaying) }
    func next() { Audio.shared.willPlay(); tell { MobileWake(); MobileNext() } }
    /// The start of this song, then the one before.
    func prev() { tell { MobileWake(); MobilePrev() } }
    /// The song before, wherever this one is, as flinging the cover back asks for.
    func prevTrack() { Audio.shared.willPlay(); tell { MobileWake(); MobilePrevTrack() } }
    func seek(_ seconds: Double) {
        playback.positionMs = Int(seconds * 1000)
        readAt = CACurrentMediaTime()
        tell { MobileSeek(Int64(seconds * 1000)) }
    }
    func toggleShuffle() { tell { MobileToggleShuffle() } }
    func cycleRepeat() { tell { MobileCycleRepeat() } }
    func jump(to k: Int) { Audio.shared.willPlay(); tell { MobileWake(); MobileJumpTo(k) } }
    func move(_ from: Int, before to: Int) { tell { MobileMoveInQueue(from, to) } }
    func playNext(_ t: Track) { tell { MobilePlayNext(encode(t), nil) } }
    func addToQueue(_ t: Track) { tell { MobileAddToQueue(encode(t), nil) } }
    func setRate(_ r: Double) { Settings.shared.rate = r; tell { MobileSetRate(r) } }
    func endRadio() { tell { MobileEndRadio() } }

    func startRadio(_ uri: String, _ name: String) {
        toast(String(localized: "电台准备中…"))
        Task {
            do {
                _ = try await io { MobileStartRadio(uri, name, $0) }
                context = ""
                Audio.shared.willPlay()
                refresh()
            } catch { toast(String(localized: "电台没能开始，稍后再试")) }
        }
    }

    /// Reads where playback is, which moves on without Go saying, as the lyrics coming in do.
    func refresh() { tell {} }

    func readDevices(_ receive: @escaping @MainActor (String) -> Void) {
        player.async {
            let json = MobileDevices()
            DispatchQueue.main.async { receive(json) }
        }
    }

    private func took(_ state: String) {
        guard !mocked, let p: Playback = try? decode(state) else { return }
        show(p)
    }

    func show(_ p: Playback) {
        let before = playback
        if p.videoFailed && !before.videoFailed { toast(String(localized: "MV 暂时无法播放")) }
        playback = p
        readAt = CACurrentMediaTime()
        if p.track?.id != before.track?.id || p.playing != before.playing || p.loading != before.loading || p.error != before.error {
            log("playback: track=\(p.track != nil) playing=\(p.playing) loading=\(p.loading) at=\(p.positionMs / 1000)s background=\(UIApplication.shared.applicationState == .background) failed=\(!p.error.isEmpty)")
        }
        NotificationCenter.default.post(name: .playback, object: nil)
        Audio.shared.follow(p)
        guard !mocked else { return }
        if p.queueKey != before.queueKey || p.at != before.at {
            player.async {
                guard let q: Queue = try? decode(MobileQueue()) else { return }
                DispatchQueue.main.async { self.show(q) }
            }
        }
        let key = "\(p.track?.id ?? ""):\(p.lyrics)"
        if key != lyricsOf {
            lyricsOf = key
            show(SongLyrics())
            guard p.lyrics else { return }
            player.async {
                guard let l: SongLyrics = try? decode(MobileLyrics()) else { return }
                DispatchQueue.main.async { if self.lyricsOf == key { self.show(l) } }
            }
        }
    }

    func show(_ q: Queue) {
        queue = q
        NotificationCenter.default.post(name: .queue, object: nil)
    }

    func show(_ l: SongLyrics) {
        lyrics = l
        NotificationCenter.default.post(name: .lyrics, object: nil)
    }

    #if DEBUG
    func mock(_ key: String, _ page: Any) { pages[key] = page }
    func mock(profile: Profile, library: LibraryLists, liked: Set<String>) {
        for list in library.made { mock("list:" + list.uri, list) }
        mocked = true
        restoring = false
        self.profile = profile
        self.library = library
        self.liked = liked
        NotificationCenter.default.post(name: .account, object: nil)
    }
    #endif
}

/// Go's calls come on its own threads.
private final class GoHost: NSObject, MobileHostProtocol {
    var changed: (@MainActor (String) -> Void)?
    func changed(_ state: String?) {
        guard let state else { return }
        DispatchQueue.main.async { self.changed?(state) }
    }
    // Android's: AVPlayer needs no page.
    func loadPage(_ url: String?) {}
    func loadVideo(_ url: String?) {
        DispatchQueue.main.async { Root.current?.player.video.load(url ?? "") }
    }
    func setDeviceVolume(_ fraction: Double) {}
}
