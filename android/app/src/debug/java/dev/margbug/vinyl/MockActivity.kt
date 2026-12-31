package dev.margbug.vinyl

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import android.util.Log
import androidx.compose.runtime.MutableState
import androidx.lifecycle.lifecycleScope
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.builtins.ListSerializer

// Detail screenshots run in a separate process without starting Vinyl or restoring a session.
// adb shell am start -n dev.margbug.vinyl/.MockActivity --es screen track
// Use credits or profile for the other two fixtures.
class MockActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val screen = intent.getStringExtra("screen")
        if (screen == "video" || screen == "video-podcast") {
            showVideoMock(screen == "video-podcast")
            return
        }
        if (screen !in listOf("track", "credits", "profile")) {
            startActivity(Intent(this, CatalogMockActivity::class.java).apply {
                putExtra("screen", screen)
                putExtra("remote", this@MockActivity.intent.getBooleanExtra("remote", false))
            })
            finish()
            return
        }
        enableEdgeToEdge()
        ThemePrefs.init(this)
        Settings.init(this)
        Settings.readLanguage(this)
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
        state.open(if (screen == "profile") Page.User("alex") else Page.Song(song.id))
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
// artist with no wide picture), daily, menu, playing or stats; --ez remote true
// has it play on another device. Debug builds alone have it.
class CatalogMockActivity : MainActivity() {
    private val album = "spotify:album:4LH4d3cOWNNsVw41Gqt2kv"
    private val concert = "spotify:album:6SD5Eb6eI6qeIyVYlIlQV9"
    private val singer = "spotify:artist:2MVfNjocvNrE03cQuxpsWK"
    private val plain = "spotify:artist:16J0pDSrYEctKiVYogq2aI"
    private val daily = "spotify:playlist:daily"

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        lifecycleScope.launch {
            while (Vinyl.restoring) delay(100)
            // Nobody asks Go what is on from here: it would say nothing is.
            appVisible = false
            setMockState("profile", Profile(userId = "alex", nickname = "Alex"))
            val on = json.decodeFromString<Playlist>(io { Mobile.detail(album) })
            setMockState("saved", setOf(album))
            val remote = intent.getBooleanExtra("remote", false)
            setMockState("playback", Playback(track = on.tracks[3], playing = true, positionMs = 141_000, durationMs = on.tracks[3].duration,
                remote = remote, device = if (remote) "Living Room" else ""))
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
                "stats" -> state.open(Page.Listening)
                "menu" -> state.menu = TrackActions(on.tracks[3])
            }
            Log.i("Mock", "ready")
        }
    }
}

internal fun setMockState(name: String, value: Any) {
    val field = Vinyl::class.java.getDeclaredField("$name\$delegate").apply { isAccessible = true }
    @Suppress("UNCHECKED_CAST")
    (field.get(null) as MutableState<Any>).value = value
}
