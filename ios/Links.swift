import Mobile
import UIKit

struct SpotifyLink: Decodable {
    let kind: String
    let id: String

    static func candidate(_ text: String) -> Bool {
        let lower = text.lowercased()
        return ["spotify:", "https://open.spotify.com/", "https://spotify.link/"].contains { lower.contains($0) }
    }

    var route: Route? {
        guard !id.isEmpty else { return nil }
        switch kind {
        case "track": return .song(id)
        case "user": return .profile(id)
        case "episode": return .episode(id)
        case "album", "playlist", "artist", "show": return .item(Item(uri: "spotify:\(kind):\(id)", name: "", cover: ""))
        default: return nil
        }
    }

    static func resolve(_ text: String) async -> SpotifyLink? {
        guard let json = try? await io({ _ in MobileResolveLink(text) }) else { return nil }
        return try? decode(json)
    }

    @MainActor private static var pending: Task<Void, Never>?
    @MainActor static func open(_ text: String, fromPaste: Bool = false) {
        pending?.cancel()
        pending = Task {
            let link = await resolve(text)
            guard !Task.isCancelled, let root = Root.current else { return }
            guard let route = link?.route else {
                guard fromPaste else { return }
                toast(String(localized: "无法打开这个 Spotify 链接"))
                return
            }
            show(route, in: root)
        }
    }

    @MainActor private static func show(_ route: Route, in root: Root) {
        root.view.layoutIfNeeded()
        root.view.window?.endEditing(true)
        if root.presentedViewController != nil {
            root.dismiss(animated: true) { root.open(route) }
        } else { root.open(route) }
    }

    @MainActor static func row(_ route: Route) -> Block {
        var style = UIButton.Configuration.tinted()
        style.cornerStyle = .large
        style.contentInsets = .init(top: 14, leading: 12, bottom: 14, trailing: 12)
        let action = button(style, String(localized: "打开 Spotify 链接"), "link")
        action.addAction(UIAction { _ in if let root = Root.current { show(route, in: root) } }, for: .touchUpInside)
        return .view(action)
    }
}

final class EpisodePage: Feed {
    private let id: String
    init(_ id: String, _ wide: Bool) {
        self.id = id
        super.init(.episode(id), wide)
        title = String(localized: "播客单集")
    }
    required init?(coder: NSCoder) { fatalError() }

    override func fetch() async throws -> [Block] {
        let id = self.id
        let episode: Track = try await Vinyl.shared.page("episode:" + id) { try await ask { MobileEpisodeDetail(id, $0) } }
        let art = cover(episode.album.picUrl, wide ? 232 : headCover(view.bounds.size), radius: 10)
        let name = label(episode.name, 22, .bold, lines: 0)
        name.textAlignment = .center
        let show = button(.plain(), episode.album.name)
        show.isEnabled = kind(of: episode.album.id) == "show"
        show.addAction(UIAction { _ in Root.current?.open(.item(Item(episode.album))) }, for: .touchUpInside)
        let play = playButton(52)
        play.configuration?.image = UIImage(systemName: "play.fill")
        play.accessibilityLabel = String(localized: "播放")
        play.addAction(UIAction { _ in Vinyl.shared.play([episode], at: 0) }, for: .touchUpInside)
        let length = label(clock(Double(episode.duration) / 1000), 14, .medium, .secondaryLabel)
        return [.view(stack(.vertical, 12, [art, name, show, length, play], align: .center))]
    }
}
