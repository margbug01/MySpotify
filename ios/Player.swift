// The player: it grows out of the mini player, follows the finger back into it, and switches
// between cover, lyrics and queue with the one cover flying between its two places.
import AVKit
import UIKit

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

/// A layout with a mini player, out of which the player grows.
protocol HasMini { var mini: MiniPlayer { get } }
extension Tabs: HasMini {}
extension Desk: HasMini {}

/// Holds the phone's tabs and the pad's desk, one of them showing, and the player over both.
final class Root: UIViewController {
    let tabs: Tabs
    let player = Player()
    /// The one on screen, for what opens a page from over it.
    private(set) static weak var current: Root?
    private(set) lazy var desk = Desk()
    /// What sinks back under the player.
    let shell = UIView()
    private let dim = UIView()
    /// A window wide and tall enough for the pad's layout; a phone held sideways is not.
    private(set) var wide = false
    /// The page last handed to the phone's tabs.
    private var handed = Route.home
    var playerShown = false { didSet { setNeedsStatusBarAppearanceUpdate() } }
    override var preferredStatusBarStyle: UIStatusBarStyle {
        switch playerShown ? player.overrideUserInterfaceStyle : showing?.over ?? .unspecified {
        case .dark: .lightContent
        case .light: .darkContent
        default: .default
        }
    }
    /// The bars follow the page on screen: the status bar what is under it, and those at the foot a page
    /// of a cover's colours all the way down.
    func dress() {
        setNeedsStatusBarAppearanceUpdate()
        let style = showing?.overrideUserInterfaceStyle ?? .unspecified
        if wide { desk.dock.overrideUserInterfaceStyle = style } else { tabs.dress(style, around: traitCollection.userInterfaceStyle) }
    }
    override func traitCollectionDidChange(_ before: UITraitCollection?) {
        super.traitCollectionDidChange(before)
        if before?.userInterfaceStyle != traitCollection.userInterfaceStyle { dress() }
    }
    /// The page on screen, under the player if that is up.
    var showing: Feed? {
        if wide { return desk.showing }
        return tabs.pages.indices.contains(tabs.selectedIndex) ? tabs.pages[tabs.selectedIndex].topViewController as? Feed : nil
    }

    init(_ tabs: Tabs) { self.tabs = tabs; super.init(nibName: nil, bundle: nil); Root.current = self }
    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black
        dim.backgroundColor = .black
        dim.alpha = 0
        dim.isUserInteractionEnabled = false
        shell.layer.cornerCurve = .continuous
        view.addSubview(shell)
        take(tabs)
        // A narrow window on a pad is a phone, tab bar at the bottom and all.
        if UIDevice.current.userInterfaceIdiom == .pad {
            if #available(iOS 17.0, *) { tabs.traitOverrides.horizontalSizeClass = .compact }
            else { setOverrideTraitCollection(UITraitCollection(horizontalSizeClass: .compact), forChild: tabs) }
        }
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
        player.start()
    }

    private func take(_ child: UIViewController & HasMini) {
        addChild(child)
        shell.addSubview(child.view)
        child.didMove(toParent: self)
        child.mini.open = { [weak self] in self?.player.show() }
    }

    /// The mini player on screen.
    var mini: MiniPlayer { wide ? desk.mini : tabs.mini }

    /// Opens a page over the one showing, from the player or a menu.
    func open(_ route: Route) {
        if playerShown { player.close() }
        if wide { desk.go(route) } else {
            let nav = tabs.pages[tabs.selectedIndex]
            guard (nav.topViewController as? Feed)?.route != route else { return }
            nav.pushViewController(page(route, wide: false), animated: true)
        }
    }

    // The window's size picks the layout, whatever the device: it changes with rotation and split screen.
    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let size = view.bounds.size
        // Bounds and centre, not the frame: the shell is scaled while the player is up.
        shell.bounds = view.bounds
        shell.center = CGPoint(x: size.width / 2, y: size.height / 2)
        tabs.view.frame = view.bounds
        let now = size.width >= 600 && size.height >= 500
        if now != wide {
            wide = now
            if now {
                // The pad's layout is made the first time a window is wide enough for it.
                if desk.parent == nil { take(desk) }
                if phonePage != handed { desk.show(phonePage) }
            } else {
                handToPhone(desk.route)
            }
            tabs.view.isHidden = wide
            if desk.parent != nil { desk.view.isHidden = !wide }
            dress()
        }
        if wide { desk.view.frame = view.bounds }
        // In a narrow window the window controls sit on the pages' own titles.
        tabs.additionalSafeAreaInsets.top = wide ? 0 : view.windowControls
    }

    /// The page the phone's tabs show, as the desk knows it.
    private var phonePage: Route {
        let i = tabs.selectedIndex
        guard tabs.pages.indices.contains(i), let route = (tabs.pages[i].topViewController as? Feed)?.route else { return .home }
        return route == .library ? .recent : route
    }

    /// Opens on the phone what the desk showed, in the tab it belongs to.
    private func handToPhone(_ route: Route) {
        let i = switch route { case .home: 0; case .search, .charts, .category: 2; case .section: 0; default: 1 }
        let nav = tabs.pages[i]
        let own = route == .home || route == .search
        nav.setViewControllers([nav.viewControllers[0]] + (own ? [] : [page(route, wide: false)]), animated: false)
        tabs.select(i)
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
    private var vinyl: Vinyl { .shared }
    private var isPlaying: Bool { vinyl.isPlaying }
    /// The song on screen, and which way the next one comes in: asked for back, from the left.
    private var shownSong = "", step = 1
    private var stepGone: DispatchWorkItem?
    private var wasPlaying = false
    private var progress: CGFloat = 0
    private var miniFrame = CGRect.zero, miniArtFrame = CGRect.zero, miniRadius: CGFloat = 0
    private var ticker: Timer?, ticks = 0

    private let card = UIView(), content = UIView()
    /// The colours of the song's cover, and those on screen: a video always lies on dark ones.
    private var colours = Artwork.plain, worn = Artwork.plain
    private let wash = Wash(Album.ground(.plain), [0, 0.45, 1])
    private let art = CoverView(frame: .zero), artShadow = UIView(), back = CoverView(frame: .zero)
    let video = Video()
    private let bigSlot = UIView(), smallSlot = UIView()
    private let names = [UILabel(), UILabel()], smallNames = [UILabel(), UILabel()]
    private var nameRow = UIStackView(), headerRow = UIStackView()
    private let lyrics = LyricsView()
    private let queuePane = UIView()
    private let queueList = QueueList()
    private let slider = UISlider()
    private let elapsed = label("", 12, .medium, deepDim), left = label("", 12, .medium, deepDim)
    private let playIcon = symbol("play.fill", 44)
    private let speed = UIButton(configuration: .plain())
    private lazy var sleepButton = SleepButton()
    #if DEBUG
    func showSleepOptions() { sleepButton.choose() }
    #endif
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

    override func viewDidLoad() {
        super.viewDidLoad()
        overrideUserInterfaceStyle = .dark
        view.accessibilityViewIsModal = true
    }

    // MARK: Building

    private func build() {
        built = true
        card.clipsToBounds = true
        card.layer.cornerCurve = .continuous
        card.backgroundColor = Artwork.plain.mid
        view.addSubview(card)
        back.contentMode = .scaleAspectFill
        // The cover's own light, far out of focus, comes thinly through its colours. It is held down, or up
        // for a pale one, to where text still reads.
        let blur = UIVisualEffectView(effect: UIBlurEffect(style: .systemMaterial))
        blur.contentView.backgroundColor = UIColor { $0.userInterfaceStyle == .light ? UIColor(white: 1, alpha: 0.4) : UIColor(white: 0, alpha: 0.45) }
        wash.alpha = 0.76
        for v in [back, blur, wash] { v.frame = card.bounds; v.autoresizingMask = [.flexibleWidth, .flexibleHeight]; card.addSubview(v) }
        card.addSubview(content)

        let grab = UIView(); grab.backgroundColor = .label.withAlphaComponent(0.35); grab.layer.cornerRadius = 2.5

        func nameColumn(_ labels: [UILabel], _ big: CGFloat, _ small: CGFloat) -> UIStackView {
            labels[0].font = .systemFont(ofSize: big, weight: .bold); labels[0].textColor = .label
            labels[1].font = .systemFont(ofSize: small, weight: .medium); labels[1].textColor = deepDim
            return stack(.vertical, 2, labels)
        }
        let heart = { [self] () -> Toggle in
            let t = Toggle("heart.fill", 22, off: "heart", dot: false)
            t.accessibilityLabel = String(localized: "喜欢")
            t.tap = { [weak self] in self?.like() }
            hearts.append(t)
            return t
        }
        func more(_ pt: CGFloat) -> UIButton {
            let b = icon("ellipsis", pt, .label)
            b.accessibilityLabel = String(localized: "更多")
            b.addAction(UIAction { _ in if let t = Vinyl.shared.track { TrackMenu.show(t) } }, for: .touchUpInside)
            return b
        }
        for l in names + smallNames { l.setContentCompressionResistancePriority(.defaultLow, for: .horizontal) }
        nameRow = stack(.horizontal, 10, [nameColumn(names, 23, 19), video.toggle, heart(), more(20)], align: .center)
        fix(smallSlot, 52, 52)
        headerRow = stack(.horizontal, 12, [smallSlot, nameColumn(smallNames, 17, 14), heart(), more(18)], align: .center)

        func toggle(_ name: String, _ pt: CGFloat, on: Bool = false) -> Toggle {
            let t = Toggle(name, pt, on: on)
            toggles[name] = t
            return t
        }
        let shuffle = toggle("shuffle", 18), again = toggle("repeat", 18), radio = toggle("dot.radiowaves.left.and.right", 18)
        shuffle.accessibilityLabel = String(localized: "随机播放")
        shuffle.tap = { Vinyl.shared.toggleShuffle() }
        again.accessibilityLabel = String(localized: "循环播放")
        again.tap = { Vinyl.shared.cycleRepeat() }
        radio.accessibilityLabel = String(localized: "电台")
        radio.tap = {
            guard let t = Vinyl.shared.track, !t.episode else { return }
            if Vinyl.shared.playback.radio.isEmpty { Vinyl.shared.startRadio(t.uri, t.name) } else { Vinyl.shared.endRadio(); toast(String(localized: "电台已停止")) }
        }
        let queueTitle = stack(.horizontal, 6, [label(String(localized: "接下来播放"), 17, .semibold, lines: 2), UIView(), shuffle, again, radio], align: .center)
        // Cut off where the screen is too low for all of it, as a phone held sideways is: it must
        // not push the controls away.
        let list = stack(.vertical, 12, [queueTitle, queueList])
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
        slider.addTarget(self, action: #selector(slidTo), for: [.touchUpInside, .touchUpOutside, .touchCancel])
        slider.accessibilityLabel = String(localized: "播放进度")
        slider.minimumTrackTintColor = .label.withAlphaComponent(0.9)
        slider.maximumTrackTintColor = coverTrack
        if #available(iOS 26.0, *) { slider.sliderStyle = .thumbless } else { slider.setThumbImage(UIImage(), for: .normal) }
        let times = stack(.horizontal, 0, [elapsed, UIView(), left])
        func transport(_ v: UIView, _ tap: @escaping () -> Void) -> Press {
            // A symbol that hugs hard would make the whole column only as wide as the three of them.
            v.setContentHuggingPriority(.defaultLow, for: .horizontal)
            let p = Press(v, tap: tap); p.depth = 0.8
            p.isAccessibilityElement = true
            p.accessibilityTraits = .button
            return p
        }
        let buttons = stack(.horizontal, 0, [
            transport(symbol("backward.fill", 30)) { [weak self] in self?.skip(-1) },
            transport(playIcon) { Vinyl.shared.togglePlay() },
            transport(symbol("forward.fill", 30)) { [weak self] in self?.skip(1) },
        ])
        buttons.distribution = .fillEqually
        for (b, name) in zip(buttons.arrangedSubviews, [String(localized: "上一首"), String(localized: "播放或暂停"), String(localized: "下一首")]) { b.accessibilityLabel = name }
        let lyricsToggle = toggle("quote.bubble", 21), queueToggle = toggle("list.bullet", 21)
        lyricsToggle.tap = { [weak self] in self.map { $0.show(mode: $0.mode == .lyrics && !$0.split ? .cover : .lyrics) } }
        queueToggle.tap = { [weak self] in self.map { $0.show(mode: $0.mode == .queue && !$0.split ? .cover : .queue) } }
        lyricsToggle.accessibilityLabel = String(localized: "歌词")
        queueToggle.accessibilityLabel = String(localized: "待播清单")
        // The system's own button and list of speakers.
        let route = AVRoutePickerView()
        route.tintColor = deepDim
        route.activeTintColor = backdropAccent
        fix(route, 40, 44)
        speed.showsMenuAsPrimaryAction = true
        speed.accessibilityLabel = String(localized: "播放速度")
        speed.configuration?.contentInsets = .zero
        fix(speed, nil, 44)
        let speedWidth = speed.widthAnchor.constraint(equalToConstant: 56)
        speedWidth.priority = .defaultHigh
        speedWidth.isActive = true
        let tools = stack(.horizontal, 0, [lyricsToggle, speed, sleepButton, deviceButton(deepDim), route, queueToggle])
        tools.distribution = .equalSpacing
        let controls = stack(.vertical, 16, [stack(.vertical, 4, [slider, times]), buttons, pad(tools, 12)])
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
        lyrics.tapped = { [weak self] in
            guard let self else { return false }
            let away = self.tucked
            self.tuck(false)
            return away
        }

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
        artShadow.insertSubview(art, at: 0)
        video.sync(vinyl.playback)
        art.isHidden = vinyl.playback.showsVideo
        view.addSubview(artShadow)

        let pan = UIPanGestureRecognizer(target: self, action: #selector(drag))
        pan.delegate = self
        view.addGestureRecognizer(pan)
        load()
        icons()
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
        root.mini.art.alpha = shown ? 1 : 0
    }

    // Rotated or resized while open.
    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        guard built, !view.isHidden, view.bounds.size != laid else { return }
        measure()
        place()
        apply(progress)
        lyrics.running = shown == .lyrics
    }

    /// Puts the song on screen.
    private func load() {
        let t = vinyl.track
        shownSong = t?.uri ?? ""
        let url = t?.album.picUrl ?? ""
        art.show(url, points: 480)
        back.show(url, points: 200)
        // Known already, they come in along with the song.
        var known = true
        Artwork.of(url, points: 200) { [weak self] in
            guard let self, self.back.url == url else { return }
            self.colours = $0
            self.wear(animated: !known)
        }
        known = false
        for l in [names[0], smallNames[0]] { l.text = t?.name }
        hearts.forEach { $0.isHidden = t?.episode == true }
        speed.isHidden = t?.episode != true
        time()
        say()
    }

    /// Takes the cover's colours, and the look that reads on them up to the clock.
    private func wear(animated: Bool) {
        let new = vinyl.playback.showsVideo ? colours.deep : colours
        guard new != worn else { return }
        worn = new
        let change = { [self] in
            wash.colors = Album.ground(new)
            card.backgroundColor = new.mid
            overrideUserInterfaceStyle = new.style
            shade()
            root.setNeedsStatusBarAppearanceUpdate()
        }
        guard animated, !view.isHidden else { return change() }
        UIView.transition(with: card, duration: 0.4, options: [.transitionCrossDissolve, .allowUserInteraction], animations: change)
    }

    /// The cover's shadow, which a pale ground needs less of.
    private func shade() { artShadow.layer.shadowOpacity = Float((worn.isLight ? 0.25 : 0.45) * progress) }

    /// Who the song is by, or why it does not play.
    private func say() {
        let p = vinyl.playback, by = p.track?.by ?? "", said = p.subtitle ?? ""
        let both = p.error.isEmpty && said != by
        for l in [names[1], smallNames[1]] {
            l.numberOfLines = p.error.isEmpty && !both ? 1 : 2
            l.text = both ? "\(by)\n\(said)" : said
            l.textColor = p.error.isEmpty ? deepDim : UIColor { UIColor(rgb: $0.userInterfaceStyle == .light ? 0x9A4300 : 0xFFB340) }
        }
    }

    private func time() {
        guard !slider.isTracking else { return }
        let at = vinyl.position, length = vinyl.duration
        elapsed.text = clock(at)
        left.text = "-" + clock(length - at)
        slider.setValue(length > 0 ? Float(at / length) : 0, animated: false)
        slider.isEnabled = length > 0
    }

    /// The switches and buttons as the player has them.
    private func icons() {
        let p = vinyl.playback
        toggles["shuffle"]?.set(p.shuffle)
        toggles["repeat"]?.set(p.repeat != 0, name: p.repeat == 2 ? "repeat.1" : "repeat")
        toggles["dot.radiowaves.left.and.right"]?.set(!p.radio.isEmpty)
        hearts.forEach { $0.set(p.track.map(vinyl.isLiked) == true) }
        if isPlaying != wasPlaying {
            wasPlaying = isPlaying
            swapSymbol(playIcon, isPlaying ? "pause.fill" : "play.fill", 44)
        }
        playIcon.alpha = p.loading && p.playing ? 0.4 : 1
        let rate = p.rate > 0 ? p.rate : 1
        let words = rate.formatted(.number.locale(appLocale)) + "×"
        if speed.configuration?.title != words {
            speed.configuration?.title = words
            speed.configuration?.baseForegroundColor = rate == 1 ? deepDim : backdropAccent
            speed.menu = UIMenu(title: String(localized: "播放速度"), children: [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2, 2.5, 3].map { r in
                UIAction(title: r.formatted(.number.locale(appLocale)) + "×", state: r == rate ? .on : .off) { _ in Vinyl.shared.setRate(r) }
            })
        }
    }

    /// Follows the player from the start, and asks it where it is while the app is on screen: the time and
    /// the lyrics move on without a word.
    func start() {
        artShadow.addSubview(video)
        view.addSubview(artShadow)
        let center = NotificationCenter.default
        center.addObserver(self, selector: #selector(sync), name: .playback, object: nil)
        center.addObserver(self, selector: #selector(sync), name: .library, object: nil)
        ticker = Timer.scheduledTimer(timeInterval: 0.5, target: self, selector: #selector(tick), userInfo: nil, repeats: true)
        ticker?.tolerance = 0.1
    }

    @objc private func tick() {
        guard UIApplication.shared.applicationState == .active, let t = vinyl.track else { return }
        if built, !view.isHidden { time(); video.tick() }
        ticks += 1
        // The sleep timer counts down even while paused.
        if ticks % 2 == 0, isPlaying || vinyl.playback.sleepSeconds > 0 || !vinyl.playback.lyrics && t.uri == shownSong && !view.isHidden { vinyl.refresh() }
    }

    @objc private func sync() {
        video.sync(vinyl.playback)
        art.isHidden = vinyl.playback.showsVideo
        guard built else { return }
        guard vinyl.track != nil else { return hide() }
        let playing = wasPlaying
        icons()
        wear(animated: true)
        if vinyl.track?.uri != shownSong { return change() }
        say()
        guard !view.isHidden else { return }
        time()
        lyrics.running = shown == .lyrics && progress == 1
        // Paused, the cover rests smaller.
        if playing != isPlaying, progress == 1, axis == .none { spring(0.55, damping: 0.6) { self.apply(1) } }
    }

    /// Nothing plays any more, as after signing out.
    private func hide() {
        guard !view.isHidden else { return }
        apply(0)
        view.isHidden = true
        root.playerShown = false
        showArt(true)
        lyrics.running = false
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
        return r.insetBy(dx: r.width * 0.055, dy: r.height * 0.055)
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
        video.fit()
        art.layer.cornerRadius = mix(7, split || mode == .cover ? 14 : 8, p)
        shade()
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
        if animated { settle(1) } else { apply(1); lyrics.running = shown == .lyrics }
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
                bounce(root.mini.art)
            }
            lyrics.running = target == 1 && shown == .lyrics
        }
    }

    // MARK: Gestures

    private enum Axis { case down, side, none }
    private var axis = Axis.none

    func gestureRecognizerShouldBegin(_ g: UIGestureRecognizer) -> Bool {
        if slider.bounds.insetBy(dx: -8, dy: -14).contains(g.location(in: slider)) { return false }
        // The lists scroll and reorder under the finger themselves.
        let list: UIView = shown == .queue ? queuePane : lyrics
        return !((shown == .queue || shown == .lyrics) && (split || mode != .cover) && list.bounds.contains(g.location(in: list)))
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
                if abs(flung) > view.bounds.width * 0.35 { skip(flung < 0 ? 1 : -1, fling: true) } else {
                    spring(0.45, damping: 0.7) { self.artShadow.transform = .identity }
                }
            }
            axis = .none
        default: break
        }
    }

    // MARK: Actions

    /// Asks for the next song or the one before; the cover flies as it comes.
    private func skip(_ to: Int, fling: Bool = false) {
        step = to
        if to > 0 { vinyl.next() } else if fling { vinyl.prevTrack() } else { vinyl.prev() }
        // The same song from its start, or none to go to: the cover comes back.
        stepGone?.cancel()
        let gone = DispatchWorkItem { [weak self] in
            guard let self else { return }
            self.step = 1
            spring(0.45, damping: 0.7) { self.artShadow.transform = .identity }
        }
        stepGone = gone
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.6, execute: gone)
    }

    /// Another song plays: its cover comes in from the side as the old one leaves.
    private func change() {
        stepGone?.cancel()
        let step = step
        self.step = 1
        // Closed, there is no cover to fly: only what plays changes.
        guard !view.isHidden, progress == 1 else {
            artShadow.transform = .identity
            load()
            if view.isHidden { bounce(root.mini.art) }
            return
        }
        let old = UIImageView(image: art.image)
        old.backgroundColor = art.backgroundColor
        old.contentMode = .scaleAspectFill
        old.clipsToBounds = true
        old.layer.cornerRadius = art.layer.cornerRadius
        old.layer.cornerCurve = .continuous
        old.bounds = artShadow.bounds
        old.center = artShadow.center
        old.transform = artShadow.transform
        UIView.transition(with: card, duration: 0.35, options: [.transitionCrossDissolve, .allowUserInteraction]) { self.load() }
        guard split || mode == .cover else {
            artShadow.transform = .identity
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
        let at = Double(slider.value) * vinyl.duration
        elapsed.text = clock(at)
        left.text = "-" + clock(vinyl.duration - at)
        // A step of VoiceOver's lets go of nothing.
        if !slider.isTracking { vinyl.seek(at) }
    }

    @objc private func slidTo() { vinyl.seek(Double(slider.value) * vinyl.duration) }

    private func like() {
        guard let t = vinyl.track else { return }
        vinyl.signedIn { vinyl.like(t, !vinyl.isLiked(t)) }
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
        guard animated else { applyMode(); apply(progress); lyrics.running = shown == .lyrics && !view.isHidden; return }
        let cover = split || new == .cover
        let panes: [(UIView, Bool)] = [(nameRow, cover), (headerRow, !cover), (lyrics, shown == .lyrics), (queuePane, shown == .queue)]
        for (pane, stays) in panes where !stays {
            UIView.animate(withDuration: 0.12, delay: 0, options: [.allowUserInteraction, .beginFromCurrentState]) { pane.alpha = 0 }
        }
        spring(0.55, damping: 0.82) { self.apply(self.progress) }
        spring(0.5, damping: 0.85, delay: 0.1) { self.applyMode() }
        lyrics.running = shown == .lyrics && !view.isHidden
    }
}

// MARK: - A bare icon that switches

/// The accent's colour with a dot under it when on. It pops as it switches.
final class Toggle: UIControl {
    private let image: UIImageView
    private let dot = UIView()
    private var name: String
    private let offName: String, pt: CGFloat, hasDot: Bool
    private(set) var on: Bool
    var tap: (() -> Void)?
    private static let haptic: UIImpactFeedbackGenerator = {
        let g = UIImpactFeedbackGenerator(style: .light)
        g.prepare()
        return g
    }()

    private let idle: UIColor, lit: UIColor
    /// `idle` is the colour while off and `lit` while on: these suit a cover's colours, the app's own pages need others.
    init(_ name: String, _ pt: CGFloat, off: String? = nil, on: Bool = false, dot hasDot: Bool = true, idle: UIColor = deepDim, lit: UIColor = backdropAccent) {
        self.name = name; offName = off ?? name; self.pt = pt; self.on = on; self.hasDot = hasDot; self.idle = idle; self.lit = lit
        image = symbol(on ? name : off ?? name, pt)
        super.init(frame: .zero)
        isAccessibilityElement = true
        accessibilityTraits = .button
        fix(self, 40, 44)
        dot.backgroundColor = lit
        dot.layer.cornerRadius = 2
        for v in [image, dot] { v.isUserInteractionEnabled = false; v.translatesAutoresizingMaskIntoConstraints = false; addSubview(v) }
        fix(dot, 4, 4)
        NSLayoutConstraint.activate([
            image.centerXAnchor.constraint(equalTo: centerXAnchor), image.centerYAnchor.constraint(equalTo: centerYAnchor),
            dot.centerXAnchor.constraint(equalTo: centerXAnchor), dot.bottomAnchor.constraint(equalTo: bottomAnchor, constant: -3),
        ])
        paint()
        addAction(UIAction { [weak self] _ in
            Toggle.haptic.impactOccurred()
            self?.tap?()
        }, for: .touchUpInside)
    }
    required init?(coder: NSCoder) { fatalError() }

    private func paint() {
        image.tintColor = on ? lit : idle
        dot.alpha = on && hasDot ? 1 : 0
        dot.transform = on ? .identity : CGAffineTransform(scaleX: 0.1, y: 0.1)
    }

    /// new is whether it is on, as what on looks like.
    func set(_ new: Bool, name: String? = nil) {
        let name = name ?? self.name
        guard new != on || name != self.name else { return }
        on = new
        self.name = name
        accessibilityTraits = on ? [.button, .selected] : .button
        swapSymbol(image, on ? name : offName, pt)
        bounce(image)
        spring(0.4, damping: 0.6) { self.paint() }
    }
}

// MARK: - Queue

/// The songs still to come: a tap plays one, its handle moves it.
final class QueueList: UITableView, UITableViewDataSource, UITableViewDelegate {
    private var songs: [Track] = []
    /// Where in the play order the first of them is.
    private var first = 0
    private var moving = false

    init() {
        super.init(frame: .zero, style: .plain)
        backgroundColor = .clear
        separatorStyle = .none
        rowHeight = 60
        dataSource = self
        delegate = self
        register(QueueCell.self, forCellReuseIdentifier: "song")
        // Only while editing does a row show its handle.
        isEditing = true
        allowsSelectionDuringEditing = true
        NotificationCenter.default.addObserver(self, selector: #selector(sync), name: .queue, object: nil)
        sync()
    }
    required init?(coder: NSCoder) { fatalError() }

    @objc private func sync() {
        guard !moving else { return }
        let q = Vinyl.shared.queue
        first = q.at + 1
        songs = q.tracks.indices.contains(q.at) ? Array(q.tracks[first...]) : []
        reloadData()
        let none = label(String(localized: "后面没有歌了"), 15, .regular, deepDim)
        none.textAlignment = .center
        backgroundView = songs.isEmpty ? none : nil
    }

    func tableView(_: UITableView, numberOfRowsInSection: Int) -> Int { songs.count }
    func tableView(_ table: UITableView, cellForRowAt at: IndexPath) -> UITableViewCell {
        let cell = table.dequeueReusableCell(withIdentifier: "song", for: at) as! QueueCell
        cell.row.show(songs[at.row], number: nil)
        return cell
    }
    func tableView(_ table: UITableView, didSelectRowAt at: IndexPath) {
        table.deselectRow(at: at, animated: true)
        Vinyl.shared.jump(to: first + at.row)
    }
    func tableView(_: UITableView, editingStyleForRowAt: IndexPath) -> UITableViewCell.EditingStyle { .none }
    func tableView(_: UITableView, shouldIndentWhileEditingRowAt: IndexPath) -> Bool { false }
    func tableView(_: UITableView, canMoveRowAt: IndexPath) -> Bool { true }
    func tableView(_ table: UITableView, moveRowAt from: IndexPath, to: IndexPath) {
        guard from.row != to.row else { return }
        songs.insert(songs.remove(at: from.row), at: to.row)
        // Go takes the place it goes before, with the song still in its old one.
        Vinyl.shared.move(first + from.row, before: first + (to.row > from.row ? to.row + 1 : to.row))
    }
}

private final class QueueCell: UITableViewCell {
    let row = SongRow(dark: true)
    override init(style: CellStyle, reuseIdentifier: String?) {
        super.init(style: style, reuseIdentifier: reuseIdentifier)
        backgroundColor = .clear
        let picked = UIView()
        picked.backgroundColor = .label.withAlphaComponent(0.08)
        selectedBackgroundView = picked
        row.frame = contentView.bounds
        row.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        contentView.addSubview(row)
    }
    required init?(coder: NSCoder) { fatalError() }
}

// MARK: - Lyrics

/// The line being sung is bright and the list glides to it. A drag looks around; a tap on a line goes there.
final class LyricsView: UIView, UITableViewDataSource, UITableViewDelegate {
    private let table = UITableView(frame: .zero, style: .plain)
    private let note = label("", 17, .medium, deepDim, lines: 0)
    /// Lines fade out into whatever is behind at both ends, which nothing painted over them could do.
    private let fade = Wash([.clear, .black, .black, .clear])
    private static let fadeTop: CGFloat = 48, fadeFoot: CGFloat = 60
    private var lines: [LyricLine] = [], synced = false
    private var current = -1
    private var link: CADisplayLink?
    private var looking = false, lookedAt = 0.0
    /// A tap while the controls are away: it brings them back. True if it did.
    var tapped: (() -> Bool)?

    /// Follows the song, while on screen.
    var running = false {
        didSet {
            guard running != oldValue else { return }
            link?.invalidate()
            link = nil
            guard running else { return }
            looking = false
            link = CADisplayLink(target: self, selector: #selector(follow))
            link?.preferredFrameRateRange = CAFrameRateRange(minimum: 15, maximum: 30, preferred: 30)
            link?.add(to: .main, forMode: .common)
            go(to: now, animated: false)
        }
    }

    init() {
        super.init(frame: .zero)
        clipsToBounds = true
        table.backgroundColor = .clear
        table.separatorStyle = .none
        table.showsVerticalScrollIndicator = false
        table.dataSource = self
        table.delegate = self
        table.estimatedRowHeight = 88
        table.register(LineCell.self, forCellReuseIdentifier: "line")
        table.frame = bounds
        table.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        addSubview(table)
        note.translatesAutoresizingMaskIntoConstraints = false
        note.textAlignment = .center
        addSubview(note)
        mask = fade
        NSLayoutConstraint.activate([
            note.centerXAnchor.constraint(equalTo: centerXAnchor), note.centerYAnchor.constraint(equalTo: centerYAnchor),
            note.widthAnchor.constraint(lessThanOrEqualTo: widthAnchor),
        ])
        let center = NotificationCenter.default
        center.addObserver(self, selector: #selector(load), name: .lyrics, object: nil)
        center.addObserver(self, selector: #selector(say), name: .playback, object: nil)
        addGestureRecognizer({ let g = UITapGestureRecognizer(target: self, action: #selector(tap)); g.cancelsTouchesInView = false; return g }())
        load()
    }
    required init?(coder: NSCoder) { fatalError() }

    @objc private func load() {
        let got = Vinyl.shared.lyrics
        lines = got.lines
        synced = got.synced
        current = -1
        setNeedsLayout()
        table.reloadData()
        table.setContentOffset(CGPoint(x: 0, y: -table.adjustedContentInset.top), animated: false)
        say()
        if running { go(to: now, animated: false) }
    }

    @objc private func say() {
        note.isHidden = !lines.isEmpty
        note.text = Vinyl.shared.playback.lyrics ? (Vinyl.shared.track?.episode == true ? String(localized: "这集没有文稿") : String(localized: "这首歌没有歌词")) : String(localized: "正在找歌词…")
    }

    /// The line at the song's position: the last begun, -1 before the first.
    private var now: Int {
        guard synced else { return -1 }
        let ms = Int(Vinyl.shared.lyricTime)
        var low = 0, high = lines.count
        while low < high {
            let mid = (low + high) / 2
            if lines[mid].at <= ms { low = mid + 1 } else { high = mid }
        }
        return low - 1
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        fade.frame = bounds
        let height = max(bounds.height, Self.fadeTop + Self.fadeFoot)
        fade.stops = [0, Self.fadeTop / height, 1 - Self.fadeFoot / height, 1].map { NSNumber(value: Double($0)) }
        // Even the first line rests clear of the fade.
        let above = synced ? max(bounds.height * 0.3, Self.fadeTop) : Self.fadeTop + 4
        guard table.contentInset.top != above else { return }
        table.contentInset = .init(top: above, left: 0, bottom: bounds.height * 0.5, right: 0)
        if running, current >= 0 { center(animated: false) }
    }

    @objc private func follow() {
        guard synced, !lines.isEmpty else { return }
        if looking, !table.isTracking, !table.isDecelerating, CACurrentMediaTime() - lookedAt > 3 {
            looking = false
            center(animated: true)
        }
        go(to: now, animated: true)
        light()
    }

    private func go(to line: Int, animated: Bool) {
        guard line != current else { return }
        current = line
        UIView.animate(withDuration: animated ? 0.4 : 0, delay: 0, options: [.allowUserInteraction, .beginFromCurrentState]) {
            for case let cell as LineCell in self.table.visibleCells { self.paint(cell) }
        }
        if !looking { center(animated: animated) }
    }

    private func center(animated: Bool) {
        guard current >= 0, current < lines.count else {
            table.setContentOffset(CGPoint(x: 0, y: -table.adjustedContentInset.top), animated: animated)
            return
        }
        table.scrollToRow(at: IndexPath(row: current, section: 0), at: .top, animated: animated && !UIAccessibility.isReduceMotionEnabled)
    }

    private func paint(_ cell: LineCell) {
        guard let row = table.indexPath(for: cell)?.row else { return }
        cell.paint(!synced ? .plain : row == current ? .sung : .other)
    }

    /// Lights the current line up to where the singing is.
    private func light() {
        guard current >= 0, current < lines.count, let cell = table.cellForRow(at: IndexPath(row: current, section: 0)) as? LineCell else { return }
        let line = lines[current]
        let next = current + 1 < lines.count ? lines[current + 1].at : line.at + 5000
        // Most of the way to the next line, where the line's own end is not known.
        let end = line.end > line.at ? min(line.end, max(next, line.at + 1)) : line.at + (next - line.at) * 85 / 100
        cell.light(min(1, max(0, (Vinyl.shared.lyricTime - Double(line.at)) / Double(max(1, end - line.at)))))
    }

    func tableView(_: UITableView, numberOfRowsInSection: Int) -> Int { lines.count }
    func tableView(_ table: UITableView, cellForRowAt at: IndexPath) -> UITableViewCell {
        let cell = table.dequeueReusableCell(withIdentifier: "line", for: at) as! LineCell
        cell.show(lines[at.row])
        cell.paint(!synced ? .plain : at.row == current ? .sung : .other)
        return cell
    }
    func scrollViewWillBeginDragging(_: UIScrollView) { looking = true; lookedAt = CACurrentMediaTime(); _ = tapped?() }
    func scrollViewDidEndDragging(_: UIScrollView, willDecelerate: Bool) { lookedAt = CACurrentMediaTime() }
    func scrollViewDidEndDecelerating(_: UIScrollView) { lookedAt = CACurrentMediaTime() }

    @objc private func tap(_ g: UITapGestureRecognizer) {
        if tapped?() == true { return }
        guard synced, let at = table.indexPathForRow(at: g.location(in: table)) else { return }
        looking = false
        Vinyl.shared.seek(Double(lines[at.row].at + Vinyl.shared.playback.videoLeadMs) / 1000)
    }
}

private final class LineCell: UITableViewCell {
    enum Look { case sung, other, plain }
    private static let unsung: CGFloat = 0.32
    private let line = label("", UIDevice.current.userInterfaceIdiom == .pad ? 30 : 28, .bold, lines: 0), translation = label("", 16, .medium, lines: 0)
    private var text = "", lit = -1

    override init(style: CellStyle, reuseIdentifier: String?) {
        super.init(style: style, reuseIdentifier: reuseIdentifier)
        backgroundColor = .clear
        selectionStyle = .none
        let column = stack(.vertical, 5, [line, translation])
        column.translatesAutoresizingMaskIntoConstraints = false
        contentView.addSubview(column)
        NSLayoutConstraint.activate([
            column.topAnchor.constraint(equalTo: contentView.topAnchor), column.bottomAnchor.constraint(equalTo: contentView.bottomAnchor, constant: -26),
            column.leadingAnchor.constraint(equalTo: contentView.leadingAnchor), column.trailingAnchor.constraint(equalTo: contentView.trailingAnchor),
        ])
    }
    required init?(coder: NSCoder) { fatalError() }

    func show(_ l: LyricLine) {
        text = l.text.isEmpty ? "♪" : l.text
        lit = -1
        line.attributedText = nil
        line.text = text
        translation.text = l.translation
        translation.isHidden = l.translation.isEmpty
    }

    func paint(_ look: Look) {
        line.alpha = look == .other ? Self.unsung : 1
        translation.alpha = look == .other ? Self.unsung : 0.8
        if look != .sung, lit != -1 {
            lit = -1
            line.attributedText = nil
            line.text = text
            line.textColor = .label
        }
    }

    /// Bright up to part of the line, the next character fading in.
    func light(_ part: Double) {
        let reached = part * Double(text.count), step = Int(reached * 8)
        guard step != lit else { return }
        lit = step
        let shown = NSMutableAttributedString(string: text)
        for (i, at) in text.indices.enumerated() {
            let on = min(1, max(0, reached - Double(i)))
            shown.addAttribute(.foregroundColor, value: UIColor.label.withAlphaComponent(Self.unsung + (1 - Self.unsung) * on), range: NSRange(at..<text.index(after: at), in: text))
        }
        line.attributedText = shown
    }
}
