package dev.margbug.vinyl

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.Settings.resources
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

internal enum class TrackOrder(val label: Int) {
    Original(R.string.list_original), Title(R.string.list_title), Artist(R.string.list_artist),
    Album(R.string.list_album), Duration(R.string.list_duration)
}

internal class TrackView(val tracks: List<Track>, val numbers: List<Int>? = null, album: Boolean = false) {
    val parts = if (album) discs(tracks) else listOf(Disc(0, 0, tracks))
}

internal class TrackIndex(tracks: List<Track>, albumName: String = "") {
    private class Entry(val track: Track, val number: Int, albumName: String) {
        val title = track.name.lowercase()
        val artist = track.artists.firstOrNull()?.name.orEmpty().lowercase()
        val album = track.album.name.ifEmpty { albumName }.lowercase()
        val artists = track.artists.joinToString("\u0000") { it.name.lowercase() }
    }

    private val entries by lazy { tracks.mapIndexed { i, t -> Entry(t, i + 1, albumName) } }
    private val orders = mutableMapOf<Pair<TrackOrder, Boolean>, List<Entry>>()

    @Synchronized
    fun select(query: String, order: TrackOrder, descending: Boolean): TrackView {
        val sorted = orders.getOrPut(order to descending) {
            val rows = entries
            val comparator = when (order) {
                TrackOrder.Original -> null
                TrackOrder.Title -> compareBy<Entry> { it.title }
                TrackOrder.Artist -> compareBy<Entry> { it.artist }
                TrackOrder.Album -> compareBy<Entry> { it.album }
                TrackOrder.Duration -> compareBy<Entry> { it.track.duration }
            }
            when {
                comparator == null -> rows
                descending -> rows.sortedWith(comparator.reversed())
                else -> rows.sortedWith(comparator)
            }
        }
        val words = query.lowercase().split(Regex("[\\s\\p{Z}]+")).filter { it.isNotEmpty() }
        val visible = if (words.isEmpty()) sorted else sorted.filter { row ->
            words.all { it in row.title || it in row.artists || it in row.album }
        }
        return TrackView(visible.map { it.track }, visible.map { it.number })
    }
}

internal class TrackFilter {
    var text by mutableStateOf("")
    var order by mutableStateOf(TrackOrder.Original)
    var descending by mutableStateOf(false)
    val original get() = text.isEmpty() && order == TrackOrder.Original && !descending
}

@Composable
internal fun rememberTrackFilter(uri: String) = rememberSaveable(uri, saver = androidx.compose.runtime.saveable.listSaver<TrackFilter, Any>(
    save = { listOf(it.text, it.order.name, it.descending) },
    restore = { values -> TrackFilter().apply {
        text = values[0] as String
        order = TrackOrder.valueOf(values[1] as String)
        descending = values[2] as Boolean
    } },
)) { TrackFilter() }

@Composable
internal fun TrackFilter.view(tracks: List<Track>, albumName: String?): TrackView {
    val base = remember(tracks, albumName) { TrackView(tracks, album = albumName != null) }
    val index = remember(base) { TrackIndex(tracks, albumName.orEmpty()) }
    if (original) return base
    val query = text
    val sort = order
    val reverse = descending
    var result by remember(index) { mutableStateOf(TrackView(emptyList())) }
    LaunchedEffect(index, query, sort, reverse) {
        result = withContext(Dispatchers.Default) { index.select(query, sort, reverse) }
    }
    return result
}

@Composable
internal fun TrackTools(filter: TrackFilter) {
    val vc = LocalVinylColors.current
    var open by remember { mutableStateOf(false) }
    Row(Modifier.fillMaxWidth().padding(top = 14.dp), verticalAlignment = Alignment.CenterVertically) {
        Row(Modifier.weight(1f).glass(CircleShape).heightIn(min = 44.dp).padding(horizontal = 12.dp),
            verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Rounded.Search, null, Modifier.size(19.dp), tint = vc.textSecondary)
            val hint = resources.getString(R.string.list_filter)
            BasicTextField(filter.text, { filter.text = it },
                modifier = Modifier.weight(1f).padding(horizontal = 6.dp).semantics { contentDescription = hint },
                singleLine = true, textStyle = TextStyle(color = vc.textPrimary, fontSize = 15.sp),
                cursorBrush = SolidColor(vc.accent), decorationBox = { field ->
                    Box(contentAlignment = Alignment.CenterStart) {
                        if (filter.text.isEmpty()) Text(hint, color = vc.textSecondary, fontSize = 15.sp, maxLines = 1)
                        field()
                    }
                })
            if (filter.text.isNotEmpty()) IconButton({ filter.text = "" }, Modifier.size(30.dp)) {
                Icon(Icons.Rounded.Close, resources.getString(R.string.clear), tint = vc.textSecondary)
            }
        }
        Spacer(Modifier.width(10.dp))
        Box {
            val active = filter.order != TrackOrder.Original || filter.descending
            GlassDisc(Icons.Rounded.SwapVert, resources.getString(R.string.list_sort), if (active) vc.accent else vc.textPrimary) { open = true }
            DropdownMenu(open, { open = false }, shape = RoundedCornerShape(20.dp), containerColor = vc.surfaceElevated) {
                TrackOrder.entries.forEach { order ->
                    DropdownMenuItem(text = { Text(resources.getString(order.label), color = vc.textPrimary) },
                        trailingIcon = { if (filter.order == order) Icon(Icons.Rounded.Check, null, tint = vc.accent) },
                        onClick = {
                            filter.order = order
                            if (order == TrackOrder.Original) filter.descending = false
                            open = false
                        })
                }
                HorizontalDivider(color = vc.hairline)
                DropdownMenuItem(enabled = filter.order != TrackOrder.Original,
                    text = { Text(resources.getString(R.string.list_desc), color = if (active) vc.textPrimary else vc.textSecondary) },
                    trailingIcon = { if (filter.descending) Icon(Icons.Rounded.Check, null, tint = vc.accent) },
                    onClick = { filter.descending = !filter.descending; open = false })
            }
        }
    }
}
