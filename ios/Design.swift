// MySpotify iOS design prototype: real UIKit, fake data. For review only, no playback or network.
// Runs from iOS 16. Launch with `-screen <name>`, `-dark 1`, `-scrolled 1`, and `-demo player|browse` to play the motion by itself.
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

struct Playlist { let name, cover: String }
let playlists = [
    ("每周新发现", "duo"), ("Daily Mix 1", "canto"), ("Daily Mix 2", "stranger"), ("廣東精選", "admit"),
    ("通勤路上", "hits"), ("睡前", "rnb"), ("K 歌金曲", "top"), ("周末放空", "mint"),
].map { Playlist(name: $0.0, cover: $0.1) }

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

func cover(_ name: String, _ side: CGFloat? = nil, radius: CGFloat = 8) -> UIImageView {
    let v = UIImageView(image: UIImage(named: name))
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

/// A row of cards to swipe along: 150pt on a phone, in a wider window as wide as the columns of a grid.
final class Shelf: Scroll {
    private var widths: [NSLayoutConstraint] = []

    init(_ items: [(image: String, title: String, sub: String)]) {
        super.init(frame: .zero)
        clipsToBounds = false
        showsHorizontalScrollIndicator = false
        let row = stack(.horizontal, 12, items.map { item in
            let card = stack(.vertical, 6, [cover(item.image, nil, radius: 10), label(item.title, 14, .semibold), label(item.sub, 12, .regular, .secondaryLabel)])
            widths.append(card.widthAnchor.constraint(equalToConstant: 150))
            return Press(card)
        }, align: .top)
        row.translatesAutoresizingMaskIntoConstraints = false
        addSubview(row)
        NSLayoutConstraint.activate(widths + [
            row.topAnchor.constraint(equalTo: contentLayoutGuide.topAnchor),
            row.bottomAnchor.constraint(equalTo: contentLayoutGuide.bottomAnchor),
            row.leadingAnchor.constraint(equalTo: contentLayoutGuide.leadingAnchor, constant: 20),
            row.trailingAnchor.constraint(equalTo: contentLayoutGuide.trailingAnchor, constant: -20),
            row.heightAnchor.constraint(equalTo: frameLayoutGuide.heightAnchor),
        ])
    }
    required init?(coder: NSCoder) { fatalError() }

    override func layoutSubviews() {
        let room = bounds.width - 40
        let n = floor((room + 12) / 182)
        let side = bounds.width < 600 ? 150 : floor((room - (n - 1) * 12) / n)
        if widths.first?.constant != side { widths.forEach { $0.constant = side } }
        super.layoutSubviews()
    }
}

/// Cells in equal columns, as many as fit with none narrower than `min`. A phone's width gets `few`.
final class Grid: UIStackView {
    private let cells: [UIView]
    private let across, min: CGFloat
    private let few, most: Int
    private var columns = 0
    var changed: ((Int) -> Void)?

    init(_ cells: [UIView], spacing: CGFloat, across: CGFloat? = nil, min: CGFloat = 170, few: Int = 2, most: Int = 6) {
        self.cells = cells; self.across = across ?? spacing; self.min = min; self.few = few; self.most = most
        super.init(frame: .zero)
        axis = .vertical
        self.spacing = spacing
        arrange(few)
    }
    required init(coder: NSCoder) { fatalError() }

    private func arrange(_ n: Int) {
        guard n != columns else { return }
        columns = n
        arrangedSubviews.forEach { $0.removeFromSuperview() }
        for i in stride(from: 0, to: cells.count, by: n) {
            let row = stack(.horizontal, across, (i..<i + n).map { $0 < cells.count ? cells[$0] : UIView() }, align: .top)
            row.distribution = .fillEqually
            addArrangedSubview(row)
        }
        changed?(n)
    }

    override func layoutSubviews() {
        arrange(bounds.width < 560 ? few : Swift.max(few, Swift.min(most, Int((bounds.width + across) / (min + across)))))
        super.layoutSubviews()
    }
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

func header(_ title: String, _ trailing: UIView) -> UIView {
    pad(stack(.horizontal, 12, [label(title, 32, .bold), UIView(), trailing], align: .center))
}

/// A row that says how wide it is each time it is laid out.
final class Sized: UIStackView {
    var resized: ((CGFloat) -> Void)?
    override func layoutSubviews() {
        resized?(bounds.width)
        super.layoutSubviews()
    }
}

// A vertically scrolling page. A root page draws its own title row and, once scrolled, covers the status bar.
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
        let art = cover("stranger", nil, radius: 10)
        art.transform = CGAffineTransform(rotationAngle: 0.07)
        // A wide window has room for two more covers beside the one.
        let more = [("canto", -0.05), ("duo", 0.03)].map { name, turn in
            let v = cover(name, nil, radius: 10)
            v.transform = CGAffineTransform(rotationAngle: turn)
            return v
        }
        let h = Sized(arrangedSubviews: [info] + more + [art])
        h.spacing = 12
        h.translatesAutoresizingMaskIntoConstraints = false
        hero.addSubview(h)
        NSLayoutConstraint.activate([
            h.topAnchor.constraint(equalTo: hero.topAnchor, constant: 18), h.bottomAnchor.constraint(equalTo: hero.bottomAnchor, constant: -18),
            h.leadingAnchor.constraint(equalTo: hero.leadingAnchor, constant: 18), h.trailingAnchor.constraint(equalTo: hero.trailingAnchor, constant: -14),
        ])
        let sides = (more + [art]).map { $0.widthAnchor.constraint(equalToConstant: 132) }
        NSLayoutConstraint.activate(sides)
        h.resized = { width in
            let wide = width >= 560
            // Only on a change: a stack view counts repeated hides and then wants as many shows.
            more.forEach { if $0.isHidden == wide { $0.isHidden = !wide } }
            sides.forEach { $0.constant = wide ? 156 : 132 }
        }
        h.resized?(0)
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
        add(pad(Grid(shortcuts, spacing: 8, most: 4)))

        add(sectionTitle("为你打造"))
        add(Shelf([
            ("duo", "每周新发现", "每周一更新"), ("canto", "Daily Mix 1", "陳奕迅、方大同"), ("stranger", "Daily Mix 2", "孫燕姿、蔡健雅"),
            ("hits", "Daily Mix 3", "孫燕姿、陶喆"), ("top", "发现新歌", "为你推荐"), ("next", "年度回顾", "你的 2026"),
        ]))
        add(sectionTitle("最近播放"))
        add(Shelf([
            ("wgo", "What's Going On...?", "陳奕迅"), ("question", "?", "陳奕迅"), ("duo", "DUO 演唱会", "陳奕迅"),
            ("admit", "認了吧", "陳奕迅"), ("canto", "廣東精選", "陳奕迅"), ("rnb", "Groovin' R&B", "Spotify"),
        ]))
    }
}

// MARK: - Library

final class Library: Page {
    override var headerTitle: String? { "音乐库" }
    override func build() {
        add(header("音乐库", circle(nil, "plus")))
        let rows = [("music.note.list", "歌单", "12"), ("music.mic", "艺人", "6"), ("square.stack", "专辑", "9"), ("heart", "喜欢的歌曲", "238"), ("antenna.radiowaves.left.and.right", "播客", "3")]
        var lines: [UIView] = []
        let list = Grid(rows.map { r in
            let icon = symbol(r.0, 20, accent, .medium); fix(icon, 30)
            let row = stack(.horizontal, 14, [icon, label(r.1, 20), UIView(), label(r.2, 15, .regular, .secondaryLabel), symbol("chevron.right", 13, .tertiaryLabel)], align: .center)
            fix(row, nil, 52)
            let line = UIView(); line.backgroundColor = .separator; fix(line, nil, 1 / 3)
            lines.append(pad(line, 22))
            return stack(.vertical, 0, [row, lines[lines.count - 1]])
        }, spacing: 0, across: 24, min: 280, few: 1)
        // One under the other, the last row needs no line.
        list.changed = { if let last = lines.last, last.isHidden != ($0 == 1) { last.isHidden = $0 == 1 } }
        list.changed?(1)
        add(pad(list))
        add(sectionTitle("最近添加", chevron: false))
        let items = [("wgo", "What's Going On...?"), ("admit", "認了吧"), ("stranger", "Stranger Under My Skin"), ("canto", "廣東精選"), ("question", "?"), ("duo", "DUO 演唱会")]
            .map { ($0.0, $0.1, "专辑 · 陳奕迅") }
            + [("hits", "Hot Hits Japan"), ("top", "Today's Top Hits"), ("rnb", "Groovin' R&B"), ("mint", "mint")].map { ($0.0, $0.1, "歌单 · Spotify") }
        add(pad(Grid(items.map { item in Press(stack(.vertical, 5, [cover(item.0, nil, radius: 10), label(item.1, 14, .semibold), label(item.2, 12, .regular, .secondaryLabel)])) { [weak self] in self?.openAlbum() } }, spacing: 14)))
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
        let cats: [(String, Int, String)] = [
            ("音乐", 0x2F6B5E, "admit"), ("播客", 0x006450, "question"), ("为你打造", 0x1E3264, "canto"), ("新歌热播", 0x608108, "stranger"),
            ("华语流行", 0x35506B, "wgo"), ("流行", 0x477D95, "admit"), ("排行榜", 0x8D67AB, "duo"), ("嘻哈", 0x4A4E5A, "canto"),
            ("情绪", 0x6B5B95, "stranger"), ("驾车", 0x2D46B9, "wgo"),
        ]
        add(pad(Grid(cats.map { name, rgb, img in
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
        }, spacing: 12)))
    }
}

// MARK: - Album

/// An album, or a playlist from the side bar. In a wide window held sideways the cover and the
/// buttons stay on the left and only the tracks scroll.
final class Album: Page {
    let list: Playlist?
    private let art: UIImageView
    private var artSide: NSLayoutConstraint!
    private var head = UIStackView()
    private var beside = false
    private let dock = UIButton()
    private var docked = false
    private let barTitle: UILabel

    init(_ list: Playlist? = nil) {
        self.list = list
        art = cover(list?.cover ?? "wgo", nil, radius: 12)
        barTitle = label(list?.name ?? "What's Going On...?", 16, .semibold)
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
    override func scrollViewDidScroll(_ s: UIScrollView) {
        super.scrollViewDidScroll(s)
        // Beside the tracks the cover and buttons never leave, so nothing has to stand in for them.
        let y = beside ? 0 : s.contentOffset.y + s.adjustedContentInset.top
        let p = min(1, max(0, y / 232))
        let scale = y < 0 ? 1 - y / 460 : 1 - 0.4 * p
        art.transform = CGAffineTransform(translationX: 0, y: y < 0 ? y / 2 : 116 * (1 - scale)).scaledBy(x: scale, y: scale)
        art.alpha = 1 - p
        barTitle.alpha = min(1, max(0, (y - 230) / 40))
        float(y > 330)
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let window = view.window?.bounds.size ?? view.bounds.size
        let now = window.width > window.height && view.bounds.width >= 700 && view.bounds.height >= 600
        // The cover sits between the bar's two buttons instead of under them; a column of its own starts below the bar.
        let top = now ? 0 : -(navigationController?.navigationBar.frame.height ?? 44)
        if additionalSafeAreaInsets.top != top { additionalSafeAreaInsets.top = top }
        if now != beside { place(beside: now) }
        artSide.constant = beside ? min(280, view.bounds.height - 420) : 232
        let left: CGFloat = beside ? 340 : 0
        scroll.frame = CGRect(x: left, y: 0, width: view.bounds.width - left, height: view.bounds.height)
    }

    private func place(beside new: Bool) {
        beside = new
        head.removeFromSuperview()
        if beside {
            view.addSubview(head)
            NSLayoutConstraint.activate([
                head.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor, constant: 8),
                head.leadingAnchor.constraint(equalTo: view.leadingAnchor), head.widthAnchor.constraint(equalToConstant: 340),
            ])
        } else {
            content.insertArrangedSubview(head, at: 0)
        }
        scrollViewDidScroll(scroll)
    }

    private var songs: [Song] {
        guard let list, let start = playlists.firstIndex(where: { $0.name == list.name }) else { return album }
        let covers = playlists.map(\.cover)
        return album.indices.map { i in
            let song = album[(i + start) % album.count]
            return Song(title: song.title, artist: song.artist, cover: covers[(i + start) % covers.count], time: song.time)
        }
    }

    override func build() {
        scroll.delegate = self
        // The frame is set by hand, to leave the left column free.
        scroll.autoresizingMask = []
        barTitle.alpha = 0
        navigationItem.titleView = barTitle
        let clear = UINavigationBarAppearance(), solid = UINavigationBarAppearance()
        clear.configureWithTransparentBackground()
        solid.configureWithOpaqueBackground()
        solid.shadowColor = .clear
        navigationItem.scrollEdgeAppearance = clear
        navigationItem.standardAppearance = solid
        navigationItem.compactAppearance = solid
        navigationItem.largeTitleDisplayMode = .never
        navigationItem.rightBarButtonItem = UIBarButtonItem(image: UIImage(systemName: "ellipsis"), menu: UIMenu(children: [UIAction(title: "分享") { _ in }]))
        artSide = art.widthAnchor.constraint(equalToConstant: 232)
        artSide.isActive = true
        let by = label(list == nil ? "陳奕迅" : "为你打造", 19, .medium, accent)
        let header = stack(.vertical, 4, [art, label(barTitle.text ?? "", 23, .bold), by, label(list == nil ? "专辑 · 2006 · 10 首歌曲" : "歌单 · 10 首歌曲", 12, .medium, .secondaryLabel)], align: .center)
        header.setCustomSpacing(18, after: art)
        var main = UIButton.Configuration.filled(); main.cornerStyle = .capsule; main.buttonSize = .large; main.baseForegroundColor = onAccent
        var alt = UIButton.Configuration.gray(); alt.cornerStyle = .capsule; alt.buttonSize = .large; alt.baseForegroundColor = accent
        // Tight at the sides, so that both titles keep to one line in the narrow left column.
        for c in [\UIButton.Configuration.contentInsets.leading, \.contentInsets.trailing] { main[keyPath: c] = 8; alt[keyPath: c] = 8 }
        let both = stack(.horizontal, 12, [button(main, "播放", "play.fill"), button(alt, "随机播放", "shuffle")])
        both.distribution = .fillEqually
        let saved = icon("checkmark.circle.fill", 28, accent)
        let buttons = stack(.horizontal, 12, [both, saved], align: .center)
        // As wide as the page on a phone, no wider than this on a larger screen.
        let row = stack(.vertical, 0, [buttons], align: .center)
        let full = buttons.widthAnchor.constraint(equalTo: row.widthAnchor)
        full.priority = .defaultHigh
        NSLayoutConstraint.activate([full, buttons.widthAnchor.constraint(lessThanOrEqualToConstant: 440)])
        head = stack(.vertical, 14, [pad(header), pad(row)])
        add(head)
        var c = UIButton.Configuration.filled()
        c.cornerStyle = .capsule
        c.baseForegroundColor = onAccent
        c.image = UIImage(systemName: "play.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 20, weight: .bold))
        dock.configuration = c
        dock.alpha = 0
        dock.transform = CGAffineTransform(scaleX: 0.4, y: 0.4)
        dock.layer.shadowOpacity = 0.25
        dock.layer.shadowRadius = 10
        dock.layer.shadowOffset = CGSize(width: 0, height: 4)
        dock.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(dock)
        fix(dock, 54, 54)
        NSLayoutConstraint.activate([
            dock.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -16),
            // Just under the bar. The safe area was pulled up beneath it, hence the offset.
            dock.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor, constant: 62),
        ])
        add(stack(.vertical, 0, songs.enumerated().map { i, song in
            let p = Press(trackRow(song, number: list == nil ? i + 1 : nil, showCover: list != nil, current: song.title == playing.title))
            p.depth = 0.97
            return p
        }))
        guard list == nil else { return }
        add(sectionTitle("陳奕迅的更多专辑"))
        add(Shelf([("admit", "認了吧", "2007"), ("stranger", "Stranger Under My Skin", "2010"), ("question", "?", "2011")]))
    }
}

// MARK: - Mini player (the tab bar's bottom accessory, or the play bar of a wide window)

final class MiniPlayer: UIView, UIGestureRecognizerDelegate {
    let art: UIImageView
    private let title = label(playing.title, 14, .semibold), artist = label(playing.artist, 11, .regular, .secondaryLabel)
    private let state = symbol("pause.fill", 19)
    var open: (() -> Void)?, toggle: (() -> Void)?, forward: (() -> Void)?
    private weak var skipButton: UIView?
    override func layoutSubviews() {
        super.layoutSubviews()
        skipButton?.isHidden = bounds.width < 290
    }
    init(art side: CGFloat = 32) {
        art = cover(playing.cover, side, radius: 7)
        super.init(frame: .zero)
        if side > 32 {
            title.font = .systemFont(ofSize: 15, weight: .semibold)
            artist.font = .systemFont(ofSize: 12)
        }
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
