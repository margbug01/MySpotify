package dev.margbug.vinyl

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Surface
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import android.util.Log
import androidx.compose.runtime.MutableState
import androidx.lifecycle.lifecycleScope
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.builtins.ListSerializer

// Detail screenshots run in a separate process without starting Vinyl or restoring a session.
// adb shell am start -n dev.margbug.vinyl/.MockActivity --es screen track
// Other fixtures: credits, profile, episode, link, sleep, timer, about. Add --ez remote true for Connect.
class MockActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val screen = intent.getStringExtra("screen")
        if (screen == "video" || screen == "video-podcast") {
            showVideoMock(screen == "video-podcast")
            return
        }
        if (screen !in listOf("track", "credits", "profile", "episode", "link", "sleep", "timer", "about")) {
            startActivity(Intent(this, CatalogMockActivity::class.java).apply {
                putExtra("screen", screen)
                this@MockActivity.intent.extras?.let(::putExtras)
            })
            finish()
            return
        }
        enableEdgeToEdge()
        ThemePrefs.init(this)
        Settings.init(this)
        Settings.readLanguage(this)
        if (screen == "about") {
            startLog(this)
            setContent {
                VinylTheme(dark = isSystemInDarkTheme()) {
                    Surface(Modifier.fillMaxSize(), color = LocalVinylColors.current.background) {
                        Column(Modifier.statusBarsPadding().padding(20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                            Column(Modifier.widthIn(max = 640.dp)) { AboutSettings() }
                        }
                    }
                }
            }
            Log.i("Mock", "ready")
            return
        }
        val state = AppState()
        val dusk = "android.resource://$packageName/${R.drawable.mock_dusk}"
        val tide = "android.resource://$packageName/${R.drawable.mock_tide}"
        val artists = listOf(Artist("mira", "Mira Lake"), Artist("kai", "Kai Lin"))
        val songs = listOf("Last Light", "Open Water", "Radio Silence", "Before Sunrise", "Northbound").mapIndexed { i, name ->
            val cover = if (i % 2 == 0) dusk else tide
            Track("song$i", name, if (i == 0) artists else artists.take(1), Album("spotify:album:demo$i", name, cover), 214000L + i * 9000L)
        }
        val releases = songs.map { Playlist(uri = it.album.id, name = it.name, cover = it.album.picUrl, artists = it.artists, tracks = listOf(it)) }
        val lists = listOf("Morning Walk", "Window Seat", "夜间电台", "Sunday Coffee", "Low Tide").mapIndexed { i, name ->
            Playlist(uri = "spotify:playlist:demo$i", name = name, cover = releases[i].cover, creator = Creator("Alex Chen"), owner = "alex", tracks = songs)
        }
        val credits = Credits(listOf(
            CreditGroup("Artists", artists.map { Credit(it.name, artistUri(it.id), listOf("Vocals")) }),
            CreditGroup("Songwriting", listOf(Credit("Mira Lake", artistUri("mira"), listOf("Composer", "Lyricist")), Credit("Jules Reed", roles = listOf("Composer")))),
            CreditGroup("Production", listOf(Credit("Kai Lin", artistUri("kai"), listOf("Producer", "Mixing Engineer")))),
        ), listOf("North Pier Records"))
        val song = songs.first()
        val artist = ArtistCard(artistUri("mira"), "Mira Lake", tide)
        songs.forEach { track ->
            Pages.loaded["song:${track.id}"] = Remote.Ok(TrackPage(track, 3495120840L, 2025, artist, releases, songs - track))
            Pages.loaded["credits:${track.id}"] = Remote.Ok(credits)
            Pages.loaded["song-lyrics:${track.id}"] = Remote.Ok(if (track == song) {
                "The ferry leaves at half past four\nA paper cup rolls down the shore\nI watch the harbor lights turn blue\nAnd save the window seat for you\n\nThe last light slips beneath the pier\nThe town grows quiet in the mirror"
            } else "")
        }
        artists.forEach {
            val uri = artistUri(it.id)
            Pages.loaded["artist:$uri"] = Remote.Ok(ArtistPage(uri, it.name, tide, topTracks = songs, popular = releases))
        }
        (lists + releases).forEach { Pages.loaded["tracks:${it.uri}"] = Remote.Ok(it) }
        Pages.loaded["user:alex"] = Remote.Ok(UserPage("alex", "Alex Chen", color = 0x417D75, followers = 12480, following = 96, playlists = lists, total = lists.size))
        Pages.loaded["home:null:"] = Remote.Ok(Home(shortcuts = lists.map { HomeItem(list = it) }))
        val remote = intent.getBooleanExtra("remote", false)
        setMockState("playback", if (screen == "sleep" || screen == "timer") {
            Playback(track = song, playing = true, positionMs = 47_000, durationMs = song.duration,
                sleepSeconds = 1347, remote = remote, device = if (remote) "Living Room" else "")
        } else Playback())
        when (screen) {
            "profile" -> state.open(Page.User("alex"))
            "episode" -> {
                val episode = song.copy(id = "demo", name = "A walk by the water", episode = true,
                    album = Album("spotify:show:demo", "Field Notes", tide), duration = 1800000L)
                Pages.loaded["episode:demo"] = Remote.Ok(TrackPage(episode))
                Pages.loaded["tracks:${episode.album.id}"] = Remote.Ok(Playlist(uri = episode.album.id,
                    name = episode.album.name, cover = tide, tracks = listOf(episode)))
                state.open(Page.Episode(episode.id))
            }
            "link" -> {
                val text = "https://open.spotify.com/track/0123456789abcdefghijkl"
                Pages.loaded["song:0123456789abcdefghijkl"] = Pages.loaded.getValue("song:${song.id}")
                Pages.loaded["song-lyrics:0123456789abcdefghijkl"] = Pages.loaded.getValue("song-lyrics:${song.id}")
                state.search.setTextAndPlaceCursorAtEnd(text)
                state.query = text
                state.select(Tab.Search)
                val c = resources.configuration
                if (shellFor(c.screenWidthDp, c.screenHeightDp) != Shell.Phone) state.open(Page.Search)
            }
            "sleep", "timer" -> {
                state.nowPlaying = true
                state.sleepOpen = screen == "sleep"
            }
            else -> state.open(Page.Song(song.id))
        }
        if (screen == "credits") state.menu = TrackActions(song, panel = TrackActions.Panel.Credits)
        setContent { VinylTheme(dark = isSystemInDarkTheme()) { App(state) {} } }
        Log.i("Mock", "ready")
    }
}

// Original catalog screenshots use a made-up listener and a real album.
//
//   adb shell am start -n dev.margbug.vinyl/.MockActivity --es screen live
//
// screen is home, album, live (a concert on three discs), singer, plain (an
// artist with no wide picture), daily, menu, playing, lyrics, queue, stats, lists, searches or releases;
// --es album <uri> has another album, --ez paused true stops the song and --ez remote true
// has it play on another device. Debug builds alone have it.
class CatalogMockActivity : MainActivity() {
    private val album by lazy { intent.getStringExtra("album") ?: "spotify:album:4LH4d3cOWNNsVw41Gqt2kv" }
    private val concert = "spotify:album:6SD5Eb6eI6qeIyVYlIlQV9"
    private val singer = "spotify:artist:2MVfNjocvNrE03cQuxpsWK"
    private val plain = "spotify:artist:16J0pDSrYEctKiVYogq2aI"
    private val daily = "spotify:playlist:daily"
    private val words = listOf("路灯把影子拉得很长" to "The streetlight stretches our shadows", "我们走过安静的街" to "We walk down a quiet street",
        "风从山的那边吹来" to "The wind comes over the mountain", "带着一点旧时光" to "Carrying a little of the old days",
        "你说不必再回头" to "You said there is no need to look back", "我就把话收进口袋" to "So I put my words away",
        "车窗上起了薄薄的雾" to "A thin mist forms on the window", "远处的灯一盏盏熄灭" to "Far lamps go out one by one",
        "天亮之前还有一段路" to "There is still some road before dawn", "我们慢慢走" to "We take it slowly")

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        lifecycleScope.launch {
            while (Vinyl.restoring) delay(100)
            // Nobody asks Go what is on from here: it would say nothing is.
            appVisible = false
            setMockState("profile", Profile(userId = "alex", nickname = "Alex"))
            val screen = intent.getStringExtra("screen")
            if (screen == "lists" || screen == "searches" || screen == "releases") {
                showCollection(screen)
                Log.i("Mock", "ready")
                return@launch
            }
            val on = json.decodeFromString<Playlist>(io { Mobile.detail(album) })
            setMockState("saved", setOf(album))
            val remote = intent.getBooleanExtra("remote", false)
            val at = minOf(3, on.tracks.lastIndex)
            setMockState("playback", Playback(track = on.tracks[at], playing = !intent.getBooleanExtra("paused", false), positionMs = 141_000,
                durationMs = on.tracks[at].duration, remote = remote, device = if (remote) "Living Room" else "", lyrics = true))
            setMockState("queue", Queue(at, on.tracks))
            setMockState("lyrics", Lyrics(true, words.mapIndexed { i, (text, translation) ->
                LyricLine(at = 128_000L + i * 4000L, end = 131_500L + i * 4000L, text = text, translation = translation)
            }))
            val by = json.decodeFromString<ArtistPage>(io { Mobile.artist(singer) })
            val home = json.decodeFromString<Home>(io { Mobile.homeFacet("") })
            val charts = json.decodeFromString(ListSerializer(Playlist.serializer()), io { Mobile.charts() })
            val mix = Playlist(uri = daily, name = "每日推荐 1", cover = by.popular[0].cover, tracks = by.topTracks, owner = "spotify")
            val lists = listOf(mix, Playlist(uri = "spotify:playlist:mine", name = "通勤路上", cover = charts[0].cover)) + by.popular + charts
            Pages.loaded["tracks:$daily"] = Remote.Ok(mix)
            Pages.loaded["home:alex:"] = Remote.Ok(home.copy(daily = daily, shortcuts = lists.take(16).map { HomeItem(list = it) }))
            when (intent.getStringExtra("screen")) {
                "album" -> state.open(Page.Tracks(album))
                "live" -> state.open(Page.Tracks(concert))
                "singer" -> state.open(Page.Artist(singer))
                "plain" -> state.open(Page.Artist(plain))
                "daily" -> state.open(Page.Tracks(daily))
                "playing" -> state.nowPlaying = true
                "lyrics", "queue" -> {
                    state.playerView = if (screen == "queue") NowPlayingView.Queue else NowPlayingView.Lyrics
                    state.nowPlaying = true
                }
                "stats" -> state.open(Page.Listening)
                "menu" -> state.menu = TrackActions(on.tracks[at])
            }
            Log.i("Mock", "ready")
        }
    }

    private fun showCollection(screen: String) {
        val titles = listOf("晚风", "Daylight", "Paper Moon", "夏日列车", "Waves", "山海", "Midnight Blue", "回声")
        val artists = listOf("林夏", "June", "North Shore", "鹿川")
        val songs = List(3000) { i ->
            val guests = if (i % 3 == 0) listOf(Artist(name = "Echo Club")) else emptyList()
            Track(id = "mock-$i", uid = "row-$i", name = "${titles[i % titles.size]} ${i + 1}",
                artists = listOf(Artist(name = artists[i % artists.size])) + guests,
                album = Album(name = titles[(i / 4) % titles.size]), duration = 145000L + i % 17 * 8000L)
        }
        val mine = Playlist(uri = "spotify:playlist:mine", name = "通勤路上", owner = "alex",
            tracks = songs, trackCount = songs.size, creator = Creator("Alex"))
        val albums = List(32) { i ->
            Playlist(uri = "spotify:album:mock-$i", name = "${titles[i % titles.size]} ${i + 1}",
                artists = listOf(Artist(name = "June")), year = 2026 - i / 2)
        }
        val terms = listOf("June", "晚风", "Paper Moon", "Echo Club", "夏日列车")
        state.moves.mock = true
        state.history.mock = terms
        Pages.loaded["tracks:${mine.uri}"] = Remote.Ok(mine)
        Pages.loaded["home:alex:"] = Remote.Ok(Home())
        Pages.loaded[Vinyl.libraryKey()] = Remote.Ok(Library(made = listOf(mine)))
        Pages.loaded["categories:alex"] = Remote.Ok(emptyList<Category>())
        Pages.loaded["releases:$singer:albums"] = Remote.Ok(Releases(albums, albums.size))
        albums.forEachIndexed { i, p ->
            Pages.loaded["tracks:${p.uri}"] = Remote.Ok(p.copy(tracks = songs.subList(i, i + 3)))
        }
        terms.forEach { term ->
            Pages.loaded["search:$term"] = Remote.Ok(Found(tracks = songs.filter {
                term in it.name || term in it.artistNames
            }.take(8), albums = albums.take(4)))
        }
        when (screen) {
            "lists" -> state.open(Page.Tracks(mine.uri))
            "releases" -> state.open(Page.Discography(singer, "June", ReleaseKind.Albums))
            "searches" -> {
                state.history.requestFocus = true
                state.select(Tab.Search)
                val c = resources.configuration
                state.drawer = shellFor(c.screenWidthDp, c.screenHeightDp) == Shell.Drawer
            }
        }
    }
}

internal fun setMockState(name: String, value: Any) {
    val field = Vinyl::class.java.getDeclaredField("$name\$delegate").apply { isAccessible = true }
    @Suppress("UNCHECKED_CAST")
    (field.get(null) as MutableState<Any>).value = value
}
