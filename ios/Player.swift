// The player: it grows out of the mini player, follows the finger back into it, and switches
// between cover, lyrics and queue with the one cover flying between its two places.
import UIKit

let queue: [Song] = [
    playing,
    Song(title: "淘汰", artist: "陳奕迅", cover: "admit", time: "4:44"),
    Song(title: "十年", artist: "陳奕迅", cover: "stranger", time: "3:25"),
    Song(title: "愛情轉移", artist: "陳奕迅", cover: "canto", time: "4:18"),
]

private func mix(_ a: CGFloat, _ b: CGFloat, _ t: CGFloat) -> CGFloat { a + (b - a) * t }
private func mix(_ a: CGRect, _ b: CGRect, _ t: CGFloat) -> CGRect {
    CGRect(x: mix(a.minX, b.minX, t), y: mix(a.minY, b.minY, t), width: mix(a.width, b.width, t), height: mix(a.height, b.height, t))
}

// MARK: - Root: the pages, and the player over them

extension UIView {
    /// The height iPadOS's window controls take at the top of a window that does not fill the screen.
    var windowControls: CGFloat {
        // Only an iPad has them: an iPhone's rounded corners would otherwise count as well.
        guard #available(iOS 26.0, *), UIDevice.current.userInterfaceIdiom == .pad, let window else { return 0 }
        return max(0, window.edgeInsets(for: .safeArea(cornerAdaptation: .vertical)).top - window.safeAreaInsets.top)
    }
}

/// Holds the phone's tabs and the pad's desk, one of them showing, and the player over both.
final class Root: UIViewController {
    let tabs: Tabs
    let player = Player()
    private(set) lazy var desk = Desk(player)
    /// What sinks back under the player.
    let shell = UIView()
    private let dim = UIView()
    /// A window wide and tall enough for the pad's layout; a phone held sideways is not.
    private(set) var wide = false
    /// The page last handed to the phone's tabs.
    private var handed = Route.home
    var playerShown = false { didSet { setNeedsStatusBarAppearanceUpdate() } }
    override var preferredStatusBarStyle: UIStatusBarStyle { playerShown ? .lightContent : .default }

    init(_ tabs: Tabs) { self.tabs = tabs; super.init(nibName: nil, bundle: nil) }
    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black
        dim.backgroundColor = .black
        dim.alpha = 0
        dim.isUserInteractionEnabled = false
        shell.layer.cornerCurve = .continuous
        view.addSubview(shell)
        for child in [tabs, desk] as [UIViewController] {
            addChild(child)
            shell.addSubview(child.view)
            child.didMove(toParent: self)
        }
        // A narrow window on a pad is a phone, tab bar at the bottom and all.
        if UIDevice.current.userInterfaceIdiom == .pad {
            if #available(iOS 17.0, *) { tabs.traitOverrides.horizontalSizeClass = .compact }
            else { setOverrideTraitCollection(UITraitCollection(horizontalSizeClass: .compact), forChild: tabs) }
        }
        desk.view.isHidden = true
        addChild(player)
        player.view.frame = view.bounds
        player.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(player.view)
        player.didMove(toParent: self)
        view.insertSubview(dim, belowSubview: player.view)
        dim.frame = view.bounds
        dim.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        player.view.isHidden = true
        player.root = self
        for mini in [tabs.mini, desk.mini] {
            mini.open = { [weak self] in self?.player.show() }
            mini.toggle = { [weak self] in self?.player.togglePlay() }
            mini.forward = { [weak self] in self?.player.skip(1) }
        }
        player.start()
    }

    // The window's size picks the layout, whatever the device: it changes with rotation and split screen.
    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let size = view.bounds.size
        // Bounds and centre, not the frame: the shell is scaled while the player is up.
        shell.bounds = view.bounds
        shell.center = CGPoint(x: size.width / 2, y: size.height / 2)
        tabs.view.frame = view.bounds
        desk.view.frame = view.bounds
        let now = size.width >= 600 && size.height >= 500
        if now != wide {
            wide = now
            if now {
                if phonePage != handed { desk.show(phonePage) }
            } else {
                handToPhone(desk.route)
            }
            tabs.view.isHidden = wide
            desk.view.isHidden = !wide
        }
        // In a narrow window the window controls sit on the pages' own titles.
        tabs.additionalSafeAreaInsets.top = wide ? 0 : view.windowControls
    }

    /// The page the phone's tabs show, as the desk knows it.
    private var phonePage: Route {
        let i = tabs.selectedIndex
        guard tabs.pages.indices.contains(i) else { return .home }
        if let page = tabs.pages[i].topViewController as? Album { return .item(page.item) }
        return [Route.home, .recent, .search][i]
    }

    /// Opens on the phone what the desk showed, as near as its three tabs have it.
    private func handToPhone(_ route: Route) {
        func select(_ i: Int, _ item: Item? = nil) {
            let nav = tabs.pages[i]
            nav.setViewControllers([nav.viewControllers[0]] + (item.map { [Album($0)] } ?? []), animated: false)
            tabs.select(i)
        }
        switch route {
        case .home: select(0)
        case .recent, .list: select(1)
        case .search: select(2)
        case .item(let item): select(1, item)
        }
        handed = phonePage
    }

    /// The pages sink back as the player comes up: p is 0 closed, 1 open.
    func sink(_ p: CGFloat) {
        dim.alpha = 0.45 * p
        let s = 1 - 0.07 * p
        shell.transform = CGAffineTransform(scaleX: s, y: s)
        shell.layer.cornerRadius = (traitCollection.userInterfaceIdiom == .pad ? 18 : 44) * p
        shell.clipsToBounds = p > 0
    }
}

// MARK: - Player

final class Player: UIViewController, UIGestureRecognizerDelegate {
    enum Mode { case cover, lyrics, queue }
    weak var root: Root!
    private(set) var mode = Mode.cover
    /// A wide screen held sideways: cover and controls on the left, lyrics or queue beside them.
    private var split: Bool { root.wide && view.bounds.width >= 900 && view.bounds.width > view.bounds.height }
    /// What is on screen: beside the cover there is always one of the two lists.
    private var shown: Mode { split && mode == .cover ? .lyrics : mode }
    private var upright: [NSLayoutConstraint] = [], sideways: [NSLayoutConstraint] = []
    private var grabTop: NSLayoutConstraint!, controlsBottom: NSLayoutConstraint!, cap: NSLayoutConstraint!
    private var laid = CGSize.zero
    private(set) var isPlaying = true
    private(set) var shuffle = true
    private var liked = true, repeating = false
    private var index = 0
    private var progress: CGFloat = 0
    private var miniFrame = CGRect.zero, miniArtFrame = CGRect.zero, miniRadius: CGFloat = 0
    private var clock: Timer?

    private let card = UIView(), content = UIView()
    private let art = UIImageView(), artShadow = UIView(), back = UIImageView()
    private let bigSlot = UIView(), smallSlot = UIView()
    private let names = [UILabel(), UILabel()], smallNames = [UILabel(), UILabel()]
    private var nameRow = UIStackView(), headerRow = UIStackView()
    private let lyrics = Lyrics()
    private let queuePane = UIView()
    private let queueRows = stack(.vertical, 2, [])
    private let slider = UISlider()
    private let elapsed = label("", 12, .medium, UIColor(white: 1, alpha: 0.6)), left = label("", 12, .medium, UIColor(white: 1, alpha: 0.6))
    private let playIcon = symbol("pause.fill", 44, .white)
    private var toggles: [String: Toggle] = [:]
    private var hearts: [Toggle] = []
    private var controlsView = UIView()
    private var lyricsAbove: NSLayoutConstraint!, lyricsFull: NSLayoutConstraint!
    private var tucked = false
    private var idle: DispatchWorkItem?

    private func tuck(_ away: Bool) {
        idle?.cancel()
        if tucked != away {
            tucked = away
            lyricsAbove.isActive = false
            lyricsFull.isActive = false
            (away ? lyricsFull : lyricsAbove).isActive = true
            spring(0.6, damping: 0.88) {
                self.controlsView.alpha = away ? 0 : 1
                self.controlsView.transform = away ? CGAffineTransform(translationX: 0, y: 90) : .identity
                self.content.layoutIfNeeded()
            }
        }
        guard !away, !split, mode == .lyrics else { return }
        let work = DispatchWorkItem { [weak self] in
            guard let self, !self.split, self.mode == .lyrics, self.isPlaying, !self.view.isHidden else { return }
            self.tuck(true)
        }
        idle = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 4, execute: work)
    }
    private var built = false
    private var seconds: CGFloat = 76

    override func viewDidLoad() {
        super.viewDidLoad()
        overrideUserInterfaceStyle = .dark
    }

    // MARK: Building

    private func build() {
        built = true
        let dimText = UIColor(white: 1, alpha: 0.6)
        card.clipsToBounds = true
        card.layer.cornerCurve = .continuous
        card.backgroundColor = UIColor(rgb: 0x121212)
        view.addSubview(card)
        back.contentMode = .scaleAspectFill
        let blur = UIVisualEffectView(effect: UIBlurEffect(style: .systemThickMaterialDark))
        let tint = UIView(); tint.backgroundColor = UIColor(rgb: 0x101418, 0.35)
        for v in [back, blur, tint] { v.frame = card.bounds; v.autoresizingMask = [.flexibleWidth, .flexibleHeight]; card.addSubview(v) }
        card.addSubview(content)

        let grab = UIView(); grab.backgroundColor = UIColor(white: 1, alpha: 0.35); grab.layer.cornerRadius = 2.5

        func nameColumn(_ labels: [UILabel], _ big: CGFloat, _ small: CGFloat) -> UIStackView {
            labels[0].font = .systemFont(ofSize: big, weight: .bold); labels[0].textColor = .white
            labels[1].font = .systemFont(ofSize: small, weight: .medium); labels[1].textColor = dimText
            return stack(.vertical, 2, labels)
        }
        let heart = { [self] () -> Toggle in
            let t = Toggle("heart.fill", 22, off: "heart", on: liked, dot: false)
            t.tap = { [weak self] in self?.like() }
            hearts.append(t)
            return t
        }
        nameRow = stack(.horizontal, 10, [nameColumn(names, 23, 19), heart(), icon("ellipsis", 20, .white)], align: .center)
        fix(smallSlot, 52, 52)
        headerRow = stack(.horizontal, 12, [smallSlot, nameColumn(smallNames, 17, 14), heart(), icon("ellipsis", 18, .white)], align: .center)

        func toggle(_ name: String, _ pt: CGFloat, on: Bool = false) -> Toggle {
            let t = Toggle(name, pt, on: on)
            if name == "shuffle" || name == "repeat" { t.tap = { [weak self] in self?.flip(name) } }
            toggles[name] = t
            return t
        }
        let queueTitle = stack(.horizontal, 6, [
            label("接下来播放", 17, .semibold, .white), UIView(),
            toggle("shuffle", 18, on: shuffle), toggle("repeat", 18, on: repeating), toggle("dot.radiowaves.left.and.right", 18),
        ], align: .center)
        // Cut off where the screen is too low for all of it, as a phone held sideways is: it must
        // not push the controls away.
        let list = stack(.vertical, 12, [queueTitle, queueRows, UIView()])
        list.translatesAutoresizingMaskIntoConstraints = false
        queuePane.addSubview(list)
        queuePane.clipsToBounds = true
        let end = list.bottomAnchor.constraint(equalTo: queuePane.bottomAnchor)
        end.priority = .init(200)
        NSLayoutConstraint.activate([
            list.topAnchor.constraint(equalTo: queuePane.topAnchor), end,
            list.leadingAnchor.constraint(equalTo: queuePane.leadingAnchor), list.trailingAnchor.constraint(equalTo: queuePane.trailingAnchor),
        ])

        slider.addTarget(self, action: #selector(slid), for: .valueChanged)
        slider.minimumTrackTintColor = UIColor(white: 1, alpha: 0.9)
        slider.maximumTrackTintColor = UIColor(white: 1, alpha: 0.2)
        if #available(iOS 26.0, *) { slider.sliderStyle = .thumbless } else { slider.setThumbImage(UIImage(), for: .normal) }
        let times = stack(.horizontal, 0, [elapsed, UIView(), left])
        func transport(_ v: UIView, _ tap: @escaping () -> Void) -> Press {
            // A symbol that hugs hard would make the whole column only as wide as the three of them.
            v.setContentHuggingPriority(.defaultLow, for: .horizontal)
            let p = Press(v, tap: tap); p.depth = 0.8; return p
        }
        let buttons = stack(.horizontal, 0, [
            transport(symbol("backward.fill", 30, .white)) { [weak self] in self?.skip(-1) },
            transport(playIcon) { [weak self] in self?.togglePlay() },
            transport(symbol("forward.fill", 30, .white)) { [weak self] in self?.skip(1) },
        ])
        buttons.distribution = .fillEqually
        let lyricsToggle = toggle("quote.bubble", 21), queueToggle = toggle("list.bullet", 21)
        lyricsToggle.tap = { [weak self] in self.map { $0.show(mode: $0.mode == .lyrics && !$0.split ? .cover : .lyrics) } }
        queueToggle.tap = { [weak self] in self.map { $0.show(mode: $0.mode == .queue && !$0.split ? .cover : .queue) } }
        let tools = stack(.horizontal, 0, [lyricsToggle, icon("airplayaudio", 21, dimText), queueToggle])
        tools.distribution = .equalSpacing
        let controls = stack(.vertical, 16, [stack(.vertical, 4, [slider, times]), buttons, pad(tools, 26)])
        fix(buttons, nil, 60)

        for v in [grab, bigSlot, nameRow, headerRow, lyrics, queuePane, controls] as [UIView] {
            v.translatesAutoresizingMaskIntoConstraints = false
            content.addSubview(v)
        }
        // bigSlot is the largest square that fits above the title. The column holding it and the
        // controls is as wide as the screen up to 480, or the left half of a wide one.
        let stage = UILayoutGuide(), column = UILayoutGuide()
        content.addLayoutGuide(stage)
        content.addLayoutGuide(column)
        let wide = bigSlot.widthAnchor.constraint(equalTo: stage.widthAnchor)
        wide.priority = .defaultHigh
        grabTop = grab.topAnchor.constraint(equalTo: content.topAnchor)
        controlsBottom = controls.bottomAnchor.constraint(equalTo: content.bottomAnchor)
        NSLayoutConstraint.activate([
            grabTop, grab.centerXAnchor.constraint(equalTo: content.centerXAnchor),
            grab.widthAnchor.constraint(equalToConstant: 40), grab.heightAnchor.constraint(equalToConstant: 5),
            controls.leadingAnchor.constraint(equalTo: column.leadingAnchor),
            controls.trailingAnchor.constraint(equalTo: column.trailingAnchor),
            controlsBottom,
            nameRow.leadingAnchor.constraint(equalTo: controls.leadingAnchor), nameRow.trailingAnchor.constraint(equalTo: controls.trailingAnchor),
            nameRow.bottomAnchor.constraint(equalTo: controls.topAnchor, constant: -18),
            stage.topAnchor.constraint(equalTo: grab.bottomAnchor, constant: 16), stage.bottomAnchor.constraint(equalTo: nameRow.topAnchor, constant: -16),
            stage.leadingAnchor.constraint(equalTo: controls.leadingAnchor), stage.trailingAnchor.constraint(equalTo: controls.trailingAnchor),
            wide, bigSlot.heightAnchor.constraint(equalTo: bigSlot.widthAnchor),
            bigSlot.widthAnchor.constraint(lessThanOrEqualTo: stage.widthAnchor), bigSlot.heightAnchor.constraint(lessThanOrEqualTo: stage.heightAnchor),
            bigSlot.centerXAnchor.constraint(equalTo: stage.centerXAnchor), bigSlot.centerYAnchor.constraint(equalTo: stage.centerYAnchor),
            headerRow.topAnchor.constraint(equalTo: grab.bottomAnchor, constant: 18),
            headerRow.leadingAnchor.constraint(equalTo: controls.leadingAnchor), headerRow.trailingAnchor.constraint(equalTo: controls.trailingAnchor),
        ])
        controlsView = controls
        lyricsAbove = lyrics.bottomAnchor.constraint(equalTo: controls.topAnchor, constant: -16)
        lyricsFull = lyrics.bottomAnchor.constraint(equalTo: content.bottomAnchor, constant: -24)
        lyrics.tapped = { [weak self] in self?.tuck(false) }

        let full = column.widthAnchor.constraint(equalTo: content.widthAnchor, constant: -56)
        let half = column.widthAnchor.constraint(equalTo: content.widthAnchor, multiplier: 0.5, constant: -96)
        full.priority = .init(999)
        half.priority = .init(999)
        // Only a pad caps the column; a phone's is the width of its screen.
        cap = column.widthAnchor.constraint(lessThanOrEqualToConstant: 480)
        upright = [full, column.centerXAnchor.constraint(equalTo: content.centerXAnchor),
                   queuePane.bottomAnchor.constraint(equalTo: controls.topAnchor, constant: -16)]
        sideways = [half, column.widthAnchor.constraint(lessThanOrEqualToConstant: 440),
                    NSLayoutConstraint(item: column, attribute: .centerX, relatedBy: .equal, toItem: content, attribute: .centerX, multiplier: 0.52, constant: 0),
                    queuePane.bottomAnchor.constraint(equalTo: controls.bottomAnchor),
                    lyrics.bottomAnchor.constraint(equalTo: controls.bottomAnchor)]
        for pane in [lyrics, queuePane] as [UIView] {
            upright += [
                pane.topAnchor.constraint(equalTo: headerRow.bottomAnchor, constant: 18),
                pane.leadingAnchor.constraint(equalTo: controls.leadingAnchor), pane.trailingAnchor.constraint(equalTo: controls.trailingAnchor),
            ]
            sideways += [
                pane.topAnchor.constraint(equalTo: grab.bottomAnchor, constant: 40),
                pane.leadingAnchor.constraint(equalTo: content.centerXAnchor, constant: 24),
                pane.trailingAnchor.constraint(equalTo: content.trailingAnchor, constant: -56),
            ]
        }

        artShadow.layer.shadowOpacity = 0.45
        artShadow.layer.shadowRadius = 24
        artShadow.layer.shadowOffset = CGSize(width: 0, height: 12)
        art.contentMode = .scaleAspectFill
        art.clipsToBounds = true
        art.layer.cornerCurve = .continuous
        art.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        artShadow.addSubview(art)
        view.addSubview(artShadow)

        let pan = UIPanGestureRecognizer(target: self, action: #selector(drag))
        pan.delegate = self
        view.addGestureRecognizer(pan)
        load()
    }

    /// Picks the constraints for the screen's shape and lays the content out in it.
    private func place() {
        laid = view.bounds.size
        if split, tucked { tuck(false) }
        cap.isActive = false
        NSLayoutConstraint.deactivate((split ? upright : sideways) + [lyricsAbove, lyricsFull])
        NSLayoutConstraint.activate(split ? sideways : upright)
        if !split { (tucked ? lyricsFull : lyricsAbove).isActive = true }
        cap.isActive = !split && root.wide
        grabTop.constant = view.safeAreaInsets.top + view.windowControls + 4
        controlsBottom.constant = -max(view.safeAreaInsets.bottom, 12) - 4
        content.bounds.size = view.bounds.size
        content.layoutIfNeeded()
        toggles["quote.bubble"]?.set(shown == .lyrics)
        toggles["list.bullet"]?.set(shown == .queue)
        applyMode()
    }

    /// Where the mini player on screen is, the phone's or the pad's: it moves with the window.
    private func measure() {
        root.shell.transform = .identity
        root.view.layoutIfNeeded()
        let art: UIView
        if root.wide {
            art = root.desk.mini.art
            miniFrame = root.desk.dock.convert(root.desk.dock.bounds, to: view)
            miniRadius = miniFrame.height / 2
        } else {
            let mini = root.tabs.mini
            mini.superview?.layoutIfNeeded()
            art = mini.art
            miniFrame = (mini.superview ?? mini).convert((mini.superview ?? mini).bounds, to: view)
            miniRadius = min(miniFrame.height / 2, 26)
        }
        miniArtFrame = art.convert(art.bounds, to: view)
        showArt(view.isHidden)
    }

    /// The mini player's cover is away while the player has it.
    private func showArt(_ shown: Bool) {
        for art in [root.tabs.mini.art, root.desk.mini.art] { art.alpha = shown ? 1 : 0 }
    }

    // Rotated or resized while open.
    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        guard built, !view.isHidden, view.bounds.size != laid else { return }
        measure()
        place()
        apply(progress)
        lyrics.running = shown == .lyrics && isPlaying
    }

    private var song: Song { queue[index] }
    /// The song's length in seconds.
    private var length: CGFloat { song.time.split(separator: ":").reduce(0) { $0 * 60 + CGFloat(Int($1)!) } }

    private func load() {
        art.image = UIImage(named: song.cover)
        back.image = art.image
        for (l, t) in zip(names + smallNames, [song.title, song.artist, song.title, song.artist]) { l.text = t }
        queueRows.arrangedSubviews.forEach { $0.removeFromSuperview() }
        for step in 1..<queue.count {
            let k = (index + step) % queue.count
            let row = trackRow(queue[k], trailing: "line.3.horizontal", onDark: true)
            (row as? UIStackView)?.directionalLayoutMargins = .zero
            let p = Press(row) { [weak self] in self?.skip(step) }
            p.depth = 0.97
            queueRows.addArrangedSubview(p)
        }
        time()
    }

    private func time() {
        func format(_ s: CGFloat) -> String { String(format: "%d:%02d", Int(s) / 60, Int(s) % 60) }
        elapsed.text = format(seconds)
        left.text = "-" + format(length - seconds)
        slider.setValue(Float(seconds / length), animated: true)
    }

    /// The made-up clock: it runs for the bar of a pad as much as for the open player.
    func start() {
        clock = Timer.scheduledTimer(withTimeInterval: 0.5, repeats: true) { [weak self] _ in self?.tick() }
        changed()
    }

    private func tick() {
        guard isPlaying else { return }
        seconds += 0.5
        if seconds >= length { skip(1); return }
        if built, !view.isHidden {
            UIView.animate(withDuration: 0.5, delay: 0, options: [.curveLinear, .allowUserInteraction]) { self.time() }
        }
        NotificationCenter.default.post(name: .playback, object: self)
    }

    /// Tells the mini player and the pad what plays now.
    private func changed() {
        root.tabs.mini.show(song, playing: isPlaying)
        root.desk.mini.show(song, playing: isPlaying)
        NotificationCenter.default.post(name: .playback, object: self)
    }

    // MARK: Open, close

    private var fullFrame: CGRect { view.bounds }

    /// The open player's corners follow the screen's: round where the display is, square where it is not.
    private var screenRadius: CGFloat { view.safeAreaInsets.bottom > 0 ? traitCollection.userInterfaceIdiom == .pad ? 18 : 55 : 0 }

    /// Where the cover rests when open, in this view: smaller while paused.
    private var artTarget: CGRect {
        let small = !split && mode != .cover
        let slot = small ? smallSlot : bigSlot
        // The header slides in from below: measure where it will rest, not where it is.
        var r = slot.convert(slot.bounds, to: content).offsetBy(dx: fullFrame.minX, dy: fullFrame.minY)
        if slot === smallSlot { r.origin.y -= headerRow.transform.ty }
        guard !small, !isPlaying else { return r }
        return r.insetBy(dx: r.width * 0.09, dy: r.height * 0.09)
    }

    /// Lays everything out at p: 0 is the mini player, 1 the open player.
    private func apply(_ p: CGFloat) {
        progress = p
        let full = fullFrame
        card.frame = mix(miniFrame, full, p)
        card.layer.cornerRadius = mix(miniRadius, screenRadius, p)
        card.alpha = min(1, p * 5)
        content.frame = CGRect(x: -card.frame.minX, y: 0, width: full.width, height: full.height)
        content.alpha = min(1, max(0, (p - 0.3) / 0.6))
        artShadow.frame = mix(miniArtFrame, artTarget, p)
        art.frame = artShadow.bounds
        art.layer.cornerRadius = mix(7, split || mode == .cover ? 14 : 8, p)
        artShadow.layer.shadowOpacity = Float(0.45 * p)
        root.sink(p)
    }

    private func prepare() {
        loadViewIfNeeded()
        view.isHidden = false
        if !built { build() }
        measure()
        place()
    }

    func show(animated: Bool = true, as new: Mode? = nil) {
        prepare()
        if let new {
            mode = new
            toggles["quote.bubble"]?.set(shown == .lyrics)
            toggles["list.bullet"]?.set(shown == .queue)
            applyMode()
        }
        apply(progress)
        root.playerShown = true
        if animated { settle(1) } else { apply(1); lyrics.running = shown == .lyrics && isPlaying }
    }

    func close() { settle(0) }

    private func settle(_ target: CGFloat, velocity: CGFloat = 0) {
        let distance = abs(target - progress)
        if target == 0 {
            measure()
            apply(progress)
        }
        spring(0.55, damping: 0.84, velocity: distance > 0.01 ? velocity / distance : 0) {
            self.apply(target)
        } done: { [self] in
            guard progress == target else { return } // interrupted
            if target == 0 {
                view.isHidden = true
                root.playerShown = false
                showArt(true)
                bounce(root.wide ? root.desk.mini.art : root.tabs.mini.art)
            }
            lyrics.running = target == 1 && shown == .lyrics && isPlaying
        }
    }

    // MARK: Gestures

    private enum Axis { case down, side, none }
    private var axis = Axis.none

    func gestureRecognizerShouldBegin(_ g: UIGestureRecognizer) -> Bool {
        !slider.bounds.insetBy(dx: -8, dy: -14).contains(g.location(in: slider))
    }

    /// Down follows the finger back to the mini player; sideways on the cover changes the song.
    @objc private func drag(_ g: UIPanGestureRecognizer) {
        let move = g.translation(in: view), speed = g.velocity(in: view)
        let travel = miniFrame.minY - fullFrame.minY
        switch g.state {
        case .began:
            measure()
            apply(progress)
            let onCover = (split || mode == .cover) && artShadow.frame.contains(g.location(in: view))
            axis = onCover && abs(speed.x) > abs(speed.y) ? .side : speed.y > 0 ? .down : .none
        case .changed:
            if axis == .down { apply(1 - min(1, max(0, move.y) / travel)) }
            if axis == .side { artShadow.transform = CGAffineTransform(translationX: move.x, y: 0).rotated(by: move.x / view.bounds.width * 0.12) }
        case .ended, .cancelled:
            if axis == .down {
                let go = move.y + speed.y * 0.15 > travel * 0.3
                settle(go ? 0 : 1, velocity: abs(speed.y) / travel)
            }
            if axis == .side {
                let flung = move.x + speed.x * 0.15
                if abs(flung) > view.bounds.width * 0.35 { skip(flung < 0 ? 1 : -1) } else {
                    spring(0.45, damping: 0.7) { self.artShadow.transform = .identity }
                }
            }
            axis = .none
        default: break
        }
    }

    // MARK: Actions

    func togglePlay() {
        isPlaying.toggle()
        changed()
        guard built else { return }
        swapSymbol(playIcon, isPlaying ? "pause.fill" : "play.fill", 44)
        guard !view.isHidden else { return }
        spring(0.55, damping: 0.6) { self.apply(1) }
        lyrics.running = shown == .lyrics && isPlaying
    }

    func skip(_ step: Int) {
        let next = (index + step + queue.count) % queue.count
        // Closed, there is no cover to fly: only what plays changes.
        guard built, !view.isHidden else {
            index = next
            seconds = 0
            if built { load() }
            changed()
            bounce(root.wide ? root.desk.mini.art : root.tabs.mini.art)
            return
        }
        let old = UIImageView(image: art.image)
        old.contentMode = .scaleAspectFill
        old.clipsToBounds = true
        old.layer.cornerRadius = art.layer.cornerRadius
        old.layer.cornerCurve = .continuous
        old.bounds = artShadow.bounds
        old.center = artShadow.center
        old.transform = artShadow.transform
        index = next
        seconds = 0
        UIView.transition(with: card, duration: 0.35, options: [.transitionCrossDissolve, .allowUserInteraction]) { self.load() }
        changed()
        guard split || mode == .cover else {
            UIView.transition(with: artShadow, duration: 0.35, options: .transitionCrossDissolve) {}
            return
        }
        let w = view.bounds.width, side: CGFloat = step > 0 ? -1 : 1
        view.insertSubview(old, belowSubview: artShadow)
        artShadow.transform = CGAffineTransform(translationX: -side * w, y: 0)
        spring(0.5, damping: 0.86) {
            old.transform = CGAffineTransform(translationX: side * w, y: 0).rotated(by: side * 0.08)
            self.artShadow.transform = .identity
        } done: { old.removeFromSuperview() }
    }

    @objc private func slid() {
        seconds = CGFloat(slider.value) * length
        time()
    }

    func like() {
        liked.toggle()
        hearts.forEach { $0.flip() }
        changed()
    }

    /// Shuffle and repeat, from the queue's header or an album's button.
    func flip(_ name: String) {
        if name == "shuffle" { shuffle.toggle() } else if name == "repeat" { repeating.toggle() }
        toggles[name]?.flip()
        changed()
    }

    private func applyMode() {
        let cover = split || mode == .cover
        nameRow.alpha = cover ? 1 : 0
        nameRow.transform = cover ? .identity : CGAffineTransform(translationX: 0, y: 24)
        headerRow.alpha = cover ? 0 : 1
        headerRow.transform = cover ? CGAffineTransform(translationX: 0, y: 24) : .identity
        lyrics.alpha = shown == .lyrics ? 1 : 0
        lyrics.transform = shown == .lyrics ? .identity : CGAffineTransform(translationX: 0, y: 40)
        queuePane.alpha = shown == .queue ? 1 : 0
        queuePane.transform = shown == .queue ? .identity : CGAffineTransform(translationX: 0, y: 40)
    }

    func show(mode new: Mode, animated: Bool = true) {
        mode = new
        toggles["quote.bubble"]?.set(shown == .lyrics)
        toggles["list.bullet"]?.set(shown == .queue)
        tuck(false)
        guard animated else { applyMode(); apply(progress); lyrics.running = shown == .lyrics && isPlaying; return }
        let cover = split || new == .cover
        let panes: [(UIView, Bool)] = [(nameRow, cover), (headerRow, !cover), (lyrics, shown == .lyrics), (queuePane, shown == .queue)]
        for (pane, stays) in panes where !stays {
            UIView.animate(withDuration: 0.12, delay: 0, options: [.allowUserInteraction, .beginFromCurrentState]) { pane.alpha = 0 }
        }
        spring(0.55, damping: 0.82) { self.apply(self.progress) }
        spring(0.5, damping: 0.85, delay: 0.1) { self.applyMode() }
        lyrics.running = shown == .lyrics && isPlaying
    }
}

// MARK: - A bare icon that switches

/// Green with a dot under it when on. It pops as it switches.
final class Toggle: UIControl {
    private let image: UIImageView
    private let dot = UIView()
    private let name: String, offName: String, pt: CGFloat, hasDot: Bool
    private(set) var on: Bool
    var tap: (() -> Void)?
    private static let haptic: UIImpactFeedbackGenerator = {
        let g = UIImpactFeedbackGenerator(style: .light)
        g.prepare()
        return g
    }()

    private let idle: UIColor
    /// `idle` is the colour while off: the dim white suits the player, a light page needs its own.
    init(_ name: String, _ pt: CGFloat, off: String? = nil, on: Bool = false, dot hasDot: Bool = true, idle: UIColor = UIColor(white: 1, alpha: 0.6)) {
        self.name = name; offName = off ?? name; self.pt = pt; self.on = on; self.hasDot = hasDot; self.idle = idle
        image = symbol(on ? name : off ?? name, pt, .white)
        super.init(frame: .zero)
        fix(self, 40, 44)
        dot.backgroundColor = accent
        dot.layer.cornerRadius = 2
        for v in [image, dot] { v.isUserInteractionEnabled = false; v.translatesAutoresizingMaskIntoConstraints = false; addSubview(v) }
        fix(dot, 4, 4)
        NSLayoutConstraint.activate([
            image.centerXAnchor.constraint(equalTo: centerXAnchor), image.centerYAnchor.constraint(equalTo: centerYAnchor),
            dot.centerXAnchor.constraint(equalTo: centerXAnchor), dot.bottomAnchor.constraint(equalTo: bottomAnchor, constant: -3),
        ])
        paint()
        addAction(UIAction { [weak self] _ in
            guard let self else { return }
            if let tap = self.tap { tap() } else { self.flip() }
        }, for: .touchUpInside)
    }
    required init?(coder: NSCoder) { fatalError() }

    private func paint() {
        image.tintColor = on ? accent : idle
        dot.alpha = on && hasDot ? 1 : 0
        dot.transform = on ? .identity : CGAffineTransform(scaleX: 0.1, y: 0.1)
    }

    func set(_ new: Bool) {
        guard new != on else { return }
        on = new
        swapSymbol(image, on ? name : offName, pt)
        bounce(image)
        spring(0.4, damping: 0.6) { self.paint() }
    }

    func flip() {
        set(!on)
        if window != nil, alpha > 0, superview?.alpha ?? 0 > 0 { Toggle.haptic.impactOccurred() }
    }
}

// MARK: - Lyrics

/// The line being sung is bright and the list glides to it.
/// The times are made up: the lines are placeholders, not the song's words.
final class Lyrics: UIView {
    private let lines = [("路灯把影子拉得很长", "The streetlight stretches our shadows"), ("我们走过安静的街", "We walk down a quiet street"), ("风从山的那边吹来", "The wind comes over the mountain"), ("带着一点旧时光", "Carrying a little of the old days"), ("你说不必再回头", "You said there is no need to look back"), ("我就把话收进口袋", "So I put my words away"), ("车窗上起了薄薄的雾", "A thin mist forms on the window"), ("远处的灯一盏盏熄灭", "Far lamps go out one by one"), ("天亮之前还有一段路", "There is still some road before dawn"), ("我们慢慢走", "We take it slowly")]
    private let column = stack(.vertical, 22, [])
    private var texts: [(UILabel, UILabel)] = []
    private var current = 0
    private var timer: Timer?
    private var link: CADisplayLink?
    private var since = 0.0
    var tapped: (() -> Void)?

    var running = false {
        didSet {
            guard running != oldValue else { return }
            timer?.invalidate()
            link?.invalidate()
            guard running else { return }
            since = CACurrentMediaTime()
            link = CADisplayLink(target: self, selector: #selector(sweep))
            link?.add(to: .main, forMode: .common)
            timer = Timer.scheduledTimer(withTimeInterval: 2.6, repeats: true) { [weak self] _ in
                guard let self else { return }
                self.go((self.current + 1) % self.lines.count)
            }
        }
    }

    init() {
        super.init(frame: .zero)
        clipsToBounds = true
        for (text, translated) in lines {
            let line = label(text, 22, .bold, .white, lines: 0), t = label(translated, 14, .medium, .white, lines: 0)
            texts.append((line, t))
            column.addArrangedSubview(stack(.vertical, 3, [line, t]))
        }
        column.translatesAutoresizingMaskIntoConstraints = false
        addSubview(column)
        NSLayoutConstraint.activate([
            column.topAnchor.constraint(equalTo: topAnchor), column.leadingAnchor.constraint(equalTo: leadingAnchor),
            column.trailingAnchor.constraint(equalTo: trailingAnchor),
        ])
        paint()
        addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(tap)))
    }
    required init?(coder: NSCoder) { fatalError() }
    @objc private func tap() { tapped?() }

    /// Lights the current line up to where the singing is, the next character fading in.
    @objc private func sweep() {
        let text = lines[current].0
        let reached = (CACurrentMediaTime() - since) / 2.2 * Double(text.count)
        let lit = NSMutableAttributedString(string: text)
        for i in 0..<text.count {
            let on = min(1, max(0, reached - Double(i)))
            lit.addAttribute(.foregroundColor, value: UIColor(white: 1, alpha: 0.35 + 0.65 * on), range: NSRange(location: i, length: 1))
        }
        texts[current].0.attributedText = lit
    }

    private func paint() {
        for (i, (line, translation)) in texts.enumerated() {
            line.alpha = i == current ? 1 : 0.35
            if i != current { line.textColor = .white }
            translation.alpha = i == current ? 0.7 : 0.25
        }
    }

    private func go(_ next: Int) {
        current = next
        since = CACurrentMediaTime()
        sweep()
        layoutIfNeeded()
        let up = max(0, column.arrangedSubviews[next].center.y - bounds.height * 0.3)
        UIView.animate(withDuration: 0.4, delay: 0, options: [.curveEaseInOut, .allowUserInteraction, .beginFromCurrentState]) {
            self.column.transform = CGAffineTransform(translationX: 0, y: -up)
            self.paint()
        }
    }
}
