// The pieces every screen is made of: colours, labels, covers, buttons, the mini player.
import UIKit

// On a cover's colours, which are deep or, for a pale sleeve, pale: Artwork.style says which look goes there.
private func onCover(_ deep: UIColor, _ pale: UIColor) -> UIColor { UIColor { $0.userInterfaceStyle == .light ? pale : deep } }
/// The smaller text, which Artwork keeps its colours fit for.
let deepDim = onCover(UIColor(white: 1, alpha: 0.78), UIColor(rgb: 0x111114, 0.8))
/// The play button and what is on it.
let coverPill = onCover(.white, UIColor(rgb: 0x1B1B1F)), onCoverPill = onCover(.black, .white)
/// The round buttons beside it.
let coverDisc = onCover(UIColor(white: 1, alpha: 0.16), UIColor(white: 1, alpha: 0.62))
/// The lines between songs, and what is left of a progress bar.
let coverLine = onCover(UIColor(white: 1, alpha: 0.14), UIColor(white: 0, alpha: 0.1)), coverTrack = onCover(UIColor(white: 1, alpha: 0.24), UIColor(white: 0, alpha: 0.16))

/// How wide a cover heads a page of this size on a phone: held sideways, no more than half the height.
func headCover(_ page: CGSize) -> CGFloat { min(264, max(232, page.width * 0.66), page.height * 0.52).rounded() }

extension UIColor {
    convenience init(rgb: Int, _ a: CGFloat = 1) {
        self.init(red: CGFloat(rgb >> 16 & 255) / 255, green: CGFloat(rgb >> 8 & 255) / 255, blue: CGFloat(rgb & 255) / 255, alpha: a)
    }
}

// MARK: - Small builders

func label(_ text: String, _ size: CGFloat, _ weight: UIFont.Weight = .regular, _ color: UIColor = .label, lines: Int = 1) -> UILabel {
    let l = UILabel()
    l.text = text
    l.font = UIFontMetrics.default.scaledFont(for: .systemFont(ofSize: size, weight: weight))
    l.textColor = color
    l.numberOfLines = lines
    return l
}

func stack(_ axis: NSLayoutConstraint.Axis, _ spacing: CGFloat, _ views: [UIView], align: UIStackView.Alignment = .fill) -> UIStackView {
    let s = UIStackView(arrangedSubviews: views)
    s.axis = axis
    s.spacing = spacing
    s.alignment = align
    return s
}

func pad(_ v: UIView, _ h: CGFloat = 20, _ top: CGFloat = 0, _ bottom: CGFloat = 0) -> UIStackView {
    let s = stack(.vertical, 0, [v])
    s.isLayoutMarginsRelativeArrangement = true
    s.directionalLayoutMargins = .init(top: top, leading: h, bottom: bottom, trailing: h)
    return s
}

func fix(_ v: UIView, _ w: CGFloat? = nil, _ h: CGFloat? = nil) {
    v.translatesAutoresizingMaskIntoConstraints = false
    if let w { v.widthAnchor.constraint(equalToConstant: w).isActive = true }
    if let h { v.heightAnchor.constraint(equalToConstant: h).isActive = true }
}

@MainActor func cover(_ url: String, _ side: CGFloat? = nil, radius: CGFloat = 8) -> CoverView {
    let v = CoverView(frame: .zero)
    v.show(url, points: side ?? 300)
    v.contentMode = .scaleAspectFill
    v.clipsToBounds = true
    v.layer.cornerRadius = radius
    v.layer.cornerCurve = .continuous
    fix(v, side, side)
    if side == nil { v.heightAnchor.constraint(equalTo: v.widthAnchor).isActive = true }
    v.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
    v.setContentCompressionResistancePriority(.defaultLow, for: .vertical)
    return v
}

func symbol(_ name: String, _ pt: CGFloat, _ color: UIColor = .label, _ weight: UIImage.SymbolWeight = .semibold) -> UIImageView {
    let v = UIImageView(image: UIImage(systemName: name, withConfiguration: UIImage.SymbolConfiguration(pointSize: pt, weight: weight)))
    v.tintColor = color
    v.contentMode = .center
    v.setContentHuggingPriority(.required, for: .horizontal)
    v.setContentCompressionResistancePriority(.required, for: .horizontal)
    return v
}

func button(_ config: UIButton.Configuration, _ title: String? = nil, _ image: String? = nil, pt: CGFloat = 15) -> UIButton {
    var c = config
    c.title = title
    if let image { c.image = UIImage(systemName: image) }
    c.preferredSymbolConfigurationForImage = .init(pointSize: pt, weight: .semibold)
    c.imagePadding = 6
    return UIButton(configuration: c)
}

func icon(_ name: String, _ pt: CGFloat, _ color: UIColor, on: Bool = false) -> UIButton {
    var c = UIButton.Configuration.plain()
    c.image = UIImage(systemName: name, withConfiguration: UIImage.SymbolConfiguration(pointSize: pt, weight: .semibold))
    c.baseForegroundColor = on ? accent : color
    c.contentInsets = .zero
    let b = UIButton(configuration: c)
    fix(b, 40, 44)
    guard on else { return b }
    let dot = UIView()
    dot.backgroundColor = accent
    dot.layer.cornerRadius = 2
    dot.translatesAutoresizingMaskIntoConstraints = false
    b.addSubview(dot)
    fix(dot, 4, 4)
    dot.centerXAnchor.constraint(equalTo: b.centerXAnchor).isActive = true
    dot.bottomAnchor.constraint(equalTo: b.bottomAnchor, constant: -3).isActive = true
    return b
}

/// The round play button: glass from iOS 26.
func playButton(_ side: CGFloat) -> UIButton {
    var c = UIButton.Configuration.filled()
    if #available(iOS 26.0, *) { c = .prominentGlass() }
    c.cornerStyle = .capsule
    c.baseBackgroundColor = accent
    c.baseForegroundColor = onAccent
    c.contentInsets = .zero
    let b = UIButton(configuration: c)
    fix(b, side, side)
    return b
}

/// A bar that is not there at the top of a page and is the page's own colour once it scrolls: no haze.
func solidWhenScrolled(_ item: UINavigationItem) {
    let clear = UINavigationBarAppearance(), solid = UINavigationBarAppearance()
    clear.configureWithTransparentBackground()
    solid.configureWithOpaqueBackground()
    solid.shadowColor = .clear
    item.scrollEdgeAppearance = clear
    item.standardAppearance = solid
    item.compactAppearance = solid
}

/// What a page's top bar lies on once it scrolls: a haze of a colour, without an edge at its foot.
final class Veil: UIView {
    private let haze = UIVisualEffectView(effect: UIBlurEffect(style: .regular)), fade = Wash([.black, .black, .clear], [0, 0.86, 1])
    init(_ color: UIColor) {
        super.init(frame: .zero)
        isUserInteractionEnabled = false
        alpha = 0
        tint(color)
        haze.mask = fade
        addSubview(haze)
    }
    required init?(coder: NSCoder) { fatalError() }
    func tint(_ color: UIColor) { haze.contentView.backgroundColor = color.withAlphaComponent(0.72) }
    override func layoutSubviews() {
        super.layoutSubviews()
        haze.frame = bounds
        fade.frame = bounds
    }
}

// MARK: - Mini player (the tab bar's bottom accessory)

final class MiniPlayer: UIView, UIGestureRecognizerDelegate {
    let art = cover("", 32, radius: 7)
    private let title = label(String(localized: "未在播放"), 14, .semibold), artist = label("", 11, .regular, .secondaryLabel)
    private let state = symbol("play.fill", 19)
    private var stateName = "play.fill"
    var open: (() -> Void)?
    private weak var skipButton: UIView?
    override func layoutSubviews() {
        super.layoutSubviews()
        skipButton?.isHidden = bounds.width < 290
    }
    private let remoteProgress = UIProgressView(progressViewStyle: .bar)
    init(wide: Bool = false) {
        super.init(frame: .zero)
        let play = Press(state) { Vinyl.shared.togglePlay() }
        let forward = Press(symbol("forward.fill", 17)) { Vinyl.shared.next() }
        play.accessibilityLabel = String(localized: "播放")
        forward.accessibilityLabel = String(localized: "下一首")
        for button in [play, forward] {
            button.depth = 0.75
            button.isAccessibilityElement = true
            button.accessibilityTraits = .button
            fix(button, 36, 40)
        }
        self.play = play
        skipButton = forward
        let names = stack(.vertical, 0, [title, artist])
        for l in [title, artist] { l.setContentCompressionResistancePriority(.defaultLow, for: .horizontal) }
        let row = stack(.horizontal, 10, [art, names, play, forward], align: .center)
        if wide { row.insertArrangedSubview(deviceButton(), at: 2) }
        row.translatesAutoresizingMaskIntoConstraints = false
        addSubview(row)
        remoteProgress.isUserInteractionEnabled = false
        remoteProgress.progressTintColor = accent
        remoteProgress.translatesAutoresizingMaskIntoConstraints = false
        addSubview(remoteProgress)
        NSLayoutConstraint.activate([
            row.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 14), row.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -8),
            row.centerYAnchor.constraint(equalTo: centerYAnchor),
            remoteProgress.leadingAnchor.constraint(equalTo: names.leadingAnchor),
            remoteProgress.trailingAnchor.constraint(equalTo: names.trailingAnchor),
            remoteProgress.topAnchor.constraint(equalTo: names.bottomAnchor, constant: 2),
        ])
        let tap = UITapGestureRecognizer(target: self, action: #selector(tapped))
        tap.delegate = self
        addGestureRecognizer(tap)
        NotificationCenter.default.addObserver(self, selector: #selector(sync), name: .playback, object: nil)
        sync()
    }
    private weak var play: Press?
    // Taps on the buttons are theirs, not a request to open the player.
    func gestureRecognizer(_ g: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool { !(touch.view is Press) }
    required init?(coder: NSCoder) { fatalError() }
    @objc private func tapped() { if Vinyl.shared.track != nil { open?() } }

    @objc private func sync() {
        let p = Vinyl.shared.playback
        title.text = p.track?.name ?? String(localized: "未在播放")
        artist.text = p.subtitle
        remoteProgress.isHidden = !p.remote || Vinyl.shared.duration <= 0
        if !remoteProgress.isHidden { remoteProgress.progress = Float(Vinyl.shared.position / Vinyl.shared.duration) }
        artist.isHidden = p.track == nil
        art.show(p.track?.album.picUrl ?? "", points: 32)
        let name = p.playing ? "pause.fill" : "play.fill"
        if name != stateName {
            stateName = name
            swapSymbol(state, name, 19)
            play?.accessibilityLabel = p.playing ? String(localized: "暂停") : String(localized: "播放")
        }
        state.alpha = p.playing && p.loading ? 0.4 : 1
    }
}
