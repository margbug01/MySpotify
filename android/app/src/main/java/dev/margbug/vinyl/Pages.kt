package dev.margbug.vinyl

import androidx.compose.animation.animateColorAsState
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.BlurredEdgeTreatment
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.semantics.heading
import androidx.compose.material.icons.rounded.Share
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Pause
import android.content.Context
import android.content.Intent
import coil3.request.ImageRequest
import java.time.LocalTime
import dev.margbug.vinyl.Settings.resources
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.widthIn
import androidx.compose.ui.draw.shadow
import androidx.compose.animation.core.tween
import android.text.Html
import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.History
import androidx.compose.material.icons.rounded.Insights
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.Person
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Podcasts
import androidx.compose.material.icons.rounded.Radio
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.rounded.Shuffle
import androidx.compose.material.icons.rounded.Verified
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil3.compose.AsyncImage
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.launch

const val LIKED = "spotify:collection:tracks"

// AccountButton opens Settings: the listener's picture, or a circular settings icon.
@Composable
fun AccountButton() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    Box {
        IconButton(onClick = { app.settings = true }, modifier = Modifier.semantics { contentDescription = resources.getString(R.string.settings) }) {
            val p = Vinyl.profile
            if (p != null) {
                Avatar(p, 34.dp)
            } else {
                Box(
                    Modifier
                        .size(34.dp)
                        .clip(CircleShape)
                        .background(vc.surface)
                        .border(0.5.dp, vc.hairline, CircleShape),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(Icons.Rounded.Settings, null, tint = vc.accent, modifier = Modifier.size(19.dp))
                }
            }
        }
        UpdateDot()
    }
}

val homeFacets = listOf("" to R.string.all, "music-chip" to R.string.music, "podcasts-chip" to R.string.podcasts)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomePage() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    var facet by rememberSaveable { mutableStateOf("") }
    val key = "home:${Vinyl.profile?.userId}:$facet"
    val listState = rememberLazyListState()
    val collapse = rememberCollapseFraction(listState)

    // By the clock here, read again as the app comes back: what Spotify said
    // may be hours old.
    val title = resources.getString(remember(appVisible) { greeting(LocalTime.now().hour) })

    if (Vinyl.restoring) {
        Box(Modifier.fillMaxSize().background(vc.background)) {
            Column {
                LargeTitleRow(title, 0f)
                Loaded(key, Remote.Loading) {}
            }
        }
        return
    }
    val home = remote(key) { json.decodeFromString<Home>(io { Mobile.homeFacet(facet) }) }
    val open = { item: HomeItem ->
        when {
            item.list != null -> app.open(pageOf(item.list.uri))
            item.artist != null -> app.open(Page.Artist(item.artist.uri))
            item.episode != null -> app.play(listOf(item.episode), 0)
        }
    }

    var refreshing by remember { mutableStateOf(false) }
    if (home !is Remote.Loading && refreshing) refreshing = false

    val mfyKey = "category:$MADE_FOR_YOU_URI:${Vinyl.profile?.userId}"
    val mfyRemote = if (facet.isEmpty() && Vinyl.profile != null) {
        remote(mfyKey) { json.decodeFromString<CategoryPage>(io { Mobile.category(MADE_FOR_YOU_URI) }) }
    } else null
    val mfyPage = (mfyRemote as? Remote.Ok)?.value

    Box(Modifier.fillMaxSize().background(vc.background)) {
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = {
                refreshing = true
                Pages.drop(key)
                if (facet.isEmpty()) {
                    Pages.drop("category:$MADE_FOR_YOU_URI:${Vinyl.profile?.userId}")
                }
            },
            modifier = Modifier.fillMaxSize(),
        ) {
            when (home) {
                is Remote.Ok -> {
                    val h = home.value
                    // Spotify sends the shortcuts in fours and eights: never three across.
                    val across = if (LocalContentWidth.current >= 900) 4 else 2
                    LazyColumn(
                        state = listState,
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp),
                    ) {
                        item(key = "large-title") { LargeTitleRow(title, collapse) }

                        // Facet filter pills: 全部 / 音乐 / 播客
                        item(key = "facets") {
                            FlowRow(
                                Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 4.dp),
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                homeFacets.forEach { (id, labelId) ->
                                    val label = resources.getString(labelId)
                                    val selected = facet == id
                                    Box(
                                        Modifier
                                            .glass(CircleShape, if (selected) vc.accent else null)
                                            .clickable { facet = if (selected && id.isNotEmpty()) "" else id }
                                            .padding(horizontal = 15.dp, vertical = 7.dp),
                                    ) {
                                        Text(
                                            label,
                                            fontSize = 13.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = if (selected) vc.onAccent else vc.textPrimary,
                                        )
                                    }
                                }
                            }
                            Spacer(Modifier.height(6.dp))
                        }

                        // Spotify Daily Mix hero card at the top of Home (falls back to Made For You's
                        // first personalized mix such as daylist if Spotify hasn't generated a Daily Mix yet).
                        val heroUri = h.daily.ifEmpty {
                            mfyPage?.let { madeForYouLists(it).firstOrNull()?.uri }.orEmpty()
                        }
                        val heroFallbackTitle = if (h.daily.isEmpty()) {
                            mfyPage?.let { madeForYouLists(it).firstOrNull()?.name }?.ifEmpty { null }
                        } else null
                        if (facet.isEmpty() && heroUri.isNotEmpty()) {
                            item(key = "daily-card") { DailyMixCard(heroUri, fallbackTitle = heroFallbackTitle, modifier = Modifier.widthIn(max = 720.dp)) }
                        }

                        if (facet.isEmpty()) {
                            homeShortcuts(h, if (across == 4) 8 else 6, except = heroUri).chunked(across).forEachIndexed { i, pair ->
                                item(key = "shortcut:$i") {
                                    Row(
                                        Modifier.padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 4.dp),
                                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                                    ) {
                                        pair.forEach { s -> ShortcutTile(s, Modifier.weight(1f)) { open(s) } }
                                        repeat(across - pair.size) { Spacer(Modifier.weight(1f)) }
                                    }
                                }
                            }
                        }

                        // Made For You personalized mixes shelf (Daily Mix 1–6, Discover Weekly, Release Radar...)
                        if (facet.isEmpty() && Vinyl.profile != null) {
                            item(key = "made-for-you") { MadeForYouShelf(excludeDailyUri = heroUri) }
                        }

                        h.sections.forEachIndexed { i, s ->
                            if (s.items.isEmpty()) return@forEachIndexed
                            item(key = "section:$i") {
                                SectionTitle(
                                    text = s.title,
                                    showChevron = s.uri.isNotEmpty(),
                                    onClick = if (s.uri.isNotEmpty()) ({ app.open(Page.Section(s.uri, facet)) }) else null,
                                )
                            }
                            item(key = "row:$i") {
                                LazyRow(
                                    contentPadding = PaddingValues(horizontal = VinylDimens.ScreenHorizontal),
                                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                                ) {
                                    items(s.items) { item ->
                                        when {
                                            item.list != null -> Card(item.list.name, item.list.byline, item.list.cover) { open(item) }
                                            item.artist != null -> Card(item.artist.name, resources.getString(R.string.artist), item.artist.avatar, round = true) { open(item) }
                                            item.episode != null -> Card(item.episode.name, item.episode.album.name, item.episode.album.picUrl) { open(item) }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
                else -> Column(Modifier.fillMaxSize()) {
                    LargeTitleRow(title, 0f)
                    Loaded(key, home) {}
                }
            }
        }
        StatusBarFill(Modifier.align(Alignment.TopCenter))
    }
}

// greeting is what to say at an hour of the day.
fun greeting(hour: Int) = when (hour) {
    in 5..11 -> R.string.good_morning
    in 12..17 -> R.string.good_afternoon
    else -> R.string.good_evening
}

// homeShortcuts are the home feed's first most, without the list the card over
// them already shows.
fun homeShortcuts(h: Home, most: Int, except: String = "") =
    h.shortcuts.filter { except.isEmpty() || it.list?.uri != except }.take(most)

@Composable
private fun ShortcutTile(item: HomeItem, modifier: Modifier, onClick: () -> Unit) {
    val vc = LocalVinylColors.current
    val (name, image) = item.list?.let { it.name to it.cover }
        ?: item.artist?.let { it.name to it.avatar }
        ?: item.episode?.let { it.name to it.album.picUrl }
        ?: ("" to "")
    val shape = RoundedCornerShape(10.dp)
    Row(
        modifier
            .press(depth = 0.96f, onClick = onClick)
            .clip(shape)
            .background(vc.surface)
            .border(0.5.dp, vc.hairline, shape),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Cover(image, 54.dp, RoundedCornerShape(topStart = 10.dp, bottomStart = 10.dp))
        Text(
            name,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            fontSize = 13.sp,
            lineHeight = 17.sp,
            fontWeight = FontWeight.SemiBold,
            color = vc.textPrimary,
            modifier = Modifier.padding(horizontal = 10.dp),
        )
    }
}

@Composable
fun SearchPage() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val focus = LocalFocusManager.current
    val listState = rememberLazyListState()
    val collapse = rememberCollapseFraction(listState)
    val queryState = app.search
    val desk = LocalShell.current != Shell.Phone
    val typed = queryState.text.toString().trim()
    LaunchedEffect(typed, queryState.composition) {
        if (queryState.composition == null && typed != app.query) {
            if (typed.isNotEmpty()) kotlinx.coroutines.delay(300)
            app.query = typed
        }
    }
    val asked = app.query.takeIf { it == typed }.orEmpty()
    val showRecent = !desk && app.history.focused && queryState.text.isBlank() && app.history.terms.isNotEmpty()
    fun openedResult() {
        if (asked == queryState.text.toString().trim()) app.history.update(note = asked)
    }
    LaunchedEffect(asked, showRecent) {
        if (showRecent || asked.isNotEmpty()) listState.scrollToItem(0)
    }

    Box(Modifier.fillMaxSize().background(vc.background)) {
        val key = "search:$asked"
        val link = isLinkText(asked)
        val found = if (asked.isNotEmpty() && !link) {
            remote(key) { json.decodeFromString<Found>(io { Mobile.search(asked) }) }
        } else null

        LazyColumn(
            state = listState,
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp),
        ) {
            if (!desk) item(key = "large-title") { LargeTitleRow(resources.getString(R.string.search), collapse) }
            if (!desk) item(key = "search-field") {
                SearchPillField(
                    state = queryState,
                    onSearch = {
                        app.submitSearch()
                        focus.clearFocus()
                    },
                    onClear = {
                        queryState.clearText()
                        app.query = ""
                    },
                )
            }

            if (showRecent) {
                recentSearches(app, sidebar = false)
            } else if (link) {
                item(key = "open-link") { SpotifyLinkResult(asked) }
            } else if (asked.isEmpty() || found == null) {
                item(key = "browse-categories") { BrowseCategoriesSection() }
            } else {
                when (found) {
                    Remote.Loading -> item(key = "loading") { Loaded(key, found) {} }
                    is Remote.Failed -> item(key = "failed") { Loaded(key, found) {} }
                    is Remote.Ok -> {
                        val f = found.value
                        if (f.tracks.isNotEmpty()) {
                            item(key = "songs-block") {
                                var all by rememberSaveable(asked) { mutableStateOf(false) }
                                val songs = if (all) f.tracks else f.tracks.take(6)
                                Column {
                                    SectionTitle(resources.getString(R.string.songs))
                                    songs.forEachIndexed { i, t ->
                                        TrackRow(t, showDivider = i < songs.lastIndex) { openedResult(); app.play(f.tracks, i) }
                                    }
                                    if (f.tracks.size > songs.size || (all && f.tracks.size > 6)) {
                                        TextButton(
                                            onClick = { all = !all },
                                            modifier = Modifier.padding(horizontal = 12.dp),
                                        ) {
                                            Text(if (all) resources.getString(R.string.collapse) else resources.getQuantityString(R.plurals.show_songs, f.tracks.size, f.tracks.size), color = vc.accent, fontWeight = FontWeight.SemiBold)
                                        }
                                    }
                                }
                            }
                        }
                        artistCards(resources.getString(R.string.artists), f.artists) { openedResult(); app.open(Page.Artist(it.uri)) }
                        cards(resources.getString(R.string.albums), f.albums) { openedResult(); app.open(pageOf(it.uri)) }
                        cards(resources.getString(R.string.playlists), f.playlists) { openedResult(); app.open(pageOf(it.uri)) }
                        cards(resources.getString(R.string.podcasts), f.podcasts) { openedResult(); app.open(pageOf(it.uri)) }
                        if (f.tracks.isEmpty() && f.artists.isEmpty() && f.albums.isEmpty() && f.playlists.isEmpty() && f.podcasts.isEmpty()) {
                            item(key = "empty") {
                                Text(resources.getString(R.string.no_results, asked), color = vc.textSecondary, modifier = Modifier.padding(24.dp))
                            }
                        }
                    }
                }
            }
        }
        StatusBarFill(Modifier.align(Alignment.TopCenter))
    }
}

@Composable
private fun SearchPillField(
    state: TextFieldState,
    onSearch: () -> Unit,
    onClear: () -> Unit,
) {
    val vc = LocalVinylColors.current
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 6.dp)
            .heightIn(min = 46.dp)
            .glass(CircleShape)
            .padding(horizontal = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(Icons.Rounded.Search, null, tint = vc.textSecondary, modifier = Modifier.size(20.dp))
        Spacer(Modifier.width(8.dp))
        Box(Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
            if (state.text.isEmpty()) {
                Text(resources.getString(R.string.search_placeholder), color = vc.textSecondary, fontSize = 15.sp, lineHeight = 19.sp, modifier = Modifier.padding(vertical = 6.dp))
            }
            BasicTextField(
                state = state,
                lineLimits = TextFieldLineLimits.SingleLine,
                textStyle = TextStyle(color = vc.textPrimary, fontSize = 15.sp),
                cursorBrush = SolidColor(vc.accent),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                onKeyboardAction = { onSearch() },
                modifier = Modifier.fillMaxWidth().searchFocus().semantics { contentDescription = resources.getString(R.string.search) },
            )
        }
        if (state.text.isNotEmpty()) {
            IconButton(onClick = onClear, modifier = Modifier.size(30.dp)) {
                Icon(Icons.Rounded.Close, resources.getString(R.string.clear), tint = vc.textSecondary, modifier = Modifier.size(18.dp))
            }
        }
    }
}

// SignInPrompt stands where the listener's own things would.
@Composable
fun SignInPrompt(what: String) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    Column(Modifier.fillMaxWidth().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        Text(what, color = vc.textSecondary, fontSize = 15.sp)
        Spacer(Modifier.height(16.dp))
        CapsuleActionButton(
            label = resources.getString(R.string.sign_in),
            icon = null,
            container = vc.accent,
            content = vc.onAccent,
            onClick = { app.signingIn = true },
            modifier = Modifier.width(160.dp),
        )
    }
}

// LibraryPage shows Apple-Music-style category entries (歌单 / 艺人 / 专辑 / 歌曲 / 播客)
// followed by a 2-column recently added LP-sleeve grid.
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LibraryPage() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val listState = rememberLazyListState()
    val collapse = rememberCollapseFraction(listState)

    Box(Modifier.fillMaxSize().background(vc.background)) {
        if (Vinyl.restoring) {
            Column {
                LargeTitleRow(resources.getString(R.string.library), 0f)
                Loaded("", Remote.Loading) {}
            }
            return
        }
        if (Vinyl.profile == null) {
            Column {
                LargeTitleRow(resources.getString(R.string.library), 0f)
                LibraryEntryRow(Icons.Rounded.Insights, resources.getString(R.string.listening), "") { app.open(Page.Listening) }
                SignInPrompt(resources.getString(R.string.login_library))
            }
            return
        }

        val key = Vinyl.libraryKey()
        val lib = remote(key) { Vinyl.library() }
        var refreshing by remember { mutableStateOf(false) }
        if (lib !is Remote.Loading && refreshing) refreshing = false
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = { refreshing = true; Pages.drop(key) },
            modifier = Modifier.fillMaxSize(),
        ) {
            Loaded(key, lib) { l ->
                val across = columns()
                val allLists = shelved(l)
                val playlistCount = allLists.count { it.kind == "playlist" } + 1
                val artistCount = l.artists.distinctBy { it.uri }.size
                val albumCount = allLists.count { it.kind == "album" }
                val podcastCount = allLists.count { it.kind == "show" }

                LazyColumn(
                    state = listState,
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp),
                ) {
                    item(key = "large-title") { LargeTitleRow(resources.getString(R.string.library), collapse) }

                    // Apple-Music-style category navigation rows
                    item(key = "categories") {
                        Column(Modifier.fillMaxWidth()) {
                            NewPlaylistButton()
                            LibraryEntryRow(Icons.Rounded.History, resources.getString(R.string.recent), "") { app.open(Page.Recent) }
                            LibraryEntryRow(Icons.Rounded.Insights, resources.getString(R.string.listening), "") { app.open(Page.Listening) }
                            LibraryEntryRow(Icons.AutoMirrored.Rounded.QueueMusic, resources.getString(R.string.playlists), formatCount(playlistCount)) {
                                app.open(Page.LibraryCategory(LibraryKind.Playlists))
                            }
                            LibraryEntryRow(Icons.Rounded.Person, resources.getString(R.string.artists), formatCount(artistCount)) {
                                app.open(Page.LibraryCategory(LibraryKind.Artists))
                            }
                            LibraryEntryRow(Icons.Rounded.Album, resources.getString(R.string.albums), formatCount(albumCount)) {
                                app.open(Page.LibraryCategory(LibraryKind.Albums))
                            }
                            LibraryEntryRow(Icons.Rounded.MusicNote, resources.getString(R.string.songs), if (Vinyl.liked.isNotEmpty()) formatCount(Vinyl.liked.size) else "") {
                                app.open(Page.Tracks(LIKED))
                            }
                            LibraryEntryRow(Icons.Rounded.Podcasts, resources.getString(R.string.podcasts), formatCount(podcastCount), showDivider = false) {
                                app.open(Page.LibraryCategory(LibraryKind.Podcasts))
                            }
                        }
                    }

                    // recently added 2-column cover grid
                    item(key = "recent-title") { SectionTitle(resources.getString(R.string.recently_added)) }

                    val gridItems = listOf(Playlist(uri = LIKED, name = resources.getString(R.string.liked_songs), note = resources.getQuantityString(R.plurals.song_count, Vinyl.liked.size, Vinyl.liked.size))) + allLists
                    val rows = gridItems.chunked(across)
                    itemsIndexed(rows, key = { idx, _ -> "recent-row:$idx" }) { _, pair ->
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 8.dp),
                            horizontalArrangement = Arrangement.spacedBy(14.dp),
                        ) {
                            pair.forEach { p ->
                                RecentGridCell(p, Modifier.weight(1f)) {
                                    app.open(if (p.uri == LIKED) Page.Tracks(LIKED) else pageOf(p.uri))
                                }
                            }
                            repeat(across - pair.size) { Spacer(Modifier.weight(1f)) }
                        }
                    }
                }
            }
        }
        StatusBarFill(Modifier.align(Alignment.TopCenter))
    }
}

@Composable
private fun LibraryEntryRow(
    icon: ImageVector,
    label: String,
    count: String,
    showDivider: Boolean = true,
    onClick: () -> Unit,
) {
    val vc = LocalVinylColors.current
    Column(Modifier.fillMaxWidth()) {
        Row(
            Modifier
                .fillMaxWidth()
                .clickable(onClick = onClick)
                .padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(icon, null, tint = vc.accent, modifier = Modifier.size(24.dp))
            Spacer(Modifier.width(16.dp))
            Text(label, fontSize = 18.sp, fontWeight = FontWeight.Normal, color = vc.textPrimary, modifier = Modifier.weight(1f))
            if (count.isNotEmpty() && count != "0") {
                Text(count, fontSize = 14.sp, color = vc.textSecondary, modifier = Modifier.padding(end = 4.dp))
            }
            Icon(Icons.Rounded.ChevronRight, null, tint = vc.textTertiary, modifier = Modifier.size(20.dp))
        }
        if (showDivider) {
            HorizontalDivider(
                modifier = Modifier.padding(start = VinylDimens.ScreenHorizontal + 40.dp, end = VinylDimens.ScreenHorizontal),
                thickness = 0.5.dp,
                color = vc.divider,
            )
        }
    }
}

@Composable
private fun RecentGridCell(p: Playlist, modifier: Modifier, onClick: () -> Unit) {
    val vc = LocalVinylColors.current
    val shape = RoundedCornerShape(VinylDimens.SleeveRadius)
    Column(modifier.press(onClick = onClick)) {
        if (p.uri == LIKED) {
            Box(
                Modifier
                    .fillMaxWidth()
                    .aspectRatio(1f)
                    .clip(shape)
                    .background(vc.accent)
                    .border(0.5.dp, vc.hairline, shape),
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Rounded.Favorite, null, tint = vc.onAccent, modifier = Modifier.size(56.dp))
            }
        } else {
            CoverFill(
                url = p.cover,
                shape = shape,
                elevation = if (vc.dark) 8.dp else 10.dp,
                shadowColor = if (vc.dark) Color.Black else Color(0x4022180E),
                modifier = Modifier.fillMaxWidth().aspectRatio(1f),
            )
        }
        Spacer(Modifier.height(7.dp))
        Text(p.name, fontSize = 14.sp, fontWeight = FontWeight.Medium, color = vc.textPrimary, maxLines = if (p.uri == LIKED) 3 else 1, overflow = TextOverflow.Ellipsis)
        val kind = when {
            p.uri == LIKED -> p.note
            p.byline.isNotEmpty() -> p.byline
            p.kind == "album" -> resources.getString(R.string.album)
            p.kind == "show" -> resources.getString(R.string.podcast)
            else -> resources.getString(R.string.playlist)
        }
        Text(kind, fontSize = 12.sp, color = vc.textSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

// LibraryCategoryPage opens when tapping 歌单 / 艺人 / 专辑 / 播客 from LibraryPage.
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LibraryCategoryPage(kind: LibraryKind) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val listState = rememberLazyListState()
    val collapse = rememberCollapseFraction(listState)
    val key = Vinyl.libraryKey()
    val lib = remote(key) { Vinyl.library() }
    var refreshing by remember { mutableStateOf(false) }
    if (lib !is Remote.Loading && refreshing) refreshing = false

    val backdrop = rememberBackdrop()
    Box(Modifier.fillMaxSize().background(vc.background)) {
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = { refreshing = true; Pages.drop(key) },
            modifier = Modifier.fillMaxSize().recordedIn(backdrop).background(vc.background),
        ) {
            Loaded(key, lib) { l ->
                val lists = shelved(l).filter {
                    when (kind) {
                        LibraryKind.Playlists -> it.kind == "playlist"
                        LibraryKind.Albums -> it.kind == "album"
                        LibraryKind.Podcasts -> it.kind == "show"
                        LibraryKind.Artists -> false
                    }
                }
                val artists = if (kind == LibraryKind.Artists) l.artists.distinctBy { it.uri } else emptyList()

                LazyColumn(
                    state = listState,
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp),
                ) {
                    item(key = "cat-header") {
                        Column(Modifier.fillMaxWidth().statusBarsPadding().padding(top = 56.dp, start = VinylDimens.ScreenHorizontal, end = VinylDimens.ScreenHorizontal, bottom = 10.dp)) {
                            Text(resources.getString(kind.label), style = MaterialTheme.typography.displaySmall, color = vc.textPrimary)
                        }
                    }
                    if (kind == LibraryKind.Playlists) {
                        item(key = "create") { NewPlaylistButton() }
                        item(key = LIKED) {
                            ListRow(resources.getString(R.string.liked_songs), resources.getQuantityString(R.plurals.playlist_count, Vinyl.liked.size, Vinyl.liked.size), "", liked = true) { app.open(Page.Tracks(LIKED)) }
                        }
                    }
                    items(lists, key = { it.uri }) { p ->
                        val tag = when (p.kind) { "album" -> resources.getString(R.string.album); "show" -> resources.getString(R.string.podcast); else -> resources.getString(R.string.playlist) }
                        ListRow(p.name, listOf(tag, p.byline).filter { it.isNotEmpty() }.joinToString(" · "), p.cover) {
                            app.open(pageOf(p.uri))
                        }
                    }
                    items(artists, key = { it.uri }) { a ->
                        ListRow(a.name, resources.getString(R.string.artist), a.avatar, round = true) { app.open(Page.Artist(a.uri)) }
                    }
                    if (kind != LibraryKind.Playlists && lists.isEmpty() && artists.isEmpty()) {
                        item(key = "empty") {
                            Column(
                                Modifier.fillMaxWidth().padding(vertical = 72.dp, horizontal = 32.dp),
                                horizontalAlignment = Alignment.CenterHorizontally,
                            ) {
                                Icon(Icons.Rounded.MusicNote, null, tint = vc.textTertiary, modifier = Modifier.size(48.dp))
                                Spacer(Modifier.height(10.dp))
                                Text(resources.getString(kind.empty), color = vc.textSecondary, fontSize = 15.sp)
                            }
                        }
                    }
                }
            }
        }
        FloatingPageTopBar(
            title = resources.getString(kind.label),
            collapseFraction = collapse,
            onBack = { app.back() },
            modifier = Modifier.align(Alignment.TopCenter),
            backdrop = backdrop,
        )
    }
}

// shelved is what the library lists, once each: the liked songs, which
// Spotify lists among what the listener made, stand first on their own,
// and a list both made and saved shows once, keys in a list being unique.
fun shelved(l: Library) = (l.made + l.saved).distinctBy { it.uri }.filter { it.uri != LIKED }

@Composable
fun ListRow(title: String, subtitle: String, image: String, round: Boolean = false, liked: Boolean = false, onClick: () -> Unit) {
    val vc = LocalVinylColors.current
    Column(Modifier.fillMaxWidth()) {
        Row(
            Modifier
                .fillMaxWidth()
                .clickable(onClick = onClick)
                .padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 9.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (liked) {
                Box(
                    Modifier
                        .size(54.dp)
                        .clip(RoundedCornerShape(VinylDimens.SleeveRadius))
                        .background(vc.accent),
                    contentAlignment = Alignment.Center,
                ) { Icon(Icons.Rounded.Favorite, null, tint = vc.onAccent, modifier = Modifier.size(24.dp)) }
            } else {
                Cover(image, 54.dp, if (round) CircleShape else RoundedCornerShape(VinylDimens.SleeveRadius))
            }
            Column(Modifier.weight(1f).padding(start = 13.dp)) {
                Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis, fontSize = 16.sp, fontWeight = FontWeight.Medium, color = vc.textPrimary)
                if (subtitle.isNotEmpty()) {
                    Text(subtitle, maxLines = 1, overflow = TextOverflow.Ellipsis, fontSize = 13.sp, color = vc.textSecondary)
                }
            }
            Icon(Icons.Rounded.ChevronRight, null, tint = vc.textTertiary, modifier = Modifier.size(20.dp))
        }
        HorizontalDivider(
            modifier = Modifier.padding(start = VinylDimens.ScreenHorizontal + 67.dp, end = VinylDimens.ScreenHorizontal),
            thickness = 0.5.dp,
            color = vc.divider,
        )
    }
}

fun plain(html: String) = Html.fromHtml(html, Html.FROM_HTML_MODE_COMPACT).toString().trim()

// TracksPage is a playlist, an album, a podcast or the liked songs, on the
// colours of its own cover from top to bottom, whatever the app's mode.
@Composable
fun TracksPage(uri: String) {
    val accent = ThemePrefs.accent
    val app = LocalApp.current
    val key = "tracks:$uri"
    val r = remote(key) { io { json.decodeFromString<Playlist>(Mobile.detail(uri)) } }
    val cover = (r as? Remote.Ok)?.value?.cover.orEmpty()
    val art = if (uri == LIKED) likedColors(LocalShell.current == Shell.Phone, accent.dark) else rememberArtworkColors(cover)
    LaunchedEffect(uri, art.isLight) { app.pale[Page.Tracks(uri)] = art.isLight }
    val colors = remember(accent, art.isLight) { coverColors(art.isLight, accent) }
    CompositionLocalProvider(LocalVinylColors provides colors) { CoverTracksPage(uri, key, r, art) }
}

@Composable
private fun CoverTracksPage(uri: String, key: String, r: Remote<Playlist>, art: ArtworkColors) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val context = LocalContext.current
    val p = (r as? Remote.Ok)?.value
    val listState = rememberLazyListState()
    val side = headCover()
    // The cover shrinks away under the bar first; the page's colour comes in
    // there after it, and the name once the one below the cover has gone.
    val veil = rememberCollapseFraction(listState, thresholdDp = side - 38.dp, from = side - 78.dp)
    val named = rememberCollapseFraction(listState, thresholdDp = side + 58.dp, from = side + 32.dp)
    val headerGone = rememberHeaderGone(listState, below = HeaderFoot)
    val mine = p?.kind == "playlist" && p.owner.isNotEmpty() && p.owner == Vinyl.profile?.userId
    val beside = isTwoPane()
    val headerWidth = 340.dp
    val filter = rememberTrackFilter(uri)
    // Only what the listener put together is searched and sorted: an album, a
    // daily mix or another's playlist is there to be played.
    val tools = uri == LIKED || mine
    val view = filter.view(p?.tracks.orEmpty(), p?.takeIf { it.kind == "album" }?.name)
    val queue = view.tracks
    val songState = if (beside) rememberLazyListState() else listState
    if (beside) {
        val controls = Triple(filter.text, filter.order, filter.descending)
        var previous by remember { mutableStateOf(controls) }
        LaunchedEffect(controls) {
            if (previous != controls) songState.scrollToItem(0)
            previous = controls
        }
    }
    val movable = mine && filter.original && !app.moves.busy && remember(view) {
        queue.all { !it.uid.isNullOrBlank() }
    }
    val drag = rememberSongDrag(songState, if (beside) 0 else 1, if (movable) queue.size else 0)
    val dragModifier = Modifier.songDrag(drag) { from, to -> app.moves.move(uri, from, to) }
    val phone = LocalShell.current == Shell.Phone
    val backdrop = rememberBackdrop()

    val top by animateColorAsState(art.top, tween(400), label = "top")
    val mid by animateColorAsState(art.mid, tween(400), label = "mid")
    val bottom by animateColorAsState(art.bottom, tween(400), label = "bottom")

    // On a tablet the page is a sheet between the bars, which keep their own colours.
    Box(Modifier.fillMaxSize().then(if (phone) Modifier else Modifier.clip(RoundedCornerShape(topStart = 14.dp, topEnd = 14.dp)))) {
        Box(
            Modifier
                .fillMaxSize()
                .recordedIn(backdrop)
                .drawBehind { drawRect(Brush.verticalGradient(0f to top, 0.45f to mid, 1f to bottom)) },
        ) {
            Loaded(key, r) { list ->
                val album = list.takeIf { it.kind == "album" }
                val parts = view.parts
                val songs: LazyListScope.() -> Unit = {
                    if (queue.isEmpty()) {
                        item(key = "empty") {
                            Text(if (filter.text.isEmpty()) resources.getString(R.string.empty) else resources.getString(R.string.no_results, filter.text), color = vc.textSecondary, modifier = Modifier.padding(24.dp))
                        }
                    }
                    parts.forEach { disc ->
                        if (disc.number > 0) {
                            item(key = "disc:${disc.first}") {
                                Text(
                                    resources.getString(R.string.disc_number, disc.number),
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = vc.textSecondary,
                                    modifier = Modifier.padding(start = VinylDimens.ScreenHorizontal, top = if (disc.first == 0) 2.dp else 20.dp, bottom = 6.dp).semantics { heading() },
                                )
                            }
                        }
                        itemsIndexed(disc.tracks, key = { i, t -> "${disc.first + i}:${t.id}" }) { i, t ->
                            val index = disc.first + i
                            MovableSong(drag, index) {
                                TrackRow(
                                    t = t,
                                    number = view.numbers?.get(index) ?: (i + 1),
                                    showCover = album == null,
                                    showDivider = i < disc.tracks.lastIndex,
                                    playlist = if (mine) uri else null,
                                    album = album,
                                ) { app.play(queue, index, shuffle = if (filter.original) null else false, from = uri) }
                            }
                        }
                    }
                }
                val room = LocalDockHeight.current + 24.dp
                if (beside) {
                    Row(Modifier.fillMaxSize()) {
                        Column(Modifier.width(headerWidth).fillMaxHeight().verticalScroll(rememberScrollState()).padding(bottom = room)) {
                            ListHeader(list, uri, mine, queue, filter.takeIf { tools }) { 0f }
                        }
                        // Its own place: the header is not in this list, so the
                        // other layout's scroll position means nothing here.
                        LazyColumn(
                            state = songState,
                            modifier = Modifier.weight(1f).statusBarsPadding().then(dragModifier),
                            contentPadding = PaddingValues(top = 12.dp, bottom = room),
                            content = songs,
                        )
                    }
                } else {
                    LazyColumn(
                        state = songState,
                        modifier = Modifier.fillMaxSize().then(dragModifier),
                        contentPadding = PaddingValues(bottom = room),
                    ) {
                        item(key = "header") {
                            ListHeader(list, uri, mine, queue, filter.takeIf { tools }) { if (listState.firstVisibleItemIndex > 0) Float.MAX_VALUE else listState.firstVisibleItemScrollOffset.toFloat() }
                        }
                        songs()
                    }
                }
            }
        }

        UndoRemoval(uri, app.moves)
        FloatingPageTopBar(
            title = if (uri == LIKED) resources.getString(R.string.liked_songs) else p?.name.orEmpty(),
            // Side by side, the name is there to read all along.
            collapseFraction = if (beside) 0f else veil,
            titleFraction = if (beside) 0f else named,
            onBack = { app.back() },
            modifier = if (beside) Modifier.align(Alignment.TopStart).width(headerWidth) else Modifier.align(Alignment.TopCenter),
            backdrop = backdrop,
            veil = top,
            actions = {
                val list = p ?: return@FloatingPageTopBar
                BarPlay(!beside && headerGone && queue.any { !it.unplayable }, Vinyl.isPlaying(uri, queue), vc.pill, vc.onPill) {
                    app.playOrPause(uri, queue)
                }
                MoreButton(buildList {
                    if (mine) {
                        add(MoreAction(Icons.Rounded.Edit, resources.getString(R.string.rename_playlist)) { app.edit = PlaylistEdit.Rename(list) })
                        add(MoreAction(Icons.Rounded.DeleteOutline, resources.getString(R.string.delete_playlist)) { app.edit = PlaylistEdit.Delete(list) })
                    }
                    if (uri != LIKED) add(shareAction(context, uri))
                })
            },
        )
    }
}

// The liked songs have no cover to take colours from: the heart's own ground.
@Composable
private fun likedColors(phone: Boolean, accent: Color) = remember(phone, accent) {
    val c = if (phone) accent else Color(0xFF450AF5)
    buildArtworkColors(c, c)
}

internal fun shareAction(context: Context, uri: String) = MoreAction(Icons.Rounded.Share, resources.getString(R.string.share)) {
    val send = Intent(Intent.ACTION_SEND).setType("text/plain")
        .putExtra(Intent.EXTRA_TEXT, "https://open.spotify.com/${uriKind(uri)}/${uri.substringAfterLast(':')}")
    context.startActivity(Intent.createChooser(send, null))
}

private val HeaderFoot = 14.dp

// headCover is how wide the cover at a page's head is: two thirds of a phone,
// or held sideways no more than half its height.
@Composable
internal fun headCover(): Dp {
    if (LocalShell.current != Shell.Phone) return 204.dp
    val screen = LocalConfiguration.current
    return minOf(264f, maxOf(232f, screen.screenWidthDp * 0.66f), screen.screenHeightDp * 0.52f).dp
}

// ListHeader is the cover, what it is, and the buttons. scrolled is how far it
// has gone up, in pixels.
@Composable
private fun ListHeader(list: Playlist, uri: String, mine: Boolean, queue: List<Track>, filter: TrackFilter?, scrolled: () -> Float) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val playable = queue.any { !it.unplayable }
    val shape = RoundedCornerShape(10.dp)
    val side = headCover()

    Column(
        Modifier
            .fillMaxWidth()
            .statusBarsPadding()
            .padding(top = 58.dp, start = VinylDimens.ScreenHorizontal, end = VinylDimens.ScreenHorizontal, bottom = HeaderFoot),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        // Pushed up, the cover shrinks towards its foot and fades, rather than
        // being cut off by the bar.
        Box(
            Modifier.graphicsLayer {
                val s = (1f - scrolled() / size.height).coerceIn(0.3f, 1f)
                scaleX = s
                scaleY = s
                translationY = size.height / 2 * (1f - s)
                alpha = ((s - 0.38f) / 0.35f).coerceIn(0f, 1f)
            },
        ) {
            if (uri == LIKED && LocalShell.current != Shell.Phone) {
                LikedArt(Modifier.size(side), 76.dp)
            } else if (uri == LIKED) {
                Box(
                    Modifier.size(side).shadow(24.dp, shape).background(vc.accent),
                    contentAlignment = Alignment.Center,
                ) { Icon(Icons.Rounded.Favorite, null, tint = vc.onAccent, modifier = Modifier.size(76.dp)) }
            } else {
                Cover(url = list.cover, size = side, shape = shape, elevation = 24.dp)
            }
        }
        Spacer(Modifier.height(16.dp))
        Text(
            if (uri == LIKED) resources.getString(R.string.liked_songs) else list.name,
            fontSize = 22.sp,
            lineHeight = 27.sp,
            fontWeight = FontWeight.Bold,
            letterSpacing = (-0.3).sp,
            color = vc.textPrimary,
            textAlign = TextAlign.Center,
            maxLines = 3,
            overflow = TextOverflow.Ellipsis,
        )
        if (list.byline.isNotEmpty()) {
            Spacer(Modifier.height(3.dp))
            val primaryArtist = list.artists.firstOrNull { it.id.isNotEmpty() }
            Text(
                list.byline,
                fontSize = 17.sp,
                lineHeight = 22.sp,
                fontWeight = FontWeight.SemiBold,
                color = vc.textPrimary.copy(alpha = 0.92f),
                textAlign = TextAlign.Center,
                modifier = if (primaryArtist != null) {
                    Modifier.clickable { app.open(Page.Artist(artistUri(primaryArtist.id))) }
                } else if (list.kind == "playlist" && list.owner.isNotBlank() && list.owner != "spotify" && list.creator.nickname.isNotBlank()) {
                    Modifier.clickable { app.open(Page.User(list.owner)) }
                } else Modifier,
            )
        }
        val kindLabel = when {
            uri == LIKED -> resources.getString(R.string.collection)
            list.kind == "album" -> resources.getString(R.string.album)
            list.kind == "show" -> resources.getString(R.string.podcast)
            else -> resources.getString(R.string.playlist)
        }
        val meta = listOf(
            if (list.year > 0) list.year.toString() else "",
            kindLabel,
            if (list.tracks.isNotEmpty()) resources.getQuantityString(if (list.kind == "show") R.plurals.episode_total else R.plurals.song_total, list.tracks.size, list.tracks.size) else "",
        ).filter { it.isNotEmpty() }.joinToString(" · ")
        Spacer(Modifier.height(3.dp))
        Text(meta, fontSize = 13.sp, lineHeight = 18.sp, fontWeight = FontWeight.Medium, color = vc.textSecondary)

        val description = remember(list.description) { plain(list.description) }
        if (description.isNotEmpty()) {
            Text(
                description,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                fontSize = 13.sp,
                lineHeight = 18.sp,
                color = vc.textSecondary,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(top = 4.dp),
            )
        }

        Spacer(Modifier.height(16.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically) {
            if (playable) {
                val shuffled = Vinyl.playback.shuffle && Vinyl.isOn(uri, queue)
                GlassDisc(Icons.Rounded.Shuffle, resources.getString(R.string.shuffle), if (shuffled) vc.accent else vc.textPrimary) {
                    app.shuffle(queue, from = uri)
                }
                val playing = Vinyl.isPlaying(uri, queue)
                Row(
                    Modifier
                        .size(156.dp, 44.dp)
                        .press(depth = 0.96f) { app.playOrPause(uri, queue) }
                        .background(vc.pill, CircleShape),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(if (playing) Icons.Rounded.Pause else Icons.Rounded.PlayArrow, null, tint = vc.onPill, modifier = Modifier.size(24.dp))
                    Spacer(Modifier.width(5.dp))
                    Text(resources.getString(if (playing) R.string.pause else R.string.play), color = vc.onPill, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, maxLines = 1)
                }
            }
            if (uri != LIKED && !mine) {
                val on = uri in Vinyl.saved
                GlassDisc(
                    if (on) Icons.Rounded.Check else Icons.Rounded.Add,
                    resources.getString(if (on) R.string.remove_library else R.string.add_library),
                    if (on) vc.accent else vc.textPrimary,
                ) {
                    if (Vinyl.profile == null) {
                        app.signingIn = true
                        return@GlassDisc
                    }
                    scope.launch {
                        try {
                            Vinyl.save(uri, !on)
                            Toast.makeText(context, if (on) resources.getString(R.string.removed_library) else resources.getString(R.string.added_library), Toast.LENGTH_SHORT).show()
                        } catch (e: Exception) {
                            Toast.makeText(context, e.userMessage(), Toast.LENGTH_SHORT).show()
                        }
                    }
                }
            }
        }
        if (filter != null) TrackTools(filter)
    }
}

@Composable
fun CapsuleActionButton(
    label: String,
    icon: ImageVector?,
    container: Color,
    content: Color,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    loading: Boolean = false,
) {
    val shape = RoundedCornerShape(14.dp)
    Row(
        modifier
            .heightIn(min = 48.dp)
            .press(depth = 0.96f, enabled = enabled && !loading, onClick = onClick)
            .clip(shape)
            .background(container)
            .padding(horizontal = if (LocalContentWidth.current < 380) 6.dp else 12.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (loading) {
            Spinner(color = content)
            Spacer(Modifier.width(6.dp))
        } else if (icon != null) {
            Icon(icon, null, tint = content, modifier = Modifier.size(20.dp))
            Spacer(Modifier.width(6.dp))
        }
        Text(label, color = content, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, textAlign = TextAlign.Center, lineHeight = 17.sp)
    }
}

private val PictureHeight = 300.dp

@Composable
fun ArtistPage(uri: String) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val context = LocalContext.current
    val key = "artist:$uri"
    val r = remote(key) { json.decodeFromString<ArtistPage>(io { Mobile.artist(uri) }) }
    val artist = (r as? Remote.Ok)?.value
    val listState = rememberLazyListState()
    val foot = PictureHeight - barHeight()
    val collapse = rememberCollapseFraction(listState, thresholdDp = foot - 16.dp, from = foot - 56.dp)
    val headerGone = rememberHeaderGone(listState)
    val backdrop = rememberBackdrop()
    val accent = ThemePrefs.accent
    val overPicture = artist != null && collapse < 0.5f
    LaunchedEffect(overPicture) { app.overPicture = overPicture }
    val radio = rememberRadio(uri, artist?.name.orEmpty())

    Box(Modifier.fillMaxSize()) {
        Box(Modifier.fillMaxSize().recordedIn(backdrop).background(vc.background)) {
            Loaded(key, r) { a ->
                var more by rememberSaveable { mutableStateOf(false) }
                val top = if (more) a.topTracks else a.topTracks.take(5)
                LazyColumn(
                    state = listState,
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp),
                ) {
                    item(key = "header") {
                        Column {
                            ArtistPicture(a)
                            ArtistButtons(a, radio)
                        }
                    }
                    if (a.topTracks.isNotEmpty()) item(key = "popular") { SectionTitle(resources.getString(R.string.popular), above = 12.dp, below = 6.dp) }
                    itemsIndexed(top, key = { i, t -> "top$i:${t.id}" }) { i, t ->
                        TrackRow(t, number = i + 1, showDivider = i < top.lastIndex) { app.play(a.topTracks, i, from = a.uri) }
                    }
                    if (a.topTracks.size > 5) {
                        item(key = "more") {
                            TextButton(onClick = { more = !more }, modifier = Modifier.padding(horizontal = 12.dp)) {
                                Text(if (more) resources.getString(R.string.collapse) else resources.getString(R.string.show_more), color = vc.accent, fontWeight = FontWeight.SemiBold)
                            }
                        }
                    }
                    releaseShelf(app, a, ReleaseKind.Albums, a.albums)
                    releaseShelf(app, a, ReleaseKind.Singles, a.singles)
                    releaseShelf(app, a, ReleaseKind.Compilations, a.compilations)
                    cards(resources.getString(R.string.featured), a.popular) { app.open(pageOf(it.uri)) }
                    artistCards(resources.getString(R.string.related), a.related) { app.open(Page.Artist(it.uri)) }
                    val bio = plain(a.bio)
                    if (bio.isNotEmpty()) {
                        item(key = "bio-title") { SectionTitle(resources.getString(R.string.artist_about)) }
                        item(key = "bio") {
                            Text(
                                bio,
                                fontSize = 14.sp,
                                lineHeight = 21.sp,
                                color = vc.textSecondary,
                                modifier = Modifier.padding(horizontal = VinylDimens.ScreenHorizontal),
                            )
                        }
                    }
                }
            }
        }
        CompositionLocalProvider(LocalVinylColors provides if (overPicture) remember(accent) { deepColors(accent) } else vc) {
            FloatingPageTopBar(
                title = artist?.name.orEmpty(),
                collapseFraction = collapse,
                titleFraction = ((collapse - 0.5f) * 2f).coerceAtLeast(0f),
                onBack = { app.back() },
                modifier = Modifier.align(Alignment.TopCenter),
                backdrop = backdrop,
                veil = vc.background,
                actions = {
                    val a = artist ?: return@FloatingPageTopBar
                    BarPlay(headerGone && a.topTracks.any { !it.unplayable }, Vinyl.isPlaying(a.uri, a.topTracks), vc.accent, vc.onAccent) {
                        app.playOrPause(a.uri, a.topTracks)
                    }
                    MoreButton(listOf(
                        MoreAction(Icons.Rounded.Radio, resources.getString(R.string.radio), radio.start),
                        shareAction(context, a.uri),
                    ))
                },
            )
        }
    }
}

// ArtistPicture is the top of an artist's page, up behind the clock: their
// wide picture with the name on its foot, or their own, out of focus behind
// itself.
@Composable
private fun ArtistPicture(a: ArtistPage) {
    val wide = a.banner.isNotEmpty()
    Box(Modifier.fillMaxWidth().height(PictureHeight).clipToBounds().background(ArtworkColors.FallbackDark.mid)) {
        if (wide) {
            AsyncImage(a.banner, null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
        } else if (a.avatar.isNotEmpty()) {
            // So small a picture is soft on its own where nothing can blur it.
            AsyncImage(
                ImageRequest.Builder(LocalContext.current).data(a.avatar).size(32).build(),
                null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize().graphicsLayer { scaleX = 1.3f; scaleY = 1.3f }.blur(32.dp, BlurredEdgeTreatment.Unbounded),
            )
            Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.25f)))
        }
        Box(
            Modifier.fillMaxSize().drawBehind {
                drawRect(Brush.verticalGradient(0f to Color.Black.copy(alpha = 0.45f), 1f to Color.Transparent, endY = 130.dp.toPx()))
                drawRect(Brush.verticalGradient(0.35f to Color.Transparent, 0.68f to Color.Black.copy(alpha = 0.40f), 1f to Color.Black.copy(alpha = 0.78f)))
            },
        )
        val shade = Shadow(Color.Black.copy(alpha = 0.35f), blurRadius = 12f)
        Column(
            Modifier.align(if (wide) Alignment.BottomStart else Alignment.BottomCenter).padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 14.dp),
            horizontalAlignment = if (wide) Alignment.Start else Alignment.CenterHorizontally,
        ) {
            if (!wide && a.avatar.isNotEmpty()) {
                Cover(a.avatar, 128.dp, CircleShape, elevation = 16.dp)
                Spacer(Modifier.height(8.dp))
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    a.name,
                    style = MaterialTheme.typography.displaySmall.copy(fontWeight = FontWeight.ExtraBold, shadow = shade),
                    color = Color.White,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false).semantics { heading() },
                )
                if (a.verified) {
                    Icon(Icons.Rounded.Verified, resources.getString(R.string.verified), tint = Color(0xFF4CB3FF), modifier = Modifier.padding(start = 8.dp).size(24.dp))
                }
            }
            if (a.monthlyListeners > 0) {
                Text(
                    resources.getQuantityString(R.plurals.listeners, a.monthlyListeners.toInt(), a.monthlyListeners),
                    style = TextStyle(fontSize = 13.sp, lineHeight = 18.sp, fontWeight = FontWeight.Medium, shadow = shade),
                    color = Color.White.copy(alpha = 0.88f),
                )
            }
        }
    }
}

// Radio is an artist's radio, which takes a while to start.
private class ArtistRadio(val starting: Boolean, val start: () -> Unit)

@Composable
private fun rememberRadio(uri: String, name: String): ArtistRadio {
    val app = LocalApp.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var starting by remember { mutableStateOf(false) }
    return ArtistRadio(starting) {
        when {
            starting -> {}
            Vinyl.profile == null -> app.signingIn = true
            else -> {
                starting = true
                scope.launch {
                    try {
                        Vinyl.startRadio(uri, name)
                    } catch (e: Exception) {
                        Toast.makeText(context, e.userMessage(), Toast.LENGTH_SHORT).show()
                    }
                    starting = false
                }
            }
        }
    }
}

@Composable
private fun ArtistButtons(a: ArtistPage, radio: ArtistRadio) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var followed by remember(a.uri) { mutableStateOf(a.followed) }
    Row(
        Modifier.fillMaxWidth().padding(start = VinylDimens.ScreenHorizontal, end = VinylDimens.ScreenHorizontal, top = 10.dp),
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .height(38.dp)
                .press(depth = 0.94f) {
                    if (Vinyl.profile == null) {
                        app.signingIn = true
                        return@press
                    }
                    val want = !followed
                    followed = want
                    scope.launch {
                        try {
                            Vinyl.save(a.uri, want)
                        } catch (e: Exception) {
                            followed = !want
                            Toast.makeText(context, e.userMessage(), Toast.LENGTH_SHORT).show()
                        }
                    }
                }
                .glass(CircleShape)
                .padding(horizontal = 18.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                resources.getString(if (followed) R.string.following else R.string.follow),
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                color = if (followed) vc.accent else vc.textPrimary,
                maxLines = 1,
            )
        }
        val playable = a.topTracks.any { !it.unplayable }
        if (playable) {
            val shuffled = Vinyl.playback.shuffle && Vinyl.isOn(a.uri, a.topTracks)
            GlassDisc(Icons.Rounded.Shuffle, resources.getString(R.string.shuffle), if (shuffled) vc.accent else vc.textPrimary, size = 38.dp) {
                app.shuffle(a.topTracks, from = a.uri)
            }
        }
        GlassDisc(Icons.Rounded.Radio, resources.getString(R.string.radio), vc.textPrimary, size = 38.dp, loading = radio.starting, onClick = radio.start)
        Spacer(Modifier.weight(1f))
        if (playable) {
            val playing = Vinyl.isPlaying(a.uri, a.topTracks)
            Box(
                Modifier
                    .size(48.dp)
                    .press(depth = 0.88f) { app.playOrPause(a.uri, a.topTracks) }
                    .background(vc.accent, CircleShape)
                    .semantics { contentDescription = resources.getString(if (playing) R.string.pause else R.string.play) },
                contentAlignment = Alignment.Center,
            ) {
                Icon(if (playing) Icons.Rounded.Pause else Icons.Rounded.PlayArrow, null, tint = vc.onAccent, modifier = Modifier.size(32.dp))
            }
        }
    }
}
