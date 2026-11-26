package dev.margbug.vinyl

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
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.Repeat
import androidx.compose.material.icons.rounded.RepeatOne
import androidx.compose.material.icons.rounded.Shuffle
import androidx.compose.material.icons.rounded.SkipNext
import androidx.compose.material.icons.rounded.SkipPrevious
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Slider
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.margbug.vinyl.mobile.Mobile

private enum class View(val label: String) { Cover("封面"), Lyrics("歌词"), Queue("队列") }

// NowPlaying is what plays, full screen: its cover, lyrics or the queue,
// where it is, and every key.
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NowPlaying() {
    val app = LocalApp.current
    val p = Vinyl.playback
    val t = p.track
    var view by rememberSaveable { mutableStateOf(View.Cover) }
    Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Column(
            Modifier.fillMaxSize()
                .background(Brush.verticalGradient(listOf(Color(0xFF2A3A33), MaterialTheme.colorScheme.background)))
                .statusBarsPadding().navigationBarsPadding()
                .padding(horizontal = 20.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                IconButton(onClick = { app.nowPlaying = false }) { Icon(Icons.Rounded.KeyboardArrowDown, "收起") }
                Text(
                    if (p.radio.isNotEmpty()) "电台 · ${p.radio}" else "正在播放",
                    style = MaterialTheme.typography.titleSmall, textAlign = TextAlign.Center,
                    maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f),
                )
                IconButton(enabled = t != null, onClick = { app.menu = t }) { Icon(Icons.Rounded.MoreVert, "更多") }
            }
            if (t == null) return@Column
            SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth().padding(vertical = 8.dp)) {
                View.entries.forEachIndexed { i, v ->
                    SegmentedButton(
                        selected = view == v, onClick = { view = v },
                        shape = SegmentedButtonDefaults.itemShape(i, View.entries.size),
                    ) { Text(v.label) }
                }
            }
            Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                when (view) {
                    View.Cover -> Cover(t.album.picUrl.replace("ab67616d00004851", "ab67616d0000b273"), 340.dp, RoundedCornerShape(12.dp), Modifier.aspectRatio(1f))
                    View.Lyrics -> LyricsView(p)
                    View.Queue -> QueueView()
                }
            }
            Row(Modifier.padding(top = 16.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(t.name, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text(
                        if (t.episode) t.album.name else t.artistNames,
                        color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.clickable {
                            if (t.episode) app.open(pageOf(t.album.id))
                            else t.artists.firstOrNull()?.let { app.open(Page.Artist(artistUri(it.id))) }
                        },
                    )
                }
                if (!t.episode) {
                    val liked = t.likeId in Vinyl.liked
                    IconButton(onClick = { Vinyl.like(t, !liked) }) {
                        Icon(
                            if (liked) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder, if (liked) "取消喜欢" else "喜欢",
                            tint = if (liked) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                        )
                    }
                }
            }
            if (p.error.isNotEmpty()) Text(p.error, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
            Seeker(p)
            Row(
                Modifier.fillMaxWidth().padding(bottom = 8.dp),
                horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically,
            ) {
                val on = MaterialTheme.colorScheme.primary
                val off = MaterialTheme.colorScheme.onSurface
                IconButton(onClick = { Mobile.toggleShuffle(); Vinyl.reread() }) {
                    Icon(Icons.Rounded.Shuffle, if (p.shuffle) "关闭随机播放" else "随机播放", tint = if (p.shuffle) on else off)
                }
                IconButton(onClick = { Vinyl.prev() }, modifier = Modifier.size(56.dp)) { Icon(Icons.Rounded.SkipPrevious, "上一首", Modifier.size(36.dp)) }
                PlayButton(p, Modifier.size(72.dp), filled = true)
                IconButton(onClick = { Vinyl.next() }, modifier = Modifier.size(56.dp)) { Icon(Icons.Rounded.SkipNext, "下一首", Modifier.size(36.dp)) }
                IconButton(onClick = { Mobile.cycleRepeat(); Vinyl.reread() }) {
                    Icon(
                        if (p.repeat == 2) Icons.Rounded.RepeatOne else Icons.Rounded.Repeat,
                        when (p.repeat) { 1 -> "列表循环"; 2 -> "单曲循环"; else -> "不循环" },
                        tint = if (p.repeat != 0) on else off,
                    )
                }
            }
            if (p.radio.isNotEmpty()) {
                TextButton(onClick = { Mobile.endRadio(); Vinyl.reread() }, modifier = Modifier.align(Alignment.CenterHorizontally)) {
                    Text("结束电台")
                }
            }
        }
    }
}

fun artistUri(id: String) = if (id.startsWith("spotify:")) id else "spotify:artist:$id"

// Seeker is where the track is, which the listener drags to move it.
@Composable
private fun Seeker(p: Playback) {
    var dragging by remember { mutableStateOf<Float?>(null) }
    val duration = p.durationMs.coerceAtLeast(1)
    val at = dragging ?: (p.positionMs.toFloat() / duration).coerceIn(0f, 1f)
    Slider(
        value = at,
        onValueChange = { dragging = it },
        onValueChangeFinished = {
            dragging?.let { Vinyl.seek((it * duration).toLong()) }
            dragging = null
        },
        modifier = Modifier.semantics { contentDescription = "进度" },
    )
    Row(Modifier.fillMaxWidth()) {
        Text(clock((at * duration).toLong()), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.weight(1f))
        Text(clock(p.durationMs), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

// LyricsView follows the song with its lyrics: the line sung stands out,
// and tapped, a line is where the song goes.
@Composable
private fun LyricsView(p: Playback) {
    val l = Vinyl.lyrics
    if (l.lines.isEmpty()) {
        Text(if (p.lyrics) "这首歌没有歌词" else "歌词加载中…", color = MaterialTheme.colorScheme.onSurfaceVariant)
        return
    }
    val current = if (l.synced) l.lines.indexOfLast { it.at <= p.positionMs } else -1
    val list = rememberLazyListState()
    LaunchedEffect(current) {
        if (current >= 0 && !list.isScrollInProgress) list.animateScrollToItem(current, -300)
    }
    LazyColumn(Modifier.fillMaxSize(), state = list, contentPadding = PaddingValues(vertical = 120.dp)) {
        itemsIndexed(l.lines) { i, line ->
            val now = i == current
            Column(
                Modifier.fillMaxWidth()
                    .clickable(enabled = l.synced) { Vinyl.seek(line.at) }
                    .padding(vertical = 8.dp),
            ) {
                Text(
                    line.text.ifEmpty { "♪" },
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = if (now) FontWeight.Bold else FontWeight.Normal,
                    color = if (now || !l.synced) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurface.copy(alpha = 0.45f),
                )
                if (line.translation.isNotEmpty()) {
                    Text(line.translation, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
    }
}

// QueueView lists the tracks in the order they play: tapped, one plays.
@Composable
private fun QueueView() {
    val q = Vinyl.queue
    val list = rememberLazyListState()
    LaunchedEffect(Unit) { if (q.at > 0) list.scrollToItem(q.at) }
    LazyColumn(Modifier.fillMaxSize(), state = list) {
        itemsIndexed(q.tracks, key = { k, t -> "$k:${t.id}" }) { k, t ->
            val now = k == q.at
            Row(
                Modifier.fillMaxWidth().clickable { Vinyl.jumpTo(k) }.padding(vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Cover(t.album.picUrl, 44.dp)
                Column(Modifier.weight(1f).padding(start = 12.dp)) {
                    Text(
                        t.name, maxLines = 1, overflow = TextOverflow.Ellipsis,
                        color = if (now) MaterialTheme.colorScheme.primary else if (k < q.at) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface,
                        fontWeight = if (now) FontWeight.Bold else FontWeight.Normal,
                    )
                    Text(t.artistNames, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
        if (q.tracks.isEmpty()) item { Spacer(Modifier.height(1.dp)) }
    }
}
