package dev.margbug.vinyl

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.DragHandle
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.delay

internal class RemovedSong(val uri: String, val track: Track, val after: String)

internal class PlaylistMoves {
    var busy by mutableStateOf(false)
        private set
    var removed by mutableStateOf<RemovedSong?>(null)
    var mock = false

    private fun edit(uri: String, change: suspend (Playlist) -> Unit) {
        if (busy) return
        val list = (Pages.loaded["tracks:$uri"] as? Remote.Ok)?.value as? Playlist ?: return
        if (list.owner.isBlank() || list.owner != Vinyl.profile?.userId || list.kind != "playlist") return
        busy = true
        Vinyl.runAction {
            try {
                change(list)
                if (!mock) Pages.drop(Vinyl.libraryKey())
            } finally {
                busy = false
            }
        }
    }

    fun move(uri: String, from: Int, to: Int) = edit(uri) { list ->
        val rows = list.tracks.toMutableList()
        if (from !in rows.indices || to !in rows.indices) return@edit
        val song = rows.removeAt(from)
        val uid = song.uid ?: return@edit
        rows.add(to, song)
        val after = if (to == 0) "" else rows[to - 1].uid ?: return@edit
        val key = "tracks:$uri"
        val preview = Remote.Ok(list.copy(tracks = rows))
        Pages.loaded[key] = preview
        try {
            if (!mock) io { Mobile.moveInPlaylist(uri, uid, after) }
        } catch (e: Exception) {
            if (Pages.loaded[key] === preview) Pages.loaded[key] = Remote.Ok(list)
            throw e
        }
    }

    fun remove(uri: String, song: Track) = edit(uri) { list ->
        val uid = song.uid ?: return@edit
        val at = list.tracks.indexOfFirst { it.uid == uid }
        if (at < 0) return@edit
        val after = if (at == 0) "" else list.tracks[at - 1].uid ?: return@edit
        if (!mock) io { Mobile.removeFromPlaylist(uri, uid) }
        val key = "tracks:$uri"
        if ((Pages.loaded[key] as? Remote.Ok)?.value === list) {
            val rows = list.tracks.toMutableList().apply { removeAt(at) }
            Pages.loaded[key] = Remote.Ok(list.copy(tracks = rows, trackCount = rows.size))
            removed = RemovedSong(uri, song, after)
        } else Pages.drop(key)
    }

    fun undo(item: RemovedSong) = edit(item.uri) { list ->
        if (mock) {
            val at = list.tracks.indexOfFirst { it.uid == item.after } + 1
            val rows = list.tracks.toMutableList().apply { add(at, item.track.copy(uid = java.util.UUID.randomUUID().toString())) }
            Pages.loaded["tracks:${item.uri}"] = Remote.Ok(list.copy(tracks = rows, trackCount = rows.size))
        } else {
            io { Mobile.putInPlaylist(item.uri, item.track.id, item.after) }
            Pages.drop("tracks:${item.uri}")
        }
        removed = null
    }
}

@Composable
internal fun BoxScope.UndoRemoval(uri: String, moves: PlaylistMoves) {
    val item = moves.removed?.takeIf { it.uri == uri } ?: return
    val vc = LocalVinylColors.current
    LaunchedEffect(item) {
        delay(7000)
        if (moves.removed === item) moves.removed = null
    }
    Row(Modifier.align(Alignment.BottomCenter).padding(bottom = LocalDockHeight.current + 12.dp)
        .glass(RoundedCornerShape(22.dp), vc.surfaceElevated).padding(horizontal = 14.dp),
        verticalAlignment = Alignment.CenterVertically) {
        Text(resources.getString(R.string.list_removed), color = vc.textPrimary)
        TextButton(onClick = { moves.undo(item) }, enabled = !moves.busy) {
            Text(resources.getString(R.string.list_undo), color = vc.accent)
        }
    }
}

private val HandleWidth = 42.dp

internal class SongDrag(val state: LazyListState, val first: Int, val count: Int) {
    var source by mutableIntStateOf(-1)
    var y by mutableFloatStateOf(0f)
    val target by derivedStateOf {
        val info = state.layoutInfo
        val row = info.visibleItemsInfo.minByOrNull {
            kotlin.math.abs(it.offset + info.beforeContentPadding + it.size / 2 - y)
        }
        ((row?.index ?: first) - first).coerceIn(0, count - 1)
    }
}

@Composable
internal fun rememberSongDrag(state: LazyListState, first: Int, count: Int): SongDrag? {
    if (count < 2) return null
    val drag = remember(state, first, count) { SongDrag(state, first, count) }
    val edge = with(LocalDensity.current) { 68.dp.toPx() }
    val dock = with(LocalDensity.current) { LocalDockHeight.current.toPx() }
    LaunchedEffect(drag, drag.source, edge, dock) {
        if (drag.source < 0) return@LaunchedEffect
        while (true) {
            withFrameNanos { }
            val bottom = state.layoutInfo.viewportSize.height - dock
            val delta = when {
                drag.y < edge -> drag.y - edge
                drag.y > bottom - edge -> drag.y - bottom + edge
                else -> 0f
            }
            if (delta != 0f) state.scrollBy(delta.coerceIn(-edge, edge) * 0.22f)
        }
    }
    return drag
}

// Keep the pointer on the list even when the original handle leaves composition.
@Composable
internal fun Modifier.songDrag(drag: SongDrag?, drop: (Int, Int) -> Unit): Modifier {
    if (drag == null) return this
    val layoutDirection = LocalLayoutDirection.current
    return pointerInput(drag, layoutDirection) {
        awaitEachGesture {
            val down = awaitFirstDown(requireUnconsumed = false, pass = PointerEventPass.Initial)
            val x = if (layoutDirection == LayoutDirection.Ltr) size.width - down.position.x else down.position.x
            if (x > HandleWidth.toPx()) return@awaitEachGesture
            val info = drag.state.layoutInfo
            val y = down.position.y - info.beforeContentPadding
            val row = info.visibleItemsInfo.firstOrNull { y >= it.offset && y < it.offset + it.size } ?: return@awaitEachGesture
            val from = row.index - drag.first
            if (from !in 0 until drag.count) return@awaitEachGesture
            down.consume()
            drag.y = down.position.y
            try {
                while (true) {
                    val change = awaitPointerEvent(PointerEventPass.Initial).changes.firstOrNull { it.id == down.id } ?: break
                    if (change.isConsumed) break
                    change.consume()
                    if (drag.source < 0) {
                        if (!change.pressed) break
                        if (kotlin.math.abs(change.position.y - down.position.y) < viewConfiguration.touchSlop) continue
                        drag.source = from
                    }
                    drag.y = change.position.y
                    if (!change.pressed) {
                        val to = drag.target
                        if (to != from) drop(from, to)
                        break
                    }
                }
            } finally {
                drag.source = -1
            }
        }
    }
}

@Composable
internal fun MovableSong(drag: SongDrag?, index: Int, content: @Composable () -> Unit) {
    if (drag == null) return content()
    val vc = LocalVinylColors.current
    val moving = drag.source >= 0
    val target = moving && drag.target == index
    Box {
        Row(Modifier.fillMaxWidth().then(if (drag.source == index) Modifier.background(vc.glassPillActive) else Modifier),
            verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.weight(1f)) { content() }
            Icon(Icons.Rounded.DragHandle, resources.getString(R.string.list_move), Modifier.width(HandleWidth), tint = vc.textSecondary)
        }
        if (target) Spacer(Modifier.align(if (index > drag.source) Alignment.BottomCenter else Alignment.TopCenter)
            .fillMaxWidth().height(2.dp).background(vc.accent))
    }
}
