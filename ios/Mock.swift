#if DEBUG
// For looking at screens in the simulator, where nobody is signed in: launch with `-screen <name>`,
// `-dark 1`, `-scroll 400` (points down the page), `-pull 90` (held pulled down), `-height 700` (a lower window, as a pad's held sideways), `-legacy 1` (the bar before iOS 26), and `-mock 1` for a made-up listener with
// a real album playing, `-album <uri>` another one, `-paused 1` stopped, `-remote 1` on another device. Not in release builds.
import Mobile
import UIKit

@MainActor enum Mock {
    private static let args = UserDefaults.standard
    private static let album = args.string(forKey: "album") ?? "spotify:album:4LH4d3cOWNNsVw41Gqt2kv"
    /// A concert on three discs, each song named after it; and who sang it, with a wide picture.
    private static let concert = "spotify:album:6SD5Eb6eI6qeIyVYlIlQV9", singer = "spotify:artist:2MVfNjocvNrE03cQuxpsWK"
    private static let words = [("路灯把影子拉得很长", "The streetlight stretches our shadows"), ("我们走过安静的街", "We walk down a quiet street"), ("风从山的那边吹来", "The wind comes over the mountain"), ("带着一点旧时光", "Carrying a little of the old days"), ("你说不必再回头", "You said there is no need to look back"), ("我就把话收进口袋", "So I put my words away"), ("车窗上起了薄薄的雾", "A thin mist forms on the window"), ("远处的灯一盏盏熄灭", "Far lamps go out one by one"), ("天亮之前还有一段路", "There is still some road before dawn"), ("我们慢慢走", "We take it slowly")]

    /// `-guest 1`: plays without anybody signed in, as podcasts hosted elsewhere do, to try the player itself.
    static var guest: Bool { args.bool(forKey: "guest") }

    static func start() {
        guard args.bool(forKey: "mock") else { return }
        let vinyl = Vinyl.shared
        if let screen = args.string(forKey: "screen"), ["lists", "searches", "releases"].contains(screen) {
            let names = ["晚风", "Daylight", "Paper Moon", "夏日列车", "Waves", "山海", "Midnight Blue", "回声"]
            let songs = (0..<3000).map { i in
                Track(id: "mock-\(i)", name: names[i % names.count] + " \(i + 1)", artists: [Artist(name: "June")],
                      album: AlbumRef(name: "Echo"), duration: 145000 + i % 17 * 8000, uid: "u\(i)")
            }
            let mine = Playlist(uri: "spotify:playlist:mine", name: "通勤路上", trackCount: songs.count, owner: "alex", tracks: songs)
            let albums = (0..<32).map { i in
                Playlist(uri: "spotify:album:mock-\(i)", name: names[i % names.count] + " \(i + 1)", note: String(2026 - i / 2))
            }
            SearchHistory.sample = ["June", "晚风", "Paper Moon", "Echo Club", "夏日列车"]
            vinyl.mock("home:", HomeFeed())
            vinyl.mock("categories", [Category]())
            vinyl.mock("releases:" + singer + ":albums", Releases(items: albums))
            vinyl.mock(profile: Profile(userId: "alex", nickname: "Alex"), library: LibraryLists(made: [mine]), liked: [])
            vinyl.show(Playback(track: songs[12], durationMs: songs[12].duration))
            return
        }
        vinyl.mock(profile: Profile(userId: "alex", nickname: "Alex"), library: LibraryLists(), liked: [])
        let screen = args.string(forKey: "screen") ?? ""
        if ["video", "videoepisode", "videoqueue"].contains(screen) {
            let episode = screen == "videoepisode"
            let album = AlbumRef(id: "spotify:album:night", name: "City Lights", picUrl: likedURI)
            let song = Track(id: "night", name: "Midnight Walk", artists: [Artist(id: "alex", name: "Alex Rivera"), Artist(id: "mia", name: "Mia Chen")], album: album, duration: 40000, episode: episode, video: true)
            let page = args.string(forKey: "videoURL") ?? ""
            vinyl.show(Playback(track: song, playing: true, durationMs: song.duration, lyrics: true, hasVideo: true, videoOn: !page.isEmpty, showsVideo: !page.isEmpty, videoLeadMs: page.isEmpty ? 0 : 1000))
            vinyl.show(SongLyrics(synced: true, lines: words.enumerated().map { LyricLine(at: $0 * 4000, text: $1.0) }))
            vinyl.show(Queue(tracks: [song, Track(id: "dawn", name: "Dawn", album: album, video: true), Track(id: "sun", name: "Sunrise", album: album)]))
            return
        }
        if ["track", "credits", "profile", "songmenu", "songmore", "trackmenu", "sleep", "timer", "accent", "update", "badge", "link", "paste", "singleepisode"].contains(screen) {
            let artist = Artist(id: "alex", name: "Alex Rivera")
            let album = AlbumRef(id: "spotify:album:night", name: "City Lights", picUrl: likedURI)
            let song = Track(id: "night", name: "Midnight Walk", artists: [artist, Artist(id: "mia", name: "Mia Chen")], album: album, duration: 245000)
            let similar = Track(id: "dawn", name: "Dawn", artists: [artist], album: album, duration: 193000)
            let list = Playlist(uri: "spotify:playlist:city", name: "City Walks", cover: likedGreen, creator: Creator(nickname: "Alex"), owner: "alex", tracks: [song, similar])
            vinyl.mock("list:" + list.uri, list)
            vinyl.mock("track:night", SongDetail(track: song, plays: 12345678, year: 2025, artist: ArtistCard(uri: artist.uri, name: artist.name), popular: [Playlist(uri: album.id, name: album.name, cover: album.picUrl)], recommended: [similar]))
            vinyl.mock("words:night", words.prefix(4).map { $0.0 }.joined(separator: "\n"))
            vinyl.mock("profile:alex", UserDetail(name: "Alex", image: "", color: 0x4966BF, followers: 2563, following: 31, playlists: [list]))
            let author = Credits.Person(name: artist.name, artist: artist.uri, roles: ["Composer", "Lyrics"])
            let producer = Credits.Person(name: "Mia Chen", artist: "", roles: ["Producer"])
            vinyl.mock("credits:night", Credits(groups: [.init(name: "Writing", people: [author]), .init(name: "Production", people: [producer])], sources: ["City Lights Records"]))
            vinyl.mock("home:", HomeFeed(shortcuts: [HomeItem(list: list)]))
            vinyl.mock("categories", [Category]())
            let episode = Track(id: "night", name: "Midnight Walk", album: AlbumRef(id: "spotify:show:city", name: "City Lights", picUrl: likedURI), duration: 1845000, episode: true)
            vinyl.mock("episode:night", episode)
            vinyl.mock("list:spotify:show:city", Playlist(uri: episode.album.id, name: episode.album.name, cover: likedURI, tracks: [episode]))
            if let detail: SongDetail = vinyl.kept("track:night") {
                vinyl.mock("track:0000000000000000000001", detail)
                vinyl.mock("words:0000000000000000000001", "")
            }
            if ["update", "badge"].contains(screen) { Updates.shared.sample() }
            var state = Playback(track: song, durationMs: song.duration)
            if ["sleep", "timer"].contains(screen) {
                state.sleepSeconds = 863
                state.remote = args.bool(forKey: "remote")
                if state.remote { state.device = "Living Room" }
            }
            vinyl.show(state)
            return
        }
        Task {
            guard let p: Playlist = try? await ask({ MobileDetail(album, $0) }), let charts: [Playlist] = try? await ask(MobileCharts) else { return }
            guard !p.tracks.isEmpty else { return }
            let at = min(3, p.tracks.count - 1)
            let mine = Playlist(uri: "spotify:playlist:mine", name: "通勤路上", cover: charts.first?.cover ?? "", owner: "alex", tracks: p.tracks.map { var t = $0; t.uid = "u" + t.id; return t })
            let saved = [Playlist(uri: p.uri, name: p.name, cover: p.cover, artists: p.artists)] + charts
            let artists = p.artists.map { ArtistCard(uri: $0.uri, name: $0.name) }
            // A listener's home: their mix, first among the sixteen shortcuts too, and the greeting of hours ago.
            if let home: HomeFeed = try? await ask({ MobileHomeFacet("", $0) }), let by: ArtistPage = try? await ask({ MobileArtist(singer, $0) }), !by.popular.isEmpty {
                let mix = Playlist(uri: "spotify:playlist:daily", name: "每日推荐 1", cover: by.popular[0].cover, about: "张敬轩、陈奕迅、容祖儿、谢安琪、林奕匡和更多", owner: "spotify", tracks: p.tracks)
                let shortcuts = ([mix, Playlist(uri: likedURI, name: likedName)] + by.popular + charts).prefix(16)
                vinyl.mock("list:" + mix.uri, mix)
                vinyl.mock("home:", HomeFeed(greeting: "下午好", daily: mix.uri, shortcuts: shortcuts.map { HomeItem(list: $0) }, sections: home.sections))
            }
            vinyl.mock(profile: Profile(userId: "alex", nickname: "Alex"), library: LibraryLists(made: [mine], saved: saved, artists: artists), liked: [p.tracks[at].id])
            var now = Playback(track: p.tracks[at], playing: !args.bool(forKey: "paused"), positionMs: 21_000, durationMs: p.tracks[at].duration, shuffle: true, rate: 1, at: at, queueKey: "mock", lyrics: true)
            if args.bool(forKey: "remote") { now.remote = true; now.device = "Living Room" }
            if args.string(forKey: "screen") == "episode" { now.track?.episode = true; now.rate = 1.5 }
            vinyl.show(now)
            vinyl.show(Queue(at: at, tracks: p.tracks))
            vinyl.show(SongLyrics(synced: true, lines: words.enumerated().map { LyricLine(at: 12_000 + $0 * 4000, end: 15_500 + $0 * 4000, text: $1.0, translation: $1.1) }))
        }
    }

    private static var resized = false
    static func open(_ root: Root) {
        root.view.window?.overrideUserInterfaceStyle = args.object(forKey: "dark") == nil ? .unspecified : args.bool(forKey: "dark") ? .dark : .light
        let height = CGFloat(args.double(forKey: "height"))
        if height > 0 { root.view.window?.frame.size.height = height }
        let screen = args.string(forKey: "screen") ?? "home"
        // `-width 400`: the window narrows to that after ten seconds, and is whole again after twenty.
        let width = CGFloat(args.double(forKey: "width"))
        if width > 0, !resized, let window = root.view.window {
            resized = true
            let whole = window.frame
            after(10) { window.frame.size.width = width }
            after(20) { window.frame = whole }
        }
        // Once the window has its width, and what is made up is there.
        after(args.bool(forKey: "mock") && Vinyl.shared.track == nil ? 0.5 : 1) {
            if args.bool(forKey: "mock"), Vinyl.shared.track == nil { return open(root) }
            @MainActor func go(_ route: Route) { root.open(route) }
            let pull = args.double(forKey: "pull"), scroll = pull > 0 ? -pull : args.double(forKey: "scroll")
            if scroll != 0 {
                // Once the page is there: before, it is too short to scroll.
                @MainActor func go(_ tries: Int) {
                    guard let page = root.showing, page.loaded, page.route != .home || screen == "home" else { return tries > 0 ? after(1) { go(tries - 1) } : () }
                    after(1.5) {
                        let to = CGPoint(x: 0, y: scroll - page.list.adjustedContentInset.top)
                        guard scroll < 0 else { return page.list.setContentOffset(to, animated: true) }
                        // Let go it would spring back.
                        Timer.scheduledTimer(withTimeInterval: 1 / 60, repeats: true) { _ in MainActor.assumeIsolated { page.list.contentOffset = to } }
                    }
                }
                go(20)
            }
            if let key = args.string(forKey: "selectAccent") {
                after(0.6) { AccentOption.all.first { $0.key == key }?.select() }
            }
            switch screen {
            case "library": root.wide ? go(.shelf(.albums)) : root.tabs.select(1)
            case "search", "results", "searches", "link", "paste":
                if root.wide { go(.search) } else { root.tabs.select(2) }
                if screen == "link" { after(0.7) { (root.showing as? SearchPage)?.type("spotify:track:0000000000000000000001") } }
                if screen == "paste" || screen == "searches" { after(0.7) { (root.showing as? SearchPage)?.focusSearch() } }
                if screen == "results" {
                    after(1.5) {
                        (root.showing as? SearchPage)?.type("Daft Punk")
                    }
                }
            case "singleepisode": go(.episode("night"))
            case "accent": SettingsPage.show(accentPage: true)
            case "update":
                SettingsPage.show()
                after(0.7) {
                    guard let nav = UIViewController.top as? UINavigationController, let settings = nav.topViewController as? SettingsPage else { return }
                    settings.tableView.scrollToRow(at: IndexPath(row: 0, section: settings.tableView.numberOfSections - 1), at: .top, animated: false)
                }
            case "sleep", "timer":
                root.player.show(animated: false)
                if screen == "sleep" { after(0.5) { root.player.showSleepOptions() } }
            case "album": go(.item(Item(uri: album, name: "", cover: "")))
            case "mine", "lists": go(.item(Item(uri: "spotify:playlist:mine", name: "通勤路上", cover: "")))
            case "daily": go(.item(Item(uri: "spotify:playlist:daily", name: "每日推荐 1", cover: "")))
            case "releases": go(.releases(Item(uri: singer, name: "张敬轩", cover: ""), .albums))
            case "artist": go(.item(Item(uri: "spotify:artist:4tZwfgrHOc3mvqYlEYSvVi", name: "", cover: "")))
            case "live": go(.item(Item(uri: concert, name: "", cover: "")))
            case "singer": go(.item(Item(uri: singer, name: "", cover: "")))
            case "plain": go(.item(Item(uri: "spotify:artist:16J0pDSrYEctKiVYogq2aI", name: "", cover: "")))
            case "show": go(.item(Item(uri: "spotify:show:2MAi0BvDc6GTFvKFPXnkCL", name: "", cover: "")))
            case "play":
                Task {
                    guard let p = try? await Album.detail("spotify:show:2MAi0BvDc6GTFvKFPXnkCL") else { return }
                    Vinyl.shared.play(Array(p.tracks.prefix(4)), at: 0)
                    after(2) { root.player.show() }
                }
            case "charts": go(.charts)
            case "category": go(.category("spotify:page:0JQ5DAqbMKFEC4WFtoNRpw", "流行"))
            case "recent": go(.recent)
            case "settings": SettingsPage.show()
            case "signin": SignIn.show()
            case "drawer": root.desk.openDrawer()
            case "track": go(.song("night"))
            case "profile": go(.profile("alex"))
            case "credits": Vinyl.shared.track.map { CreditsSheet.show($0) }
            case "songmenu", "songmore": Vinyl.shared.track.map { TrackMenu.show($0, more: screen == "songmore") }
            case "trackmenu":
                go(.song("night"))
                after(0.6) { Vinyl.shared.track.map { TrackMenu.show($0, more: true) } }
            case "menu": Vinyl.shared.track.map { TrackMenu.show($0) }
            case "add": Vinyl.shared.track.map { AddToPlaylist.show($0) }
            case "video", "videoepisode", "videoqueue":
                guard args.bool(forKey: "mock") else { return }
                root.player.show(as: screen == "videoqueue" ? .queue : .cover)
                let video = root.player.video
                guard let page = args.string(forKey: "videoURL"), !page.isEmpty else { return }
                video.load(page)
                video.toggle.addAction(UIAction { [weak video] _ in
                    let vinyl = Vinyl.shared
                    var p = vinyl.playback
                    p.positionMs = Int(vinyl.lyricTime)
                    p.videoOn.toggle()
                    p.showsVideo = p.videoOn
                    p.videoLeadMs = p.videoOn ? 1000 : 0
                    p.positionMs = max(0, p.positionMs + p.videoLeadMs)
                    vinyl.show(p)
                    video?.load(p.videoOn ? page : "")
                }, for: .touchUpInside)
            case "playing", "episode": root.player.show()
            case "lyrics": root.player.show(as: .lyrics)
            case "queue": root.player.show(as: .queue)
            default: break
            }
        }
    }
}
#endif
