// How an album's page says its songs' names: a concert's name, place and year fold into "(Live)". The
// songs themselves keep their names. tests/check_titles.swift checks it.
import Foundation

/// A song's name for a row: without what says only where it was sung, and whether that was live.
struct TrackTitle: Equatable {
    var name: String
    var live = false
}

func displayTrackTitle(trackName: String, albumName: String) -> TrackTitle {
    var rest = Substring(trackName), kept = "", dated = false, live = false
    while let (head, part, said) = lastPart(rest) {
        switch meaning(of: said, album: albumName) {
        // A date after a concert is the concert's.
        case .live: live = true; if dated { kept = "" }
        case .year where live: break
        case .year: dated = kept.isEmpty; kept = part + kept
        case .other: dated = false; kept = part + kept
        }
        rest = head
    }
    guard live else { return TrackTitle(name: trackName) }
    let name = (rest + kept).trimmingCharacters(in: .whitespaces)
    return TrackTitle(name: name, live: true)
}

/// Splits off what ends a name, "… (part)" or "… - part": what is before it, it as written, and what it says.
private func lastPart(_ s: Substring) -> (head: Substring, part: String, said: String)? {
    let end = s.lastIndex { !$0.isWhitespace }.map { s.index(after: $0) } ?? s.startIndex
    let s = s[..<end]
    var cut: (at: String.Index, said: Substring)?
    let pairs: [Character: Character] = [")": "(", "）": "（", "]": "[", "】": "【"]
    if let close = s.last, let open = pairs[close] {
        var depth = 0
        for i in s.indices.reversed() {
            if s[i] == close { depth += 1 } else if s[i] == open { depth -= 1 }
            if depth == 0 { cut = (i, s[s.index(after: i)...].dropLast()); break }
        }
    }
    let dashes = [" - ", " – ", " — ", " － "].compactMap { s.range(of: $0, options: .backwards) }
    if cut == nil, let dash = dashes.max(by: { $0.lowerBound < $1.lowerBound }) {
        cut = (dash.lowerBound, s[dash.upperBound...])
    }
    // A name that is nothing but a part in brackets is a name.
    guard let cut, s[..<cut.at].contains(where: { !$0.isWhitespace }) else { return nil }
    var from = cut.at
    while from > s.startIndex, s[s.index(before: from)].isWhitespace { from = s.index(before: from) }
    return (s[..<from], String(s[from...]), cut.said.trimmingCharacters(in: .whitespaces))
}

private enum Meaning { case live, year, other }

private func meaning(of part: String, album: String) -> Meaning {
    func has(_ pattern: String, _ s: String) -> Bool { s.range(of: pattern, options: [.regularExpression, .caseInsensitive]) != nil }
    // Who else sings, and which version it is, stay.
    if has(#"^(feat|ft|with|duet)\b|合唱|合作"#, part) { return .other }
    if has(#"\b(studio|remix|mix|remaster(ed)?|acoustic|demo|instrumental|karaoke|edit)\b|錄音室|录音室|伴奏|演奏版"#, part) { return .other }
    if has(#"^['’]?\d{2,4}$"#, part) { return .year }
    let venue = #"演唱[會会]|音[樂乐][會会]|演奏[會会]|巡[迴回]|巡演|[現现][場场]|ライブ|ライヴ|コンサート|\bconcert\b|\b(world|live) tour\b"#
    // "Live" is a verb too: only as "Live at …", "… Live 2014" and the like is it a concert.
    let sung = #"^(recorded )?live$|^(recorded )?live (at|from|version|ver\b|session|performance|recording|edition|['’]?\d{2,4}\b|[/@])|^(recorded )?live (in|on) (?!the moment|my |your |love\b|peace\b)\S|\blive\b.*\b(19|20)\d{2}\b|\b(19|20)\d{2}\b.*\blive\b"#
    if has(venue, part) || has(sung, part) { return .live }
    // A concert's own album names its songs after itself.
    guard has(venue, album) || has(#"\blive\b"#, album) else { return .other }
    let said = words(part), title = Set(words(album))
    return said.count > 1 && said.allSatisfy(title.contains) ? .live : .other
}

private func words(_ s: String) -> [String] {
    s.lowercased().split { !$0.isLetter && !$0.isNumber }.map(String.init)
}
