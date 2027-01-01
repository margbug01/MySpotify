import UIKit

extension Notification.Name {
    static let accentChanged = Notification.Name("accentChanged")
}

@available(iOS 17.0, *)
private struct AccentTrait: UITraitDefinition {
    static let defaultValue = ""
    static let affectsColorAppearance = true
}

struct AccentOption {
    let key: String, name: String
    /// backdrop is for a cover's deep colours, ink for a pale one's.
    let light: Int, dark: Int, backdrop: Int, ink: Int

    static let all = [
        AccentOption(key: "green", name: String(localized: "Spotify 绿"), light: 0x1DB954, dark: 0x1ED760, backdrop: 0x1ED760, ink: 0x0A6A2D),
        AccentOption(key: "rose", name: String(localized: "玫瑰红"), light: 0xE92C45, dark: 0xFF4660, backdrop: 0xFF6B81, ink: 0xB0122B),
        AccentOption(key: "pink", name: String(localized: "绯红粉"), light: 0xFA2D58, dark: 0xFF4D73, backdrop: 0xFF7A96, ink: 0xB01040),
        AccentOption(key: "amber", name: String(localized: "暖琥珀"), light: 0xD96B1A, dark: 0xFF8F3D, backdrop: 0xFFA866, ink: 0x8F4000),
        AccentOption(key: "cobalt", name: String(localized: "黑胶蓝"), light: 0x256CE6, dark: 0x4F92FF, backdrop: 0x7CB0FF, ink: 0x1B52B8),
        AccentOption(key: "iris", name: String(localized: "暮光紫"), light: 0x8446D9, dark: 0xA770FF, backdrop: 0xC29BFF, ink: 0x6E2FC0),
    ]
    private(set) static var current = all.first { $0.key == UserDefaults.standard.string(forKey: "accent") } ?? all[0]

    static func resolve(_ traits: UITraitCollection) -> AccentOption {
        if #available(iOS 17.0, *) {
            let key = traits[AccentTrait.self]
            if let option = all.first(where: { $0.key == key }) { return option }
        }
        return current
    }

    func color(_ traits: UITraitCollection) -> UIColor {
        UIColor(rgb: traits.userInterfaceStyle == .dark ? dark : light)
    }

    @MainActor func select() {
        guard key != Self.current.key else { return }
        Self.current = self
        UserDefaults.standard.set(key, forKey: "accent")
        for scene in UIApplication.shared.connectedScenes.compactMap({ $0 as? UIWindowScene }) {
            if #available(iOS 17.0, *) {
                scene.traitOverrides[AccentTrait.self] = key
            } else {
                // iOS 16 has no custom color traits. Refresh dynamic colors in place.
                for window in scene.windows where window.rootViewController is Root {
                    let original = window.overrideUserInterfaceStyle
                    UIView.performWithoutAnimation {
                        window.overrideUserInterfaceStyle = window.traitCollection.userInterfaceStyle == .dark ? .light : .dark
                        window.layoutIfNeeded()
                        window.overrideUserInterfaceStyle = original
                    }
                }
            }
            for window in scene.windows where window.rootViewController is Root {
                window.tintColor = UIColor { self.color($0) }
            }
        }
        NotificationCenter.default.post(name: .accentChanged, object: nil)
    }
}

let accent = UIColor { AccentOption.resolve($0).color($0) }
/// The accent on a cover's colours, deep or pale.
let backdropAccent = UIColor { UIColor(rgb: $0.userInterfaceStyle == .light ? AccentOption.resolve($0).ink : AccentOption.resolve($0).backdrop) }
let onAccent = UIColor { AccentOption.resolve($0).key == "green" ? .black : .white }

final class AccentPage: UITableViewController {
    override func viewDidLoad() {
        super.viewDidLoad()
        title = String(localized: "强调色")
    }
    override func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int { AccentOption.all.count }
    override func tableView(_ tableView: UITableView, cellForRowAt indexPath: IndexPath) -> UITableViewCell {
        let option = AccentOption.all[indexPath.row]
        let cell = UITableViewCell()
        var content = cell.defaultContentConfiguration()
        content.text = option.name
        content.image = UIImage(systemName: "circle.fill")
        content.imageProperties.tintColor = UIColor { option.color($0) }
        cell.contentConfiguration = content
        if option.key == AccentOption.current.key {
            cell.accessoryType = .checkmark
            cell.accessibilityTraits.insert(.selected)
        }
        return cell
    }
    override func tableView(_ tableView: UITableView, didSelectRowAt indexPath: IndexPath) {
        AccentOption.all[indexPath.row].select()
        tableView.reloadData()
    }
}
