package dev.margbug.vinyl

import dev.margbug.vinyl.Settings.resources
import androidx.compose.foundation.layout.heightIn
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.AnimatedVisibilityScope
import androidx.compose.animation.ExperimentalSharedTransitionApi
import androidx.compose.animation.SharedTransitionScope
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.rounded.BarChart
import androidx.compose.material.icons.rounded.CalendarToday
import androidx.compose.material.icons.rounded.ChevronLeft
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.FormatQuote
import androidx.compose.material.icons.rounded.GraphicEq
import androidx.compose.material.icons.rounded.GridView
import androidx.compose.material.icons.rounded.History
import androidx.compose.material.icons.rounded.Insights
import androidx.compose.material.icons.rounded.LibraryMusic
import androidx.compose.material.icons.rounded.Home
import androidx.compose.material.icons.rounded.Menu
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Repeat
import androidx.compose.material.icons.rounded.RepeatOne
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Shuffle
import androidx.compose.material.icons.rounded.SkipNext
import androidx.compose.material.icons.rounded.SkipPrevious
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.serialization.builtins.ListSerializer

// The tablet's layout, the desktop app's: a sidebar with everything the
// listener has, arrows along the top, and the player across the foot.

val DeskBarHeight = 84.dp
private val PagePad = 28.dp
private val CardGap = 24.dp

private fun homeKey(facet: String) = "home:${Vinyl.profile?.userId}:$facet"

@Composable
internal fun rememberHome(facet: String): Remote<Home> =
    remote(homeKey(facet)) { json.decodeFromString<Home>(io { Mobile.homeFacet(facet) }) }

// MARK: the sidebar

@Composable
fun Sidebar(modifier: Modifier = Modifier) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    // Today's mix is named by the home feed.
    val daily = if (Vinyl.restoring) "" else (rememberHome("") as? Remote.Ok)?.value?.daily.orEmpty()
    val library = if (Vinyl.profile != null) remote(Vinyl.libraryKey()) { Vinyl.library() } else null
    val lib = (library as? Remote.Ok)?.value
    val current = app.current
    val atHome = current == Page.Home || current == null && app.tab == Tab.Home

    Column(
        modifier
            .fillMaxHeight()
            .background(vc.surface)
            // Blank space in it takes the tap, rather than what is under it.
            .pointerInput(Unit) { detectTapGestures {} }
            .statusBarsPadding()
            .navigationBarsPadding()
            .padding(horizontal = 14.dp),
    ) {
        SidebarSearch()
        val typed = app.search.text.toString().trim()
        if (app.history.focused && (app.drawer || current != Page.Search) && isLinkText(typed)) {
            Box(Modifier.heightIn(max = 128.dp)) { SpotifyLinkResult(typed) }
        }
        val recent = app.history.focused && app.search.text.isBlank() && app.history.terms.isNotEmpty()
        val sidebarState = androidx.compose.foundation.lazy.rememberLazyListState()
        androidx.compose.runtime.LaunchedEffect(recent) { if (recent) sidebarState.scrollToItem(0) }
        LazyColumn(Modifier.weight(1f), state = sidebarState, verticalArrangement = Arrangement.spacedBy(3.dp)) {
            if (recent) recentSearches(app, sidebar = true)
            item {
                NavRow(Icons.Rounded.Home, resources.getString(R.string.for_you), atHome) { if (!atHome) app.open(Page.Home) else app.drawer = false }
            }
            if (daily.isNotEmpty()) item {
                val page = Page.Tracks(daily)
                NavRow(Icons.Rounded.CalendarToday, resources.getString(R.string.daily), current == page) { app.open(page) }
            }
            item { NavRow(Icons.Rounded.BarChart, resources.getString(R.string.charts), current == Page.Charts) { app.open(Page.Charts) } }
            item { NavRow(Icons.Rounded.GridView, resources.getString(R.string.browse), current == Page.Browse) { app.open(Page.Browse) } }
            item { NavRow(Icons.Rounded.History, resources.getString(R.string.recent), current == Page.Recent) { app.open(Page.Recent) } }
            item { NavRow(Icons.Rounded.Insights, resources.getString(R.string.listening), current == Page.Listening || current is Page.ListeningDay) { app.open(Page.Listening) } }
            if (Vinyl.profile != null) {
                item { NavRow(Icons.Rounded.LibraryMusic, resources.getString(R.string.library), app.tab == Tab.Library && current == null) { app.select(Tab.Library) } }
                item { NewPlaylistButton() }
            }
            if (lib != null) {
                covers(resources.getString(R.string.my_playlists), lib.made.distinctBy { it.uri })
                covers(resources.getString(R.string.saved), lib.saved.distinctBy { it.uri })
                if (lib.artists.isNotEmpty()) {
                    item { SideHeading(resources.getString(R.string.followed_artists)) }
                    items(lib.artists.distinctBy { it.uri }, key = { it.uri }) { a ->
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .press(depth = 0.96f) { app.open(Page.Artist(a.uri)) }
                                .clip(RoundedCornerShape(8.dp))
                                .background(if (current == Page.Artist(a.uri)) vc.glassPillActive else Color.Transparent)
                                .padding(horizontal = 8.dp, vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Cover(a.avatar, 28.dp, CircleShape)
                            Text(a.name, Modifier.padding(start = 10.dp), fontSize = 13.5.sp, color = vc.textPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                    }
                }
            }
        }
        AccountRow()
    }
}

@Composable
private fun SidebarSearch() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val state = app.search
    val shape = RoundedCornerShape(9.dp)
    val focus = LocalFocusManager.current
    val keyboard = LocalSoftwareKeyboardController.current
    val search = {
        keyboard?.hide()
        focus.clearFocus()
        app.submitSearch()
        app.open(Page.Search)
    }
    Row(
        Modifier
            .fillMaxWidth()
            .padding(top = 12.dp, bottom = 14.dp)
            .heightIn(min = 36.dp)
            .clip(shape)
            .background(vc.glassPillActive)
            .padding(horizontal = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(Icons.Rounded.Search, null, tint = vc.textSecondary, modifier = Modifier.size(16.dp))
        Box(Modifier.weight(1f).padding(start = 8.dp), contentAlignment = Alignment.CenterStart) {
            if (state.text.isEmpty()) Text(resources.getString(R.string.search_hint), fontSize = 13.5.sp, lineHeight = 16.sp, color = vc.textSecondary)
            BasicTextField(
                state = state,
                lineLimits = TextFieldLineLimits.SingleLine,
                textStyle = TextStyle(color = vc.textPrimary, fontSize = 13.5.sp),
                cursorBrush = SolidColor(vc.accent),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                onKeyboardAction = { search() },
                modifier = Modifier.fillMaxWidth().searchFocus().semantics { contentDescription = resources.getString(R.string.search) },
            )
        }
    }
}

@Composable
private fun NavRow(icon: ImageVector, label: String, selected: Boolean, onClick: () -> Unit) {
    val vc = LocalVinylColors.current
    Row(
        Modifier
            .fillMaxWidth()
            .press(depth = 0.96f, onClick = onClick)
            .clip(RoundedCornerShape(8.dp))
            .background(if (selected) vc.glassPillActive else Color.Transparent)
            .heightIn(min = 40.dp)
            .padding(horizontal = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, null, tint = if (selected) vc.accent else vc.textPrimary, modifier = Modifier.size(18.dp))
        Text(label, Modifier.padding(start = 10.dp), fontSize = 14.sp, fontWeight = FontWeight.Medium, color = vc.textPrimary)
    }
}

@Composable
private fun SideHeading(text: String) {
    Text(
        text,
        Modifier.padding(start = 10.dp, top = 18.dp, bottom = 8.dp),
        fontSize = 12.sp,
        fontWeight = FontWeight.SemiBold,
        color = LocalVinylColors.current.textSecondary,
    )
}

// covers is a sidebar section of playlists, two covers across, as the
// desktop's.
private fun LazyListScope.covers(title: String, lists: List<Playlist>) {
    if (lists.isEmpty()) return
    item { SideHeading(title) }
    items(lists.chunked(2), key = { it.first().uri + title }) { pair ->
        val app = LocalApp.current
        val vc = LocalVinylColors.current
        Row(Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            pair.forEach { p ->
                Column(Modifier.weight(1f).press { app.open(pageOf(p.uri)) }) {
                    if (p.uri == LIKED) {
                        LikedArt(Modifier.fillMaxWidth().aspectRatio(1f), 30.dp)
                    } else {
                        CoverFill(p.cover, RoundedCornerShape(8.dp), Modifier.fillMaxWidth().aspectRatio(1f))
                    }
                    Text(
                        if (p.uri == LIKED) resources.getString(R.string.my_likes) else p.name,
                        Modifier.padding(top = 6.dp),
                        fontSize = 12.sp,
                        color = if (app.current == pageOf(p.uri)) vc.accent else vc.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            if (pair.size == 1) Spacer(Modifier.weight(1f))
        }
    }
}

// LikedArt is the cover of the liked songs, as Spotify's and the desktop's: a
// heart on violet fading to mint.
@Composable
fun LikedArt(modifier: Modifier, heart: Dp) {
    Box(
        modifier.clip(RoundedCornerShape(8.dp)).background(Brush.linearGradient(listOf(Color(0xFF450AF5), Color(0xFFC4EFD9)))),
        contentAlignment = Alignment.Center,
    ) { Icon(Icons.Rounded.Favorite, null, tint = Color.White, modifier = Modifier.size(heart)) }
}

@Composable
private fun AccountRow() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val me = Vinyl.profile
    Row(
        Modifier
            .fillMaxWidth()
            .padding(vertical = 8.dp)
            .press(depth = 0.97f) {
                app.drawer = false
                if (me == null) app.signingIn = true else app.settings = true
            }
            .padding(horizontal = 10.dp, vertical = 6.dp)
            .semantics { contentDescription = resources.getString(R.string.account_settings) },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (me != null) Avatar(me, 30.dp) else Box(Modifier.size(30.dp).clip(CircleShape).background(vc.glassPillActive))
        Text(me?.name ?: resources.getString(R.string.sign_in), Modifier.weight(1f).padding(start = 10.dp), fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold, color = vc.textPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Icon(Icons.Rounded.ChevronRight, null, tint = vc.textSecondary, modifier = Modifier.size(18.dp))
    }
}

// SideDrawer is the sidebar over a window too narrow to have it beside, as
// on the desktop. A tap outside it or back closes it.
@Composable
fun SideDrawer(open: Boolean) {
    val app = LocalApp.current
    AnimatedVisibility(open, enter = fadeIn(tween(200)), exit = fadeOut(tween(200))) {
        Box(
            Modifier
                .fillMaxSize()
                .background(Color(0x47000000))
                .clickable(remember { MutableInteractionSource() }, indication = null) { app.drawer = false }
                .semantics { contentDescription = resources.getString(R.string.close_sidebar) },
        )
    }
    AnimatedVisibility(
        open,
        enter = slideInHorizontally(spring(dampingRatio = 0.9f, stiffness = 420f)) { -it },
        exit = slideOutHorizontally(tween(200)) { -it },
    ) {
        Sidebar(Modifier.width(Shell.Sidebar.sideWidth).shadow(24.dp))
    }
}

// MARK: the arrows along the top

@Composable
fun DeskTopBar() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    Row(
        Modifier.fillMaxWidth().background(vc.background).statusBarsPadding().height(52.dp).padding(horizontal = PagePad - 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (LocalShell.current == Shell.Drawer) BarButton(Icons.Rounded.Menu, resources.getString(R.string.sidebar), vc.textPrimary) { app.drawer = true }
        val back = app.current != null || app.tab != Tab.Home
        BarButton(Icons.Rounded.ChevronLeft, resources.getString(R.string.back), if (back) vc.textPrimary else vc.textTertiary, enabled = back) { app.back() }
        BarButton(Icons.Rounded.ChevronRight, resources.getString(R.string.forward), if (app.canGoForward) vc.textPrimary else vc.textTertiary, enabled = app.canGoForward) { app.goForward() }
        Spacer(Modifier.weight(1f))
        Box {
            BarButton(Icons.Rounded.Settings, resources.getString(R.string.settings), vc.textSecondary, size = 21.dp) { app.settings = true }
            UpdateDot()
        }
    }
}

@Composable
private fun BarButton(icon: ImageVector, description: String, tint: Color, size: Dp = 24.dp, enabled: Boolean = true, onClick: () -> Unit) {
    Box(
        Modifier.size(40.dp).press(depth = 0.82f, enabled = enabled, onClick = onClick).semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) { Icon(icon, null, tint = tint, modifier = Modifier.size(size)) }
}

// MARK: the player across the foot

// DeskPlayerBar is the desktop's: what plays on the left, the controls and the
// position in the middle, the lyrics and the queue on the right. The player
// grows out of it, as out of a phone's mini player.
@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
fun SharedTransitionScope.DeskPlayerBar(animatedVisibilityScope: AnimatedVisibilityScope, modifier: Modifier = Modifier) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val p = Vinyl.playback
    val t = p.track
    val open = { view: NowPlayingView ->
        if (t != null) {
            app.playerView = view
            app.nowPlaying = true
        }
    }
    Column(
        modifier
            .fillMaxWidth()
            .sharedBounds(
                sharedContentState = rememberSharedContentState(key = PlayerCard),
                animatedVisibilityScope = animatedVisibilityScope,
                enter = fadeIn(tween(200)),
                exit = fadeOut(tween(120)),
                boundsTransform = { _, _ -> PlayerSpring },
                resizeMode = SharedTransitionScope.ResizeMode.RemeasureToBounds,
            )
            .background(vc.background)
            .pointerInput(Unit) { detectTapGestures {} }
            .navigationBarsPadding(),
    ) {
        HorizontalDivider(thickness = 0.5.dp, color = vc.divider)
        BoxWithConstraints(Modifier.fillMaxWidth().height(DeskBarHeight)) {
            val roomy = maxWidth >= 720.dp
            Row(Modifier.fillMaxSize().padding(horizontal = 20.dp), verticalAlignment = Alignment.CenterVertically) {
                Row(Modifier.weight(1f), verticalAlignment = Alignment.CenterVertically) {
                    if (t == null) {
                        Text(resources.getString(R.string.idle), fontSize = 13.sp, color = vc.textSecondary)
                    } else {
                        Box(Modifier.clickable { open(NowPlayingView.Cover) }.semantics { contentDescription = resources.getString(R.string.open_player) }) {
                            Cover(
                                url = t.album.picUrl,
                                size = 48.dp,
                                shape = RoundedCornerShape(8.dp),
                                modifier = Modifier.sharedElement(
                                    sharedContentState = rememberSharedContentState(key = "np-cover-${t.id}"),
                                    animatedVisibilityScope = animatedVisibilityScope,
                                    boundsTransform = { _, _ -> spring(dampingRatio = 0.88f, stiffness = 340f) },
                                ),
                            )
                        }
                        Column(Modifier.weight(1f, fill = false).padding(start = 12.dp).clickable { open(NowPlayingView.Cover) }) {
                            Text(t.name, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold, color = vc.textPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            Text(
                                p.error.ifEmpty { p.outputLabel().ifEmpty { if (t.episode) t.album.name else t.artistNames } },
                                fontSize = 12.sp,
                                color = if (p.error.isNotEmpty()) vc.error else if (p.remote) vc.accent else vc.textSecondary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        if (!t.episode) {
                            val liked = t.likeId in Vinyl.liked
                            val pop = popScale(liked)
                            BarButton(
                                if (liked) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                                if (liked) resources.getString(R.string.unlike) else resources.getString(R.string.like),
                                if (liked) vc.accent else vc.textSecondary,
                                size = 20.dp * pop,
                            ) { Vinyl.like(t, !liked) }
                        }
                    }
                }
                if (t == null) {
                    DeviceButton(p)
                    return@Row
                }
                Column(Modifier.weight(1.3f).padding(horizontal = 12.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        BarButton(Icons.Rounded.Shuffle, resources.getString(R.string.shuffle), if (p.shuffle) vc.accent else vc.textSecondary, size = 18.dp) {
                            Mobile.toggleShuffle(); Vinyl.reread()
                        }
                        BarButton(Icons.Rounded.SkipPrevious, resources.getString(R.string.previous), vc.textPrimary) { Vinyl.prev() }
                        BarButton(if (p.playing) Icons.Rounded.Pause else Icons.Rounded.PlayArrow, if (p.playing) resources.getString(R.string.pause) else resources.getString(R.string.play), vc.textPrimary, size = 32.dp) {
                            Vinyl.togglePlay()
                        }
                        BarButton(Icons.Rounded.SkipNext, resources.getString(R.string.next), vc.textPrimary) { Vinyl.next() }
                        BarButton(
                            if (p.repeat == 2) Icons.Rounded.RepeatOne else Icons.Rounded.Repeat,
                            resources.getString(R.string.repeat),
                            if (p.repeat != 0) vc.accent else vc.textSecondary,
                            size = 18.dp,
                        ) { Mobile.cycleRepeat(); Vinyl.reread() }
                    }
                    BarSeeker(p)
                }
                if (roomy) {
                    Row(Modifier.weight(0.6f), horizontalArrangement = Arrangement.End, verticalAlignment = Alignment.CenterVertically) {
                        DeviceButton(p)
                        BarButton(Icons.Rounded.FormatQuote, if (t.episode) resources.getString(R.string.transcript) else resources.getString(R.string.lyrics), vc.textSecondary, size = 20.dp) { open(NowPlayingView.Lyrics) }
                        BarButton(Icons.AutoMirrored.Rounded.QueueMusic, resources.getString(R.string.queue), vc.textSecondary, size = 20.dp) { open(NowPlayingView.Queue) }
                    }
                } else DeviceButton(p)
            }
        }
    }
}

// BarSeeker is the thin position line, seeking when the finger lifts.
@Composable
private fun BarSeeker(p: Playback) {
    val vc = LocalVinylColors.current
    var dragged by remember { mutableStateOf<Float?>(null) }
    var width by remember { mutableFloatStateOf(1f) }
    val at = dragged ?: (p.positionMs.toFloat() / p.durationMs.coerceAtLeast(1)).coerceIn(0f, 1f)
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text(clock(seekPositionMs(at, p.durationMs)), maxLines = 1, fontSize = 10.5.sp, color = vc.textSecondary, textAlign = TextAlign.End)
        Box(
            Modifier
                .weight(1f)
                .padding(horizontal = 8.dp)
                .height(20.dp)
                .onSizeChanged { width = it.width.toFloat().coerceAtLeast(1f) }
                .semantics { contentDescription = resources.getString(R.string.progress) }
                .pointerInput(p.durationMs) {
                    awaitEachGesture {
                        val down = awaitFirstDown()
                        down.consume()
                        var latest = (down.position.x / width).coerceIn(0f, 1f)
                        dragged = latest
                        while (true) {
                            val change = awaitPointerEvent().changes.firstOrNull { it.id == down.id } ?: break
                            change.consume()
                            if (!change.pressed) {
                                Vinyl.seek(seekPositionMs(latest, p.durationMs))
                                break
                            }
                            latest = (change.position.x / width).coerceIn(0f, 1f)
                            dragged = latest
                        }
                        dragged = null
                    }
                },
            contentAlignment = Alignment.CenterStart,
        ) {
            val line = if (dragged != null) 6.dp else 4.dp
            Box(Modifier.fillMaxWidth().height(line).clip(CircleShape).background(vc.textPrimary.copy(alpha = 0.14f))) {
                Box(Modifier.fillMaxWidth(at).height(line).clip(CircleShape).background(vc.accent))
            }
        }
        Text(clock(p.durationMs), maxLines = 1, fontSize = 10.5.sp, color = vc.textSecondary)
    }
}

// MARK: the pages

// cardsAcross is how many cards go across a page, and how wide each is.
@Composable
private fun cardsAcross(): Pair<Int, Dp> {
    val room = LocalContentWidth.current.dp - PagePad * 2
    val across = ((room + CardGap) / (150.dp + CardGap)).toInt().coerceAtLeast(2)
    return across to (room - CardGap * (across - 1)) / across
}

// isOn is whether uri is the album of the song playing: the only list the
// player can tell it plays.
private fun isOn(uri: String): Boolean {
    val album = Vinyl.playback.track?.album?.id.orEmpty()
    return Vinyl.playback.playing && album.isNotEmpty() && uriKind(uri) == "album" && uri.substringAfterLast(':') == album.substringAfterLast(':')
}

// DeskCard is a cover with its name and a line or two about it.
@Composable
private fun DeskCard(title: String, note: String, image: String, width: Dp, round: Boolean = false, playing: Boolean = false, onClick: () -> Unit) {
    val vc = LocalVinylColors.current
    Column(Modifier.width(width).press(depth = 0.96f, onClick = onClick)) {
        Box {
            CoverFill(image, if (round) CircleShape else RoundedCornerShape(10.dp), Modifier.fillMaxWidth().aspectRatio(1f))
            if (playing) {
                Box(
                    Modifier
                        .align(Alignment.BottomEnd)
                        .padding(8.dp)
                        .size(44.dp)
                        .press(depth = 0.85f) { Vinyl.togglePlay() }
                        .shadow(8.dp, CircleShape)
                        .background(vc.accent, CircleShape)
                        .semantics { contentDescription = resources.getString(R.string.pause) },
                    contentAlignment = Alignment.Center,
                ) { Icon(Icons.Rounded.Pause, null, tint = vc.onAccent) }
            }
        }
        Text(title, Modifier.fillMaxWidth().padding(top = 10.dp), fontSize = 13.5.sp, fontWeight = FontWeight.Medium, lineHeight = 18.sp, color = vc.textPrimary, maxLines = 2, overflow = TextOverflow.Ellipsis, textAlign = if (round) TextAlign.Center else TextAlign.Start)
        if (note.isNotEmpty()) {
            Text(note, Modifier.fillMaxWidth().padding(top = 3.dp), fontSize = 12.sp, lineHeight = 17.sp, color = vc.textSecondary, maxLines = 2, overflow = TextOverflow.Ellipsis, textAlign = if (round) TextAlign.Center else TextAlign.Start)
        }
    }
}

@Composable
private fun DeskTitle(text: String, all: (() -> Unit)? = null) {
    val vc = LocalVinylColors.current
    Row(Modifier.fillMaxWidth().padding(start = PagePad, end = PagePad, top = 26.dp, bottom = 14.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(text, Modifier.weight(1f), fontSize = 22.sp, fontWeight = FontWeight.Bold, color = vc.textPrimary)
        if (all != null) {
            Text(resources.getString(R.string.show_all), Modifier.press(onClick = all).padding(8.dp), fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = vc.textSecondary)
        }
    }
}

// DeskHome is the home feed as the desktop shows it: the facets, the
// shortcuts, then each section's cards in a row of their own.
@Composable
fun DeskHome() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    var facet by rememberSaveable { mutableStateOf("") }
    if (Vinyl.restoring) {
        Loaded("", Remote.Loading) {}
        return
    }
    val key = homeKey(facet)
    val home = rememberHome(facet)
    val open = { item: HomeItem ->
        when {
            item.list != null -> app.open(pageOf(item.list.uri))
            item.artist != null -> app.open(Page.Artist(item.artist.uri))
            item.episode != null -> app.play(listOf(item.episode), 0)
        }
    }
    val (_, cardWidth) = cardsAcross()
    val tiles = if (LocalContentWidth.current - 56 >= 760) 4 else 2
    LazyColumn(Modifier.fillMaxSize().statusBarsPadding(), contentPadding = PaddingValues(bottom = LocalDockHeight.current + 32.dp)) {
        item(key = "facets") {
            Row(Modifier.padding(start = PagePad, end = PagePad, top = 8.dp, bottom = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                homeFacets.forEach { (id, labelId) ->
                    val label = resources.getString(labelId)
                    val selected = facet == id
                    Text(
                        label,
                        Modifier
                            .press { facet = if (selected && id.isNotEmpty()) "" else id }
                            .clip(CircleShape)
                            .background(if (selected) vc.textPrimary else vc.glassPillActive)
                            .padding(horizontal = 16.dp, vertical = 8.dp),
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = if (selected) vc.background else vc.textPrimary,
                    )
                }
            }
        }
        if (home !is Remote.Ok) {
            item(key = "waiting") { Loaded(key, home) {} }
            return@LazyColumn
        }
        val h = home.value
        if (facet.isEmpty()) {
            items(homeShortcuts(h, 8).chunked(tiles)) { row ->
                Row(Modifier.padding(horizontal = PagePad, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    row.forEach { Shortcut(it, Modifier.weight(1f)) { open(it) } }
                    repeat(tiles - row.size) { Spacer(Modifier.weight(1f)) }
                }
            }
        }
        h.sections.filter { it.items.isNotEmpty() }.forEach { s ->
            item(key = "title:${s.uri}:${s.title}") {
                DeskTitle(s.title, if (s.uri.isNotEmpty()) ({ app.open(Page.Section(s.uri, facet)) }) else null)
            }
            item(key = "row:${s.uri}:${s.title}") {
                LazyRow(contentPadding = PaddingValues(horizontal = PagePad), horizontalArrangement = Arrangement.spacedBy(CardGap)) {
                    items(s.items) { item ->
                        when {
                            item.list != null -> DeskCard(item.list.name, plain(item.list.description).ifEmpty { item.list.byline }, item.list.cover, cardWidth, playing = isOn(item.list.uri)) { open(item) }
                            item.artist != null -> DeskCard(item.artist.name, resources.getString(R.string.artist), item.artist.avatar, cardWidth, round = true) { open(item) }
                            item.episode != null -> DeskCard(item.episode.name, item.episode.album.name, item.episode.album.picUrl, cardWidth) { open(item) }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun Shortcut(item: HomeItem, modifier: Modifier, onClick: () -> Unit) {
    val vc = LocalVinylColors.current
    val (name, image) = item.list?.let { it.name to it.cover }
        ?: item.artist?.let { it.name to it.avatar }
        ?: item.episode?.let { it.name to it.album.picUrl }
        ?: ("" to "")
    Row(
        modifier.press(depth = 0.97f, onClick = onClick).clip(RoundedCornerShape(6.dp)).background(vc.textPrimary.copy(alpha = 0.06f)).height(60.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Cover(image, 60.dp, RoundedCornerShape(6.dp))
        Text(name, Modifier.weight(1f).padding(horizontal = 12.dp), fontSize = 14.sp, fontWeight = FontWeight.Bold, lineHeight = 18.sp, color = vc.textPrimary, maxLines = 2, overflow = TextOverflow.Ellipsis)
        if (item.list?.let { isOn(it.uri) } == true) {
            Icon(Icons.Rounded.GraphicEq, resources.getString(R.string.now_playing), tint = vc.accent, modifier = Modifier.padding(end = 12.dp).size(18.dp))
        }
    }
}

// deskGrid lays cards out in rows of across.
private fun <T> LazyListScope.deskGrid(all: List<T>, across: Int, card: @Composable (T) -> Unit) {
    items(all.chunked(across)) { row ->
        Row(Modifier.padding(start = PagePad, end = PagePad, bottom = CardGap), horizontalArrangement = Arrangement.spacedBy(CardGap)) {
            row.forEach { card(it) }
        }
    }
}

@Composable
fun ChartsPage() {
    val app = LocalApp.current
    val key = "charts"
    val r = remote(key) { json.decodeFromString(ListSerializer(Playlist.serializer()), io { Mobile.charts() }) }
    val (across, width) = cardsAcross()
    LazyColumn(Modifier.fillMaxSize().statusBarsPadding(), contentPadding = PaddingValues(bottom = LocalDockHeight.current + 32.dp)) {
        item { DeskTitle(resources.getString(R.string.charts)) }
        if (r is Remote.Ok) {
            deskGrid(r.value, across) { DeskCard(it.name, plain(it.description).ifEmpty { it.byline }, it.cover, width) { app.open(pageOf(it.uri)) } }
        } else {
            item { Loaded(key, r) {} }
        }
    }
}

@Composable
fun BrowsePage() {
    LazyColumn(Modifier.fillMaxSize().statusBarsPadding(), contentPadding = PaddingValues(bottom = LocalDockHeight.current + 32.dp)) {
        item { BrowseCategoriesSection() }
    }
}

// RecentPage shows what the listener played in Spotify’s own apps.
@Composable
fun RecentPage() {
    val app = LocalApp.current
    val (across, width) = cardsAcross()
    val me = Vinyl.profile
    val key = "recent:${me?.userId}"
    val r = if (me != null) remote(key) { json.decodeFromString<RecentPlays>(io { Mobile.recent() }) } else null
    LazyColumn(Modifier.fillMaxSize().statusBarsPadding(), contentPadding = PaddingValues(bottom = LocalDockHeight.current + 32.dp)) {
        item { DeskTitle(resources.getString(R.string.recent)) }
        when (r) {
            null -> item { SignInPrompt(resources.getString(R.string.login_recent)) }
            is Remote.Ok -> {
                deskGrid(r.value.lists, across) { DeskCard(it.name, it.byline, it.cover, width, playing = isOn(it.uri)) { app.open(pageOf(it.uri)) } }
                if (r.value.artists.isNotEmpty()) item { DeskTitle(resources.getString(R.string.artists)) }
                deskGrid(r.value.artists, across) { DeskCard(it.name, resources.getString(R.string.artist), it.avatar, width, round = true) { app.open(Page.Artist(it.uri)) } }
            }
            else -> item { Loaded(key, r) {} }
        }
    }
}
