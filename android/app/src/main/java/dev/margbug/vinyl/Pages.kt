package dev.margbug.vinyl

import android.text.Html
import android.widget.Toast
import androidx.compose.foundation.background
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Radio
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.rounded.Shuffle
import androidx.compose.material.icons.rounded.Verified
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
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
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.launch

const val LIKED = "spotify:collection:tracks"

// AccountButton opens Settings: the listener's picture, or the gear.
@Composable
fun AccountButton() {
    val app = LocalApp.current
    IconButton(onClick = { app.settings = true }) {
        val p = Vinyl.profile
        if (p != null) Avatar(p, 32.dp) else Icon(Icons.Rounded.Settings, "设置")
    }
}

@Composable
fun PageHeader(title: String) {
    Row(
        Modifier.fillMaxWidth().padding(start = 16.dp, end = 8.dp, top = 8.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(title, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
        AccountButton()
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomePage() {
    val app = LocalApp.current
    val key = "home:${Vinyl.profile?.userId}"
    if (Vinyl.restoring) {
        Column { PageHeader("首页"); Loaded(key, Remote.Loading) {} }
        return
    }
    val home = remote(key) { json.decodeFromString<Home>(io { Mobile.home() }) }
    val open = { item: HomeItem ->
        when {
            item.list != null -> app.open(pageOf(item.list.uri))
            item.artist != null -> app.open(Page.Artist(item.artist.uri))
            item.episode != null -> app.play(listOf(item.episode), 0)
        }
    }
    Column {
        PageHeader((home as? Remote.Ok)?.value?.greeting?.ifEmpty { null } ?: "首页")
        PullToRefreshBox(isRefreshing = home is Remote.Loading, onRefresh = { Pages.drop(key) }) {
            Loaded(key, home) { h ->
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 16.dp)) {
                    // The shortcuts, two to a row, as the web player shows them.
                    h.shortcuts.chunked(2).forEachIndexed { i, pair ->
                        item(key = "shortcut:$i") {
                            Row(Modifier.padding(horizontal = 12.dp, vertical = 4.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                pair.forEach { s -> Shortcut(s, Modifier.weight(1f)) { open(s) } }
                                if (pair.size == 1) Spacer(Modifier.weight(1f))
                            }
                        }
                    }
                    h.sections.forEachIndexed { i, s ->
                        if (s.items.isEmpty()) return@forEachIndexed
                        item(key = "section:$i") { SectionTitle(s.title) }
                        item(key = "row:$i") {
                            LazyRow(contentPadding = PaddingValues(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                items(s.items) { item ->
                                    when {
                                        item.list != null -> Card(item.list.name, item.list.byline, item.list.cover) { open(item) }
                                        item.artist != null -> Card(item.artist.name, "艺人", item.artist.avatar, round = true) { open(item) }
                                        item.episode != null -> Card(item.episode.name, item.episode.album.name, item.episode.album.picUrl) { open(item) }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun Shortcut(item: HomeItem, modifier: Modifier, onClick: () -> Unit) {
    val (name, image) = item.list?.let { it.name to it.cover }
        ?: item.artist?.let { it.name to it.avatar }
        ?: item.episode?.let { it.name to it.album.picUrl }
        ?: ("" to "")
    Row(
        modifier.clip(RoundedCornerShape(6.dp)).background(MaterialTheme.colorScheme.surfaceVariant).clickable(onClick = onClick),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Cover(image, 56.dp, RoundedCornerShape(0.dp))
        Text(
            name, maxLines = 2, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall,
            fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(horizontal = 8.dp),
        )
    }
}

@Composable
fun SearchPage() {
    val app = LocalApp.current
    val focus = LocalFocusManager.current
    var query by rememberSaveable { mutableStateOf("") }
    var asked by rememberSaveable { mutableStateOf("") }
    Column {
        PageHeader("搜索")
        OutlinedTextField(
            value = query,
            onValueChange = { query = it },
            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp).semantics { contentDescription = "搜索" },
            placeholder = { Text("歌曲、艺人、专辑、歌单、播客") },
            leadingIcon = { Icon(Icons.Rounded.Search, null) },
            trailingIcon = { if (query.isNotEmpty()) IconButton(onClick = { query = "" }) { Icon(Icons.Rounded.Close, "清除") } },
            singleLine = true,
            shape = RoundedCornerShape(24.dp),
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            keyboardActions = KeyboardActions(onSearch = {
                asked = query.trim()
                focus.clearFocus()
            }),
        )
        if (asked.isEmpty()) {
            Text("输入后按键盘上的搜索", color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(24.dp))
            return
        }
        val key = "search:$asked"
        val found = remote(key) { json.decodeFromString<Found>(io { Mobile.search(asked) }) }
        Loaded(key, found) { f ->
            // A few songs first, so that the artists and albums are near.
            var all by rememberSaveable(asked) { mutableStateOf(false) }
            val songs = if (all) f.tracks else f.tracks.take(6)
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 16.dp)) {
                if (f.tracks.isNotEmpty()) item(key = "songs") { SectionTitle("歌曲") }
                itemsIndexed(songs, key = { i, t -> "t$i:${t.id}" }) { i, t -> TrackRow(t) { app.play(f.tracks, i) } }
                if (f.tracks.size > songs.size || all && f.tracks.size > 6) item(key = "all") {
                    TextButton(onClick = { all = !all }, modifier = Modifier.padding(horizontal = 8.dp)) {
                        Text(if (all) "收起" else "显示全部 ${f.tracks.size} 首")
                    }
                }
                artistCards("艺人", f.artists) { app.open(Page.Artist(it.uri)) }
                cards("专辑", f.albums) { app.open(pageOf(it.uri)) }
                cards("歌单", f.playlists) { app.open(pageOf(it.uri)) }
                cards("播客", f.podcasts) { app.open(pageOf(it.uri)) }
                if (f.tracks.isEmpty() && f.artists.isEmpty() && f.albums.isEmpty() && f.playlists.isEmpty() && f.podcasts.isEmpty()) {
                    item { Text("没有找到「$asked」", modifier = Modifier.padding(24.dp)) }
                }
            }
        }
    }
}

// SignInPrompt stands where the listener's own things would.
@Composable
fun SignInPrompt(what: String) {
    val app = LocalApp.current
    Column(Modifier.fillMaxWidth().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        Text("登录 Spotify 后才能$what", color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(16.dp))
        Button(onClick = { app.signingIn = true }) { Text("登录") }
    }
}

private enum class Shelf(val label: String) { All("全部"), Playlists("歌单"), Albums("专辑"), Podcasts("播客"), Artists("艺人") }

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LibraryPage() {
    val app = LocalApp.current
    Column {
        PageHeader("音乐库")
        if (Vinyl.restoring) return@Column Loaded("", Remote.Loading) {}
        if (Vinyl.profile == null) return@Column SignInPrompt("看到自己的音乐库")
        val key = Vinyl.libraryKey()
        val lib = remote(key) { Vinyl.library() }
        var shelf by rememberSaveable { mutableStateOf(Shelf.All) }
        LazyRow(contentPadding = PaddingValues(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            items(Shelf.entries) { s -> FilterChip(selected = shelf == s, onClick = { shelf = s }, label = { Text(s.label) }) }
        }
        PullToRefreshBox(isRefreshing = lib is Remote.Loading, onRefresh = { Pages.drop(key) }) {
            Loaded(key, lib) { l ->
                val lists = shelved(l).filter {
                    when (shelf) {
                        Shelf.All -> true
                        Shelf.Playlists -> it.kind == "playlist"
                        Shelf.Albums -> it.kind == "album"
                        Shelf.Podcasts -> it.kind == "show"
                        Shelf.Artists -> false
                    }
                }
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(vertical = 8.dp)) {
                    if (shelf == Shelf.All || shelf == Shelf.Playlists) {
                        item(key = LIKED) {
                            ListRow("喜欢的歌曲", "歌单 · ${Vinyl.liked.size} 首", "", liked = true) { app.open(Page.Tracks(LIKED)) }
                        }
                    }
                    items(lists, key = { it.uri }) { p ->
                        val kind = when (p.kind) { "album" -> "专辑"; "show" -> "播客"; else -> "歌单" }
                        ListRow(p.name, listOf(kind, p.byline).filter { it.isNotEmpty() }.joinToString(" · "), p.cover) { app.open(pageOf(p.uri)) }
                    }
                    if (shelf == Shelf.All || shelf == Shelf.Artists) {
                        items(l.artists.distinctBy { it.uri }, key = { it.uri }) { a -> ListRow(a.name, "艺人", a.avatar, round = true) { app.open(Page.Artist(a.uri)) } }
                    }
                }
            }
        }
    }
}

// shelved is what the library lists, once each: the liked songs, which
// Spotify lists among what the listener made, stand first on their own,
// and a list both made and saved shows once, keys in a list being unique.
fun shelved(l: Library) = (l.made + l.saved).distinctBy { it.uri }.filter { it.uri != LIKED }

@Composable
fun ListRow(title: String, subtitle: String, image: String, round: Boolean = false, liked: Boolean = false, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 16.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (liked) {
            Box(
                Modifier.size(56.dp).clip(RoundedCornerShape(6.dp))
                    .background(Brush.linearGradient(listOf(Color(0xFF4B2BD6), Color(0xFF8FC1B4)))),
                contentAlignment = Alignment.Center,
            ) { Icon(Icons.Rounded.Favorite, null, tint = Color.White) }
        } else {
            Cover(image, 56.dp, if (round) CircleShape else RoundedCornerShape(6.dp))
        }
        Column(Modifier.weight(1f).padding(start = 12.dp)) {
            Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis, fontWeight = FontWeight.SemiBold)
            Text(subtitle, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

fun plain(html: String) = Html.fromHtml(html, Html.FROM_HTML_MODE_COMPACT).toString().trim()

// TracksPage is a playlist, an album, a podcast or the liked songs, with
// their tracks.
@Composable
fun TracksPage(uri: String) {
    val app = LocalApp.current
    val key = "tracks:$uri"
    val r = remote(key) { json.decodeFromString<Playlist>(io { Mobile.detail(uri) }) }
    val p = (r as? Remote.Ok)?.value
    Column {
        TopBar(if (uri == LIKED) "喜欢的歌曲" else p?.name.orEmpty())
        Loaded(key, r) { list ->
            val album = list.kind == "album"
            val playable = list.tracks.filter { !it.unplayable }
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 16.dp)) {
                item(key = "header") { ListHeader(list, uri, playable.isNotEmpty()) }
                if (list.tracks.isEmpty()) item { Text("这里还没有内容", color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(24.dp)) }
                itemsIndexed(list.tracks, key = { i, t -> "$i:${t.id}" }) { i, t ->
                    TrackRow(t, number = if (album) i + 1 else null, showCover = !album) { app.play(list.tracks, i) }
                }
            }
        }
    }
}

@Composable
private fun ListHeader(list: Playlist, uri: String, playable: Boolean) {
    val app = LocalApp.current
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    Column(Modifier.fillMaxWidth().padding(16.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        if (uri != LIKED) Cover(list.cover, 200.dp)
        Spacer(Modifier.height(12.dp))
        Text(if (uri == LIKED) "喜欢的歌曲" else list.name, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
        val about = listOf(list.byline, if (list.tracks.isNotEmpty()) "${list.tracks.size} 首" else "").filter { it.isNotEmpty() }
        Text(about.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        val description = remember(list.description) { plain(list.description) }
        if (description.isNotEmpty()) {
            Text(
                description, maxLines = 3, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 6.dp),
            )
        }
        Spacer(Modifier.height(12.dp))
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            // Saving an album, a playlist or a podcast to the library, which
            // the listener's own playlists and liked songs already are in.
            val savable = uri != LIKED && Vinyl.profile != null && list.owner != Vinyl.profile?.userId
            if (savable) {
                val on = uri in Vinyl.saved
                IconButton(onClick = {
                    scope.launch {
                        try {
                            Vinyl.save(uri, !on)
                            Toast.makeText(context, if (on) "已从音乐库移除" else "已加入音乐库", Toast.LENGTH_SHORT).show()
                        } catch (e: Exception) {
                            Toast.makeText(context, "没能保存：${e.message}", Toast.LENGTH_SHORT).show()
                        }
                    }
                }) { Icon(if (on) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder, if (on) "从音乐库移除" else "加入音乐库", tint = if (on) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface) }
            }
            OutlinedButton(enabled = playable, onClick = {
                val ok = list.tracks.indices.filter { !list.tracks[it].unplayable }
                if (Vinyl.profile == null) app.signingIn = true else Vinyl.play(list.tracks, ok.random(), shuffle = true)
            }) {
                Icon(Icons.Rounded.Shuffle, null, Modifier.size(18.dp))
                Spacer(Modifier.width(6.dp))
                Text("随机播放")
            }
            FilledIconButton(
                enabled = playable,
                onClick = { if (Vinyl.profile == null) app.signingIn = true else Vinyl.play(list.tracks, list.tracks.indexOfFirst { !it.unplayable }, shuffle = false) },
                modifier = Modifier.size(56.dp),
                colors = IconButtonDefaults.filledIconButtonColors(containerColor = MaterialTheme.colorScheme.primary),
            ) { Icon(Icons.Rounded.PlayArrow, "播放", Modifier.size(32.dp)) }
        }
    }
}

@Composable
fun ArtistPage(uri: String) {
    val app = LocalApp.current
    val key = "artist:$uri"
    val r = remote(key) { json.decodeFromString<ArtistPage>(io { Mobile.artist(uri) }) }
    Column {
        TopBar((r as? Remote.Ok)?.value?.name.orEmpty())
        Loaded(key, r) { a ->
            var more by rememberSaveable { mutableStateOf(false) }
            val top = if (more) a.topTracks else a.topTracks.take(5)
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 16.dp)) {
                item(key = "header") { ArtistHeader(a) }
                if (a.topTracks.isNotEmpty()) item(key = "popular") { SectionTitle("热门歌曲") }
                itemsIndexed(top, key = { i, t -> "top$i:${t.id}" }) { i, t -> TrackRow(t, number = i + 1) { app.play(a.topTracks, i) } }
                if (a.topTracks.size > 5) item(key = "more") {
                    TextButton(onClick = { more = !more }, modifier = Modifier.padding(horizontal = 8.dp)) { Text(if (more) "收起" else "显示更多") }
                }
                cards("专辑", a.albums.items) { app.open(pageOf(it.uri)) }
                cards("单曲和 EP", a.singles.items) { app.open(pageOf(it.uri)) }
                cards("合辑", a.compilations.items) { app.open(pageOf(it.uri)) }
                cards("收录歌单", a.popular) { app.open(pageOf(it.uri)) }
                artistCards("相似艺人", a.related) { app.open(Page.Artist(it.uri)) }
                val bio = plain(a.bio)
                if (bio.isNotEmpty()) {
                    item(key = "bio-title") { SectionTitle("关于") }
                    item(key = "bio") { Text(bio, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(horizontal = 16.dp)) }
                }
            }
        }
    }
}

@Composable
private fun ArtistHeader(a: ArtistPage) {
    val app = LocalApp.current
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var followed by remember(a.uri) { mutableStateOf(a.followed) }
    var radio by remember { mutableStateOf(false) }
    Column {
        if (a.banner.isNotEmpty()) {
            AsyncImage(a.banner, null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxWidth().aspectRatio(16f / 9))
        } else {
            Box(Modifier.fillMaxWidth().padding(top = 8.dp), contentAlignment = Alignment.Center) { Cover(a.avatar, 160.dp, CircleShape) }
        }
        Column(Modifier.padding(horizontal = 16.dp, vertical = 12.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(a.name, style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
                if (a.verified) Icon(Icons.Rounded.Verified, "认证艺人", tint = Color(0xFF4C9BFF), modifier = Modifier.padding(start = 6.dp))
            }
            if (a.monthlyListeners > 0) {
                Text("每月 %,d 位听众".format(a.monthlyListeners), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Spacer(Modifier.height(12.dp))
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                if (Vinyl.profile != null) {
                    OutlinedButton(onClick = {
                        val want = !followed
                        followed = want
                        scope.launch {
                            try {
                                Vinyl.save(a.uri, want)
                            } catch (e: Exception) {
                                followed = !want
                                Toast.makeText(context, "没能${if (want) "关注" else "取消关注"}：${e.message}", Toast.LENGTH_SHORT).show()
                            }
                        }
                    }) { Text(if (followed) "已关注" else "关注") }
                }
                OutlinedButton(enabled = !radio, onClick = {
                    if (Vinyl.profile == null) {
                        app.signingIn = true
                        return@OutlinedButton
                    }
                    radio = true
                    scope.launch {
                        try {
                            Vinyl.startRadio(a.uri, a.name)
                        } catch (e: Exception) {
                            Toast.makeText(context, "电台没能开始：${e.message}", Toast.LENGTH_SHORT).show()
                        }
                        radio = false
                    }
                }) {
                    if (radio) Spinner() else Icon(Icons.Rounded.Radio, null, Modifier.size(18.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("电台")
                }
                Spacer(Modifier.weight(1f))
                FilledIconButton(
                    enabled = a.topTracks.isNotEmpty(),
                    onClick = { app.play(a.topTracks, 0) },
                    modifier = Modifier.size(56.dp),
                    colors = IconButtonDefaults.filledIconButtonColors(containerColor = MaterialTheme.colorScheme.primary),
                ) { Icon(Icons.Rounded.PlayArrow, "播放热门歌曲", Modifier.size(32.dp)) }
            }
        }
    }
}
