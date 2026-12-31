import Mobile
import UIKit

extension Playback {
    var subtitle: String? {
        if !error.isEmpty { return error }
        if connecting { return String(localized: "正在连接…") }
        guard remote, !device.isEmpty else { return track?.by }
        return String(localized: "正在 \(device) 上播放")
    }
}

@MainActor func deviceButton(_ color: UIColor = .label) -> Press {
    let button = Press(symbol("hifispeaker.2", 19, color)) {
        Vinyl.shared.signedIn {
            let nav = UINavigationController(rootViewController: Devices(style: .insetGrouped))
            nav.sheetPresentationController?.detents = [.medium(), .large()]
            nav.sheetPresentationController?.prefersGrabberVisible = true
            UIViewController.top?.present(nav, animated: true)
        }
    }
    fix(button, 40, 44)
    button.isAccessibilityElement = true
    button.accessibilityLabel = String(localized: "播放设备")
    button.accessibilityTraits = .button
    return button
}

private struct Device: Codable, Hashable {
    @Or var id = ""
    @Or var name = ""
    @Or var type = ""
    @Or var local = false
    @Or var active = false
    @Or var volume = 0.0
    @Or var adjustable = false

    var icon: String {
        switch type.lowercased() {
        case "smartphone", "phone": return "iphone"
        case "tablet": return "ipad"
        case "computer", "desktop": return "desktopcomputer"
        case "tv", "cast_video", "castvideo": return "tv"
        case "automobile", "car": return "car"
        case "gameconsole", "game_console": return "gamecontroller"
        case "avr", "audio_dongle": return "hifireceiver"
        default: return "hifispeaker"
        }
    }
}

private struct DeviceList: Decodable, Equatable {
    @Or var devices: [Device] = []
    @Or var connecting = false
    @Or var error = ""
}

private final class Devices: UITableViewController {
    private var list = DeviceList()
    private let volume = UISlider()
    private lazy var footer = pad(volume, 28)

    override func viewDidLoad() {
        super.viewDidLoad()
        title = String(localized: "播放设备")
        navigationItem.rightBarButtonItem = UIBarButtonItem(systemItem: .done, primaryAction: UIAction { [weak self] _ in
            self?.dismiss(animated: true)
        })
        volume.accessibilityLabel = String(localized: "远端音量")
        volume.minimumValueImage = UIImage(systemName: "speaker.fill")
        volume.maximumValueImage = UIImage(systemName: "speaker.wave.3.fill")
        volume.isContinuous = false
        volume.addAction(UIAction { [weak self] _ in
            guard let self else { return }
            let fraction = Double(self.volume.value)
            Vinyl.shared.tell { MobileRemoteVolume(fraction) }
        }, for: .valueChanged)
        NotificationCenter.default.addObserver(self, selector: #selector(refresh), name: .playback, object: nil)
        refresh()
    }

    @objc private func refresh() {
        Vinyl.shared.readDevices { [weak self] json in
            guard let self else { return }
            let next: DeviceList = (try? decode(json)) ?? DeviceList(error: String(localized: "无法获取设备"))
            guard next != self.list else { return }
            self.list = next
            if let active = next.devices.first(where: { $0.active && !$0.local && $0.adjustable }) {
                if !self.volume.isTracking { self.volume.value = Float(active.volume) }
                self.volume.isEnabled = !next.connecting
                self.footer.frame.size.height = 52
                if self.tableView.tableFooterView == nil { self.tableView.tableFooterView = self.footer }
            } else { self.tableView.tableFooterView = nil }
            self.navigationItem.leftBarButtonItem = next.error.isEmpty ? nil : UIBarButtonItem(
                systemItem: .refresh, primaryAction: UIAction { _ in Vinyl.shared.tell { MobileRetryConnect() } })
            self.navigationItem.leftBarButtonItem?.accessibilityLabel = String(localized: "重试")
            self.tableView.reloadData()
        }
    }

    override func tableView(_ tableView: UITableView, titleForHeaderInSection section: Int) -> String? {
        list.connecting ? String(localized: "正在连接…") : nil
    }

    override func tableView(_ tableView: UITableView, titleForFooterInSection section: Int) -> String? {
        if !list.error.isEmpty { return list.error }
        return list.connecting || list.devices.contains(where: { !$0.local }) ? nil : String(localized: "未发现其他设备")
    }

    override func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int { list.devices.count }

    override func tableView(_ tableView: UITableView, cellForRowAt indexPath: IndexPath) -> UITableViewCell {
        let device = list.devices[indexPath.row]
        let cell = UITableViewCell(style: .subtitle, reuseIdentifier: nil)
        var content = cell.defaultContentConfiguration()
        content.image = UIImage(systemName: device.icon)
        content.text = device.name
        content.secondaryText = device.local ? String(localized: "本机") : nil
        content.imageProperties.tintColor = device.active ? accent : .secondaryLabel
        if device.active {
            content.textProperties.font = .preferredFont(forTextStyle: .headline)
            cell.accessibilityTraits.insert(.selected)
        }
        cell.contentConfiguration = content
        cell.accessoryType = device.active ? .checkmark : .none
        cell.selectionStyle = device.active || list.connecting ? .none : .default
        return cell
    }

    override func tableView(_ tableView: UITableView, didSelectRowAt indexPath: IndexPath) {
        tableView.deselectRow(at: indexPath, animated: true)
        let device = list.devices[indexPath.row]
        guard !device.active, !list.connecting else { return }
        Vinyl.shared.tell { MobileTransfer(device.id) }
    }
}
