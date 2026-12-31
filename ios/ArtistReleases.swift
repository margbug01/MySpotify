import Mobile
import UIKit

enum ReleaseKind: String, CaseIterable {
    case albums, singles, compilations

    var title: String {
        switch self {
        case .albums: String(localized: "全部专辑")
        case .singles: String(localized: "单曲和 EP")
        case .compilations: String(localized: "全部合辑")
        }
    }

    func key(_ artist: Item) -> String { "releases:" + artist.uri + ":" + rawValue }

    @MainActor func grid(_ artist: Item) async throws -> Block {
        let releases: Releases = try await Vinyl.shared.page(key(artist)) {
            try await ask { MobileArtistReleases(artist.uri, artist.name, self.rawValue, $0) }
        }
        return .grid(artist.name, releases.items.map(Item.release))
    }
}

extension Item {
    static func release(_ p: Playlist) -> Item {
        Item(uri: p.uri, name: p.name, cover: p.cover, note: p.note)
    }
}

extension Route {
    var isReleases: Bool {
        if case .releases = self { return true }
        return false
    }
}

extension ArtistPage {
    func releaseStrips(_ artist: Item) -> [Block] {
        var strips: [Block] = [.strip(String(localized: "热门作品"), popular.map(Item.release), nil)]
        for kind in ReleaseKind.allCases {
            let group = switch kind {
            case .albums: albums
            case .singles: singles
            case .compilations: compilations
            }
            guard let group, !group.items.isEmpty else { continue }
            strips.append(.strip(kind.title, group.items.map(Item.release), .releases(artist, kind)))
        }
        return strips
    }
}
