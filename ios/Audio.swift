// The system's side of playing: the audio session, the lock screen and its buttons, calls and
// headphones, and the time it takes to go on to the next song out of sight.
import AVFoundation
import MediaPlayer
import Mobile
import UIKit

@MainActor final class Audio: NSObject {
    static let shared = Audio()
    private let session = AVAudioSession.sharedInstance()
    private var active = false
    /// Playing as a call or another app took the sound: it goes on once that is over.
    private var interrupted = false
    private var outside = false
    /// A video's page has a session of its own, and only one of the two sounds at a time: taking the sound
    /// for the app's stops the video, and the video's start looks like a call. The page sees to calls itself.
    private var pagePlays: Bool { Vinyl.shared.playback.showsVideo && !outside }
    private var task = UIBackgroundTaskIdentifier.invalid
    private var taskEnd: DispatchWorkItem?
    private var shown = "", artwork: MPMediaItemArtwork?, artworkOf = ""
    private var told = "", toldAt = 0.0, toldPosition = 0.0

    func start() {
        do { try session.setCategory(.playback, mode: .default) } catch { log("audio: no playback category: \((error as NSError).code)") }
        let center = NotificationCenter.default
        center.addObserver(self, selector: #selector(interruption), name: AVAudioSession.interruptionNotification, object: session)
        center.addObserver(self, selector: #selector(routeChange), name: AVAudioSession.routeChangeNotification, object: session)
        center.addObserver(self, selector: #selector(reset), name: AVAudioSession.mediaServicesWereResetNotification, object: session)
        center.addObserver(self, selector: #selector(hidden), name: UIApplication.didEnterBackgroundNotification, object: nil)
        center.addObserver(self, selector: #selector(back), name: UIApplication.willEnterForegroundNotification, object: nil)

        let keys = MPRemoteCommandCenter.shared(), vinyl = Vinyl.shared
        func on(_ command: MPRemoteCommand, _ name: String, _ act: @escaping @MainActor (MPRemoteCommandEvent) -> Void) {
            command.addTarget { event in
                DispatchQueue.main.async {
                    log("remote: \(name)")
                    // Woken from a suspension, it needs a moment to get the song going.
                    self.hold()
                    act(event)
                }
                return .success
            }
        }
        on(keys.playCommand, "play") { _ in vinyl.setPlaying(true) }
        on(keys.pauseCommand, "pause") { _ in vinyl.setPlaying(false) }
        on(keys.togglePlayPauseCommand, "toggle") { _ in vinyl.togglePlay() }
        on(keys.nextTrackCommand, "next") { _ in vinyl.next() }
        on(keys.previousTrackCommand, "previous") { _ in vinyl.prev() }
        on(keys.changePlaybackPositionCommand, "seek") { event in
            if let to = (event as? MPChangePlaybackPositionCommandEvent)?.positionTime { vinyl.seek(to) }
        }
    }

    /// The listener asked for a song: the sound is the app's again, whoever took it.
    func willPlay() {
        interrupted = false
        if !Vinyl.shared.playback.remote && !Vinyl.shared.playback.connecting && !pagePlays { activate() }
    }

    private func activate() {
        do {
            try session.setActive(true)
            if !active { log("audio: session active, out to \(session.currentRoute.outputs.map(\.portType.rawValue).joined(separator: ","))") }
            active = true
        } catch {
            active = false
            log("audio: session not active: \((error as NSError).code)")
        }
    }

    // MARK: What plays

    func follow(_ p: Playback) {
        if p.remote {
            interrupted = false
            letGo()
            if active {
                do {
                    try session.setActive(false, options: .notifyOthersOnDeactivation)
                    active = false
                } catch { log("audio: cannot deactivate: \((error as NSError).code)") }
            }
            if !told.isEmpty {
                MPNowPlayingInfoCenter.default().nowPlayingInfo = nil
                told = ""
            }
            return
        }
        if pagePlays {
            // Not let go of, which would stop the song's last moment: the page takes it.
            (active, interrupted) = (false, false)
        } else if p.playing, !active, !interrupted { activate() }
        // Between songs nothing sounds, and iOS would suspend the app before the next has its licence.
        if p.playing, UIApplication.shared.applicationState != .active, p.loading || !p.error.isEmpty || p.track?.id != shown { hold() }
        shown = p.track?.id ?? ""
        show(p)
    }

    private func show(_ p: Playback) {
        let center = MPNowPlayingInfoCenter.default()
        guard let t = p.track else {
            center.nowPlayingInfo = nil
            told = ""
            return
        }
        // The system moves the time on by itself: it is told of what changed, and of a jump.
        let speed = p.playing && !p.loading ? (t.episode && p.rate > 0 ? p.rate : 1) : 0
        let position = Vinyl.shared.position, now = CACurrentMediaTime()
        let what = "\(t.uri) \(speed) \(Vinyl.shared.duration) \(artwork != nil)"
        if what == told, abs(toldPosition + (now - toldAt) * speed - position) < 1.5 { return }
        (told, toldAt, toldPosition) = (what, now, position)
        var info: [String: Any] = [
            MPMediaItemPropertyTitle: t.name,
            MPMediaItemPropertyArtist: t.by,
            MPMediaItemPropertyAlbumTitle: t.album.name,
            MPMediaItemPropertyPlaybackDuration: Vinyl.shared.duration,
            MPNowPlayingInfoPropertyElapsedPlaybackTime: position,
            MPNowPlayingInfoPropertyPlaybackRate: speed,
            MPNowPlayingInfoPropertyDefaultPlaybackRate: 1.0,
            MPNowPlayingInfoPropertyMediaType: MPNowPlayingInfoMediaType.audio.rawValue,
        ]
        if artworkOf != t.album.picUrl {
            artworkOf = t.album.picUrl
            artwork = nil
            Covers.shared.load(t.album.picUrl, 600) { [weak self] image in
                guard let self, let image, self.artworkOf == t.album.picUrl else { return }
                self.artwork = Audio.artwork(image)
                if !Vinyl.shared.playback.remote { self.show(Vinyl.shared.playback) }
            }
        }
        if let artwork { info[MPMediaItemPropertyArtwork] = artwork }
        center.nowPlayingInfo = info
    }

    // MediaPlayer asks for the image on a queue of its own, where a closure of the main actor's would trap.
    nonisolated private static func artwork(_ image: UIImage) -> MPMediaItemArtwork {
        MPMediaItemArtwork(boundsSize: image.size) { _ in image }
    }

    // MARK: Out of sight

    /// Keeps the app running for a while with nothing sounding.
    private func hold() {
        guard !Vinyl.shared.playback.remote else { return }
        taskEnd?.cancel()
        if task == .invalid {
            log("background: holding on for the song, \(Int(min(UIApplication.shared.backgroundTimeRemaining, 999)))s left")
            task = UIApplication.shared.beginBackgroundTask(withName: "next song") { [weak self] in
                log("background: out of time")
                self?.letGo()
            }
        }
        let end = DispatchWorkItem { [weak self] in
            guard let self else { return }
            let p = Vinyl.shared.playback
            // Still waiting for the network or Spotify: for as long as iOS lets it.
            if p.playing, p.loading || !p.error.isEmpty { self.hold() } else { self.letGo() }
        }
        taskEnd = end
        DispatchQueue.main.asyncAfter(deadline: .now() + 12, execute: end)
    }

    private func letGo() {
        taskEnd?.cancel()
        guard task != .invalid else { return }
        UIApplication.shared.endBackgroundTask(task)
        task = .invalid
    }

    @objc private func hidden() {
        outside = true
        // The song takes over from the video: its session has to be there before iOS suspends the app.
        if Vinyl.shared.playback.showsVideo, Vinyl.shared.isPlaying { activate() }
        Vinyl.shared.tell { MobileSetVideoBackground(true) }
        flushListeningInBackground()
        log("background: entered, playing=\(Vinyl.shared.isPlaying)")
        if !Vinyl.shared.playback.remote { hold() }
        Vinyl.shared.saveSession()
    }

    @objc private func back() {
        // As the app starts, too.
        guard outside else { return }
        outside = false
        Vinyl.shared.tell { MobileSetVideoBackground(false) }
        log("background: left")
        letGo()
        Vinyl.shared.resumed()
    }

    // MARK: Calls, headphones

    // The session's notifications come on threads of the system's.
    @objc nonisolated private func interruption(_ note: Notification) {
        let type = (note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt).flatMap(AVAudioSession.InterruptionType.init)
        let options = AVAudioSession.InterruptionOptions(rawValue: note.userInfo?[AVAudioSessionInterruptionOptionKey] as? UInt ?? 0)
        DispatchQueue.main.async {
            guard !Vinyl.shared.playback.remote else { return }
            if self.pagePlays { return log("audio: interruption \(type == .began ? "began" : "ended"), left to the video") }
            let playing = Vinyl.shared.isPlaying
            log("audio: interruption \(type == .began ? "began" : "ended"), playing=\(playing) resume=\(options.contains(.shouldResume))")
            if type == .began {
                self.active = false
                self.interrupted = playing
                if playing { Vinyl.shared.tell { MobilePauseLocal() } }
            } else if self.interrupted {
                self.interrupted = false
                guard options.contains(.shouldResume) else { return }
                self.activate()
                Vinyl.shared.setPlaying(true)
            }
        }
    }

    @objc nonisolated private func routeChange(_ note: Notification) {
        let reason = (note.userInfo?[AVAudioSessionRouteChangeReasonKey] as? UInt).flatMap(AVAudioSession.RouteChangeReason.init)
        guard reason == .oldDeviceUnavailable else { return }
        DispatchQueue.main.async {
            guard !Vinyl.shared.playback.remote else { return }
            log("audio: headphones gone")
            Vinyl.shared.tell { MobilePauseLocal() }
        }
    }

    /// The system's audio started over, and every player with it: the next play opens the song anew.
    @objc nonisolated private func reset(_ note: Notification) {
        DispatchQueue.main.async {
            log("audio: media services were reset")
            self.active = false
            try? self.session.setCategory(.playback, mode: .default)
            Vinyl.shared.tell { MobileRelease() }
        }
    }
}
