import Mobile
import UIKit

/// UIKit's reorder control handles lifting, edge scrolling and dropping between rows.
final class PlaylistOrder: UITableViewController {
    private var playlist: Playlist

    init(_ playlist: Playlist) {
        self.playlist = playlist
        super.init(style: .plain)
        title = String(localized: "调整顺序")
        overrideUserInterfaceStyle = .dark
    }
    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        navigationItem.rightBarButtonItem = UIBarButtonItem(systemItem: .done, primaryAction: UIAction { [weak self] _ in
            self?.dismiss(animated: true)
        })
        tableView.register(OrderCell.self, forCellReuseIdentifier: "track")
        tableView.rowHeight = 60
        tableView.setEditing(true, animated: false)
    }

    override func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int { playlist.tracks.count }
    override func tableView(_ tableView: UITableView, cellForRowAt path: IndexPath) -> UITableViewCell {
        let cell = tableView.dequeueReusableCell(withIdentifier: "track", for: path) as! OrderCell
        cell.row.show(playlist.tracks[path.row], number: nil)
        return cell
    }
    override func tableView(_ tableView: UITableView, editingStyleForRowAt path: IndexPath) -> UITableViewCell.EditingStyle { .none }
    override func tableView(_ tableView: UITableView, shouldIndentWhileEditingRowAt path: IndexPath) -> Bool { false }
    override func tableView(_ tableView: UITableView, canMoveRowAt path: IndexPath) -> Bool { true }
    override func tableView(_ tableView: UITableView, moveRowAt source: IndexPath, to destination: IndexPath) {
        guard source != destination else { return }
        let old = playlist, vinyl = Vinyl.shared
        guard vinyl.isMine(old) else { dismiss(animated: true); return }
        let moved = playlist.tracks.remove(at: source.row)
        playlist.tracks.insert(moved, at: destination.row)
        let previous = destination.row == 0 ? "" : playlist.tracks[destination.row - 1].uid
        tableView.isUserInteractionEnabled = false
        navigationItem.rightBarButtonItem?.isEnabled = false
        isModalInPresentation = true
        Task {
            defer {
                tableView.isUserInteractionEnabled = true
                navigationItem.rightBarButtonItem?.isEnabled = true
                isModalInPresentation = false
            }
            do {
                if !vinyl.mocked {
                    _ = try await io { MobileMoveInPlaylist(old.uri, moved.uid, previous, $0) }
                }
                vinyl.playlistChanged(playlist)
            } catch {
                playlist = old
                tableView.reloadData()
                toast(String(localized: "没能保存") + "：" + error.localizedDescription)
            }
        }
    }
}

private final class OrderCell: UITableViewCell {
    let row = SongRow(dark: true)
    override init(style: UITableViewCell.CellStyle, reuseIdentifier: String?) {
        super.init(style: style, reuseIdentifier: reuseIdentifier)
        showsReorderControl = true
        row.translatesAutoresizingMaskIntoConstraints = false
        contentView.addSubview(row)
        NSLayoutConstraint.activate([
            row.leadingAnchor.constraint(equalTo: contentView.layoutMarginsGuide.leadingAnchor),
            row.trailingAnchor.constraint(equalTo: contentView.trailingAnchor),
            row.topAnchor.constraint(equalTo: contentView.topAnchor), row.bottomAnchor.constraint(equalTo: contentView.bottomAnchor),
        ])
    }
    required init?(coder: NSCoder) { fatalError() }
}

@MainActor enum PlaylistRemoval {
    private static var busy = Set<String>()
    private static weak var banner: UIView?

    static func remove(_ track: Track, from list: Playlist) {
        let vinyl = Vinyl.shared
        guard vinyl.isMine(list), let index = list.tracks.firstIndex(where: { $0.uid == track.uid }),
              busy.insert(list.uri).inserted else { return }
        banner?.removeFromSuperview()
        let previous = index == 0 ? "" : list.tracks[index - 1].uid
        attempt(nil, String(localized: "没能移除")) {
            defer { busy.remove(list.uri) }
            try await vinyl.remove(track, from: list.uri)
            guard vinyl.isMine(list) else { return }
            var updated = list
            updated.tracks.remove(at: index)
            updated.trackCount = max(updated.tracks.count, updated.trackCount - 1)
            vinyl.playlistChanged(updated)
            offerUndo {
                guard vinyl.isMine(list), busy.insert(list.uri).inserted else { return }
                attempt(nil, String(localized: "没能保存")) {
                    defer { busy.remove(list.uri) }
                    if vinyl.mocked {
                        var restored = list
                        restored.tracks[index].uid = UUID().uuidString
                        vinyl.playlistChanged(restored)
                    } else {
                        _ = try await io { MobilePutInPlaylist(list.uri, track.id, previous, $0) }
                        // Spotify assigns a new UID. Discard the old snapshot before asking for it.
                        vinyl.playlistChanged(list, refresh: true)
                    }
                }
            }
        }
    }

    static func canReorder(_ uri: String) -> Bool {
        guard !busy.contains(uri) else { return false }
        banner?.removeFromSuperview()
        return true
    }

    private static func offerUndo(_ undo: @escaping () -> Void) {
        guard let page = Root.current?.showing else { return }
        let text = label(String(localized: "已从歌单移除"), 15, .medium, .white, lines: 0)
        let button = UIButton(configuration: .plain())
        button.setTitle(String(localized: "撤销"), for: .normal)
        button.tintColor = accent
        let box = pad(stack(.horizontal, 12, [text, button], align: .center), 14, 5, 5)
        banner?.removeFromSuperview()
        banner = box
        box.backgroundColor = UIColor(white: 0.12, alpha: 0.98)
        box.layer.cornerRadius = 18
        box.translatesAutoresizingMaskIntoConstraints = false
        page.view.addSubview(box)
        let safe = page.view.safeAreaLayoutGuide
        NSLayoutConstraint.activate([
            box.centerXAnchor.constraint(equalTo: safe.centerXAnchor), box.widthAnchor.constraint(lessThanOrEqualTo: safe.widthAnchor, constant: -24),
            box.bottomAnchor.constraint(equalTo: safe.bottomAnchor, constant: -16),
        ])
        button.addAction(UIAction { [weak box] _ in box?.removeFromSuperview(); undo() }, for: .touchUpInside)
        UIAccessibility.post(notification: .layoutChanged, argument: button)
        after(7) { [weak box] in box?.removeFromSuperview() }
    }
}
