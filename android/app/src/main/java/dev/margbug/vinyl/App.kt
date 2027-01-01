package dev.margbug.vinyl

import android.os.Build
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.ui.graphics.BlurEffect
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.graphicsLayer
import dev.margbug.vinyl.Settings.resources
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.Row
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.Column
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.animation.togetherWith
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.core.spring
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.ExperimentalSharedTransitionApi
import androidx.compose.animation.SharedTransitionLayout
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Home
import androidx.compose.material.icons.rounded.LibraryMusic
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay

// Bottom navigation tabs aligned with the Apple Music reference order: 首页 / 音乐库 / 搜索.
enum class Tab(val label: Int, val icon: ImageVector) {
    Home(R.string.home, Icons.Rounded.Home),
    Library(R.string.library, Icons.Rounded.LibraryMusic),
    Search(R.string.search, Icons.Rounded.Search),
}

// Page is one opened over a tab's own: a list of tracks (a playlist, an
// album, a podcast, the liked songs), an artist, a Library category sub-list,
// a browse category (including Made For You), or a home section's full grid.
sealed interface Page {
    data class Tracks(val uri: String) : Page
    data class Song(val id: String) : Page
    data class Episode(val id: String) : Page
    data class User(val username: String) : Page
    data class Artist(val uri: String) : Page
    data class Discography(val uri: String, val name: String, val kind: ReleaseKind) : Page
    data class LibraryCategory(val kind: LibraryKind) : Page
    data class Category(val uri: String, val name: String = "", val locale: java.util.Locale = Settings.locale) : Page
    data class Section(val uri: String, val facet: String) : Page

    // The sidebar's own places, on a tablet.
    data object Home : Page
    data object Charts : Page
    data object Browse : Page
    data object Recent : Page
    data object Listening : Page
    data class ListeningDay(val day: String) : Page
    data object Search : Page
}

enum class LibraryKind(val label: Int, val empty: Int) {
    Playlists(R.string.playlists, R.string.empty_playlists),
    Artists(R.string.artists, R.string.empty_artists),
    Albums(R.string.albums, R.string.empty_albums),
    Podcasts(R.string.podcasts, R.string.empty_podcasts),
}

// Shown is what the screen under the dock is showing.
private data class Shown(val tab: Tab, val depth: Int, val page: Page?)

private val PageSlide = spring(dampingRatio = 0.92f, stiffness = 380f, visibilityThreshold = IntOffset(1, 1))

fun pageOf(uri: String): Page = if (uriKind(uri) == "artist") Page.Artist(uri) else Page.Tracks(uri)

// AppState is where the app is: the tab, the pages opened in each, and what
// shows over them.
class AppState {
    var tab by mutableStateOf(Tab.Home)
    val stacks = Tab.entries.associateWith { mutableStateListOf<Page>() }
    var devicesOpen by mutableStateOf(false)
    var signingIn by mutableStateOf(false)
    var sleepOpen by mutableStateOf(false)
    var nowPlaying by mutableStateOf(false)
    var settings by mutableStateOf(false)
    var menu by mutableStateOf<TrackActions?>(null)
    var edit by mutableStateOf<PlaylistEdit?>(null)
    var addTo by mutableStateOf<Track?>(null)

    // The page on screen, null for a tab's own.
    val current: Page? get() = stacks.getValue(tab).lastOrNull()

    // The pages, and whether the player, of a cover pale enough for dark text.
    val pale = mutableStateMapOf<Page, Boolean>()
    var palePlayer by mutableStateOf(false)

    // Whether the artist's page shown still has its picture under the clock.
    var overPicture by mutableStateOf(false)

    // What back stepped out of, for forward to step into again.
    private val forward = mutableStateListOf<Page>()
    val canGoForward get() = forward.isNotEmpty()

    internal val moves = PlaylistMoves()
    // One search survives crossing the phone/tablet breakpoint.
    internal val history = SearchHistory()
    val search = TextFieldState()
    var query by mutableStateOf("")
    var drawer by mutableStateOf(false)
    // Which view the player is asked to open at, from the tablet's bar.
    var playerView by mutableStateOf<NowPlayingView?>(null)

    fun open(p: Page) {
        sleepOpen = false
        nowPlaying = false
        settings = false
        menu = null
        drawer = false
        if (current == p) return
        forward.clear()
        stacks.getValue(tab).add(p)
    }

    fun forgetPlaylist(uri: String) {
        val page = Page.Tracks(uri)
        stacks.values.forEach { it.removeAll { it == page } }
        forward.removeAll { it == page }
    }

    fun returnHome() {
        search.edit { replace(0, length, "") }
        query = ""
        history.clear()
        moves.removed = null
        stacks.values.forEach { it.clear() }
        select(Tab.Home)
    }

    fun goForward() {
        if (forward.isNotEmpty()) stacks.getValue(tab).add(forward.removeAt(forward.lastIndex))
    }

    fun select(t: Tab) {
        // The tab shown, tapped again, goes back to its own page.
        if (t == tab) stacks.getValue(t).clear()
        forward.clear()
        drawer = false
        tab = t
    }

    // play plays tracks from i: signed out, Spotify plays nothing, so the
    // listener signs in first.
    fun play(tracks: List<Track>, i: Int, shuffle: Boolean? = null, from: String = "") {
        when {
            Vinyl.restoring -> return
            Vinyl.profile == null -> signingIn = true
            else -> Vinyl.play(tracks, i, shuffle, from)
        }
    }

    // playOrPause is a page's play button: from its first song, or pausing and
    // going on where its songs are what plays.
    fun playOrPause(uri: String, tracks: List<Track>) {
        if (Vinyl.isOn(uri, tracks)) return Vinyl.togglePlay()
        val first = tracks.indexOfFirst { !it.unplayable }
        if (first >= 0) play(tracks, first, shuffle = false, from = uri)
    }

    fun shuffle(tracks: List<Track>, from: String) {
        val any = tracks.indices.filter { !tracks[it].unplayable }.randomOrNull() ?: return
        play(tracks, any, shuffle = true, from = from)
    }

    // back closes what is over the pages, then the page on top, then goes
    // home; false once at home, where the system takes it.
    fun back(): Boolean {
        val stack = stacks.getValue(tab)
        when {
            drawer -> drawer = false
            addTo != null -> addTo = null
            menu != null -> menu = null
            signingIn -> signingIn = false
            nowPlaying -> nowPlaying = false
            settings -> settings = false
            stack.isNotEmpty() -> forward.add(stack.removeAt(stack.lastIndex))
            tab != Tab.Home -> select(Tab.Home)
            else -> return false
        }
        return true
    }

    val canGoBack get() = drawer || addTo != null || menu != null || signingIn || nowPlaying || settings || stacks.getValue(tab).isNotEmpty() || tab != Tab.Home
}

val LocalApp = staticCompositionLocalOf<AppState> { error("no app") }

// appVisible is whether the activity is on screen: what moves on its own,
// where a song is, is only asked for then.
var appVisible by mutableStateOf(false)

@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
fun App(app: AppState, onSystemBarLightIcons: (Boolean) -> Unit) {
    val pages = rememberSaveableStateHolder()
    val screen = LocalConfiguration.current
    val shell = shellFor(screen.screenWidthDp, screen.screenHeightDp)
    val vc = LocalVinylColors.current.let { if (shell == Shell.Phone) it else deskColors(it) }
    val accent = ThemePrefs.accent
    // On a phone a list's page is of its cover's colours, deep or pale in light
    // mode and dark, and the dock and the clock over it go with it.
    val phone = shell == Shell.Phone
    val overDeep = phone && (app.current is Page.Tracks || app.current is Page.Song || app.current is Page.Episode)
    val palePage = app.current?.let { app.pale[it] } == true
    val pageColors = remember(accent, palePage) { coverColors(palePage, accent) }
    val playerColors = remember(accent, app.palePlayer) { coverColors(app.palePlayer, accent) }
    val backdrop = rememberBackdrop()
    val threshold = with(LocalDensity.current) { 20.dp.toPx() }
    val dock = remember(threshold) { DockScroll(threshold) }

    if (shell != Shell.Drawer) app.drawer = false

    // Another tab or page starts with the dock open, and the keyboard down.
    val focus = LocalFocusManager.current
    LaunchedEffect(app.tab, app.stacks.getValue(app.tab).size) {
        dock.open()
        focus.clearFocus()
    }

    val lightIcons = when {
        app.settings || app.signingIn -> vc.dark
        app.nowPlaying -> !app.palePlayer
        overDeep -> !palePage
        else -> vc.dark || phone && app.current is Page.Artist && app.overPicture
    }
    LaunchedEffect(lightIcons) { onSystemBarLightIcons(lightIcons) }

    // A sheet of glass blurs the whole app behind it: it is a window of its
    // own, with no backdrop to look through to.
    val haze by animateFloatAsState(if (app.menu != null || app.addTo != null || app.sleepOpen) 1f else 0f, tween(220), label = "haze")

    // Where the song is moves on, and its lyrics come in, without Go saying.
    LaunchedEffect(appVisible) {
        while (appVisible) {
            if (Vinyl.playback.track != null) Vinyl.refresh()
            delay(when {
                Vinyl.playback.playing -> 500L
                Vinyl.playback.sleepSeconds > 0 -> 1000L
                else -> 2000L
            })
        }
    }

    CompositionLocalProvider(LocalApp provides app, LocalVinylColors provides vc, LocalShell provides shell) {
        BackHandler(enabled = app.canGoBack) { app.back() }
        SharedTransitionLayout {
            Box(
                Modifier
                    .fillMaxSize()
                    .graphicsLayer {
                        val radius = 22.dp.toPx() * haze
                        renderEffect = if (Build.VERSION.SDK_INT >= 31 && radius > 1f) BlurEffect(radius, radius, TileMode.Clamp) else null
                    }
                    .background(vc.background),
            ) {
                Row(
                    Modifier
                        .fillMaxSize()
                        .recordedIn(backdrop)
                        .background(vc.background)
                ) {
                if (shell == Shell.Sidebar) Sidebar(Modifier.width(shell.sideWidth))
                Column(
                    Modifier
                        .weight(1f)
                        .fillMaxHeight()
                ) {
                // The arrows stand over the pages, which then have no status bar to clear.
                if (shell != Shell.Phone) DeskTopBar()
                Box(
                    Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .then(if (shell != Shell.Phone) Modifier.consumeWindowInsets(WindowInsets.statusBars) else Modifier)
                        .nestedScroll(dock)
                ) {
                    CompositionLocalProvider(
                        LocalContentWidth provides screen.screenWidthDp - shell.sideWidth.value.toInt(),
                        LocalDockHeight provides if (shell == Shell.Phone) VinylDimens.FloatingDockHeight else DeskBarHeight,
                    ) {
                    val stack = app.stacks.getValue(app.tab)
                    AnimatedContent(
                        targetState = Shown(app.tab, stack.size, stack.lastOrNull()),
                        // Deeper slides in from the right, back from the left; another tab fades.
                        transitionSpec = {
                            val deeper = targetState.depth - initialState.depth
                            when {
                                targetState.tab != initialState.tab || deeper == 0 ->
                                    fadeIn(tween(180)) togetherWith fadeOut(tween(120))
                                deeper > 0 ->
                                    slideInHorizontally(PageSlide) { it } togetherWith
                                        (slideOutHorizontally(PageSlide) { -it / 4 } + fadeOut(tween(260)))
                                else ->
                                    (slideInHorizontally(PageSlide) { -it / 4 } + fadeIn(tween(260))) togetherWith
                                        slideOutHorizontally(PageSlide) { it }
                            }.apply { targetContentZIndex = targetState.depth.toFloat() }
                        },
                        label = "page",
                    ) { shown ->
                        val top = shown.page
                        pages.SaveableStateProvider("${shown.tab}/${shown.depth}/$top") {
                            when (top) {
                                null -> when (shown.tab) {
                                    Tab.Home -> if (shell == Shell.Phone) HomePage() else DeskHome()
                                    Tab.Library -> LibraryPage()
                                    Tab.Search -> SearchPage()
                                }
                                Page.Home -> if (shell == Shell.Phone) HomePage() else DeskHome()
                                Page.Charts -> ChartsPage()
                                Page.Browse -> BrowsePage()
                                Page.Recent -> RecentPage()
                                Page.Listening -> ListeningPage()
                                is Page.ListeningDay -> ListeningDayPage(top.day)
                                Page.Search -> SearchPage()
                                is Page.Tracks -> TracksPage(top.uri)
                                is Page.Song -> SongPage(top)
                                is Page.Episode -> EpisodePage(top)
                                is Page.User -> UserProfilePage(top.username)
                                is Page.Artist -> ArtistPage(top.uri)
                                is Page.Discography -> DiscographyPage(top)
                                is Page.LibraryCategory -> LibraryCategoryPage(top.kind)
                                is Page.Category -> CategoryDetailPage(top.uri, if (top.locale == Settings.locale) top.name else "")
                                is Page.Section -> HomeSectionPage(top.uri, top.facet)
                            }
                        }
                    }
                    }
                }
                }
                }

                // The floating glass dock.
                // Uses fade (never slide/resize) so the shared cover grows cleanly without clipping or squashing.
                AnimatedVisibility(
                    visible = !app.nowPlaying,
                    enter = fadeIn(tween(220)),
                    exit = fadeOut(tween(150)),
                    modifier = Modifier.align(Alignment.BottomCenter),
                ) {
                    // With a sidebar there are no tabs below: the desktop's player bar alone.
                    if (shell != Shell.Phone) {
                        DeskPlayerBar(
                            animatedVisibilityScope = this@AnimatedVisibility,
                            modifier = Modifier.padding(start = shell.sideWidth),
                        )
                    } else CompositionLocalProvider(
                        LocalVinylColors provides if (overDeep) pageColors else vc,
                        LocalBackdrop provides backdrop,
                    ) {
                        FloatingBottomDock(
                            playback = Vinyl.playback,
                            activeTab = app.tab,
                            folded = dock.folded,
                            onUnfold = { dock.open() },
                            onSelectTab = {
                                dock.open()
                                app.select(it)
                            },
                            onOpenNowPlaying = { app.nowPlaying = true },
                            animatedVisibilityScope = this@AnimatedVisibility,
                        )
                    }
                }

                // Full-screen Now Playing sheet with shared-element cover transition.
                AnimatedVisibility(
                    visible = app.nowPlaying,
                    enter = fadeIn(tween(240)),
                    exit = fadeOut(tween(220)),
                ) {
                    NowPlaying(animatedVisibilityScope = this@AnimatedVisibility)
                }

                AnimatedVisibility(
                    visible = app.settings,
                    enter = slideInVertically { it },
                    exit = slideOutVertically { it },
                ) {
                    SettingsPage()
                }
                if (shell == Shell.Drawer) SideDrawer(app.drawer && !app.nowPlaying)
                if (app.devicesOpen) DeviceSheet()
                if (app.signingIn) SignIn()
                CompositionLocalProvider(LocalVinylColors provides if (app.nowPlaying) playerColors else if (overDeep) pageColors else vc) {
                    if (app.sleepOpen && app.nowPlaying) SleepSheet()
                    app.menu?.let { TrackMenu(it) }
                    app.addTo?.let { AddToPlaylist(it) }
                }
                app.edit?.let { PlaylistDialog(it) }
            }
        }
    }
}

@Composable
fun PlayButton(
    p: Playback,
    modifier: Modifier = Modifier,
    filled: Boolean = false,
    tintOverride: Color? = null,
    iconSize: androidx.compose.ui.unit.Dp = 28.dp,
) {
    val vc = LocalVinylColors.current
    IconButton(
        onClick = LocalPlayerActions.current.toggle,
        modifier = if (filled) modifier.background(vc.accent, CircleShape) else modifier,
    ) {
        val tint = tintOverride ?: if (filled) vc.onAccent else vc.textPrimary
        when {
            p.loading && p.playing -> CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp, color = tint)
            p.playing -> Icon(Icons.Rounded.Pause, resources.getString(R.string.pause), tint = tint, modifier = Modifier.size(iconSize))
            else -> Icon(Icons.Rounded.PlayArrow, resources.getString(R.string.play), tint = tint, modifier = Modifier.size(iconSize))
        }
    }
}
