// MySpotify iOS design prototype: real UIKit, fake data. For review only, no playback or network.
// The phone's screens; a pad's are in Pad.swift. Runs from iOS 16.
// Launch with `-screen <name>`, `-dark 1`, `-scrolled 1`, and `-demo player|browse` to play the motion by itself.
import UIKit

// Spotify's green, brighter on dark. What is drawn on it is black, as Spotify does.
let accent = UIColor { UIColor(rgb: $0.userInterfaceStyle == .dark ? 0x1ED760 : 0x1DB954) }
let onAccent = UIColor.black

extension UIColor {
    convenience init(rgb: Int, _ a: CGFloat = 1) {
        self.init(red: CGFloat(rgb >> 16 & 255) / 255, green: CGFloat(rgb >> 8 & 255) / 255, blue: CGFloat(rgb & 255) / 255, alpha: a)
    }
}

struct Song { let title, artist, cover, time: String }
let album: [Song] = [
    ("裙下之臣", "4:25"), ("最後的嬉皮士", "3:33"), ("白玫瑰", "4:00"), ("黑擇明", "4:34"),
    ("富士山下", "4:19"), ("不如不見", "4:10"), ("心深傷透", "4:11"), ("解藥", "4:12"), ("沙龍", "4:01"), ("葡萄成熟時", "4:23"),
].map { Song(title: $0.0, artist: "陳奕迅", cover: "wgo", time: $0.1) }
let playing = album[4]

/// What a card or a row of the side bar opens.
struct Item: Equatable {
    enum Kind { case album, playlist, liked, artist }
    let name, cover: String
    var note = ""
    var kind = Kind.playlist
}
/// The album being played.
let thisAlbum = Item(name: "What's Going On...?", cover: "wgo", note: "陳奕迅", kind: .album)

let categories: [(name: String, color: Int, cover: String)] = [
    ("音乐", 0x2F6B5E, "admit"), ("播客", 0x006450, "question"), ("为你打造", 0x1E3264, "canto"), ("新歌热播", 0x608108, "stranger"),
    ("华语流行", 0x35506B, "wgo"), ("流行", 0x477D95, "admit"), ("排行榜", 0x8D67AB, "duo"), ("嘻哈", 0x4A4E5A, "canto"),
    ("情绪", 0x6B5B95, "stranger"), ("驾车", 0x2D46B9, "wgo"),
]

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

/// The cover of the liked songs, as on the desktop: a white heart on violet fading to mint.
private let likedArt = UIGraphicsImageRenderer(size: CGSize(width: 300, height: 300)).image { context in
    let colors = [UIColor(rgb: 0x450AF5).cgColor, UIColor(rgb: 0xC4EFD9).cgColor] as CFArray
    let fade = CGGradient(colorsSpace: nil, colors: colors, locations: nil)!
    context.cgContext.drawLinearGradient(fade, start: .zero, end: CGPoint(x: 300, y: 300), options: [])
    let heart = UIImage(systemName: "heart.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 110, weight: .semibold))!.withTintColor(.white)
    heart.draw(at: CGPoint(x: 150 - heart.size.width / 2, y: 150 - heart.size.height / 2))
}

func art(_ name: String) -> UIImage? { name == "liked" ? likedArt : UIImage(named: name) }

func cover(_ name: String, _ side: CGFloat? = nil, radius: CGFloat = 8) -> UIImageView {
    let v = UIImageView(image: art(name))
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

func sectionTitle(_ text: String, chevron: Bool = true) -> UIView {
    var views: [UIView] = [label(text, 22, .bold)]
    if chevron { views.append(symbol("chevron.right", 14, .secondaryLabel, .bold)) }
    views.append(UIView())
    return pad(stack(.horizontal, 6, views, align: .center))
}

func shelf(_ cards: [UIView], spacing: CGFloat = 12) -> UIScrollView {
    let scroll = Scroll()
    scroll.clipsToBounds = false
    scroll.showsHorizontalScrollIndicator = false
    let row = stack(.horizontal, spacing, cards, align: .top)
    row.translatesAutoresizingMaskIntoConstraints = false
    scroll.addSubview(row)
    NSLayoutConstraint.activate([
        row.topAnchor.constraint(equalTo: scroll.contentLayoutGuide.topAnchor),
        row.bottomAnchor.constraint(equalTo: scroll.contentLayoutGuide.bottomAnchor),
        row.leadingAnchor.constraint(equalTo: scroll.contentLayoutGuide.leadingAnchor, constant: 20),
        row.trailingAnchor.constraint(equalTo: scroll.contentLayoutGuide.trailingAnchor, constant: -20),
        row.heightAnchor.constraint(equalTo: scroll.frameLayoutGuide.heightAnchor),
    ])
    return scroll
}

func card(_ image: String, _ title: String, _ sub: String, side: CGFloat = 150, round: Bool = false) -> UIView {
    let s = stack(.vertical, 6, [cover(image, side, radius: round ? side / 2 : 10), label(title, 14, .semibold), label(sub, 12, .regular, .secondaryLabel)])
    s.arrangedSubviews[1].widthAnchor.constraint(equalToConstant: side).isActive = true
    if round { s.alignment = .center }
    return Press(s)
}

func grid(_ cells: [UIView], spacing: CGFloat) -> UIView {
    let rows = stride(from: 0, to: cells.count, by: 2).map { i -> UIView in
        let r = stack(.horizontal, spacing, [cells[i], i + 1 < cells.count ? cells[i + 1] : UIView()], align: .top)
        r.distribution = .fillEqually
        return r
    }
    return pad(stack(.vertical, spacing, rows))
}

func trackRow(_ s: Song, number: Int? = nil, showCover: Bool = true, current: Bool = false, trailing: String = "ellipsis", onDark: Bool = false) -> UIView {
    let main: UIColor = onDark ? .white : .label
    let dim: UIColor = onDark ? UIColor(white: 1, alpha: 0.6) : .secondaryLabel
    var views: [UIView] = []
    if let number {
        let n: UIView = current ? symbol("waveform", 15, accent) : label("\(number)", 15, .regular, dim)
        (n as? UILabel)?.textAlignment = .center
        fix(n, 22)
        views.append(n)
    }
    if showCover { views.append(cover(s.cover, 48, radius: 6)) }
    views.append(stack(.vertical, 2, [label(s.title, 16, current ? .semibold : .regular, current && !onDark ? accent : main), label(s.artist, 13, .regular, dim)]))
    views.append(symbol(trailing, 15, dim))
    let row = stack(.horizontal, 12, views, align: .center)
    fix(row, nil, 58)
    return pad(row)
}

func circle(_ text: String? = nil, _ icon: String? = nil) -> UIButton {
    var c = UIButton.Configuration.gray()
    c.cornerStyle = .capsule
    c.baseForegroundColor = .label
    let b = button(c, text, icon, pt: 16)
    fix(b, 36, 36)
    return b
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

/// The green round play button: glass from iOS 26.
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

func header(_ title: String, _ trailing: UIView) -> UIView {
    pad(stack(.horizontal, 12, [label(title, 32, .bold), UIView(), trailing], align: .center))
}

// A vertically scrolling page. A root page draws its own title row and, once scrolled, a small blurred bar.
class Page: UIViewController, UIScrollViewDelegate {
    var headerTitle: String? { nil }
    let bar = UIView()
    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        navigationController?.setNavigationBarHidden(headerTitle != nil, animated: animated)
    }
    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        if UserDefaults.standard.bool(forKey: "scrolled") { scroll.setContentOffset(CGPoint(x: 0, y: 230), animated: false) }
    }
    func scrollViewDidScroll(_ s: UIScrollView) {
        (tabBarController as? Tabs)?.scrolled(s)
        bar.alpha = s.contentOffset.y + s.adjustedContentInset.top > 0 ? 1 : 0
    }
    let scroll = Scroll()
    let content = stack(.vertical, 14, [])
    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        scroll.frame = view.bounds
        scroll.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        scroll.alwaysBounceVertical = true
        view.addSubview(scroll)
        content.translatesAutoresizingMaskIntoConstraints = false
        scroll.addSubview(content)
        NSLayoutConstraint.activate([
            content.topAnchor.constraint(equalTo: scroll.contentLayoutGuide.topAnchor, constant: 4),
            content.bottomAnchor.constraint(equalTo: scroll.contentLayoutGuide.bottomAnchor, constant: -20),
            content.leadingAnchor.constraint(equalTo: scroll.contentLayoutGuide.leadingAnchor),
            content.trailingAnchor.constraint(equalTo: scroll.contentLayoutGuide.trailingAnchor),
            content.widthAnchor.constraint(equalTo: scroll.frameLayoutGuide.widthAnchor),
        ])
        setContentScrollView(scroll)
        if #available(iOS 26.0, *) {
            scroll.topEdgeEffect.isHidden = true
            scroll.bottomEdgeEffect.isHidden = true
        }
        build()
        scroll.delegate = self
        guard headerTitle != nil else { return }
        bar.alpha = 0
        bar.backgroundColor = .systemBackground
        bar.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(bar)
        NSLayoutConstraint.activate([
            bar.topAnchor.constraint(equalTo: view.topAnchor), bar.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            bar.trailingAnchor.constraint(equalTo: view.trailingAnchor), bar.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
        ])
    }
    func build() {}
    func openAlbum() { navigationController?.pushViewController(Album(), animated: true) }
    func add(_ v: UIView...) { v.forEach(content.addArrangedSubview) }
}

// MARK: - Home

final class Home: Page {
    override var headerTitle: String? { "晚上好" }
    private var entered = false
    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        guard !entered else { return }
        content.arrangedSubviews.forEach { $0.alpha = 0; $0.transform = CGAffineTransform(translationX: 0, y: 34) }
    }
    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        guard !entered else { return }
        entered = true
        for (i, v) in content.arrangedSubviews.enumerated() {
            spring(0.65, damping: 0.82, delay: 0.055 * Double(i)) { v.alpha = 1; v.transform = .identity }
        }
    }
    override func build() {
        add(header("晚上好", circle("A")))

        let chips = ["全部", "音乐", "播客"].enumerated().map { i, t -> UIButton in
            var c: UIButton.Configuration = i == 0 ? .filled() : .gray()
            c.cornerStyle = .capsule
            c.buttonSize = .small
            c.contentInsets = .init(top: 7, leading: 16, bottom: 7, trailing: 16)
            c.baseForegroundColor = i == 0 ? onAccent : .label
            return button(c, t)
        }
        add(pad(stack(.horizontal, 8, chips + [UIView()])))

        let hero = UIView()
        hero.backgroundColor = UIColor(rgb: 0x1B242C)
        hero.layer.cornerRadius = 18
        hero.layer.cornerCurve = .continuous
        hero.clipsToBounds = true
        var play = UIButton.Configuration.filled()
        play.cornerStyle = .capsule
        play.baseForegroundColor = onAccent
        let info = stack(.vertical, 4, [
            label("每日推荐", 24, .bold, .white),
            label("陳奕迅、方大同、陶喆 等", 13, .regular, UIColor(white: 1, alpha: 0.7)),
            UIView(), stack(.horizontal, 0, [button(play, "播放", "play.fill", pt: 12), UIView()]),
        ])
        let art = cover("stranger", 132, radius: 10)
        art.transform = CGAffineTransform(rotationAngle: 0.07)
        let h = stack(.horizontal, 12, [info, art], align: .fill)
        h.translatesAutoresizingMaskIntoConstraints = false
        hero.addSubview(h)
        NSLayoutConstraint.activate([
            h.topAnchor.constraint(equalTo: hero.topAnchor, constant: 18), h.bottomAnchor.constraint(equalTo: hero.bottomAnchor, constant: -18),
            h.leadingAnchor.constraint(equalTo: hero.leadingAnchor, constant: 18), h.trailingAnchor.constraint(equalTo: hero.trailingAnchor, constant: -14),
        ])
        let heroPress = Press(hero)
        heroPress.depth = 0.97
        add(pad(heroPress))

        let shortcuts = [("喜欢的歌曲", ""), ("What's Going On...?", "wgo"), ("認了吧", "admit"), ("Stranger Under My Skin", "stranger")].map { name, img -> UIView in
            let art: UIView
            if img.isEmpty {
                let v = UIView(); v.backgroundColor = accent
                let heart = symbol("heart.fill", 20, onAccent)
                heart.translatesAutoresizingMaskIntoConstraints = false
                v.addSubview(heart)
                heart.centerXAnchor.constraint(equalTo: v.centerXAnchor).isActive = true
                heart.centerYAnchor.constraint(equalTo: v.centerYAnchor).isActive = true
                fix(v, 52, 52); art = v
            } else { art = cover(img, 52, radius: 0) }
            let tile = stack(.horizontal, 9, [art, label(name, 13, .semibold, .label, lines: 2)], align: .center)
            tile.backgroundColor = .secondarySystemBackground
            tile.layer.cornerRadius = 10
            tile.clipsToBounds = true
            return Press(tile) { [weak self] in self?.openAlbum() }
        }
        add(grid(shortcuts, spacing: 8))

        add(sectionTitle("为你打造"))
        add(shelf([card("duo", "每周新发现", "每周一更新"), card("canto", "Daily Mix 1", "陳奕迅、方大同"), card("stranger", "Daily Mix 2", "孫燕姿、蔡健雅")]))
        add(sectionTitle("最近播放"))
        add(shelf([card("wgo", "What's Going On...?", "陳奕迅"), card("question", "?", "陳奕迅"), card("duo", "DUO 演唱会", "陳奕迅")]))
    }
}

// MARK: - Library

final class Library: Page {
    override var headerTitle: String? { "音乐库" }
    override func build() {
        add(header("音乐库", circle(nil, "plus")))
        let rows = [("music.note.list", "歌单", "12"), ("music.mic", "艺人", "6"), ("square.stack", "专辑", "9"), ("heart", "喜欢的歌曲", "238"), ("antenna.radiowaves.left.and.right", "播客", "3")]
        let list = stack(.vertical, 0, rows.enumerated().map { i, r in
            let icon = symbol(r.0, 20, accent, .medium); fix(icon, 30)
            let row = stack(.horizontal, 14, [icon, label(r.1, 20), UIView(), label(r.2, 15, .regular, .secondaryLabel), symbol("chevron.right", 13, .tertiaryLabel)], align: .center)
            fix(row, nil, 52)
            let line = UIView(); line.backgroundColor = .separator; fix(line, nil, 1 / 3)
            return i == rows.count - 1 ? row : stack(.vertical, 0, [row, pad(line, 22)])
        })
        add(pad(list))
        add(sectionTitle("最近添加", chevron: false))
        let items = [("wgo", "What's Going On...?", "专辑 · 陳奕迅"), ("admit", "認了吧", "专辑 · 陳奕迅"), ("stranger", "Stranger Under My Skin", "专辑 · 陳奕迅"), ("canto", "廣東精選", "专辑 · 陳奕迅")]
        add(grid(items.map { item in Press(stack(.vertical, 5, [cover(item.0, nil, radius: 10), label(item.1, 14, .semibold), label(item.2, 12, .regular, .secondaryLabel)])) { [weak self] in self?.openAlbum() } }, spacing: 14))
    }
}

// MARK: - Search

final class Search: Page {
    override var headerTitle: String? { "搜索" }
    override func build() {
        add(header("搜索", circle("A")))
        let field = UISearchBar()
        field.searchBarStyle = .minimal
        field.placeholder = "歌曲、艺人、专辑、播客"
        add(pad(field, 12))
        add(pad(label("浏览全部", 17, .semibold)))
        add(grid(categories.map { name, rgb, img in
            let tile = UIView()
            tile.backgroundColor = UIColor(rgb: rgb)
            tile.layer.cornerRadius = 12
            tile.layer.cornerCurve = .continuous
            tile.clipsToBounds = true
            fix(tile, nil, 100)
            let art = cover(img, 66, radius: 6)
            art.transform = CGAffineTransform(rotationAngle: 0.42)
            let t = label(name, 17, .bold, .white)
            for v in [art, t] { v.translatesAutoresizingMaskIntoConstraints = false; tile.addSubview(v) }
            NSLayoutConstraint.activate([
                t.topAnchor.constraint(equalTo: tile.topAnchor, constant: 12), t.leadingAnchor.constraint(equalTo: tile.leadingAnchor, constant: 12),
                art.trailingAnchor.constraint(equalTo: tile.trailingAnchor, constant: 8), art.bottomAnchor.constraint(equalTo: tile.bottomAnchor, constant: 8),
            ])
            return Press(tile)
        }, spacing: 12))
    }
}

// MARK: - Album

/// An album, a playlist or an artist, under the system's bar. A pad held sideways keeps the cover and
/// buttons on the left while only the tracks scroll.
final class Album: Page {
    let item: Item
    private let desk: Desk?
    private var wide: Bool { desk != nil }
    private var art = UIImageView()
    private var artSide: NSLayoutConstraint!
    private var head = UIStackView()
    private var beside = false
    private let dock = playButton(54)
    private var docked = false
    private let shuffle = Toggle("shuffle", 24, on: true, idle: .secondaryLabel)
    private let play = playButton(68)
    private var player: Player? { (view.window?.rootViewController as? Root)?.player }
    init(_ item: Item = thisAlbum, on desk: Desk? = nil) {
        self.item = item; self.desk = desk
        super.init(nibName: nil, bundle: nil)
    }
    required init?(coder: NSCoder) { fatalError() }
    private func float(_ show: Bool) {
        guard show != docked else { return }
        docked = show
        spring(0.45, damping: 0.65) {
            self.dock.alpha = show ? 1 : 0
            self.dock.transform = show ? .identity : CGAffineTransform(translationX: 0, y: 14).scaledBy(x: 0.4, y: 0.4)
        }
    }
    private lazy var barTitle = label(item.name, 16, .semibold)
    override func viewIsAppearing(_ animated: Bool) {
        super.viewIsAppearing(animated)
        sync()
    }
    /// The buttons say what the player is doing.
    @objc private func sync() {
        guard let player else { return }
        shuffle.set(player.shuffle)
        let playing = item == thisAlbum && player.isPlaying
        for (button, pt) in [(play, 26.0), (dock, 20.0)] {
            button.configuration?.image = UIImage(systemName: playing ? "pause.fill" : "play.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: pt, weight: .bold))
            button.accessibilityLabel = playing ? "暂停" : "播放"
        }
    }
    override func scrollViewDidScroll(_ s: UIScrollView) {
        super.scrollViewDidScroll(s)
        // Beside the tracks the cover and buttons never leave, so nothing has to stand in for them.
        let y = beside ? 0 : s.contentOffset.y + s.adjustedContentInset.top
        let p = min(1, max(0, y / 232))
        let scale = y < 0 ? 1 - y / 460 : 1 - 0.4 * p
        art.transform = CGAffineTransform(translationX: 0, y: y < 0 ? y / 2 : 116 * (1 - scale)).scaledBy(x: scale, y: scale)
        art.alpha = 1 - p
        barTitle.alpha = min(1, max(0, (y - 230) / 40))
        // Once the big button has gone under the bar, a small one takes its place.
        float(!beside && y > (wide ? max(head.frame.maxY, 330) - 20 : 330))
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        guard wide else { return }
        let window = view.window?.bounds.size ?? view.bounds.size
        // The side bar may lie over the page: what is left of it is the safe area.
        let safe = view.safeAreaInsets, width = view.bounds.width - safe.left - safe.right
        let now = window.width > window.height && width >= 700
        if now != beside { place(beside: now) }
        artSide.constant = beside ? min(280, view.bounds.height - 320) : 232
        if item.kind == .artist { art.layer.cornerRadius = artSide.constant / 2 }
        let left: CGFloat = beside ? 340 : 0
        scroll.frame = CGRect(x: safe.left + left, y: 0, width: width - left, height: view.bounds.height)
    }

    private func place(beside new: Bool) {
        beside = new
        head.removeFromSuperview()
        if beside {
            view.addSubview(head)
            NSLayoutConstraint.activate([
                head.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor, constant: 8),
                head.leadingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.leadingAnchor), head.widthAnchor.constraint(equalToConstant: 340),
            ])
        } else {
            content.insertArrangedSubview(head, at: 0)
        }
        scrollViewDidScroll(scroll)
    }

    private var songs: [Song] {
        guard item != thisAlbum else { return album }
        // Made up, but the same each time the page is opened.
        let start = item.name.unicodeScalars.reduce(0) { $0 + Int($1.value) }
        let covers = ["duo", "canto", "stranger", "admit", "hits", "rnb", "top", "mint"]
        return album.indices.map { i in
            let song = album[(i + start) % album.count]
            return Song(title: song.title, artist: song.artist, cover: item.kind == .album ? item.cover : covers[(i + start) % covers.count], time: song.time)
        }
    }
    /// The page lives under the system's bar, its title showing there once the cover has gone.
    private func dressBar() {
        // The bar resets the alpha of its title view, so the label that fades sits inside one.
        barTitle.alpha = 0
        let title = UIStackView(arrangedSubviews: [barTitle])
        navigationItem.titleView = title
        solidWhenScrolled(navigationItem)
        navigationItem.largeTitleDisplayMode = .never
        navigationItem.rightBarButtonItem = UIBarButtonItem(image: UIImage(systemName: "ellipsis"), menu: UIMenu(children: [UIAction(title: "分享") { _ in }]))
        // On a phone the cover sits between the bar's two buttons instead of under them.
        if !wide { additionalSafeAreaInsets.top = -(navigationController?.navigationBar.frame.height ?? 44) }
    }

    override func build() {
        scroll.delegate = self
        // A pad's frame is set by hand, to leave the left column free.
        if wide { scroll.autoresizingMask = [] }
        dressBar()
        NotificationCenter.default.addObserver(self, selector: #selector(sync), name: .playback, object: nil)
        art = cover(item.cover, nil, radius: 12)
        artSide = art.widthAnchor.constraint(equalToConstant: 232)
        artSide.isActive = true
        if item.kind == .artist { art.layer.cornerRadius = 116 }
        let (who, what) = switch item.kind {
        case .album: (item.note, "专辑 · 2006 · 10 首歌曲")
        case .playlist: ("为你打造", "歌单 · 10 首歌曲")
        case .liked: ("收藏", "歌单 · 238 首歌曲")
        case .artist: ("艺人", "241 万位月听众")
        }
        let by = label(who, 19, .medium, accent)
        let header = stack(.vertical, 4, [art, label(item.name, 23, .bold), by, label(what, 12, .medium, .secondaryLabel)], align: .center)
        header.setCustomSpacing(18, after: art)
        // Icons alone: keep, play, shuffle.
        let saved = Toggle("checkmark.circle.fill", 26, off: "plus.circle", on: true, dot: false, idle: .secondaryLabel)
        saved.accessibilityLabel = "收藏"
        shuffle.accessibilityLabel = "随机播放"
        shuffle.tap = { [weak self] in self?.player?.flip("shuffle") }
        play.addAction(UIAction { [weak self] _ in self?.player?.togglePlay() }, for: .touchUpInside)
        let row = stack(.vertical, 0, [stack(.horizontal, 36, [saved, play, shuffle], align: .center)], align: .center)
        head = stack(.vertical, 14, [pad(header), pad(row)])
        add(head)
        dock.addAction(UIAction { [weak self] _ in self?.player?.togglePlay() }, for: .touchUpInside)
        dock.alpha = 0
        dock.transform = CGAffineTransform(scaleX: 0.4, y: 0.4)
        dock.layer.shadowOpacity = 0.25
        dock.layer.shadowRadius = 10
        dock.layer.shadowOffset = CGSize(width: 0, height: 4)
        dock.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(dock)
        NSLayoutConstraint.activate([
            dock.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -16),
            // Just under the bar. A phone's safe area was pulled up beneath it, hence the offset.
            dock.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor, constant: wide ? 8 : 62),
        ])
        add(stack(.vertical, 0, songs.enumerated().map { i, song in
            let p = Press(trackRow(song, number: item.kind == .album ? i + 1 : nil, showCover: item.kind != .album, current: song.title == playing.title))
            p.depth = 0.97
            return p
        }))
        guard item.kind == .album || item.kind == .artist else { return }
        let title = item.kind == .album ? "陳奕迅的更多专辑" : "专辑"
        if let desk { add(pad(desk.more(title))); return }
        add(sectionTitle(title))
        add(shelf([card("admit", "認了吧", "2007"), card("stranger", "Stranger Under My Skin", "2010"), card("question", "?", "2011")]))
    }
}

// MARK: - Mini player (the tab bar's bottom accessory)

final class MiniPlayer: UIView, UIGestureRecognizerDelegate {
    let art = cover(playing.cover, 32, radius: 7)
    private let title = label(playing.title, 14, .semibold), artist = label(playing.artist, 11, .regular, .secondaryLabel)
    private let state = symbol("pause.fill", 19)
    var open: (() -> Void)?, toggle: (() -> Void)?, forward: (() -> Void)?
    private weak var skipButton: UIView?
    override func layoutSubviews() {
        super.layoutSubviews()
        skipButton?.isHidden = bounds.width < 290
    }
    init() {
        super.init(frame: .zero)
        let play = Press(state) { [weak self] in self?.toggle?() }
        let forward = Press(symbol("forward.fill", 17)) { [weak self] in self?.forward?() }
        for button in [play, forward] { button.depth = 0.75; fix(button, 36, 40) }
        skipButton = forward
        let row = stack(.horizontal, 10, [art, stack(.vertical, 0, [title, artist]), play, forward], align: .center)
        row.translatesAutoresizingMaskIntoConstraints = false
        addSubview(row)
        NSLayoutConstraint.activate([
            row.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 14), row.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -8),
            row.centerYAnchor.constraint(equalTo: centerYAnchor),
        ])
        let tap = UITapGestureRecognizer(target: self, action: #selector(tapped))
        tap.delegate = self
        addGestureRecognizer(tap)
    }
    // Taps on the two buttons are theirs, not a request to open the player.
    func gestureRecognizer(_ g: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool { !(touch.view is Press) }
    required init?(coder: NSCoder) { fatalError() }
    @objc private func tapped() { open?() }
    func show(_ song: Song, playing: Bool) {
        art.image = UIImage(named: song.cover)
        title.text = song.title
        artist.text = song.artist
        swapSymbol(state, playing ? "pause.fill" : "play.fill", 19)
    }
}

// MARK: - Track menu

final class TrackMenu: UIViewController {
    override func viewDidLoad() {
        super.viewDidLoad()
        let head = stack(.horizontal, 12, [cover(playing.cover, 56), stack(.vertical, 2, [label(playing.title, 17, .semibold), label("陳奕迅 · What's Going On...?", 13, .regular, .secondaryLabel)])], align: .center)
        let items = [("text.line.first.and.arrowtriangle.forward", "下一首播放"), ("text.line.last.and.arrowtriangle.forward", "加入待播清单"), ("dot.radiowaves.left.and.right", "开始电台"), ("plus.circle", "添加到歌单"), ("square.stack", "查看专辑"), ("music.mic", "查看艺人"), ("square.and.arrow.up", "分享")]
        let rows = stack(.vertical, 0, items.map { icon, t in
            let i = symbol(icon, 19, accent, .medium); fix(i, 30)
            let r = stack(.horizontal, 14, [i, label(t, 17), UIView()], align: .center)
            fix(r, nil, 48)
            return r
        })
        let all = stack(.vertical, 14, [head, rows])
        all.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(all)
        NSLayoutConstraint.activate([
            all.topAnchor.constraint(equalTo: view.topAnchor, constant: 28),
            all.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: 24),
            all.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -24),
        ])
    }
}

// MARK: - App

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        let args = UserDefaults.standard
        let screen = args.string(forKey: "screen") ?? "home"
        let window = UIWindow(windowScene: scene as! UIWindowScene)
        window.tintColor = accent
        window.overrideUserInterfaceStyle = args.bool(forKey: "dark") ? .dark : .light

        func nav(_ root: UIViewController) -> UINavigationController { UINavigationController(rootViewController: root) }
        let library = nav(Library())
        let tabs = Tabs()
        tabs.setPages(nav(Home()), library, nav(Search()))
        let root = Root(tabs)
        window.rootViewController = root
        window.makeKeyAndVisible()
        self.window = window

        // A pad's pages open once the window has its width.
        after(0.3) { if root.wide { root.desk.open(screen: screen) } }
        switch screen {
        case "library": tabs.select(1)
        case "search": tabs.select(2)
        case "album":
            tabs.select(1)
            library.pushViewController(Album(), animated: false)
        case "playing", "lyrics", "queue":
            after(0.4) {
                root.player.show(animated: false)
                if screen != "playing" { root.player.show(mode: screen == "lyrics" ? .lyrics : .queue, animated: false) }
            }
        case "menu":
            tabs.select(1)
            library.pushViewController(Album(), animated: false)
            let m = TrackMenu()
            m.sheetPresentationController?.detents = [.custom { _ in 470 }]
            m.sheetPresentationController?.prefersGrabberVisible = true
            tabs.present(m, animated: false)
        default: break
        }
        if let demo = args.string(forKey: "demo") { run(demo, root, library) }
    }

    /// Plays the motion with no finger, for recording.
    private func run(_ demo: String, _ root: Root, _ library: UINavigationController) {
        func press(_ v: Press?) {
            v?.isHighlighted = true
            after(0.22) { v?.isHighlighted = false }
        }
        func presses(in v: UIView) -> [Press] { (v as? Press).map { [$0] } ?? v.subviews.flatMap(presses) }
        let player = root.player
        let steps: [(Double, () -> Void)]
        if demo == "player" {
            steps = [
                (1.2, { player.show() }), (1.4, { player.togglePlay() }), (1.0, { player.togglePlay() }), (0.9, { player.like() }),
                (0.6, { player.like() }), (0.9, { player.show(mode: .lyrics) }), (6.4, { player.show(mode: .queue) }),
                (1.0, { player.flip("repeat") }), (0.7, { player.flip("shuffle") }), (1.0, { player.show(mode: .cover) }),
                (1.0, { player.skip(1) }), (1.2, { player.skip(1) }), (1.4, { player.close() }),
            ]
        } else {
            let home = root.tabs.pages[0].view!
            steps = [
                (1.8, { press(presses(in: home).first) }), (0.8, { press(presses(in: home).dropFirst(2).first) }),
                (0.9, { root.tabs.select(1) }), (0.8, { library.pushViewController(Album(), animated: true) }),
            ] + [(1.2, {
                guard let page = library.topViewController as? Album else { return }
                UIView.animate(withDuration: 1.6, delay: 0, options: .curveEaseInOut) {
                    page.scroll.contentOffset.y += 300
                    page.scrollViewDidScroll(page.scroll)
                }
            }), (2.2, { library.popViewController(animated: true) }), (0.9, { root.tabs.select(0) })]
        }
        var at = 0.0
        for (wait, step) in steps {
            at += wait
            after(at, step)
        }
    }
}

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(_ app: UIApplication, configurationForConnecting session: UISceneSession, options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let c = UISceneConfiguration(name: nil, sessionRole: session.role)
        c.delegateClass = SceneDelegate.self
        return c
    }
}
