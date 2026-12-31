import Mobile
import UIKit

extension Notification.Name {
    static let updateChanged = Notification.Name("updateChanged")
}

@MainActor final class Updates {
    struct Release: Decodable {
        let version: String
        let notes: String
        let url: URL
    }
    static let shared = Updates()
    static let version = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
    private var timer: Timer?
    private var request: Task<Void, Never>?
    private(set) var release: Release? {
        didSet { NotificationCenter.default.post(name: .updateChanged, object: nil) }
    }
    var automatic: Bool {
        get { UserDefaults.standard.object(forKey: "autoCheckUpdates") as? Bool ?? true }
        set {
            UserDefaults.standard.set(newValue, forKey: "autoCheckUpdates")
            start()
        }
    }

    func start() {
        timer?.invalidate()
        request?.cancel()
        guard automatic else { return }
        #if DEBUG
        guard !Vinyl.shared.mocked else { return }
        #endif
        let timer = Timer(fireAt: Date(timeIntervalSinceNow: 10), interval: 12 * 3600, target: self,
                          selector: #selector(check), userInfo: nil, repeats: true)
        RunLoop.main.add(timer, forMode: .common)
        self.timer = timer
    }

    @objc private func check() {
        let current = Self.version
        request = Task {
            let json: String? = try? await io { _ in MobileCheckIOSUpdate(current) }
            guard !Task.isCancelled, let json else { return }
            // Go builds the URL from the validated release tag. Clear the badge
            // when the latest release no longer has a matching IPA.
            release = try? decode(json)
        }
    }

    #if DEBUG
    func sample() {
        release = Release(version: "0.5.0", notes: [String(localized: "睡眠定时器"), String(localized: "强调色"), String(localized: "打开 Spotify 链接")].joined(separator: " · "), url: URL(string: "https://github.com/margbug01/MySpotify/releases/tag/v0.5.0")!)
    }
    #endif
}

final class UpdateBadge: UIView {
    init() {
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        fix(self, 9, 9)
        isUserInteractionEnabled = false
        layer.cornerRadius = 4.5
        backgroundColor = .systemRed
        NotificationCenter.default.addObserver(self, selector: #selector(sync), name: .updateChanged, object: nil)
        sync()
    }
    required init?(coder: NSCoder) { fatalError() }
    @objc private func sync() { isHidden = Updates.shared.release == nil }
}
