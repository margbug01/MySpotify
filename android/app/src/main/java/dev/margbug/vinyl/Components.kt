package dev.margbug.vinyl

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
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
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.GraphicEq
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage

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
    fun drop(key: String) = loaded.remove(key)
}

// remote loads what fetch returns, once for key, kept in Pages.
@Suppress("UNCHECKED_CAST")
@Composable
fun <T> remote(key: String, fetch: suspend () -> T): Remote<T> {
    val got = Pages.loaded[key]
    // Until it is in: dropped, it is asked for again.
    if (got == null) {
        LaunchedEffect(key) {
            Pages.loaded[key] = try {
                Remote.Ok(fetch())
            } catch (e: Exception) {
                Remote.Failed(e.message ?: e.toString())
            }
        }
    }
    return (got ?: Remote.Loading) as Remote<T>
}

// Loaded shows what remote has: a spinner, the error with a way to try
// again, or content.
@Composable
fun <T> Loaded(key: String, r: Remote<T>, content: @Composable (T) -> Unit) {
    when (r) {
        is Remote.Ok -> content(r.value)
        Remote.Loading -> Box(Modifier.fillMaxSize().padding(48.dp), contentAlignment = Alignment.TopCenter) {
            CircularProgressIndicator()
        }
        is Remote.Failed -> Column(
            Modifier.fillMaxWidth().padding(32.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text("加载失败：${r.message}", color = MaterialTheme.colorScheme.error, textAlign = TextAlign.Center)
            Spacer(Modifier.height(12.dp))
            OutlinedButton(onClick = { Pages.drop(key) }) { Text("重试") }
        }
    }
}

@Composable
fun Cover(url: String, size: Dp, shape: Shape = RoundedCornerShape(6.dp), modifier: Modifier = Modifier) {
    AsyncImage(
        model = url.ifEmpty { null },
        contentDescription = null,
        contentScale = ContentScale.Crop,
        modifier = modifier.size(size).clip(shape).background(MaterialTheme.colorScheme.surfaceVariant),
    )
}

// Avatar is the listener's picture, or the first letter of their name on
// the colour Spotify gives them where they have none.
@Composable
fun Avatar(p: Profile, size: Dp) {
    if (p.avatarUrl.isNotEmpty()) {
        Cover(p.avatarUrl, size, CircleShape)
        return
    }
    val bg = if (p.avatarColor != 0) Color(0xFF000000.toInt() or p.avatarColor) else MaterialTheme.colorScheme.primary
    Box(Modifier.size(size).clip(CircleShape).background(bg), contentAlignment = Alignment.Center) {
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
fun SectionTitle(text: String) {
    Text(
        text, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold,
        modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 20.dp, bottom = 8.dp),
    )
}

// TrackRow is a song or an episode in a list: tapped it plays, held (or its
// ⋮) it offers what else can be done with it.
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun TrackRow(t: Track, number: Int? = null, showCover: Boolean = true, onPlay: () -> Unit) {
    val app = LocalApp.current
    val current = Vinyl.playback.track?.id == t.id
    val dim = if (t.unplayable) 0.4f else 1f
    Row(
        Modifier.fillMaxWidth()
            .combinedClickable(enabled = !t.unplayable, onClick = onPlay, onLongClick = { app.menu = t })
            .padding(start = 16.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (number != null) {
            Box(Modifier.width(28.dp), contentAlignment = Alignment.CenterStart) {
                if (current) {
                    Icon(Icons.Rounded.GraphicEq, null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(18.dp))
                } else {
                    Text("$number", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
        if (showCover) {
            Cover(t.album.picUrl, 48.dp)
            Spacer(Modifier.width(12.dp))
        }
        Column(Modifier.weight(1f)) {
            Text(
                t.name, maxLines = 1, overflow = TextOverflow.Ellipsis,
                color = if (current) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onBackground.copy(alpha = dim),
            )
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (t.likeId in Vinyl.liked) {
                    Icon(Icons.Rounded.Favorite, "已喜欢", tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(12.dp))
                    Spacer(Modifier.width(4.dp))
                }
                Text(
                    if (t.episode) listOfNotNull(t.released, clock(t.duration)).joinToString(" · ") else t.artistNames,
                    maxLines = 1, overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = dim),
                )
            }
        }
        if (!t.episode) {
            Text(clock(t.duration), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        IconButton(onClick = { app.menu = t }) { Icon(Icons.Rounded.MoreVert, "更多") }
    }
}

// Card is a playlist, an album, an artist or a podcast in a row of them.
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Card(title: String, subtitle: String, image: String, round: Boolean = false, onClick: () -> Unit) {
    Column(
        Modifier.width(140.dp).clip(RoundedCornerShape(8.dp)).combinedClickable(onClick = onClick).padding(4.dp),
        horizontalAlignment = if (round) Alignment.CenterHorizontally else Alignment.Start,
    ) {
        Cover(image, 132.dp, if (round) CircleShape else RoundedCornerShape(8.dp))
        Spacer(Modifier.height(6.dp))
        Text(title, maxLines = 2, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
        if (subtitle.isNotEmpty()) {
            Text(subtitle, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

// cards lays out a titled row of playlists, albums or podcasts.
fun LazyListScope.cards(title: String, lists: List<Playlist>, open: (Playlist) -> Unit) {
    if (lists.isEmpty()) return
    item(key = "title:$title") { SectionTitle(title) }
    item(key = "row:$title") {
        LazyRow(contentPadding = PaddingValues(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            items(lists.distinctBy { it.uri }, key = { it.uri }) { p -> Card(p.name, p.byline, p.cover) { open(p) } }
        }
    }
}

fun LazyListScope.artistCards(title: String, artists: List<ArtistCard>, open: (ArtistCard) -> Unit) {
    if (artists.isEmpty()) return
    item(key = "title:$title") { SectionTitle(title) }
    item(key = "row:$title") {
        LazyRow(contentPadding = PaddingValues(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            items(artists.distinctBy { it.uri }, key = { it.uri }) { a -> Card(a.name, "艺人", a.avatar, round = true) { open(a) } }
        }
    }
}

// Spinner is a small one, for a button whose action is on its way.
@Composable
fun Spinner() = CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
