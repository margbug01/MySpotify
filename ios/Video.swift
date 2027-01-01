import Mobile
import UIKit
import WebKit

extension Vinyl {
    var lyricTime: Double { position * 1000 - Double(playback.videoLeadMs) }
}

/// Go owns the timeline and the page. The same web view moves between the cover and full screen.
final class Video: UIControl, WKNavigationDelegate {
    let toggle = button(.plain())
    private var web: WKWebView?
    private weak var slot: UIView?
    private var screen: VideoScreen?

    init() {
        super.init(frame: .zero)
        backgroundColor = .black
        clipsToBounds = true
        layer.cornerCurve = .continuous
        isHidden = true
        isAccessibilityElement = true
        accessibilityTraits = .button
        accessibilityLabel = String(localized: "全屏")
        addAction(UIAction { [weak self] _ in self?.expand() }, for: .touchUpInside)
        toggle.setContentHuggingPriority(.required, for: .horizontal)
        toggle.configuration?.contentInsets = .init(top: 0, leading: 8, bottom: 0, trailing: 8)
        toggle.configuration?.titleTextAttributesTransformer = .init { attributes in
            var attributes = attributes
            attributes.font = .systemFont(ofSize: 14, weight: .bold)
            return attributes
        }
        fix(toggle, nil, 44)
        toggle.addAction(UIAction { _ in
            let on = !Vinyl.shared.playback.videoOn
            Vinyl.shared.tell { MobileSetVideo(on) }
        }, for: .touchUpInside)
    }
    required init?(coder: NSCoder) { fatalError() }

    func load(_ address: String) {
        web?.navigationDelegate = nil
        web?.stopLoading()
        web?.removeFromSuperview()
        web = nil
        guard !address.isEmpty else { return }
        guard let url = URL(string: address) else { return failed() }
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.allowsInlineMediaPlayback = true
        config.mediaTypesRequiringUserActionForPlayback = []
        config.allowsPictureInPictureMediaPlayback = false
        let page = WKWebView(frame: bounds, configuration: config)
        page.isUserInteractionEnabled = false
        page.scrollView.contentInsetAdjustmentBehavior = .never
        page.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        page.navigationDelegate = self
        web = page
        addSubview(page)
        page.load(URLRequest(url: url))
    }

    private func failed() {
        load("")
        Vinyl.shared.tell { MobileVideoError() }
    }
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) { failed() }
    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) { failed() }
    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) { failed() }

    func sync(_ p: Playback) {
        toggle.isHidden = !p.hasVideo
        toggle.configuration?.title = p.track?.episode == true ? String(localized: "视频") : "MV"
        toggle.configuration?.baseForegroundColor = p.videoOn ? backdropAccent : deepDim
        toggle.accessibilityTraits = p.videoOn ? [.button, .selected] : .button
        if !p.showsVideo { close() }
        isHidden = !p.showsVideo
        tick()
    }

    func fit() {
        guard screen == nil, let box = superview?.bounds else { return }
        let height = box.width * 9 / 16
        frame = CGRect(x: 0, y: box.midY - height / 2, width: box.width, height: height)
        layer.cornerRadius = min(14, height / 8)
    }

    func tick() { screen?.update() }

    private func expand() {
        guard let root = Root.current, screen == nil else { return }
        slot = superview
        let full = VideoScreen()
        screen = full
        full.modalPresentationStyle = .overFullScreen
        full.modalPresentationCapturesStatusBarAppearance = true
        full.exit.addAction(UIAction { [weak self] _ in self?.close() }, for: .touchUpInside)
        full.loadViewIfNeeded()
        full.canvas.insertSubview(self, at: 0)
        layer.cornerRadius = 0
        frame = full.canvas.bounds
        autoresizingMask = [.flexibleWidth, .flexibleHeight]
        isUserInteractionEnabled = false
        root.present(full, animated: false)
    }

    private func close() {
        guard let full = screen else { return }
        screen = nil
        autoresizingMask = []
        isUserInteractionEnabled = true
        slot?.addSubview(self)
        fit()
        full.dismiss(animated: false)
    }
}

private final class VideoScreen: UIViewController {
    let canvas = UIView(), exit = icon("arrow.down.right.and.arrow.up.left", 21, .white)
    private let play = icon("pause.fill", 30, .white), slider = UISlider()
    private let lyric = label("", 18, .semibold, .white, lines: 2)
    private let controls = UIView()
    private var hide: DispatchWorkItem?
    private var vinyl: Vinyl { .shared }
    override var prefersStatusBarHidden: Bool { true }
    override var prefersHomeIndicatorAutoHidden: Bool { true }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black
        view.addSubview(canvas)
        let tap = UIButton()
        tap.isAccessibilityElement = false
        tap.addAction(UIAction { [weak self] _ in self?.reveal() }, for: .touchUpInside)
        canvas.addSubview(tap)
        canvas.addSubview(controls)
        controls.backgroundColor = UIColor.black.withAlphaComponent(0.38)
        controls.addSubview(exit)
        exit.accessibilityLabel = String(localized: "退出全屏")
        play.accessibilityLabel = String(localized: "播放或暂停")
        play.addAction(UIAction { [weak self] _ in self?.reveal(); Vinyl.shared.togglePlay() }, for: .touchUpInside)
        slider.minimumTrackTintColor = .white
        slider.maximumTrackTintColor = UIColor.white.withAlphaComponent(0.35)
        slider.isContinuous = false
        slider.addAction(UIAction { [weak self] _ in
            guard let self else { return }
            self.vinyl.seek(Double(self.slider.value) * self.vinyl.duration)
            self.reveal()
        }, for: .valueChanged)
        let row = stack(.horizontal, 18, [play, slider], align: .center)
        controls.addSubview(row)
        lyric.textAlignment = .center
        lyric.layer.shadowColor = UIColor.black.cgColor
        lyric.layer.shadowOpacity = 1
        lyric.layer.shadowRadius = 3
        lyric.layer.shadowOffset = .zero
        lyric.isUserInteractionEnabled = false
        canvas.addSubview(lyric)
        for v in [tap, controls, row, lyric] { v.translatesAutoresizingMaskIntoConstraints = false }
        NSLayoutConstraint.activate([
            tap.leadingAnchor.constraint(equalTo: canvas.leadingAnchor), tap.topAnchor.constraint(equalTo: canvas.topAnchor),
            tap.trailingAnchor.constraint(equalTo: canvas.trailingAnchor), tap.bottomAnchor.constraint(equalTo: canvas.bottomAnchor),
            controls.leadingAnchor.constraint(equalTo: canvas.leadingAnchor), controls.trailingAnchor.constraint(equalTo: canvas.trailingAnchor),
            controls.topAnchor.constraint(equalTo: canvas.topAnchor), controls.bottomAnchor.constraint(equalTo: canvas.bottomAnchor),
            exit.leadingAnchor.constraint(equalTo: controls.leadingAnchor, constant: 60), exit.topAnchor.constraint(equalTo: controls.topAnchor, constant: 12),
            row.leadingAnchor.constraint(equalTo: exit.leadingAnchor), row.trailingAnchor.constraint(equalTo: controls.trailingAnchor, constant: -60),
            row.bottomAnchor.constraint(equalTo: controls.bottomAnchor, constant: -20),
            lyric.leadingAnchor.constraint(equalTo: row.leadingAnchor), lyric.trailingAnchor.constraint(equalTo: row.trailingAnchor),
            lyric.bottomAnchor.constraint(equalTo: row.topAnchor, constant: -8),
        ])
        update()
        reveal()
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        // Rotate inside the window even with rotation lock or a narrow iPad window.
        let size = view.bounds.size, portrait = size.height > size.width
        canvas.bounds.size = portrait ? CGSize(width: size.height, height: size.width) : size
        canvas.center = CGPoint(x: view.bounds.midX, y: view.bounds.midY)
        canvas.transform = portrait ? CGAffineTransform(rotationAngle: .pi / 2) : .identity
    }

    private func reveal() {
        controls.alpha = 1
        hide?.cancel()
        guard !UIAccessibility.isVoiceOverRunning else { return }
        let work = DispatchWorkItem { [weak self] in
            guard let self else { return }
            if self.slider.isTracking { return self.reveal() }
            UIView.animate(withDuration: 0.25) { self.controls.alpha = 0 }
        }
        hide = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 3, execute: work)
    }

    func update() {
        play.configuration?.image = UIImage(systemName: vinyl.isPlaying ? "pause.fill" : "play.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 30))
        if !slider.isTracking { slider.value = vinyl.duration > 0 ? Float(vinyl.position / vinyl.duration) : 0 }
        let ms = vinyl.lyricTime
        lyric.text = vinyl.lyrics.synced ? vinyl.lyrics.lines.last { Double($0.at) <= ms }?.text : nil
    }
}
