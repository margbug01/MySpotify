package dev.margbug.vinyl

import android.os.Bundle
import android.util.Log
import androidx.compose.runtime.MutableState
import androidx.lifecycle.lifecycleScope
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.builtins.ListSerializer

// MockActivity is for looking at screens where nobody is signed in: the app
// with a made-up listener, a real album on, and the page asked for open.
//
//   adb shell am start -n dev.margbug.vinyl/.MockActivity --es screen live
//
// screen is home, album, live (a concert on three discs), singer, plain (an
// artist with no wide picture), daily, menu, playing, stats, lists, searches or releases; --ez remote true
// has it play on another device. Debug builds alone have it.
class MockActivity : MainActivity() {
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
            set("profile", Profile(userId = "alex", nickname = "Alex"))
            val screen = intent.getStringExtra("screen")
            if (screen == "lists" || screen == "searches" || screen == "releases") {
                showCollection(screen)
                Log.i("Mock", "ready")
                return@launch
            }
            val on = json.decodeFromString<Playlist>(io { Mobile.detail(album) })
            set("saved", setOf(album))
            val remote = intent.getBooleanExtra("remote", false)
            set("playback", Playback(track = on.tracks[3], playing = true, positionMs = 141_000, durationMs = on.tracks[3].duration,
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

    private fun set(name: String, value: Any) {
        val field = Vinyl::class.java.getDeclaredField("$name\$delegate").apply { isAccessible = true }
        @Suppress("UNCHECKED_CAST")
        (field.get(null) as MutableState<Any>).value = value
    }
}
