// The colours a page takes from a cover: deep ones that white text reads on, or for a pale sleeve pale ones
// that dark text does, and one to tint a card with.
import UIKit

/// top, mid and bottom run down an album's page and the player, all three dark enough for white text or, if
/// isLight, pale enough for black; tint is the cover's own colour, to be laid thinly over a light page.
struct Artwork: Equatable {
    let isLight: Bool
    let top, mid, bottom, tint: UIColor
    /// The look of what stands on these colours.
    var style: UIUserInterfaceStyle { isLight ? .light : .dark }
    /// Dark whatever the cover, for a card in the dark and round a video.
    var deep: Artwork { isLight ? Artwork(main: HSL(tint), other: HSL(tint)) : self }
    /// What stands before a cover is in, and for one without a colour of its own: black, white, grey.
    static let plain = Artwork(main: HSL(h: 220 / 360, s: 0.06, l: 0.27), other: HSL(h: 220 / 360, s: 0.06, l: 0.2))

    fileprivate init(main: HSL, other: HSL) {
        // White at 78%, as the smaller text is, still has 4.5:1 where white itself has 7:1.
        isLight = false
        top = main.under(white: 7, l: 0.22...0.36, s: 0.78).color
        mid = main.under(white: 9.5, l: 0.15...0.25, s: 0.72).color
        bottom = other.under(white: 12.5, l: 0.09...0.15, s: 0.62).color
        tint = HSL(h: main.h, s: main.s, l: min(0.55, max(0.38, main.l))).color
    }

    /// A haze of a pale sleeve's own white, r, g and b on average. Near white the least cast counts as strong
    /// colour, so its strength goes by how far the three are apart.
    fileprivate init(pale r: Double, _ g: Double, _ b: Double, tint: UIColor) {
        let cast = max(r, g, b) - min(r, g, b), own = HSL(r, g, b)
        let c = cast < 0.01 ? HSL(h: 215 / 360, s: 0.12, l: 0) : HSL(h: own.h, s: min(0.5, own.s, cast * 12), l: 0)
        isLight = true
        (top, mid, bottom) = (HSL(h: c.h, s: c.s, l: 0.89).color, HSL(h: c.h, s: c.s, l: 0.94).color, HSL(h: c.h, s: c.s, l: 0.97).color)
        self.tint = tint
    }

    /// The colours of the picture's inside: a white or black frame round a sleeve is not its colour.
    init(_ image: CGImage) {
        let n = 40
        var pixels = [UInt8](repeating: 0, count: n * n * 4)
        let edge = 0.12, w = CGFloat(image.width), h = CGFloat(image.height)
        let inside = image.cropping(to: CGRect(x: w * edge, y: h * edge, width: w * (1 - 2 * edge), height: h * (1 - 2 * edge))) ?? image
        pixels.withUnsafeMutableBytes {
            let context = CGContext(data: $0.baseAddress, width: n, height: n, bitsPerComponent: 8, bytesPerRow: n * 4,
                                    space: CGColorSpace(name: CGColorSpace.sRGB)!, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
            context?.interpolationQuality = .medium
            context?.draw(inside, in: CGRect(x: 0, y: 0, width: n, height: n))
        }
        // The hues, 20 degrees each, with how much of the picture has them and how strongly.
        var hues = [(weight: Double, count: Int, r: Double, g: Double, b: Double)](repeating: (0, 0, 0, 0, 0), count: 18)
        // Those both bright to the eye and pale: vivid yellow is bright too, but no pale sleeve.
        var luma = 0.0, pale = (count: 0.0, r: 0.0, g: 0.0, b: 0.0)
        for i in stride(from: 0, to: pixels.count, by: 4) {
            let r = Double(pixels[i]) / 255, g = Double(pixels[i + 1]) / 255, b = Double(pixels[i + 2]) / 255
            let c = HSL(r, g, b), y = 0.2126 * r + 0.7152 * g + 0.0722 * b
            luma += y
            if y >= 0.7, c.l >= 0.7 { pale = (pale.count + 1, pale.r + r, pale.g + g, pale.b + b) }
            guard c.s >= 0.14, (0.1...0.88).contains(c.l) else { continue }
            let k = min(17, Int(c.h * 18)), weight = max(r, g, b) - min(r, g, b)
            hues[k].weight += weight
            hues[k].count += 1
            hues[k].r += r * weight; hues[k].g += g * weight; hues[k].b += b * weight
        }
        func colour(_ k: Int) -> HSL { HSL(hues[k].r / hues[k].weight, hues[k].g / hues[k].weight, hues[k].b / hues[k].weight) }
        // A speck of colour on a black and white sleeve does not make its page that colour.
        let ranked = hues.indices.filter { hues[$0].count > n * n / 25 }.sorted { hues[$0].weight > hues[$1].weight }
        var deep = Artwork.plain
        if let first = ranked.first {
            let main = colour(first)
            let other = ranked.dropFirst().first { hues[$0].weight > hues[first].weight / 4 && colour($0).away(from: main) > 24 / 360 }.map(colour) ?? main
            deep = Artwork(main: main, other: other)
        }
        let all = Double(n * n)
        guard luma / all >= 0.72, pale.count / all >= 0.6 else { self = deep; return }
        self.init(pale: pale.r / pale.count, pale.g / pale.count, pale.b / pale.count, tint: deep.tint)
    }

    // MARK: Of a cover, by its address

    @MainActor private static var kept: [String: Artwork] = [:]

    /// The colours of the cover at url, at once if they are known. points is how wide the page shows it,
    /// for the two to share one download.
    @MainActor static func of(_ url: String, points: CGFloat, _ got: @escaping (Artwork) -> Void) {
        if let ready = kept[url] { return got(ready) }
        func take(_ image: UIImage?) {
            guard let image = image?.cgImage else { return got(.plain) }
            let made = Artwork(image)
            kept[url] = made
            got(made)
        }
        if url == likedURI { return take(likedArt(url)) }
        Covers.shared.load(url, Int(points * UIScreen.main.scale), take)
    }
}

/// How well a reads on b, by WCAG: 1 to 21.
func contrast(_ a: UIColor, _ b: UIColor) -> Double {
    func light(_ c: UIColor) -> Double {
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0
        c.getRed(&r, green: &g, blue: &b, alpha: nil)
        func linear(_ v: CGFloat) -> Double { v <= 0.04045 ? Double(v) / 12.92 : pow((Double(v) + 0.055) / 1.055, 2.4) }
        return 0.2126 * linear(r) + 0.7152 * linear(g) + 0.0722 * linear(b)
    }
    let x = light(a), y = light(b)
    return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

private struct HSL {
    var h, s, l: Double // each 0 to 1
    init(h: Double, s: Double, l: Double) { self.h = h; self.s = s; self.l = l }
    init(_ r: Double, _ g: Double, _ b: Double) {
        let top = max(r, g, b), low = min(r, g, b), d = top - low
        l = (top + low) / 2
        s = d == 0 ? 0 : d / (1 - abs(2 * l - 1))
        let turn = d == 0 ? 0 : top == r ? (g - b) / d : top == g ? (b - r) / d + 2 : (r - g) / d + 4
        h = (turn < 0 ? turn + 6 : turn) / 6
    }
    init(_ c: UIColor) {
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0
        c.getRed(&r, green: &g, blue: &b, alpha: nil)
        self.init(r, g, b)
    }
    var color: UIColor {
        let v = l + s * min(l, 1 - l)
        return UIColor(hue: h, saturation: v == 0 ? 0 : 2 * (1 - l / v), brightness: v, alpha: 1)
    }
    func away(from o: HSL) -> Double { min(abs(h - o.h), 1 - abs(h - o.h)) }
    /// It, as deep as the ranges say and then as deep as white text on it needs.
    func under(white ratio: Double, l range: ClosedRange<Double>, s most: Double) -> HSL {
        var c = HSL(h: h, s: min(s, most), l: min(range.upperBound, max(range.lowerBound, l)))
        while contrast(.white, c.color) < ratio, c.l > 0.04 { c.l -= 0.01 }
        return c
    }
}

/// A gradient from the top down, whose colours follow light and dark.
final class Wash: UIView {
    override class var layerClass: AnyClass { CAGradientLayer.self }
    var colors: [UIColor] = [] { didSet { paint() } }
    var stops: [NSNumber]? { didSet { (layer as! CAGradientLayer).locations = stops } }
    init(_ colors: [UIColor] = [], _ stops: [NSNumber]? = nil) {
        super.init(frame: .zero)
        isUserInteractionEnabled = false
        (layer as! CAGradientLayer).locations = stops
        self.colors = colors
        paint()
    }
    required init?(coder: NSCoder) { fatalError() }
    private func paint() { (layer as! CAGradientLayer).colors = colors.map { $0.resolvedColor(with: traitCollection).cgColor } }
    override func traitCollectionDidChange(_ before: UITraitCollection?) { super.traitCollectionDidChange(before); paint() }
}
