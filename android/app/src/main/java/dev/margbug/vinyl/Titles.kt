package dev.margbug.vinyl

// How an album's page says its songs' names: a concert's name, place and year
// fold into "(Live)". The songs themselves keep their names. The iPhone app's
// Titles.swift does the same.

// TrackTitle is a song's name for a row: without what says only where it was
// sung, and whether that was live.
data class TrackTitle(val name: String, val live: Boolean = false)

fun displayTrackTitle(trackName: String, albumName: String): TrackTitle {
    var rest = trackName
    var kept = ""
    var dated = false
    var live = false
    while (true) {
        val (head, part, said) = lastPart(rest) ?: break
        when (meaning(said, albumName)) {
            // A date after a concert is the concert's.
            Meaning.Live -> {
                live = true
                if (dated) kept = ""
            }
            Meaning.Year -> if (!live) {
                dated = kept.isEmpty()
                kept = part + kept
            }
            Meaning.Other -> {
                dated = false
                kept = part + kept
            }
        }
        rest = head
    }
    return if (live) TrackTitle((rest + kept).trim(), live = true) else TrackTitle(trackName)
}

private val brackets = mapOf(')' to '(', '）' to '（', ']' to '[', '】' to '【')
private val dashes = listOf(" - ", " – ", " — ", " － ")

// lastPart splits off what ends a name, "… (part)" or "… - part": what is
// before it, it as written, and what it says.
private fun lastPart(name: String): Triple<String, String, String>? {
    val s = name.trimEnd()
    var cut = -1
    var said = ""
    val open = s.lastOrNull()?.let { brackets[it] }
    if (open != null) {
        var depth = 0
        for (i in s.indices.reversed()) {
            if (s[i] == s.last()) depth++ else if (s[i] == open) depth--
            if (depth == 0) {
                cut = i
                said = s.substring(i + 1, s.length - 1)
                break
            }
        }
    }
    if (cut < 0) {
        val dash = dashes.maxBy { s.lastIndexOf(it) }
        cut = s.lastIndexOf(dash)
        if (cut >= 0) said = s.substring(cut + dash.length)
    }
    // A name that is nothing but a part in brackets is a name.
    if (cut < 0 || s.substring(0, cut).isBlank()) return null
    val head = s.substring(0, cut).trimEnd()
    return Triple(head, s.substring(head.length), said.trim())
}

private enum class Meaning { Live, Year, Other }

// A word's edge. \b takes Chinese for part of a word on Android and not on the
// desktop's Java, where the tests run.
private const val W = """[\p{L}\p{N}_]"""
private const val B = "(?:(?<!$W)(?=$W)|(?<=$W)(?!$W))"

private fun pattern(s: String) = Regex(s, RegexOption.IGNORE_CASE)

// Who else sings, and which version it is, stay.
private val others = pattern("""^(feat|ft|with|duet)$B|合唱|合作""")
private val versions = pattern("""$B(studio|remix|mix|remaster(ed)?|acoustic|demo|instrumental|karaoke|edit)$B|錄音室|录音室|伴奏|演奏版""")
private val year = pattern("""^['’]?[0-9]{2,4}$""")
private val venue = pattern("""演唱[會会]|音[樂乐][會会]|演奏[會会]|巡[迴回]|巡演|[現现][場场]|ライブ|ライヴ|コンサート|${B}concert$B|$B(world|live) tour$B""")

// "Live" is a verb too: only as "Live at …", "… Live 2014" and the like is it a concert.
private val sung = pattern(
    """^(recorded )?live$|^(recorded )?live (at|from|version|ver$B|session|performance|recording|edition|['’]?[0-9]{2,4}$B|[/@])""" +
        """|^(recorded )?live (in|on) (?!the moment|my |your |love$B|peace$B)\S""" +
        """|${B}live$B.*$B(19|20)[0-9]{2}$B|$B(19|20)[0-9]{2}$B.*${B}live$B"""
)
private val live = pattern("${B}live$B")
private val gaps = Regex("""[^\p{L}\p{N}]+""")

private fun meaning(part: String, album: String): Meaning {
    if (others in part || versions in part) return Meaning.Other
    if (year in part) return Meaning.Year
    if (venue in part || sung in part) return Meaning.Live
    // A concert's own album names its songs after itself.
    if (venue !in album && live !in album) return Meaning.Other
    val said = words(part)
    return if (said.size > 1 && words(album).containsAll(said)) Meaning.Live else Meaning.Other
}

private operator fun Regex.contains(s: String) = containsMatchIn(s)

private fun words(s: String) = s.lowercase().split(gaps).filter { it.isNotEmpty() }

// Disc is one disc of an album: its songs, and where they begin on the album.
data class Disc(val number: Int, val first: Int, val tracks: List<Track>)

// discs splits an album's songs by the disc they are on; one of a single disc
// stays whole, as number 0.
fun discs(tracks: List<Track>): List<Disc> {
    if (tracks.none { it.discNumber > 1 }) return listOf(Disc(0, 0, tracks))
    val out = ArrayList<Disc>()
    var first = 0
    while (first < tracks.size) {
        val n = tracks[first].discNumber
        val songs = tracks.drop(first).takeWhile { it.discNumber == n }
        out += Disc(n, first, songs)
        first += songs.size
    }
    return out
}
