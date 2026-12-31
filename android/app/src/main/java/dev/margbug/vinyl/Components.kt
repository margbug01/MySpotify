package dev.margbug.vinyl

import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.withStyle
import dev.margbug.vinyl.Settings.resources
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.GraphicEq
import androidx.compose.material.icons.rounded.MoreHoriz
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlin.coroutines.cancellation.CancellationException
import dev.margbug.vinyl.mobile.Mobile
import coil3.compose.AsyncImage
import coil3.request.ImageRequest

// Remote is what a page asks Go for: on its way, in, or failed.
sealed interface Remote<out T> {
    data object Loading : Remote<Nothing>
    data class Ok<T>(val value: T) : Remote<T>
    data class Failed(val message: String) : Remote<Nothing>
}

// Pages keeps what pages loaded, so that going back to one shows it at once
// rather than asking again; drop has one asked for again.
object Pages {
    val loaded = mutableStateMapOf<String, Remote<Any?>>()
    var network by mutableIntStateOf(0)
        private set

    fun networkChanged() {
        Mobile.networkChanged()
        invalidate()
    }

    fun invalidate() {
        network++
        loaded.clear()
    }

    fun drop(key: String) = loaded.remove(key)
}

// remote loads what fetch returns, once for key, kept in Pages.
@Suppress("UNCHECKED_CAST")
@Composable
fun <T> remote(key: String, fetch: suspend () -> T): Remote<T> {
    val got = Pages.loaded[key]
    if (got == null) {
        LaunchedEffect(key, Pages.network) { load(key, fetch) }
    }
    return (got ?: Remote.Loading) as Remote<T>
}

// load keeps what fetch returns under key. Several views may ask for the same
// key at once: the first answer is kept and the others are cancelled, which is
// not a failure to keep over it.
internal suspend fun <T> load(key: String, fetch: suspend () -> T) {
    val network = Pages.network
    val result = try {
        Remote.Ok(readRemote(fetch))
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Remote.Failed(e.userMessage())
    }
    if (network == Pages.network) Pages.loaded[key] = result
}

// Loaded shows what remote has: a spinner, the error with a way to try
// again, or content.
@Composable
fun <T> Loaded(key: String, r: Remote<T>, content: @Composable (T) -> Unit) {
    val vc = LocalVinylColors.current
    when (r) {
        is Remote.Ok -> content(r.value)
        Remote.Loading -> Box(Modifier.fillMaxSize().padding(top = 64.dp), contentAlignment = Alignment.TopCenter) {
            CircularProgressIndicator(color = vc.accent, strokeWidth = 2.5.dp)
        }
        is Remote.Failed -> LoadError(r.message) { Pages.drop(key) }
    }
}

@Composable
fun LoadError(message: String, retry: () -> Unit) {
    val vc = LocalVinylColors.current
    Column(
        Modifier.fillMaxWidth().padding(32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(message, color = vc.error, textAlign = TextAlign.Center)
        Spacer(Modifier.height(12.dp))
        OutlinedButton(onClick = retry) { Text(resources.getString(R.string.retry), color = vc.accent) }
    }
}

// Cover renders an LP-sleeve-styled cover with optional hairline border, shadow,
// and placeholderMemoryCacheKey to prevent flicker during shared-element transitions.
@Composable
fun Cover(
    url: String,
    size: Dp,
    shape: Shape = RoundedCornerShape(VinylDimens.SleeveRadius),
    modifier: Modifier = Modifier,
    elevation: Dp = 0.dp,
    shadowColor: Color = Color.Black,
    placeholderUrl: String? = null,
) {
    val vc = LocalVinylColors.current
    val context = LocalContext.current
    val request = if (url.isEmpty()) {
        null
    } else if (placeholderUrl != null && placeholderUrl.isNotEmpty()) {
        ImageRequest.Builder(context)
            .data(url)
            .placeholderMemoryCacheKey(placeholderUrl)
            .build()
    } else {
        url
    }
    AsyncImage(
        model = request,
        contentDescription = null,
        contentScale = ContentScale.Crop,
        modifier = modifier
            .size(size)
            .then(
                if (elevation > 0.dp) {
                    Modifier.shadow(elevation, shape, ambientColor = shadowColor, spotColor = shadowColor)
                } else Modifier
            )
            .clip(shape)
            .background(vc.surface)
            .border(0.5.dp, vc.hairline, shape),
    )
}

// CoverFill fills its container aspect box (e.g. responsive 2-column grid / Now Playing).
@Composable
fun CoverFill(
    url: String,
    shape: Shape = RoundedCornerShape(VinylDimens.SleeveRadius),
    modifier: Modifier = Modifier,
    elevation: Dp = 0.dp,
    shadowColor: Color = Color.Black,
    placeholderUrl: String? = null,
) {
    val vc = LocalVinylColors.current
    val context = LocalContext.current
    val request = if (url.isEmpty()) {
        null
    } else if (placeholderUrl != null && placeholderUrl.isNotEmpty()) {
        ImageRequest.Builder(context)
            .data(url)
            .placeholderMemoryCacheKey(placeholderUrl)
            .build()
    } else {
        url
    }
    AsyncImage(
        model = request,
        contentDescription = null,
        contentScale = ContentScale.Crop,
        modifier = modifier
            .then(
                if (elevation > 0.dp) {
                    Modifier.shadow(elevation, shape, ambientColor = shadowColor, spotColor = shadowColor)
                } else Modifier
            )
            .clip(shape)
            .background(vc.surface)
            .border(0.5.dp, vc.hairline, shape),
    )
}

// Avatar is the listener's picture, or the first letter of their name on
// the colour Spotify gives them where they have none.
@Composable
fun Avatar(p: Profile, size: Dp) {
    val vc = LocalVinylColors.current
    if (p.avatarUrl.isNotEmpty()) {
        Cover(p.avatarUrl, size, CircleShape)
        return
    }
    val bg = if (p.avatarColor != 0) Color(0xFF000000.toInt() or p.avatarColor) else vc.accent
    Box(
        Modifier
            .size(size)
            .clip(CircleShape)
            .background(bg)
            .border(1.dp, vc.hairline, CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            p.name.take(1).uppercase(),
            color = if (bg.luminance() > 0.5f) Color.Black else Color.White,
            fontWeight = FontWeight.Bold,
            style = if (size > 48.dp) MaterialTheme.typography.headlineMedium else MaterialTheme.typography.bodyMedium,
        )
    }
}

private fun Color.luminance() = 0.2126f * red + 0.7152f * green + 0.0722f * blue

@Composable
fun SectionTitle(text: String, showChevron: Boolean = false, above: Dp = 24.dp, below: Dp = 10.dp, onClick: (() -> Unit)? = null) {
    val vc = LocalVinylColors.current
    Row(
        Modifier
            .fillMaxWidth()
            .then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier)
            .padding(start = VinylDimens.ScreenHorizontal, end = VinylDimens.ScreenHorizontal, top = above, bottom = below),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text,
            style = MaterialTheme.typography.titleLarge,
            color = vc.textPrimary,
            modifier = Modifier.weight(1f, fill = false),
        )
        if (showChevron) {
            Icon(Icons.Rounded.ChevronRight, null, tint = vc.textSecondary, modifier = Modifier.size(22.dp))
        }
    }
}

// TrackRow is a song or an episode in a list: tapped it plays, long-pressed (with
// haptic feedback) or via ⋯ it opens TrackMenu. On an album's page its own
// artists go without saying, and so does the concert it is of.
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun TrackRow(
    t: Track,
    number: Int? = null,
    showCover: Boolean = true,
    showDivider: Boolean = true,
    playlist: String? = null,
    album: Playlist? = null,
    onPlay: () -> Unit,
) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val haptic = LocalHapticFeedback.current
    val current = Vinyl.playback.track?.id == t.id
    val dim = if (t.unplayable) 0.38f else 1f
    val by = when {
        t.episode -> listOfNotNull(t.releaseDate, clock(t.duration)).joinToString(" · ")
        album != null && t.artists.map { it.name }.toSet() == album.artists.map { it.name }.toSet() -> ""
        else -> t.artistNames
    }
    val liked = t.likeId in Vinyl.liked

    Column(Modifier.fillMaxWidth()) {
        Row(
            Modifier
                .fillMaxWidth()
                .combinedClickable(
                    enabled = !t.unplayable,
                    onClick = onPlay,
                    onLongClick = {
                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        app.menu = TrackActions(t, playlist)
                    },
                )
                .padding(start = VinylDimens.ScreenHorizontal, end = 8.dp, top = 5.dp, bottom = 5.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (number != null) {
                Box(Modifier.width(28.dp), contentAlignment = Alignment.CenterStart) {
                    if (current) {
                        Icon(Icons.Rounded.GraphicEq, null, tint = vc.accent, modifier = Modifier.size(18.dp))
                    } else {
                        Text(
                            formatCount(number),
                            fontSize = 14.sp,
                            color = vc.textSecondary,
                        )
                    }
                }
            }
            if (showCover) {
                Cover(t.album.picUrl, 44.dp, RoundedCornerShape(VinylDimens.SleeveRadius))
                Spacer(Modifier.width(12.dp))
            }
            Column(Modifier.weight(1f)) {
                val title = if (album != null) displayTrackTitle(t.name, album.name) else TrackTitle(t.name)
                Text(
                    buildAnnotatedString {
                        append(title.name)
                        if (title.live) withStyle(SpanStyle(color = vc.textSecondary.copy(alpha = vc.textSecondary.alpha * dim), fontWeight = FontWeight.Normal)) { append(" (Live)") }
                    },
                    fontSize = 16.sp,
                    fontWeight = if (current) FontWeight.SemiBold else FontWeight.Normal,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    color = if (current) vc.accent else vc.textPrimary.copy(alpha = dim),
                )
                if (by.isNotEmpty()) Row(verticalAlignment = Alignment.CenterVertically) {
                    if (liked) {
                        LikedMark()
                        Spacer(Modifier.width(4.dp))
                    }
                    Text(
                        by,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        fontSize = 13.sp,
                        color = vc.textSecondary.copy(alpha = vc.textSecondary.alpha * dim),
                    )
                }
            }
            if (by.isEmpty() && liked) LikedMark()
            if (t.video) VideoMark(t.episode)
            if (!t.episode && t.duration > 0) {
                Text(
                    clock(t.duration),
                    fontSize = 13.sp,
                    color = vc.textSecondary,
                    modifier = Modifier.padding(start = 8.dp),
                )
            }
            IconButton(
                onClick = { app.menu = TrackActions(t, playlist) },
                modifier = Modifier.size(38.dp),
            ) {
                Icon(Icons.Rounded.MoreHoriz, resources.getString(R.string.more), tint = vc.textSecondary, modifier = Modifier.size(20.dp))
            }
        }
        if (showDivider) {
            val startIndent = when {
                showCover && number != null -> VinylDimens.ScreenHorizontal + 28.dp + 56.dp
                showCover -> VinylDimens.ScreenHorizontal + 56.dp
                number != null -> VinylDimens.ScreenHorizontal + 28.dp
                else -> VinylDimens.ScreenHorizontal
            }
            HorizontalDivider(
                modifier = Modifier.padding(start = startIndent, end = VinylDimens.ScreenHorizontal),
                thickness = 0.5.dp,
                color = vc.divider,
            )
        }
    }
}

@Composable
private fun LikedMark() =
    Icon(Icons.Rounded.Favorite, resources.getString(R.string.liked), tint = LocalVinylColors.current.accent, modifier = Modifier.size(12.dp))

// Card is an LP-sleeve card for a playlist, album, artist or podcast in a horizontal rail.
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Card(title: String, subtitle: String, image: String, round: Boolean = false, onClick: () -> Unit) {
    val vc = LocalVinylColors.current
    Column(
        Modifier
            .width(150.dp)
            .press(onClick = onClick)
            .clip(RoundedCornerShape(8.dp))
            .padding(2.dp),
        horizontalAlignment = if (round) Alignment.CenterHorizontally else Alignment.Start,
    ) {
        Cover(
            url = image,
            size = 146.dp,
            shape = if (round) CircleShape else RoundedCornerShape(VinylDimens.SleeveRadius),
            elevation = if (vc.dark) 6.dp else 8.dp,
            shadowColor = if (vc.dark) Color.Black else Color(0x4022180E),
        )
        Spacer(Modifier.height(7.dp))
        Text(
            title,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            fontSize = 14.sp,
            fontWeight = FontWeight.Medium,
            color = vc.textPrimary,
            textAlign = if (round) TextAlign.Center else TextAlign.Start,
        )
        if (subtitle.isNotEmpty()) {
            Text(
                subtitle,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                fontSize = 12.sp,
                color = vc.textSecondary,
                textAlign = if (round) TextAlign.Center else TextAlign.Start,
            )
        }
    }
}

// cards lays out a titled row of playlists, albums or podcasts.
fun LazyListScope.cards(title: String, lists: List<Playlist>, open: (Playlist) -> Unit) {
    if (lists.isEmpty()) return
    item(key = "title:$title") { SectionTitle(title) }
    item(key = "row:$title") {
        LazyRow(contentPadding = PaddingValues(horizontal = VinylDimens.ScreenHorizontal), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            items(lists.distinctBy { it.uri }, key = { it.uri }) { p -> Card(p.name, p.byline, p.cover) { open(p) } }
        }
    }
}

fun LazyListScope.artistCards(title: String, artists: List<ArtistCard>, open: (ArtistCard) -> Unit) {
    if (artists.isEmpty()) return
    item(key = "title:$title") { SectionTitle(title) }
    item(key = "row:$title") {
        LazyRow(contentPadding = PaddingValues(horizontal = VinylDimens.ScreenHorizontal), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            items(artists.distinctBy { it.uri }, key = { it.uri }) { a -> Card(a.name, resources.getString(R.string.artist), a.avatar, round = true) { open(a) } }
        }
    }
}

// Spinner is a small one, for a button whose action is on its way.
@Composable
fun Spinner(color: Color = LocalVinylColors.current.accent) =
    CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp, color = color)
