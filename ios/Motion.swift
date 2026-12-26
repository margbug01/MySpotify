// The motion pieces shared by the pages and the player.
import UIKit

/// The one spring everything moves with. It takes touches while running, so any move can be interrupted.
func spring(_ duration: Double = 0.5, damping: CGFloat = 0.86, delay: Double = 0, velocity: CGFloat = 0,
            _ animations: @escaping () -> Void, done: (() -> Void)? = nil) {
    let calm = UIAccessibility.isReduceMotionEnabled
    UIView.animate(withDuration: calm ? 0.2 : duration, delay: delay, usingSpringWithDamping: calm ? 1 : damping,
                   initialSpringVelocity: velocity, options: [.allowUserInteraction, .beginFromCurrentState],
                   animations: animations, completion: { _ in done?() })
}

func after(_ seconds: Double, _ work: @escaping () -> Void) {
    DispatchQueue.main.asyncAfter(deadline: .now() + seconds, execute: work)
}

/// A small pop, for something just switched on or tapped.
func bounce(_ v: UIView) {
    v.transform = CGAffineTransform(scaleX: 0.6, y: 0.6)
    spring(0.55, damping: 0.45) { v.transform = .identity }
}

/// A symbol that morphs into the next one where the system can, and cross-fades where it cannot.
func swapSymbol(_ view: UIImageView, _ name: String, _ pt: CGFloat) {
    let image = UIImage(systemName: name, withConfiguration: UIImage.SymbolConfiguration(pointSize: pt, weight: .semibold))!
    if #available(iOS 17.0, *) {
        view.setSymbolImage(image, contentTransition: .replace.downUp)
    } else {
        UIView.transition(with: view, duration: 0.18, options: .transitionCrossDissolve) { view.image = image }
    }
}

/// Wraps a card or row so that it sinks under the finger and springs back.
final class Press: UIControl {
    var depth: CGFloat = 0.95
    var tap: (() -> Void)?
    init(_ view: UIView, tap: (() -> Void)? = nil) {
        self.tap = tap
        super.init(frame: .zero)
        view.isUserInteractionEnabled = false
        view.translatesAutoresizingMaskIntoConstraints = false
        addSubview(view)
        NSLayoutConstraint.activate([
            view.topAnchor.constraint(equalTo: topAnchor), view.bottomAnchor.constraint(equalTo: bottomAnchor),
            view.leadingAnchor.constraint(equalTo: leadingAnchor), view.trailingAnchor.constraint(equalTo: trailingAnchor),
        ])
        addAction(UIAction { [weak self] _ in self?.tap?() }, for: .touchUpInside)
    }
    required init?(coder: NSCoder) { fatalError() }
    override var isHighlighted: Bool {
        didSet {
            let down = isHighlighted
            spring(down ? 0.22 : 0.5, damping: down ? 1 : 0.55) {
                self.transform = down ? CGAffineTransform(scaleX: self.depth, y: self.depth) : .identity
            }
        }
    }
}

/// A scroll view that still scrolls when the drag starts on a Press.
final class Scroll: UIScrollView {
    override func touchesShouldCancel(in view: UIView) -> Bool { true }
}
