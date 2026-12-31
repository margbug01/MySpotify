import Mobile
import UIKit

func excludeListeningFromBackup(_ home: URL) {
    var directory = home.appendingPathComponent("listening", isDirectory: true)
    do {
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        var flags = URLResourceValues()
        flags.isExcludedFromBackup = true
        try directory.setResourceValues(flags)
    } catch { log("listening backup exclusion: \(error)") }
}

@MainActor func flushListeningInBackground() {
    let app = UIApplication.shared
    var task = UIBackgroundTaskIdentifier.invalid
    @MainActor func finish() {
        guard task != .invalid else { return }
        app.endBackgroundTask(task)
        task = .invalid
    }
    task = app.beginBackgroundTask(withName: "Listening") { finish() }
    DispatchQueue.global(qos: .userInitiated).async {
        MobileFlushListening()
        DispatchQueue.main.async { finish() }
    }
}

private let cleared = Notification.Name("listeningCleared")

extension SettingsPage {
    func confirmClearListening() {
        let alert = UIAlertController(title: String(localized: "清除听歌统计？"), message: String(localized: "本机记下的听歌记录会全部删除，无法恢复。"), preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: String(localized: "取消"), style: .cancel))
        alert.addAction(UIAlertAction(title: String(localized: "清除听歌统计"), style: .destructive) { _ in
            Task {
                do {
                    _ = try await io(MobileClearListening)
                    NotificationCenter.default.post(name: cleared, object: nil)
                    toast(String(localized: "已清除听歌统计"))
                } catch { toast(String(localized: "清除失败，请稍后再试")) }
            }
        })
        present(alert, animated: true)
    }
}

private struct Listening: Decodable {
    struct Span: Codable, Hashable {
        let ms, plays: Int
        @Or var songs: [Track] = []
        @Or var artists: [ArtistCard] = []
        @Or var albums: [Playlist] = []
    }
    @Or var spans: [Span] = []
    let days: [String: Int]?
}

enum ListeningScreen: Equatable {
    case stats, calendar, day(String)
}

final class ListeningPage: Feed {
    private var range = 0
    private var month = Date()

    override func viewDidLoad() {
        super.viewDidLoad()
        NotificationCenter.default.addObserver(self, selector: #selector(accountChanged), name: cleared, object: nil)
        NotificationCenter.default.addObserver(self, selector: #selector(loadAgain), name: UIApplication.significantTimeChangeNotification, object: nil)
        switch route {
        case .listening(.stats): title = String(localized: "听歌统计")
        case .listening(.calendar): title = String(localized: "听歌足迹")
        case .listening(.day(let key)):
            let date = try? Date(key, strategy: .iso8601.year().month().day())
            title = date?.formatted(Date.FormatStyle(date: .long, time: .omitted, locale: appLocale, timeZone: .gmt)) ?? key
        default: break
        }
    }

    @objc private func loadAgain() { load() }

    override func fetch() async throws -> [Block] {
        let zone = TimeZone.current.identifier
        if case .listening(.day(let key)) = route {
            let songs: [Track]? = try await ask { MobileListening(zone, key, $0) }
            guard let songs, !songs.isEmpty else { return [.view(Notice(String(localized: "暂无数据")))] }
            let replay = button(.tinted(), String(localized: "播放全部"), "play.fill")
            replay.addAction(UIAction { [weak self] _ in self?.play(songs, 0, "") }, for: .touchUpInside)
            return [.view(replay), .songs(String(localized: "当天听过的歌"), songs, numbers: false, covers: true, from: "")]
        }
        let summary: Listening = try await ask { MobileListening(zone, "", $0) }
        if route == .listening(.calendar) { return [.view(calendar(summary.days ?? [:]))] }
        return stats(summary)
    }

    override func play(_ tracks: [Track], _ at: Int, _ from: String) {
        let vinyl = Vinyl.shared
        if case .listening(.day) = route {
            if vinyl.playback.shuffle { vinyl.toggleShuffle() }
            if vinyl.playback.repeat == 2 { vinyl.cycleRepeat() }
        }
        super.play(tracks, at, from)
    }

    private func stats(_ summary: Listening) -> [Block] {
        let periods = UISegmentedControl(items: [String(localized: "4 周"), String(localized: "6 个月"), String(localized: "全部")])
        periods.selectedSegmentIndex = range
        periods.addAction(UIAction { [weak self, weak periods] _ in
            guard let periods else { return }
            self?.range = periods.selectedSegmentIndex
            self?.load()
        }, for: .valueChanged)
        let calendar = button(.tinted(), String(localized: "听歌足迹"), "calendar")
        calendar.addAction(UIAction { [weak self] _ in self?.open(.listening(.calendar)) }, for: .touchUpInside)
        var blocks: [Block] = [.view(periods)]
        guard summary.spans.indices.contains(range), summary.spans[range].plays > 0 else {
            let text = String(localized: "听歌统计说明")
            return blocks + [.view(calendar), .view(Notice(text))]
        }
        let span = summary.spans[range]
        func metric(_ caption: String, _ value: String) -> UIView {
            let number = label(value, wide ? 32 : 26, .bold)
            number.adjustsFontSizeToFitWidth = true
            number.minimumScaleFactor = 0.55
            return stack(.vertical, 4, [label(caption, 14, .medium, .secondaryLabel, lines: 0), number])
        }
        let totals = stack(.horizontal, 12, [metric(String(localized: "收听时长"), elapsed(span.ms)),
                                             metric(String(localized: "播放次数"), span.plays.formatted(.number.locale(appLocale)))])
        totals.distribution = .fillEqually
        blocks += [.view(pad(totals, 4, 8, 6)), .view(calendar)]
        if !span.artists.isEmpty { blocks.append(.view(artistRanks(span.artists))) }
        blocks += [.strip(String(localized: "最常听的专辑"), span.albums.map(Item.init), nil),
                   .songs(String(localized: "最常听的歌曲"), span.songs, numbers: true, covers: true, from: "")]
        return blocks
    }

    private func artistRanks(_ artists: [ArtistCard]) -> UIView {
        let title = label(String(localized: "最常听的艺人"), 22, .bold, lines: 0)
        title.accessibilityTraits = .header
        let columns = traitCollection.preferredContentSizeCategory.isAccessibilityCategory ? 1 : (wide ? 3 : 2)
        let ranks = stack(.vertical, 0, [pad(title, 0, wide ? 12 : 4, 6)])
        for start in stride(from: 0, to: artists.count, by: columns) {
            let row = stack(.horizontal, 16, [])
            row.distribution = .fillEqually
            for index in start..<(start + columns) {
                guard index < artists.count else { row.addArrangedSubview(UIView()); continue }
                let artist = artists[index]
                let rank = (index + 1).formatted(.number.locale(appLocale))
                let number = label(rank, 14, .regular, .secondaryLabel)
                number.textAlignment = .center
                number.setContentCompressionResistancePriority(.required, for: .horizontal)
                number.widthAnchor.constraint(greaterThanOrEqualToConstant: 22).isActive = true
                let line = stack(.horizontal, 8, [number, label(artist.name, 16, .medium, lines: 2)], align: .center)
                let press = Press(line) { [weak self] in self?.open(Item(artist)) }
                press.heightAnchor.constraint(greaterThanOrEqualToConstant: 44).isActive = true
                press.isAccessibilityElement = true
                press.accessibilityTraits = .button
                press.accessibilityLabel = artist.name
                press.accessibilityValue = rank
                row.addArrangedSubview(press)
            }
            ranks.addArrangedSubview(row)
        }
        return ranks
    }

    private func elapsed(_ ms: Int, compact: Bool = false) -> String {
        let duration = Duration.seconds(ms / 1000)
        if compact, ms >= 3_600_000 {
            return duration.formatted(.time(pattern: .hourMinute(padHourToLength: 1, roundSeconds: .down)).locale(appLocale))
        }
        let units: Set<Duration.UnitsFormatStyle.Unit> = ms < 60_000 ? [.seconds] : [.hours, .minutes]
        return duration.formatted(.units(allowed: units, width: compact ? .narrow : .abbreviated, fractionalPart: .hide(rounded: .down)).locale(appLocale))
    }

    private func calendar(_ days: [String: Int]) -> UIView {
        var cal = Calendar(identifier: .gregorian)
        cal.locale = appLocale
        cal.timeZone = .current
        let start = cal.dateInterval(of: .month, for: month)!.start
        let keyStyle = Date.ISO8601FormatStyle(timeZone: cal.timeZone).year().month().day()
        let first = Calendar.current.firstWeekday - 1
        let offset = (cal.component(.weekday, from: start) - 1 - first + 7) % 7
        let length = cal.range(of: .day, in: .month, for: start)!.count
        let monthName = start.formatted(Date.FormatStyle(locale: appLocale, calendar: cal).year().month(.wide))
        let heading = label(monthName, 21, .bold)
        heading.textAlignment = .center
        func arrow(_ forward: Bool) -> UIButton {
            let b = button(.plain(), nil, forward ? "chevron.right" : "chevron.left")
            b.accessibilityLabel = forward ? String(localized: "下个月") : String(localized: "上个月")
            b.isEnabled = !forward || !cal.isDate(start, equalTo: Date(), toGranularity: .month)
            fix(b, 44, 44)
            b.addAction(UIAction { [weak self] _ in
                self?.month = cal.date(byAdding: .month, value: forward ? 1 : -1, to: start)!
                self?.load()
            }, for: .touchUpInside)
            return b
        }
        func week(_ cells: [UIView]) -> UIView {
            let row = stack(.horizontal, 3, cells)
            row.distribution = .fillEqually
            return row
        }
        var rows: [UIView] = [stack(.horizontal, 4, [arrow(false), heading, arrow(true)], align: .center)]
        let names = cal.shortStandaloneWeekdaySymbols
        rows.append(week((0..<7).map { index in
            let day = label(names[(first + index) % 7], 13, .medium, .secondaryLabel)
            day.textAlignment = .center
            return day
        }))
        for base in stride(from: -offset, to: length, by: 7) {
            rows.append(week((base..<(base + 7)).map { index -> UIView in
                guard index >= 0, index < length else { return UIView() }
                let date = cal.date(byAdding: .day, value: index, to: start)!
                let key = date.formatted(keyStyle)
                let ms = days[key] ?? 0
                let day = label(String(index + 1), 16, .semibold, cal.isDateInToday(date) ? accent : .label)
                let time = label(ms > 0 ? elapsed(ms, compact: true) : "", 12, .medium, .label)
                time.adjustsFontSizeToFitWidth = true
                time.minimumScaleFactor = 0.65
                day.textAlignment = .center
                time.textAlignment = .center
                let tile = Press(pad(stack(.vertical, 3, [day, time]), 2, 10, 10)) { [weak self] in self?.open(.listening(.day(key))) }
                tile.isEnabled = ms > 0
                tile.backgroundColor = ms > 0 ? accent.withAlphaComponent(0.14) : .secondarySystemBackground
                tile.layer.cornerRadius = 9
                tile.isAccessibilityElement = true
                tile.accessibilityLabel = date.formatted(Date.FormatStyle(date: .long, time: .omitted, locale: appLocale))
                tile.accessibilityValue = ms > 0 ? elapsed(ms) : nil
                tile.accessibilityTraits = ms > 0 ? .button : .staticText
                fix(tile, nil, wide ? 76 : 60)
                return tile
            }))
        }
        let prefix = start.formatted(keyStyle).prefix(7)
        if !days.keys.contains(where: { $0.hasPrefix(prefix) }) {
            rows.append(Notice(String(localized: "暂无数据")))
        }
        return stack(.vertical, 7, rows)
    }
}
