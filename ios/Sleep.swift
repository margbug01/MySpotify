import Mobile
import UIKit

final class SleepButton: UIButton {
    private let timerTitle = String(localized: "睡眠定时器")
    private var displayedSeconds: Int?
    private weak var sheet: UIAlertController?
    private weak var finish: UIAlertAction?

    init() {
        super.init(frame: .zero)
        fix(self, 40, 44)
        accessibilityLabel = timerTitle
        titleLabel?.font = .monospacedDigitSystemFont(ofSize: 12, weight: .semibold)
        titleLabel?.adjustsFontSizeToFitWidth = true
        titleLabel?.minimumScaleFactor = 0.7
        addAction(UIAction { [weak self] _ in self?.choose() }, for: .touchUpInside)
        NotificationCenter.default.addObserver(self, selector: #selector(sync), name: .playback, object: nil)
        sync()
    }
    required init?(coder: NSCoder) { fatalError() }

    @objc private func sync() {
        let p = Vinyl.shared.playback, seconds = p.sleepSeconds
        finish?.isEnabled = !p.remote && !p.connecting
        guard displayedSeconds != seconds else { return }
        displayedSeconds = seconds
        let time = seconds > 0 ? clock(Double(seconds)) : nil
        let value = seconds == -1 ? String(localized: "播完这首") : time
        accessibilityValue = value
        setTitle(time, for: .normal)
        setTitleColor(backdropAccent, for: .normal)
        let moon = seconds == 0 ? "moon.zzz" : "moon.zzz.fill"
        setImage(time == nil ? UIImage(systemName: moon, withConfiguration: UIImage.SymbolConfiguration(pointSize: 20, weight: .semibold)) : nil, for: .normal)
        tintColor = seconds == 0 ? UIColor(white: 1, alpha: 0.6) : backdropAccent
        sheet?.message = value
    }

    func choose() {
        let menu = UIAlertController(title: timerTitle, message: accessibilityValue, preferredStyle: .actionSheet)
        sheet = menu
        func option(_ label: String, _ minutes: Int64) -> UIAlertAction {
            UIAlertAction(title: label, style: minutes == 0 ? .destructive : .default) { _ in
                let vinyl = Vinyl.shared
                guard minutes != -1 || !(vinyl.playback.remote || vinyl.playback.connecting) else { return }
                #if DEBUG
                if vinyl.mocked {
                    var p = vinyl.playback
                    p.sleepSeconds = minutes < 0 ? -1 : Int(minutes * 60)
                    vinyl.show(p)
                    return
                }
                #endif
                vinyl.tell { MobileSetSleep(minutes) }
            }
        }
        for minutes in [15, 30, 45, 60] {
            menu.addAction(option(String(localized: "\(minutes) 分钟"), Int64(minutes)))
        }
        let end = option(String(localized: "播完这首"), -1)
        menu.addAction(end)
        finish = end
        sync()
        if Vinyl.shared.playback.sleepSeconds != 0 { menu.addAction(option(String(localized: "关闭定时器"), 0)) }
        menu.addAction(UIAlertAction(title: String(localized: "取消"), style: .cancel))
        menu.popoverPresentationController?.sourceView = self
        menu.popoverPresentationController?.sourceRect = bounds
        UIViewController.top?.present(menu, animated: true)
    }
}
