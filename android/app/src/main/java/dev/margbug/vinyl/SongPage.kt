package dev.margbug.vinyl

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.*
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withLink
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile
import java.text.NumberFormat
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
internal data class TrackPage(
    @SerialName("Track") val track: Track,
    @SerialName("Plays") val plays: Long = 0,
    @SerialName("Year") val year: Int = 0,
    @SerialName("Artist") val artist: ArtistCard = ArtistCard(),
    @SerialName("Popular") val popular: List<Playlist> = emptyList(),
    @SerialName("Recommended") val recommended: List<Track> = emptyList(),
)

@Composable
internal fun SongPage(page: Page.Song) {
    val id = page.id
    val key = "song:$id"
    val result = remote(key) { json.decodeFromString<TrackPage>(io { Mobile.trackDetail(id) }) }
    val lyrics = remote("song-lyrics:$id") { io { Mobile.trackLyrics(id) }.trim() }
    TrackDetailPage(page, key, result, (lyrics as? Remote.Ok)?.value.orEmpty())
}

@Composable
internal fun TrackDetailPage(page: Page, key: String, result: Remote<TrackPage>, text: String = "") {
    val accent = ThemePrefs.accent
    val track = (result as? Remote.Ok)?.value?.track
    val art = rememberArtworkColors(track?.album?.picUrl.orEmpty())
    val colors = remember(accent, art.isLight) { coverColors(art.isLight, accent) }
    val top by animateColorAsState(art.top, tween(400), label = "top")
    val mid by animateColorAsState(art.mid, tween(400), label = "mid")
    val bottom by animateColorAsState(art.bottom, tween(400), label = "bottom")
    val app = LocalApp.current
    val phone = LocalShell.current == Shell.Phone
    LaunchedEffect(page, art.isLight) { app.pale[page] = art.isLight }
    CompositionLocalProvider(LocalVinylColors provides colors) {
        val backdrop = rememberBackdrop()
        val state = rememberLazyListState()
        val beside = isTwoPane() && result is Remote.Ok && (result.value.recommended.isNotEmpty() ||
            result.value.popular.isNotEmpty() || text.isNotBlank())
        val width = 340.dp
        val side = headCover()
        Box(Modifier.fillMaxSize().then(if (phone) Modifier else Modifier.clip(RoundedCornerShape(topStart = 14.dp, topEnd = 14.dp)))) {
            Box(Modifier.fillMaxSize().recordedIn(backdrop).drawBehind {
                drawRect(Brush.verticalGradient(0f to top, 0.45f to mid, 1f to bottom))
            }) {
                Loaded(key, result) { page ->
                    val queue = remember(page) { listOf(page.track) + page.recommended }
                    val room = LocalDockHeight.current + 24.dp
                    val sections: LazyListScope.() -> Unit = {
                        if (text.isNotBlank()) item(key = "lyrics") { SongLyrics(text) }
                        if (page.recommended.isNotEmpty()) item { SectionTitle(resources.getString(R.string.song_recommended)) }
                        itemsIndexed(page.recommended) { i, song ->
                            TrackRow(song, showDivider = i < page.recommended.lastIndex) {
                                app.play(queue, i + 1, from = page.track.uri)
                            }
                        }
                        val artist = page.artist.name.ifBlank { page.track.artists.firstOrNull()?.name.orEmpty() }
                        cards(resources.getString(R.string.artist_popular, artist), page.popular) { app.open(pageOf(it.uri)) }
                    }
                    if (beside) {
                        Row(Modifier.fillMaxSize()) {
                            Column(Modifier.width(width).verticalScroll(rememberScrollState()).padding(bottom = room)) {
                                SongHeader(page, queue)
                            }
                            LazyColumn(Modifier.weight(1f).statusBarsPadding(), contentPadding = PaddingValues(bottom = room), content = sections)
                        }
                    } else {
                        LazyColumn(Modifier.fillMaxSize(), state = state, contentPadding = PaddingValues(bottom = room)) {
                            item(key = "header") { SongHeader(page, queue) }
                            sections()
                        }
                    }
                }
            }
            FloatingPageTopBar(
                title = track?.name.orEmpty(),
                collapseFraction = if (beside) 0f else rememberCollapseFraction(state, side - 38.dp, side - 78.dp),
                titleFraction = if (beside) 0f else rememberCollapseFraction(state, side + 58.dp, side + 32.dp),
                onBack = { app.back() },
                modifier = if (beside) Modifier.width(width) else Modifier,
                backdrop = backdrop,
                veil = top,
            ) {
                if (track != null) GlassDisc(Icons.Rounded.MoreHoriz, resources.getString(R.string.more), colors.textPrimary) {
                    app.menu = TrackActions(track)
                }
            }
        }
    }
}

@Composable
private fun SongHeader(page: TrackPage, queue: List<Track>) {
    val t = page.track
    val vc = LocalVinylColors.current
    val app = LocalApp.current
    Column(
        Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = VinylDimens.ScreenHorizontal).padding(top = 58.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Cover(t.album.picUrl, headCover(), RoundedCornerShape(10.dp), elevation = 24.dp)
        Text(t.name, Modifier.padding(top = 16.dp), color = vc.textPrimary, textAlign = TextAlign.Center,
            fontSize = 24.sp, lineHeight = 29.sp, fontWeight = FontWeight.Bold)
        val separator = artistSeparator
        val plain = TextLinkStyles(SpanStyle(color = vc.textPrimary))
        if (!t.episode) Text(buildAnnotatedString {
            t.artists.forEachIndexed { i, artist ->
                if (i > 0) append(separator)
                if (artist.id.isBlank()) append(artist.name) else {
                    withLink(LinkAnnotation.Clickable(artist.id, plain) { app.open(Page.Artist(artistUri(artist.id))) }) { append(artist.name) }
                }
            }
        }, Modifier.padding(vertical = 4.dp), color = vc.textPrimary, textAlign = TextAlign.Center, fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
        if (t.album.name.isNotBlank()) {
            Text(t.album.name, Modifier.clickable(enabled = t.album.id.isNotBlank()) { app.open(pageOf(t.album.id)) }.padding(vertical = 3.dp),
                color = vc.textSecondary, textAlign = TextAlign.Center, fontSize = 15.sp)
        }
        val meta = buildList {
            if (page.year > 0) add(page.year.toString())
            if (t.duration > 0) add(clock(t.duration))
            if (page.plays > 0) add(resources.getString(R.string.song_plays, NumberFormat.getIntegerInstance(Settings.locale).format(page.plays)))
        }
        Text(meta.joinToString(" · "), color = vc.textSecondary, textAlign = TextAlign.Center, fontSize = 13.sp)
        Row(Modifier.padding(top = 16.dp), horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically) {
            val playing = Vinyl.playback.playing && Vinyl.playback.track?.id == t.id
            CapsuleActionButton(
                label = resources.getString(if (playing) R.string.pause else R.string.play),
                icon = if (playing) Icons.Rounded.Pause else Icons.Rounded.PlayArrow,
                container = vc.pill, content = vc.onPill, modifier = Modifier.width(148.dp), enabled = !t.unplayable,
                onClick = {
                    if (Vinyl.playback.track?.id == t.id) Vinyl.togglePlay()
                    else app.play(queue, 0, shuffle = false, from = t.uri)
                },
            )
            if (t.episode) return@Row
            val liked = t.likeId in Vinyl.liked
            GlassDisc(if (liked) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                resources.getString(if (liked) R.string.unlike else R.string.like), if (liked) vc.accent else vc.textPrimary) {
                if (Vinyl.profile == null) app.signingIn = true else Vinyl.like(t, !liked)
            }
        }
        if (!t.episode) TextButton(onClick = { app.menu = TrackActions(t, panel = TrackActions.Panel.Credits) }) {
            Text(resources.getString(R.string.view_credits), color = vc.textPrimary, fontWeight = FontWeight.SemiBold)
        }
    }
}

@Composable
private fun SongLyrics(text: String) {
    val vc = LocalVinylColors.current
    var expanded by rememberSaveable { mutableStateOf(false) }
    var overflow by remember(text) { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 12.dp)
        .glass(RoundedCornerShape(20.dp), if (vc.dark) Color.White.copy(alpha = 0.1f) else null).padding(18.dp)) {
        Text(resources.getString(R.string.lyrics), color = vc.textPrimary, fontSize = 18.sp, fontWeight = FontWeight.Bold)
        Text(text, Modifier.padding(top = 10.dp), color = vc.textPrimary, fontSize = 17.sp, lineHeight = 26.sp,
            maxLines = if (expanded) Int.MAX_VALUE else 5, overflow = TextOverflow.Ellipsis,
            onTextLayout = { if (!expanded) overflow = it.hasVisualOverflow })
        if (expanded || overflow) TextButton(onClick = { expanded = !expanded }) {
            Text(resources.getString(if (expanded) R.string.collapse else R.string.show_more), color = vc.textPrimary)
        }
    }
}
