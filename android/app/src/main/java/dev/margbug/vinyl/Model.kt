package dev.margbug.vinyl

import java.text.NumberFormat
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

// What the Go side (mobile/) hands over, as its JSON names it: package
// spotify's types, whose fields without tags keep Go's names. Lists Go left
// nil come as null, which coerceInputValues reads as empty.
val json = Json {
    ignoreUnknownKeys = true
    coerceInputValues = true
    explicitNulls = false
}

@Serializable
data class Artist(val id: String = "", val name: String = "")

@Serializable
data class Album(val id: String = "", val name: String = "", val picUrl: String = "")

@Serializable
data class Track(
    val id: String = "",
    val name: String = "",
    val artists: List<Artist> = emptyList(),
    val album: Album = Album(),
    val duration: Long = 0,
    val unplayable: Boolean = false,
    val uid: String? = null,
    val episode: Boolean = false,
    val video: Boolean = false,
    val linkedFrom: String? = null,
    val released: String? = null,
    val discNumber: Int = 0,
) {
    val uri get() = (if (episode) "spotify:episode:" else "spotify:track:") + id
    val releaseDate get() = released?.takeIf { it.isNotBlank() }?.let {
        runCatching { LocalDate.parse(it).format(DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).withLocale(Settings.locale)) }.getOrDefault(it)
    }
    val artistNames get() = artists.joinToString(artistSeparator) { it.name }
    // Hearts go by the ID asked for, where Spotify plays another of the song.
    val likeId get() = linkedFrom ?: id
}

@Serializable
data class Creator(@SerialName("Nickname") val nickname: String = "")

// Playlist is a playlist, an album, a podcast or the listener's liked songs:
// what a page of tracks shows. Tracks come with Detail only.
@Serializable
data class Playlist(
    @SerialName("ID") val uri: String = "",
    @SerialName("Name") val name: String = "",
    @SerialName("CoverURL") val cover: String = "",
    @SerialName("Description") val description: String = "",
    @SerialName("TrackCount") val trackCount: Int = 0,
    @SerialName("Creator") val creator: Creator = Creator(),
    @SerialName("Artists") val artists: List<Artist> = emptyList(),
    @SerialName("Note") val note: String = "",
    @SerialName("Owner") val owner: String = "",
    @SerialName("Tracks") val tracks: List<Track> = emptyList(),
    @SerialName("Year") val year: Int = 0,
) {
    val kind get() = uri.split(":").getOrNull(1).orEmpty()
    val byline
        get() = when {
            artists.isNotEmpty() -> artists.joinToString(artistSeparator) { it.name }
            creator.nickname.isNotEmpty() -> creator.nickname
            else -> note
        }
}

@Serializable
data class ArtistCard(
    @SerialName("ID") val uri: String = "",
    @SerialName("Name") val name: String = "",
    @SerialName("Avatar") val avatar: String = "",
)

@Serializable
data class HomeItem(
    @SerialName("List") val list: Playlist? = null,
    @SerialName("Artist") val artist: ArtistCard? = null,
    @SerialName("Episode") val episode: Track? = null,
)

@Serializable
data class HomeSection(
    @SerialName("URI") val uri: String = "",
    @SerialName("Title") val title: String = "",
    @SerialName("Total") val total: Int = 0,
    @SerialName("Items") val items: List<HomeItem> = emptyList(),
)

@Serializable
data class Home(
    @SerialName("Greeting") val greeting: String = "",
    @SerialName("Daily") val daily: String = "",
    @SerialName("Shortcuts") val shortcuts: List<HomeItem> = emptyList(),
    @SerialName("Sections") val sections: List<HomeSection> = emptyList(),
)

@Serializable
data class Category(
    @SerialName("ID") val id: String = "",
    @SerialName("Name") val name: String = "",
    @SerialName("Color") val color: String = "",
    @SerialName("Image") val image: String = "",
)

@Serializable
data class Shelf(
    @SerialName("Title") val title: String = "",
    @SerialName("Lists") val lists: List<Playlist> = emptyList(),
    @SerialName("Tiles") val tiles: List<Category> = emptyList(),
)

@Serializable
data class CategoryPage(
    @SerialName("Name") val name: String = "",
    @SerialName("Color") val color: String = "",
    @SerialName("Shelves") val shelves: List<Shelf> = emptyList(),
)

@Serializable
data class Library(
    @SerialName("Made") val made: List<Playlist> = emptyList(),
    @SerialName("Saved") val saved: List<Playlist> = emptyList(),
    @SerialName("Artists") val artists: List<ArtistCard> = emptyList(),
)

@Serializable
data class RecentPlays(val lists: List<Playlist> = emptyList(), val artists: List<ArtistCard> = emptyList())

@Serializable
data class Releases(
    @SerialName("Items") val items: List<Playlist> = emptyList(),
    @SerialName("Total") val total: Int = 0,
)

@Serializable
data class ArtistPage(
    @SerialName("ID") val uri: String = "",
    @SerialName("Name") val name: String = "",
    @SerialName("Avatar") val avatar: String = "",
    @SerialName("Banner") val banner: String = "",
    @SerialName("Verified") val verified: Boolean = false,
    @SerialName("Followers") val followers: Long = 0,
    @SerialName("MonthlyListeners") val monthlyListeners: Long = 0,
    @SerialName("Bio") val bio: String = "",
    @SerialName("Followed") val followed: Boolean = false,
    @SerialName("TopTracks") val topTracks: List<Track> = emptyList(),
    @SerialName("Popular") val popular: List<Playlist> = emptyList(),
    @SerialName("Albums") val albums: Releases = Releases(),
    @SerialName("Singles") val singles: Releases = Releases(),
    @SerialName("Compilations") val compilations: Releases = Releases(),
    @SerialName("Related") val related: List<ArtistCard> = emptyList(),
)

@Serializable
data class Found(
    val tracks: List<Track> = emptyList(),
    val artists: List<ArtistCard> = emptyList(),
    val albums: List<Playlist> = emptyList(),
    val playlists: List<Playlist> = emptyList(),
    val podcasts: List<Playlist> = emptyList(),
)

@Serializable
data class Profile(
    val userId: String = "",
    val nickname: String = "",
    val avatarUrl: String = "",
    val avatarColor: Int = 0,
) {
    val name get() = nickname.ifEmpty { userId }
}

@Serializable
data class Playback(
    val sleepSeconds: Int = 0,
    val remote: Boolean = false,
    val device: String = "",
    val deviceId: String = "",
    val clusterKnown: Boolean = false,
    val connecting: Boolean = false,
    val track: Track? = null,
    val playing: Boolean = false,
    val loading: Boolean = false,
    val positionMs: Long = 0,
    val durationMs: Long = 0,
    val error: String = "",
    val shuffle: Boolean = false,
    val rate: Double = 1.0,
    val repeat: Int = 0, // 0 off, 1 the queue, 2 the track
    val radio: String = "",
    val at: Int = -1,
    val count: Int = 0,
    val queueKey: String = "",
    val lyrics: Boolean = false,
    val hasVideo: Boolean = false,
    val videoOn: Boolean = false,
    val showsVideo: Boolean = false,
    val videoFailed: Boolean = false,
    val videoLeadMs: Long = 0,
) {
    val lyricPositionMs get() = positionMs - videoLeadMs
    fun lyricSeekMs(line: LyricLine) = (line.at + videoLeadMs).coerceAtLeast(0)
}

@Serializable
data class Queue(val at: Int = -1, val tracks: List<Track> = emptyList())

@Serializable
data class LyricLine(val at: Long = 0, val end: Long = 0, val text: String = "", val translation: String = "")

@Serializable
data class Lyrics(val synced: Boolean = false, val lines: List<LyricLine> = emptyList())

// Spotify's URIs: the kind is the second part.
fun uriKind(uri: String) = uri.split(":").getOrNull(1).orEmpty()

internal val artistSeparator get() = when (Settings.locale.language) {
    "zh", "ja" -> "、"
    else -> ", "
}

internal fun formatCount(n: Int) = NumberFormat.getIntegerInstance(Settings.locale).format(n)

fun clock(ms: Long): String {
    val s = (ms / 1000).coerceAtLeast(0)
    return "%d:%02d".format(Settings.locale, s / 60, s % 60)
}
