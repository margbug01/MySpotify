import Mobile
import UIKit

@MainActor enum SearchHistory {
    #if DEBUG
    static var sample: [String] = []
    #endif

    static var recent: [String] {
        #if DEBUG
        if Vinyl.shared.mocked { return sample }
        #endif
        return (try? decode(MobileRecentSearches())) ?? []
    }

    static func note(_ text: String) {
        guard !text.isEmpty else { return }
        #if DEBUG
        if Vinyl.shared.mocked {
            sample.removeAll { $0 == text }
            sample.insert(text, at: 0)
            return
        }
        #endif
        MobileNoteSearch(text)
    }

    private static func forget(_ text: String) {
        #if DEBUG
        if Vinyl.shared.mocked {
            sample.removeAll { text.isEmpty || $0 == text }
            return
        }
        #endif
        MobileForgetSearch(text)
    }

    static func rows(_ queries: [String], submit: @escaping (String) -> Void, refresh: @escaping () -> Void) -> [Block] {
        func remove(_ query: String) -> UIAction {
            UIAction { _ in forget(query); refresh() }
        }
        let clear = button(.plain(), String(localized: "清除搜索记录"))
        clear.addAction(remove(""), for: .touchUpInside)
        clear.configuration?.baseForegroundColor = .secondaryLabel
        let heading = label(String(localized: "最近搜索"), 21, .bold, lines: 0)
        var blocks: [Block] = [.view(stack(.horizontal, 4, [heading, UIView(), clear], align: .center))]
        for q in queries where !q.isEmpty {
            let pick = button(.plain(), q, "clock.arrow.circlepath")
            pick.configuration?.baseForegroundColor = .label
            pick.configuration?.imagePadding = 12
            pick.configuration?.contentInsets = .zero
            pick.contentHorizontalAlignment = .leading
            pick.addAction(UIAction { _ in submit(q) }, for: .touchUpInside)
            let delete = icon("xmark", 13, .secondaryLabel)
            delete.accessibilityLabel = String(localized: "删除搜索记录")
            delete.accessibilityValue = q
            delete.addAction(remove(q), for: .touchUpInside)
            blocks.append(.view(stack(.horizontal, 8, [pick, delete])))
        }
        return blocks
    }
}
