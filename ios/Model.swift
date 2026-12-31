// What the Go side (mobile/) hands over, as its JSON names it: package spotify's types, whose fields
// without tags keep Go's names. Lists Go left nil come as null, and what is empty may not come at all.
import Foundation

protocol Blank { static var blank: Self { get } }
extension String: Blank { static let blank = "" }
extension Int: Blank { static let blank = 0 }
extension Double: Blank { static let blank = 0.0 }
extension Bool: Blank { static let blank = false }
extension Array: Blank { static var blank: [Element] { [] } }

/// A field that is blank when Go's JSON has null for it, or nothing.
@propertyWrapper struct Or<T: Codable & Blank & Hashable>: Codable, Hashable {
    var wrappedValue: T
    init(wrappedValue: T) { self.wrappedValue = wrappedValue }
    init(from decoder: Decoder) throws { wrappedValue = try decoder.singleValueContainer().decode(T.self) }
    func encode(to encoder: Encoder) throws {
        var c = encoder.singleValueContainer()
        try c.encode(wrappedValue)
    }
}
extension KeyedDecodingContainer {
    func decode<T>(_ type: Or<T>.Type, forKey key: Key) throws -> Or<T> {
        Or(wrappedValue: try decodeIfPresent(T.self, forKey: key) ?? T.blank)
    }
}

func decode<T: Decodable>(_ json: String) throws -> T { try JSONDecoder().decode(T.self, from: Data(json.utf8)) }
func encode<T: Encodable>(_ value: T) -> String {
    (try? JSONEncoder().encode(value)).flatMap { String(data: $0, encoding: .utf8) } ?? ""
}

struct Artist: Codable, Hashable {
    @Or var id = ""
    @Or var name = ""
    var uri: String { id.hasPrefix("spotify:") ? id : "spotify:artist:" + id }
}

struct AlbumRef: Codable, Hashable {
    @Or var id = ""
    @Or var name = ""
    @Or var picUrl = ""
}

struct Track: Codable, Hashable {
    @Or var id = ""
    @Or var name = ""
    @Or var artists: [Artist] = []
    var album = AlbumRef()
    @Or var duration = 0
    @Or var unplayable = false
    @Or var uid = ""
    @Or var episode = false
    @Or var video = false
    @Or var linkedFrom = ""
    @Or var queued = false
    @Or var released = ""
    @Or var discNumber = 0

    var uri: String { (episode ? "spotify:episode:" : "spotify:track:") + id }
    /// Who a row says it is by: a podcast for an episode.
    var by: String { episode ? album.name : artists.map(\.name).joined(separator: nameComma) }
    var releaseDate: String {
        // Spotify gives a calendar day, so a time zone must not move it to yesterday.
        guard let day = try? Date(released, strategy: .iso8601.year().month().day()) else { return released }
        return day.formatted(Date.FormatStyle(date: .abbreviated, time: .omitted, locale: appLocale, timeZone: .gmt))
    }

    /// Hearts go by the ID asked for, where Spotify plays another of the song.
    var likeID: String { linkedFrom.isEmpty ? id : linkedFrom }
}

/// The username and the name of who made a playlist.
struct Creator: Codable, Hashable {
    @Or var nickname = ""
    enum CodingKeys: String, CodingKey { case nickname = "Nickname" }
}

let likedURI = "spotify:collection:tracks"
let likedName = String(localized: "我喜欢的音乐")
let appLocale = Locale(identifier: Bundle.main.preferredLocalizations.first ?? "zh-Hans")
/// Between artists' names, as credits are written, with no "and" before the last.
let nameComma = ["zh", "ja"].contains(appLocale.language.languageCode?.identifier) ? "、" : ", "

/// A playlist, an album, a podcast or the liked songs; tracks come with a page's own only.
struct Playlist: Codable, Hashable {
    @Or var uri = ""
    @Or var name = ""
    @Or var cover = ""
    @Or var about = ""
    @Or var trackCount = 0
    var creator: Creator? = nil
    @Or var artists: [Artist] = []
    @Or var note = ""
    @Or var owner = ""
    @Or var tracks: [Track] = []
    @Or var year = 0
    enum CodingKeys: String, CodingKey {
        case uri = "ID", name = "Name", cover = "CoverURL", about = "Description", trackCount = "TrackCount"
        case creator = "Creator", artists = "Artists", note = "Note", owner = "Owner", tracks = "Tracks", year = "Year"
    }
    var byline: String {
        if !artists.isEmpty { return artists.map(\.name).joined(separator: nameComma) }
        if let name = creator?.nickname, !name.isEmpty { return name }
        return note
    }
}

struct ArtistCard: Codable, Hashable {
    @Or var uri = ""
    @Or var name = ""
    @Or var avatar = ""
    enum CodingKeys: String, CodingKey { case uri = "ID", name = "Name", avatar = "Avatar" }
}

struct HomeItem: Codable {
    var list: Playlist?
    var artist: ArtistCard?
    var episode: Track?
    enum CodingKeys: String, CodingKey { case list = "List", artist = "Artist", episode = "Episode" }
}

struct HomeSection: Codable {
    @Or var uri = ""
    @Or var title = ""
    var items: [HomeItem]?
    enum CodingKeys: String, CodingKey { case uri = "URI", title = "Title", items = "Items" }
}

struct HomeFeed: Codable {
    @Or var greeting = ""
    @Or var daily = ""
    var shortcuts: [HomeItem]?
    var sections: [HomeSection]?
    enum CodingKeys: String, CodingKey { case greeting = "Greeting", daily = "Daily", shortcuts = "Shortcuts", sections = "Sections" }
}

struct Category: Codable, Hashable {
    @Or var uri = ""
    @Or var name = ""
    @Or var color = ""
    @Or var image = ""
    enum CodingKeys: String, CodingKey { case uri = "ID", name = "Name", color = "Color", image = "Image" }
}

struct Shelf: Codable, Hashable {
    @Or var title = ""
    @Or var lists: [Playlist] = []
    @Or var tiles: [Category] = []
    enum CodingKeys: String, CodingKey { case title = "Title", lists = "Lists", tiles = "Tiles" }
}

struct CategoryPage: Codable {
    @Or var name = ""
    @Or var shelves: [Shelf] = []
    enum CodingKeys: String, CodingKey { case name = "Name", shelves = "Shelves" }
}

struct LibraryLists: Codable {
    @Or var made: [Playlist] = []
    @Or var saved: [Playlist] = []
    @Or var artists: [ArtistCard] = []
    enum CodingKeys: String, CodingKey { case made = "Made", saved = "Saved", artists = "Artists" }
    /// What was made and saved, once each, but the liked songs, which stand on their own.
    var lists: [Playlist] {
        var seen: Set = [likedURI]
        return (made + saved).filter { seen.insert($0.uri).inserted }
    }
}

struct RecentPlays: Codable {
    @Or var lists: [Playlist] = []
    @Or var artists: [ArtistCard] = []
}

struct Releases: Codable, Hashable {
    @Or var items: [Playlist] = []
    enum CodingKeys: String, CodingKey { case items = "Items" }
}

struct ArtistPage: Codable {
    @Or var name = ""
    @Or var avatar = ""
    /// The wide picture over the page, if the artist has one.
    @Or var banner = ""
    @Or var verified = false
    @Or var monthlyListeners = 0
    @Or var bio = ""
    @Or var followed = false
    @Or var topTracks: [Track] = []
    @Or var popular: [Playlist] = []
    var albums: Releases?
    var singles: Releases?
    var compilations: Releases?
    @Or var related: [ArtistCard] = []
    enum CodingKeys: String, CodingKey {
        case name = "Name", avatar = "Avatar", banner = "Banner", verified = "Verified", monthlyListeners = "MonthlyListeners", bio = "Bio", followed = "Followed"
        case topTracks = "TopTracks", popular = "Popular", albums = "Albums", singles = "Singles"
        case compilations = "Compilations", related = "Related"
    }
}

struct Found: Codable {
    @Or var tracks: [Track] = []
    @Or var artists: [ArtistCard] = []
    @Or var albums: [Playlist] = []
    @Or var playlists: [Playlist] = []
    @Or var podcasts: [Playlist] = []
}

struct Profile: Codable {
    @Or var userId = ""
    @Or var nickname = ""
    @Or var avatarUrl = ""
    var name: String { nickname.isEmpty ? userId : nickname }
}

struct Playback: Codable {
    var track: Track?
    @Or var playing = false
    @Or var loading = false
    @Or var positionMs = 0
    @Or var durationMs = 0
    @Or var error = ""
    @Or var shuffle = false
    @Or var `repeat` = 0 // 0 off, 1 the queue, 2 the track
    @Or var rate = 0.0
    @Or var radio = ""
    @Or var at = 0
    @Or var queueKey = ""
    @Or var lyrics = false
    @Or var hasVideo = false
    @Or var videoOn = false
    @Or var showsVideo = false
    @Or var videoFailed = false
    @Or var videoLeadMs = 0
    @Or var sleepSeconds = 0
    @Or var remote = false
    @Or var device = ""
    @Or var connecting = false
}

struct Queue: Codable {
    @Or var at = 0
    @Or var tracks: [Track] = []
}

struct LyricLine: Codable, Hashable {
    @Or var at = 0
    @Or var end = 0
    @Or var text = ""
    @Or var translation = ""
}

struct SongLyrics: Codable {
    @Or var synced = false
    @Or var lines: [LyricLine] = []
}

/// The kind a Spotify URI names: its second part.
func kind(of uri: String) -> String {
    let parts = uri.split(separator: ":")
    return parts.count > 1 ? String(parts[1]) : ""
}

func clock(_ seconds: Double) -> String {
    let s = Int(max(0, seconds))
    return Duration.seconds(s).formatted(.time(pattern: s >= 3600 ? .hourMinuteSecond : .minuteSecond).locale(appLocale))
}

/// Spotify's descriptions carry links and entities.
func plain(_ html: String) -> String {
    var s = html.replacingOccurrences(of: "<br ?/?>", with: "\n", options: .regularExpression)
        .replacingOccurrences(of: "<[^>]+>", with: "", options: .regularExpression)
    for (entity, char) in ["&quot;": "\"", "&#x27;": "'", "&#39;": "'", "&lt;": "<", "&gt;": ">", "&nbsp;": " ", "&#x2F;": "/", "&amp;": "&"] where entity != "&amp;" {
        s = s.replacingOccurrences(of: entity, with: char)
    }
    return s.replacingOccurrences(of: "&amp;", with: "&").trimmingCharacters(in: .whitespacesAndNewlines)
}
