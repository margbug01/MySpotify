// Checks the colours a page and the player take from a cover. They are UIKit's, so it runs in a booted
// simulator, from ios/:
//   xcrun -sdk iphonesimulator swiftc -parse-as-library -target arm64-apple-ios16.0-simulator \
//     -o build/check_palette Palette.swift tests/check_palette.swift && xcrun simctl spawn booted "$PWD/build/check_palette"
import UIKit

// What Palette.swift asks of the rest of the app.
let likedURI = "liked"
@MainActor func likedArt(_ name: String) -> UIImage { UIImage() }
@MainActor final class Covers {
    static let shared = Covers()
    func load(_ url: String, _ side: Int, _ got: @escaping (UIImage?) -> Void) { got(nil) }
}

/// A sleeve of one colour, with a square of another taking up part of its side.
@MainActor func sleeve(_ rgb: Int, _ part: CGFloat = 0, of other: Int = 0) -> CGImage {
    func color(_ v: Int) -> UIColor { UIColor(red: CGFloat(v >> 16 & 255) / 255, green: CGFloat(v >> 8 & 255) / 255, blue: CGFloat(v & 255) / 255, alpha: 1) }
    let format = UIGraphicsImageRendererFormat()
    format.scale = 1
    return UIGraphicsImageRenderer(size: CGSize(width: 200, height: 200), format: format).image {
        color(rgb).setFill()
        $0.fill(CGRect(x: 0, y: 0, width: 200, height: 200))
        color(other).setFill()
        $0.fill(CGRect(x: 100 - 100 * part, y: 100 - 100 * part, width: 200 * part, height: 200 * part))
    }.cgImage!
}

@MainActor @main enum Check {
    static func main() {
        let cases: [(String, CGImage, Bool)] = [
            ("snow, faintly blue", sleeve(0xF1F4F9, 0.2, of: 0x8FA6BC), true),
            ("plain white", sleeve(0xFFFFFF), true),
            ("cream", sleeve(0xF3EAD8), true),
            ("pale pink", sleeve(0xF8D7DA), true),
            ("white with a black square on half of it", sleeve(0xFFFFFF, 0.55), false),
            ("vivid yellow", sleeve(0xEBE000), false),
            ("wine", sleeve(0x7A1230, 0.3, of: 0xE8B0C0), false),
            ("deep blue", sleeve(0x12337A), false),
            ("black", sleeve(0x050505), false),
        ]
        var wrong = 0
        func expect(_ ok: Bool, _ what: String) { if !ok { wrong += 1; print("WRONG", what) } }
        for (name, image, light) in cases {
            let art = Artwork(image)
            expect(art.isLight == light, "\(name): isLight is \(art.isLight)")
            for ground in [art.top, art.mid, art.bottom] {
                let text = contrast(light ? UIColor.black : .white, ground)
                expect(text >= 7, "\(name): text reads at \(text)")
            }
            expect(!art.deep.isLight && contrast(.white, art.deep.top) >= 7, "\(name): its deep colours are not")
        }
        expect(Artwork(sleeve(0x050505)) == .plain, "black is not charcoal")
        var r: CGFloat = 0, b: CGFloat = 0
        Artwork(sleeve(0xF1F4F9)).top.getRed(&r, green: nil, blue: &b, alpha: nil)
        expect(b > r, "snow lost its blue")
        Artwork(sleeve(0xF3EAD8)).top.getRed(&r, green: nil, blue: &b, alpha: nil)
        expect(r > b, "cream lost its warmth")
        print(wrong == 0 ? "\(cases.count) covers right" : "\(wrong) wrong")
        exit(wrong == 0 ? 0 : 1)
    }
}
