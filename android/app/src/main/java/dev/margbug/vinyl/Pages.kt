package dev.margbug.vinyl

import dev.margbug.vinyl.Settings.resources
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.widthIn
import androidx.compose.ui.draw.shadow
import androidx.compose.runtime.derivedStateOf
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.animation.core.tween
import androidx.compose.animation.core.spring
import androidx.compose.animation.fadeOut
import androidx.compose.animation.fadeIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.AnimatedVisibility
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
import androidx.compose.material.icons.rounded.FavoriteBorder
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

    if (Vinyl.restoring) {
        Box(Modifier.fillMaxSize().background(vc.background)) {
            Column {
                LargeTitleRow(resources.getString(R.string.home), 0f)
                Loaded(key, Remote.Loading) {}
            }
        }
        return
    }
    val home = remote(key) { json.decodeFromString<Home>(io { Mobile.homeFacet(facet) }) }
    val title = (home as? Remote.Ok)?.value?.greeting?.ifEmpty { null } ?: resources.getString(R.string.home)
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
                                            .clip(CircleShape)
                                            .background(if (selected) vc.accent else vc.surface)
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

                        if (facet.isEmpty() && h.shortcuts.isNotEmpty()) {
                            h.shortcuts.chunked(across).forEachIndexed { i, pair ->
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
    val asked = app.query

    Box(Modifier.fillMaxSize().background(vc.background)) {
        val key = "search:$asked"
        val found = if (asked.isNotEmpty()) {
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
                        app.query = queryState.text.toString().trim()
                        focus.clearFocus()
                    },
                    onClear = {
                        queryState.clearText()
                        app.query = ""
                    },
                )
            }

            if (asked.isEmpty() || found == null) {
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
                                        TrackRow(t, showDivider = i < songs.lastIndex) { app.play(f.tracks, i) }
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
                        artistCards(resources.getString(R.string.artists), f.artists) { app.open(Page.Artist(it.uri)) }
                        cards(resources.getString(R.string.albums), f.albums) { app.open(pageOf(it.uri)) }
                        cards(resources.getString(R.string.playlists), f.playlists) { app.open(pageOf(it.uri)) }
                        cards(resources.getString(R.string.podcasts), f.podcasts) { app.open(pageOf(it.uri)) }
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
    val shape = RoundedCornerShape(14.dp)
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 6.dp)
            .heightIn(min = 46.dp)
            .clip(shape)
            .background(vc.surface)
            .border(0.5.dp, vc.hairline, shape)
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
                modifier = Modifier.fillMaxWidth().semantics { contentDescription = resources.getString(R.string.search) },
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

    Box(Modifier.fillMaxSize().background(vc.background)) {
        PullToRefreshBox(
            isRefreshing = refreshing,
            onRefresh = { refreshing = true; Pages.drop(key) },
            modifier = Modifier.fillMaxSize(),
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

// TracksPage is a playlist, an album, a podcast or the liked songs (Plan C Vinyl Craft).
@Composable
fun TracksPage(uri: String) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val key = "tracks:$uri"
    val r = remote(key) { json.decodeFromString<Playlist>(io { Mobile.detail(uri) }) }
    val p = (r as? Remote.Ok)?.value
    val listState = rememberLazyListState()
    val collapse = rememberCollapseFraction(listState, thresholdDp = 260.dp)
    val mine = p?.kind == "playlist" && p.owner.isNotEmpty() && p.owner == Vinyl.profile?.userId
    val pageTitle = if (uri == LIKED) resources.getString(R.string.liked_songs) else p?.name.orEmpty()
    val beside = isTwoPane()
    val headerWidth = 340.dp
    val desk = LocalShell.current != Shell.Phone

    Box(Modifier.fillMaxSize().background(vc.background)) {
        Loaded(key, r) { list ->
            val album = list.kind == "album"
            val playable = list.tracks.filter { !it.unplayable }
            val palette = rememberArtworkColors(list.cover)

            val songs: LazyListScope.() -> Unit = {
                if (list.tracks.isEmpty()) {
                    item(key = "empty") {
                        Text(resources.getString(R.string.empty), color = vc.textSecondary, modifier = Modifier.padding(24.dp))
                    }
                }
                itemsIndexed(list.tracks, key = { i, t -> "$i:${t.id}" }) { i, t ->
                    TrackRow(
                        t = t,
                        number = i + 1,
                        showCover = !album,
                        showDivider = i < list.tracks.lastIndex,
                        playlist = if (mine) uri else null,
                    ) { app.play(list.tracks, i) }
                }
            }
            val room = LocalDockHeight.current + 24.dp
            if (beside) {
                Row(Modifier.fillMaxSize()) {
                    Column(Modifier.width(headerWidth).fillMaxHeight().verticalScroll(rememberScrollState()).padding(bottom = room)) {
                        ListHeader(list, uri, playable.isNotEmpty(), palette)
                    }
                    // Its own place: the header is not in this list, so the
                    // other layout's scroll position means nothing here.
                    LazyColumn(
                        state = rememberLazyListState(),
                        modifier = Modifier.weight(1f).statusBarsPadding(),
                        contentPadding = PaddingValues(top = 12.dp, bottom = room),
                        content = songs,
                    )
                }
            } else {
                LazyColumn(
                    state = listState,
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(bottom = room),
                ) {
                    item(key = "header") { ListHeader(list, uri, playable.isNotEmpty(), palette) }
                    songs()
                }
            }
        }

        val barBottom = (if (desk) 0 else WindowInsets.statusBars.getTop(LocalDensity.current)) + with(LocalDensity.current) { 70.dp.toPx() }
        val gone by remember(listState, barBottom) {
            derivedStateOf {
                val header = listState.layoutInfo.visibleItemsInfo.firstOrNull() ?: return@derivedStateOf false
                header.index > 0 || header.offset + header.size < barBottom
            }
        }
        val playable = p?.tracks?.indexOfFirst { !it.unplayable } ?: -1
        AnimatedVisibility(
            visible = !beside && gone && playable >= 0,
            enter = scaleIn(spring(dampingRatio = 0.6f, stiffness = 500f), initialScale = 0.4f) + fadeIn(tween(150)),
            exit = scaleOut(tween(150), targetScale = 0.4f) + fadeOut(tween(150)),
            modifier = Modifier.align(Alignment.TopEnd).statusBarsPadding().padding(top = 60.dp, end = 16.dp),
        ) {
            Box(
                Modifier
                    .size(56.dp)
                    .press(depth = 0.88f) {
                        val list = p ?: return@press
                        if (Vinyl.profile == null) app.signingIn = true else Vinyl.play(list.tracks, playable, shuffle = false)
                    }
                    .shadow(8.dp, CircleShape)
                    .background(vc.accent, CircleShape)
                    .semantics { contentDescription = resources.getString(R.string.play_all) },
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Rounded.PlayArrow, null, tint = vc.onAccent, modifier = Modifier.size(32.dp))
            }
        }

        FloatingPageTopBar(
            title = pageTitle,
            // Side by side, the name is there to read all along.
            collapseFraction = if (beside) 0f else collapse,
            onBack = { app.back() },
            modifier = if (beside) Modifier.align(Alignment.TopStart).width(headerWidth) else Modifier.align(Alignment.TopCenter),
            actions = {
                val list = p
                val savable = list != null && uri != LIKED && Vinyl.profile != null && list.owner != Vinyl.profile?.userId
                if (mine && list != null) {
                    CircleChromeButton(icon = Icons.Rounded.Edit, description = resources.getString(R.string.rename_playlist),
                        onClick = { app.edit = PlaylistEdit.Rename(list) })
                    CircleChromeButton(icon = Icons.Rounded.DeleteOutline, description = resources.getString(R.string.delete_playlist),
                        onClick = { app.edit = PlaylistEdit.Delete(list) })
                } else if (savable) {
                    val on = uri in Vinyl.saved
                    CircleChromeButton(
                        icon = if (on) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                        description = if (on) resources.getString(R.string.remove_library) else resources.getString(R.string.add_library),
                        tint = if (on) vc.accent else vc.textPrimary,
                        onClick = {
                            scope.launch {
                                try {
                                    Vinyl.save(uri, !on)
                                    Toast.makeText(context, if (on) resources.getString(R.string.removed_library) else resources.getString(R.string.added_library), Toast.LENGTH_SHORT).show()
                                } catch (e: Exception) {
                                    Toast.makeText(context, e.userMessage(), Toast.LENGTH_SHORT).show()
                                }
                            }
                        },
                    )
                }
            },
        )
    }
}

@Composable
private fun ListHeader(list: Playlist, uri: String, playable: Boolean, palette: ArtworkColors) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val washTop = if (vc.dark) palette.top.copy(alpha = 0.44f) else palette.glow.copy(alpha = 0.11f)
    val hasActions = uri != LIKED && Vinyl.profile != null

    Column(
        Modifier
            .fillMaxWidth()
            .background(Brush.verticalGradient(listOf(washTop, vc.background)))
            .statusBarsPadding()
            .padding(top = if (LocalShell.current == Shell.Phone || hasActions) 60.dp else 20.dp, start = VinylDimens.ScreenHorizontal, end = VinylDimens.ScreenHorizontal, bottom = 18.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        if (uri == LIKED && LocalShell.current != Shell.Phone) {
            LikedArt(Modifier.size(236.dp), 88.dp)
        } else if (uri == LIKED) {
            Box(
                Modifier
                    .size(236.dp)
                    .clip(RoundedCornerShape(VinylDimens.HeroSleeveRadius))
                    .background(vc.accent)
                    .border(0.5.dp, vc.hairline, RoundedCornerShape(VinylDimens.HeroSleeveRadius)),
                contentAlignment = Alignment.Center,
            ) { Icon(Icons.Rounded.Favorite, null, tint = vc.onAccent, modifier = Modifier.size(88.dp)) }
        } else {
            Cover(
                url = list.cover,
                size = 240.dp,
                shape = RoundedCornerShape(VinylDimens.HeroSleeveRadius),
                elevation = 28.dp,
                shadowColor = if (vc.dark) Color.Black else palette.top.copy(alpha = 0.50f),
            )
        }
        Spacer(Modifier.height(18.dp))
        Text(
            if (uri == LIKED) resources.getString(R.string.liked_songs) else list.name,
            fontSize = 23.sp,
            fontWeight = FontWeight.Bold,
            letterSpacing = (-0.4).sp,
            color = vc.textPrimary,
            textAlign = TextAlign.Center,
        )
        if (list.byline.isNotEmpty()) {
            Spacer(Modifier.height(3.dp))
            val primaryArtist = list.artists.firstOrNull { it.id.isNotEmpty() }
            Text(
                list.byline,
                fontSize = 18.sp,
                fontWeight = FontWeight.Medium,
                color = vc.accent,
                textAlign = TextAlign.Center,
                modifier = if (primaryArtist != null) {
                    Modifier.clickable { app.open(Page.Artist(artistUri(primaryArtist.id))) }
                } else Modifier,
            )
        }
        val kindLabel = when {
            uri == LIKED -> resources.getString(R.string.collection)
            list.kind == "album" -> resources.getString(R.string.album)
            list.kind == "show" -> resources.getString(R.string.podcast)
            else -> resources.getString(R.string.playlist)
        }
        val meta = listOf(kindLabel, if (list.tracks.isNotEmpty()) resources.getQuantityString(R.plurals.song_total, list.tracks.size, list.tracks.size) else "").filter { it.isNotEmpty() }.joinToString(" · ")
        Spacer(Modifier.height(4.dp))
        Text(meta, fontSize = 12.sp, fontWeight = FontWeight.Medium, color = vc.textSecondary)

        val description = remember(list.description) { plain(list.description) }
        if (description.isNotEmpty()) {
            Text(
                description,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
                fontSize = 13.sp,
                color = vc.textSecondary,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(top = 8.dp),
            )
        }

        Spacer(Modifier.height(18.dp))
        // Side-by-side Play & Shuffle capsule buttons (Plan C: solid accent Play + warm tonal Shuffle)
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            CapsuleActionButton(
                label = resources.getString(R.string.play),
                icon = Icons.Rounded.PlayArrow,
                container = if (playable) vc.accent else vc.surface,
                content = if (playable) vc.onAccent else vc.textTertiary,
                enabled = playable,
                onClick = {
                    val first = list.tracks.indexOfFirst { !it.unplayable }
                    if (first >= 0) {
                        if (Vinyl.profile == null) app.signingIn = true else Vinyl.play(list.tracks, first, shuffle = false)
                    }
                },
                modifier = Modifier.weight(1f),
            )
            CapsuleActionButton(
                label = resources.getString(R.string.shuffle),
                icon = Icons.Rounded.Shuffle,
                container = vc.surface,
                content = if (playable) vc.accent else vc.textTertiary,
                enabled = playable,
                onClick = {
                    val ok = list.tracks.indices.filter { !list.tracks[it].unplayable }
                    if (ok.isNotEmpty()) {
                        if (Vinyl.profile == null) app.signingIn = true else Vinyl.play(list.tracks, ok.random(), shuffle = true)
                    }
                },
                modifier = Modifier.weight(1f),
            )
        }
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

@Composable
fun ArtistPage(uri: String) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val key = "artist:$uri"
    val r = remote(key) { json.decodeFromString<ArtistPage>(io { Mobile.artist(uri) }) }
    val listState = rememberLazyListState()
    val collapse = rememberCollapseFraction(listState, thresholdDp = 220.dp)
    val artistName = (r as? Remote.Ok)?.value?.name.orEmpty()

    Box(Modifier.fillMaxSize().background(vc.background)) {
        Loaded(key, r) { a ->
            var more by rememberSaveable { mutableStateOf(false) }
            val top = if (more) a.topTracks else a.topTracks.take(5)
            LazyColumn(
                state = listState,
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp),
            ) {
                item(key = "header") { ArtistHeader(a) }
                if (a.topTracks.isNotEmpty()) item(key = "popular") { SectionTitle(resources.getString(R.string.popular)) }
                itemsIndexed(top, key = { i, t -> "top$i:${t.id}" }) { i, t ->
                    TrackRow(t, number = i + 1, showDivider = i < top.lastIndex) { app.play(a.topTracks, i) }
                }
                if (a.topTracks.size > 5) {
                    item(key = "more") {
                        TextButton(onClick = { more = !more }, modifier = Modifier.padding(horizontal = 12.dp)) {
                            Text(if (more) resources.getString(R.string.collapse) else resources.getString(R.string.show_more), color = vc.accent, fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
                cards(resources.getString(R.string.albums), a.albums.items) { app.open(pageOf(it.uri)) }
                cards(resources.getString(R.string.singles), a.singles.items) { app.open(pageOf(it.uri)) }
                cards(resources.getString(R.string.compilations), a.compilations.items) { app.open(pageOf(it.uri)) }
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
        FloatingPageTopBar(
            title = artistName,
            collapseFraction = collapse,
            onBack = { app.back() },
            modifier = Modifier.align(Alignment.TopCenter),
        )
    }
}

@Composable
private fun ArtistHeader(a: ArtistPage) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var followed by remember(a.uri) { mutableStateOf(a.followed) }
    var radio by remember { mutableStateOf(false) }

    Column(Modifier.fillMaxWidth()) {
        if (a.banner.isNotEmpty()) {
            val banner = Modifier.fillMaxWidth()
            Box(if (LocalContentWidth.current >= 600) banner.height(320.dp) else banner.aspectRatio(16f / 10f)) {
                AsyncImage(a.banner, null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
                Box(
                    Modifier
                        .fillMaxSize()
                        .background(Brush.verticalGradient(0f to Color.Transparent, 0.55f to Color.Transparent, 1f to vc.background))
                )
            }
        } else {
            Box(
                Modifier.fillMaxWidth().statusBarsPadding().padding(top = 64.dp, bottom = 12.dp),
                contentAlignment = Alignment.Center,
            ) {
                Cover(a.avatar, 176.dp, CircleShape, elevation = 24.dp, shadowColor = Color.Black.copy(alpha = 0.45f))
            }
        }
        Column(Modifier.padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(a.name, style = MaterialTheme.typography.displaySmall, color = vc.textPrimary, modifier = Modifier.weight(1f, fill = false))
                if (a.verified) {
                    Icon(Icons.Rounded.Verified, resources.getString(R.string.verified), tint = Color(0xFF3A8BFF), modifier = Modifier.padding(start = 8.dp).size(24.dp))
                }
            }
            if (a.monthlyListeners > 0) {
                Spacer(Modifier.height(3.dp))
                Text(resources.getQuantityString(R.plurals.listeners, a.monthlyListeners.toInt(), a.monthlyListeners), fontSize = 13.sp, color = vc.textSecondary)
            }
            Spacer(Modifier.height(16.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                val first = a.topTracks.indexOfFirst { !it.unplayable }
                if (first >= 0) {
                    CapsuleActionButton(
                        label = resources.getString(R.string.play),
                        icon = Icons.Rounded.PlayArrow,
                        container = vc.accent,
                        content = vc.onAccent,
                        onClick = { app.play(a.topTracks, first) },
                        modifier = Modifier.weight(1f),
                    )
                }
                if (Vinyl.profile != null) {
                    CapsuleActionButton(
                        label = if (followed) resources.getString(R.string.following) else resources.getString(R.string.follow),
                        icon = null,
                        container = if (followed) vc.accent.copy(alpha = 0.14f) else vc.surface,
                        content = if (followed) vc.accent else vc.textPrimary,
                        onClick = {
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
                        },
                        modifier = Modifier.weight(1f),
                    )
                }
                CapsuleActionButton(
                    label = resources.getString(R.string.radio),
                    icon = Icons.Rounded.Radio,
                    container = vc.surface,
                    content = vc.accent,
                    enabled = !radio,
                    loading = radio,
                    onClick = {
                        if (Vinyl.profile == null) {
                            app.signingIn = true
                            return@CapsuleActionButton
                        }
                        radio = true
                        scope.launch {
                            try {
                                Vinyl.startRadio(a.uri, a.name)
                            } catch (e: Exception) {
                                Toast.makeText(context, e.userMessage(), Toast.LENGTH_SHORT).show()
                            }
                            radio = false
                        }
                    },
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}
