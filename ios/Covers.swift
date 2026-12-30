// Pictures: fetched through Go, by the way the proxy settings say, and kept in memory and on disk.
import CryptoKit
import ImageIO
import Mobile
import UIKit

@MainActor final class Covers {
    static let shared = Covers()
    private let memory = NSCache<NSString, UIImage>()
    private let folder = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0].appendingPathComponent("covers")
    private var waiting: [String: [(UIImage?) -> Void]] = [:]
    private let work: OperationQueue = {
        let q = OperationQueue()
        q.maxConcurrentOperationCount = 8
        q.qualityOfService = .userInitiated
        return q
    }()

    private init() {
        memory.totalCostLimit = 120 << 20
        try? FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        work.addOperation { [folder] in Covers.prune(folder, to: 200 << 20) }
    }

    /// The picture at url if it is in memory: large pictures stand in for small ones.
    func ready(_ url: String, _ side: Int) -> UIImage? { memory.object(forKey: "\(side) \(url)" as NSString) }

    /// Loads the picture at url, at most side pixels wide.
    func load(_ url: String, _ side: Int, _ got: @escaping (UIImage?) -> Void) {
        guard !url.isEmpty else { return got(nil) }
        if let image = ready(url, side) { return got(image) }
        let key = "\(side) \(url)"
        if waiting[key] != nil { waiting[key]!.append(got); return }
        waiting[key] = [got]
        let file = folder.appendingPathComponent(SHA256.hash(data: Data(url.utf8)).prefix(16).map { String(format: "%02x", $0) }.joined())
        work.addOperation {
            var data = try? Data(contentsOf: file)
            if data != nil {
                // Used now: prune drops those used longest ago.
                try? FileManager.default.setAttributes([.modificationDate: Date()], ofItemAtPath: file.path)
            } else {
                var error: NSError?
                data = MobilePicture(url, &error)
                if error == nil, let data { try? data.write(to: file, options: .atomic) }
            }
            let image = data.flatMap { Covers.decode($0, side) }
            DispatchQueue.main.async {
                if let image { self.memory.setObject(image, forKey: key as NSString, cost: Int(image.size.width * image.size.height) * 4) }
                self.waiting.removeValue(forKey: key)?.forEach { $0(image) }
            }
        }
    }

    nonisolated private static func decode(_ data: Data, _ side: Int) -> UIImage? {
        guard let source = CGImageSourceCreateWithData(data as CFData, nil) else { return nil }
        let options = [kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceCreateThumbnailWithTransform: true,
                       kCGImageSourceShouldCacheImmediately: true, kCGImageSourceThumbnailMaxPixelSize: side] as [CFString: Any]
        return CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary).map { UIImage(cgImage: $0) }
    }

    nonisolated private static func prune(_ folder: URL, to limit: Int) {
        let keys: Set<URLResourceKey> = [.fileSizeKey, .contentModificationDateKey]
        let files = (try? FileManager.default.contentsOfDirectory(at: folder, includingPropertiesForKeys: Array(keys))) ?? []
        var kept = files.compactMap { url in (try? url.resourceValues(forKeys: keys)).map { (url, $0.fileSize ?? 0, $0.contentModificationDate ?? .distantPast) } }
        var size = kept.reduce(0) { $0 + $1.1 }
        kept.sort { $0.2 < $1.2 }
        for (url, bytes, _) in kept where size > limit {
            try? FileManager.default.removeItem(at: url)
            size -= bytes
        }
    }
}

/// A view that shows the picture at an address, a quiet square until it is in.
final class CoverView: UIImageView {
    private(set) var url = ""
    private var side = 0
    /// An artist's picture is a circle, whatever its size.
    var round = false { didSet { setNeedsLayout() } }
    override func layoutSubviews() {
        super.layoutSubviews()
        if round { layer.cornerRadius = bounds.width / 2 }
    }

    /// points is how wide it shows at most, to load no more pixels than that takes.
    func show(_ new: String, points: CGFloat) {
        let pixels = Int(points * UIScreen.main.scale)
        guard new != url || pixels != side else { return }
        url = new
        side = pixels
        backgroundColor = .tertiarySystemFill
        if new == likedURI || new == likedGreen {
            image = likedArt(new)
            return
        }
        image = Covers.shared.ready(new, pixels)
        guard image == nil, !new.isEmpty else { return }
        Covers.shared.load(new, pixels) { [weak self] got in
            guard let self, self.url == new, let got else { return }
            UIView.transition(with: self, duration: 0.2, options: [.transitionCrossDissolve, .allowUserInteraction]) { self.image = got }
        }
    }
}

/// The liked songs' cover in Spotify's green, as the phone's shortcut has it.
let likedGreen = "liked:green"
@MainActor private var likedDrawn: [String: UIImage] = [:]

/// The cover of the liked songs, as on the desktop: a white heart on violet fading to mint; or on green.
@MainActor func likedArt(_ name: String) -> UIImage {
    if let drawn = likedDrawn[name] { return drawn }
    let green = name == likedGreen
    let drawn = UIGraphicsImageRenderer(size: CGSize(width: 300, height: 300)).image { context in
        let colors = (green ? [0x1DB954, 0x1DB954] : [0x450AF5, 0xC4EFD9]).map { UIColor(rgb: $0).cgColor } as CFArray
        let fade = CGGradient(colorsSpace: nil, colors: colors, locations: nil)!
        context.cgContext.drawLinearGradient(fade, start: .zero, end: CGPoint(x: 300, y: 300), options: [])
        let heart = UIImage(systemName: "heart.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 110, weight: .semibold))!.withTintColor(green ? .black : .white)
        heart.draw(at: CGPoint(x: 150 - heart.size.width / 2, y: 150 - heart.size.height / 2))
    }
    likedDrawn[name] = drawn
    return drawn
}
