import UIKit

private enum SongOrder: CaseIterable {
    case original, title, artist, album, duration

    var title: String {
        switch self {
        case .original: String(localized: "原顺序")
        case .title: String(localized: "歌名")
        case .artist: String(localized: "艺人")
        case .album: String(localized: "专辑")
        case .duration: String(localized: "时长")
        }
    }
}

struct SongSelection: Equatable {
    fileprivate var query = "", order = SongOrder.original, reverse = false
    var original: Bool { self == SongSelection() }
}

struct SongRows {
    let tracks: [Track]
    let numbers: [Int]
    let multipleDiscs: Bool

    @MainActor func blocks(_ list: Playlist, album: Bool, selection: SongSelection, context: String) -> [Block] {
        guard !tracks.isEmpty else {
            return [.view(Notice(selection.query.isEmpty ? String(localized: "这里还没有歌曲") : String(localized: "没有找到「\(selection.query)」")))]
        }
        var style = SongStyle(numbers: true, covers: !album, from: context, whole: tracks, album: album ? list : nil, deep: true, sourceNumbers: album && multipleDiscs && selection.original ? nil : numbers)
        guard album, multipleDiscs, selection.original else { return [.songs("", tracks, style)] }
        style.disc = true
        var discs: [Block] = []
        while style.first < tracks.count {
            let n = tracks[style.first].discNumber
            let songs = Array(tracks[style.first...].prefix { $0.discNumber == n })
            discs.append(.songs(String(localized: "光盘 \(n)"), songs, style))
            style.first += songs.count
        }
        return discs
    }
}

/// One index per detail response. Cache permutations, so typing never sorts the songs again.
actor SongIndex {
    private struct Entry {
        let title, artist, album, searchable: String
    }
    private let tracks: [Track]
    private var entries: [Entry] = []
    private var orders: [SongOrder: [Bool: [Int]]] = [:]
    private var multipleDiscs = false

    private let albumName: String
    init(_ tracks: [Track], albumName: String) { self.tracks = tracks; self.albumName = albumName }

    func rows(_ selection: SongSelection) throws -> SongRows {
        try Task.checkCancellation()
        if entries.isEmpty {
            entries = tracks.map { t in
                if t.discNumber > 1 { multipleDiscs = true }
                let title = t.name.lowercased(), album = (t.album.name.isEmpty ? albumName : t.album.name).lowercased(), artists = t.artists.map { $0.name.lowercased() }
                return Entry(title: title, artist: artists.first ?? "", album: album,
                             searchable: ([title, album] + artists).joined(separator: "\n"))
            }
        }
        try Task.checkCancellation()
        let order = selection.order, reverse = selection.reverse
        var indices: [Int]
        if let cached = orders[order]?[reverse] { indices = cached } else {
            indices = Array(tracks.indices)
            if order != .original {
                // Swift's stable sort keeps equal keys in source order in either direction.
                indices.sort { a, b in
                    let i = reverse ? b : a, j = reverse ? a : b
                    switch order {
                    case .original: return i < j
                    case .title: return entries[i].title < entries[j].title
                    case .artist: return entries[i].artist < entries[j].artist
                    case .album: return entries[i].album < entries[j].album
                    case .duration: return tracks[i].duration < tracks[j].duration
                    }
                }
            }
            orders[order, default: [:]][reverse] = indices
        }
        let words = selection.query.lowercased().split(whereSeparator: \.isWhitespace).map(String.init)
        if !words.isEmpty {
            indices = indices.filter { i in words.allSatisfy { entries[i].searchable.contains($0) } }
        }
        return SongRows(tracks: selection.original ? tracks : indices.map { tracks[$0] },
                        numbers: indices.map { $0 + 1 }, multipleDiscs: multipleDiscs)
    }
}

@MainActor final class ListTools {
    let field = UISearchTextField()
    private let sort = icon("arrow.up.arrow.down", 17, .label)
    private let edit = icon("line.3.horizontal", 18, .label)
    let view: UIView
    private(set) var selection = SongSelection()
    private var editable = false
    var changed: (() -> Void)?
    var reorder: (() -> Void)?

    init() {
        view = stack(.horizontal, 6, [field, sort, edit], align: .center)
        field.placeholder = String(localized: "搜索列表")
        field.clearButtonMode = .whileEditing
        field.returnKeyType = .done
        field.autocorrectionType = .no
        field.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        fix(field, nil, 38)
        field.addAction(UIAction { [weak self] _ in
            guard let self, field.markedTextRange == nil else { return }
            let value = (field.text ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            guard value != selection.query else { return }
            selection.query = value
            update()
        }, for: .editingChanged)
        field.addAction(UIAction { [weak self] _ in self?.field.resignFirstResponder() }, for: .editingDidEndOnExit)
        sort.accessibilityLabel = String(localized: "排序")
        sort.showsMenuAsPrimaryAction = true
        edit.accessibilityLabel = String(localized: "调整顺序")
        edit.addAction(UIAction { [weak self] _ in self?.reorder?() }, for: .touchUpInside)
        update()
    }

    func allowEditing(_ allow: Bool) {
        editable = allow
        edit.isHidden = !allow || !selection.original
    }

    private func update() {
        allowEditing(editable)
        sort.configuration?.baseForegroundColor = selection.order == .original && !selection.reverse ? .label : backdropAccent
        sort.accessibilityValue = selection.order.title
        let options = SongOrder.allCases.map { order in
            UIAction(title: order.title, state: selection.order == order ? .on : .off) { [weak self] _ in
                self?.selection.order = order
                if order == .original { self?.selection.reverse = false }
                self?.update()
            }
        }
        let reverse = UIAction(title: String(localized: "倒序"), attributes: selection.order == .original ? .disabled : [], state: selection.reverse ? .on : .off) { [weak self] _ in
            self?.selection.reverse.toggle()
            self?.update()
        }
        sort.menu = UIMenu(children: [UIMenu(options: .displayInline, children: options), reverse])
        changed?()
    }
}
