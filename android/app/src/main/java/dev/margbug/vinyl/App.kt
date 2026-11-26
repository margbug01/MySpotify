package dev.margbug.vinyl

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Home
import androidx.compose.material.icons.rounded.LibraryMusic
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.SkipNext
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay

val colors = darkColorScheme(
    primary = Color(0xFF7FD4A0),
    onPrimary = Color(0xFF0B2E1A),
    background = Color(0xFF121214),
    surface = Color(0xFF1C1C1F),
    surfaceVariant = Color(0xFF26262A),
    surfaceContainer = Color(0xFF1C1C1F),
)

enum class Tab(val label: String, val icon: ImageVector) {
    Home("首页", Icons.Rounded.Home),
    Search("搜索", Icons.Rounded.Search),
    Library("音乐库", Icons.Rounded.LibraryMusic),
}

// Page is one opened over a tab's own: a list of tracks (a playlist, an
// album, a podcast, the liked songs) or an artist.
sealed interface Page {
    data class Tracks(val uri: String) : Page
    data class Artist(val uri: String) : Page
}

fun pageOf(uri: String): Page = if (uriKind(uri) == "artist") Page.Artist(uri) else Page.Tracks(uri)

// AppState is where the app is: the tab, the pages opened in each, and what
// shows over them.
class AppState {
    var tab by mutableStateOf(Tab.Home)
    val stacks = Tab.entries.associateWith { mutableStateListOf<Page>() }
    var signingIn by mutableStateOf(false)
    var nowPlaying by mutableStateOf(false)
    var settings by mutableStateOf(false)
    var menu by mutableStateOf<Track?>(null)
    var addTo by mutableStateOf<Track?>(null)

    fun open(p: Page) {
        nowPlaying = false
        settings = false
        menu = null
        stacks.getValue(tab).add(p)
    }

    fun select(t: Tab) {
        // The tab shown, tapped again, goes back to its own page.
        if (t == tab) stacks.getValue(t).clear()
        tab = t
    }

    // play plays tracks from i: signed out, Spotify plays nothing, so the
    // listener signs in first.
    fun play(tracks: List<Track>, i: Int) {
        when {
            // Who signed in is still being asked: they are not sent to sign in.
            Vinyl.restoring -> return
            Vinyl.profile == null -> signingIn = true
            else -> Vinyl.play(tracks, i)
        }
    }

    // back closes what is over the pages, then the page on top, then goes
    // home; false once at home, where the system takes it.
    fun back(): Boolean {
        val stack = stacks.getValue(tab)
        when {
            addTo != null -> addTo = null
            menu != null -> menu = null
            signingIn -> signingIn = false
            nowPlaying -> nowPlaying = false
            settings -> settings = false
            stack.isNotEmpty() -> stack.removeAt(stack.lastIndex)
            tab != Tab.Home -> tab = Tab.Home
            else -> return false
        }
        return true
    }

    val canGoBack get() = addTo != null || menu != null || signingIn || nowPlaying || settings || stacks.getValue(tab).isNotEmpty() || tab != Tab.Home
}

val LocalApp = staticCompositionLocalOf<AppState> { error("no app") }

// appVisible is whether the activity is on screen: what moves on its own,
// where a song is, is only asked for then.
var appVisible by mutableStateOf(false)

@Composable
fun App() {
    val app = remember { AppState() }
    val pages = rememberSaveableStateHolder()
    // Where the song is moves on, and its lyrics come in, without Go saying.
    LaunchedEffect(appVisible) {
        while (appVisible) {
            if (Vinyl.playback.track != null) Vinyl.refresh()
            delay(if (Vinyl.playback.playing) 500 else 2000)
        }
    }
    CompositionLocalProvider(LocalApp provides app) {
        BackHandler(enabled = app.canGoBack) { app.back() }
        Scaffold(
            containerColor = MaterialTheme.colorScheme.background,
            bottomBar = {
                Column {
                    if (Vinyl.playback.track != null) MiniPlayer(Vinyl.playback) { app.nowPlaying = true }
                    NavigationBar(containerColor = MaterialTheme.colorScheme.surface) {
                        Tab.entries.forEach { t ->
                            NavigationBarItem(
                                selected = app.tab == t,
                                onClick = { app.select(t) },
                                icon = { Icon(t.icon, null) },
                                label = { Text(t.label) },
                            )
                        }
                    }
                }
            },
        ) { padding ->
            Box(Modifier.padding(padding).fillMaxSize()) {
                val stack = app.stacks.getValue(app.tab)
                val top = stack.lastOrNull()
                // Each page keeps where it was scrolled to, gone back to.
                pages.SaveableStateProvider("${app.tab}/${stack.size}/$top") {
                    when (top) {
                        null -> when (app.tab) {
                            Tab.Home -> HomePage()
                            Tab.Search -> SearchPage()
                            Tab.Library -> LibraryPage()
                        }
                        is Page.Tracks -> TracksPage(top.uri)
                        is Page.Artist -> ArtistPage(top.uri)
                    }
                }
            }
        }
        AnimatedVisibility(app.nowPlaying, enter = slideInVertically { it }, exit = slideOutVertically { it }) {
            NowPlaying()
        }
        AnimatedVisibility(app.settings, enter = slideInVertically { it }, exit = slideOutVertically { it }) {
            SettingsPage()
        }
        if (app.signingIn) SignIn()
        app.menu?.let { TrackMenu(it) }
        app.addTo?.let { AddToPlaylist(it) }
    }
}

// TopBar is the bar over a page opened over a tab's own, with the way back.
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TopBar(title: String) {
    val app = LocalApp.current
    TopAppBar(
        title = { Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis) },
        navigationIcon = { IconButton(onClick = { app.back() }) { Icon(Icons.AutoMirrored.Rounded.ArrowBack, "返回") } },
        colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.background),
        // The Scaffold it is in keeps clear of the status bar already.
        windowInsets = WindowInsets(0),
    )
}

// MiniPlayer is the bar over the tabs: what plays, how far, and its keys;
// tapped, Now Playing opens.
@Composable
fun MiniPlayer(p: Playback, open: () -> Unit) {
    val t = p.track ?: return
    Surface(color = MaterialTheme.colorScheme.surfaceVariant) {
        Column(Modifier.clickable(onClick = open)) {
            Row(Modifier.padding(horizontal = 8.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                Cover(t.album.picUrl, 44.dp)
                Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
                    Text(t.name, maxLines = 1, overflow = TextOverflow.Ellipsis, fontWeight = FontWeight.SemiBold)
                    Text(
                        p.error.ifEmpty { t.artistNames },
                        maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall,
                        color = if (p.error.isNotEmpty()) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                PlayButton(p, Modifier.size(48.dp))
                IconButton(onClick = { Vinyl.next() }) { Icon(Icons.Rounded.SkipNext, "下一首") }
            }
            LinearProgressIndicator(
                progress = { if (p.durationMs > 0) (p.positionMs.toFloat() / p.durationMs).coerceIn(0f, 1f) else 0f },
                modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp),
                trackColor = MaterialTheme.colorScheme.background,
                drawStopIndicator = {},
            )
        }
    }
}

@Composable
fun PlayButton(p: Playback, modifier: Modifier = Modifier, filled: Boolean = false) {
    IconButton(
        onClick = { Vinyl.togglePlay() },
        modifier = if (filled) modifier.background(MaterialTheme.colorScheme.primary, androidx.compose.foundation.shape.CircleShape) else modifier,
    ) {
        val tint = if (filled) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurface
        when {
            p.loading && p.playing -> androidx.compose.material3.CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp, color = tint)
            p.playing -> Icon(Icons.Rounded.Pause, "暂停", tint = tint)
            else -> Icon(Icons.Rounded.PlayArrow, "播放", tint = tint)
        }
    }
}
