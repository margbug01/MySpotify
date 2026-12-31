package dev.margbug.vinyl

import android.content.res.Resources
import android.text.format.DateFormat
import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ChevronLeft
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile
import java.time.LocalDate
import java.time.YearMonth
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.time.format.TextStyle
import java.time.temporal.WeekFields
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.Serializable

@Serializable
private data class ListeningSummary(val spans: List<ListeningSpan> = emptyList(), val days: Map<String, Long> = emptyMap())

@Serializable
private data class ListeningSpan(
    val ms: Long = 0,
    val plays: Int = 0,
    val songs: List<Track> = emptyList(),
    val artists: List<ArtistCard> = emptyList(),
    val albums: List<Playlist> = emptyList(),
)

// Settings can cover either page while its data is being cleared.
private var clearRevision by mutableIntStateOf(0)

@Composable
private inline fun <reified T> ListeningContent(day: String, content: @Composable (T) -> Unit) {
    val app = LocalApp.current
    val zone = ZoneId.systemDefault().id
    var retry by remember { mutableIntStateOf(0) }
    val result by produceState<Remote<T>>(Remote.Loading, day, zone, appVisible, clearRevision, retry) {
        if (!appVisible) return@produceState
        value = try {
            Remote.Ok(io { json.decodeFromString<T>(Mobile.listening(zone, day)) })
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Remote.Failed(e.userMessage())
        }
    }
    Column(Modifier.fillMaxSize().background(LocalVinylColors.current.background)) {
        val title = if (day.isEmpty()) resources.getString(R.string.listening) else
            LocalDate.parse(day).format(DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).withLocale(Settings.locale))
        FloatingPageTopBar(title, 1f, onBack = { app.back() })
        when (val r = result) {
            Remote.Loading -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { Spinner() }
            is Remote.Failed -> LoadError(r.message) { retry++ }
            is Remote.Ok -> content(r.value)
        }
    }
}

@Composable
private fun Choices(labels: List<Int>, selected: Int, choose: (Int) -> Unit) {
    val vc = LocalVinylColors.current
    val shape = RoundedCornerShape(12.dp)
    Row(Modifier.padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 6.dp)
        .clip(shape).background(vc.surfaceElevated).padding(3.dp).selectableGroup(), verticalAlignment = Alignment.CenterVertically) {
        labels.forEachIndexed { i, id ->
            val active = selected == i
            Box(Modifier.weight(1f).clip(shape).then(if (active) Modifier.background(vc.accent) else Modifier)
                .selectable(active, role = Role.Tab) { choose(i) }.heightIn(min = 44.dp).padding(4.dp), contentAlignment = Alignment.Center) {
                Text(resources.getString(id), fontSize = 14.sp, fontWeight = FontWeight.SemiBold,
                    textAlign = TextAlign.Center, color = if (active) vc.onAccent else vc.textPrimary)
            }
        }
    }
}

@Composable
fun ListeningPage() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    var tab by rememberSaveable { mutableIntStateOf(0) }
    var range by rememberSaveable { mutableIntStateOf(0) }
    var month by rememberSaveable { mutableStateOf(YearMonth.now().toString()) }
    ListeningContent<ListeningSummary>("") { summary ->
        Choices(listOf(R.string.listening, R.string.listening_calendar), tab) { tab = it }
        val span = summary.spans.getOrNull(range) ?: ListeningSpan()
        val padding = PaddingValues(bottom = LocalDockHeight.current + 24.dp)
        if (tab == 1) {
            LazyColumn(contentPadding = padding) {
                item { ListeningCalendar(summary.days, YearMonth.parse(month)) { month = it.toString() } }
                if (summary.days.isEmpty()) item { ListeningEmpty() }
            }
        } else {
            LazyColumn(contentPadding = padding) {
                item { Choices(listOf(R.string.listening_weeks, R.string.listening_months, R.string.all), range) { range = it } }
                item {
                    Row(Modifier.padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 12.dp)
                        .background(vc.surfaceElevated, RoundedCornerShape(VinylDimens.CardRadius)).padding(16.dp),
                        horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        for ((label, value) in listOf(R.string.listening_time to duration(span.ms), R.string.listening_plays to formatCount(span.plays))) {
                            Column(Modifier.weight(1f)) {
                                Text(resources.getString(label), color = vc.textSecondary, fontSize = 14.sp)
                                Text(value, color = vc.textPrimary, fontSize = 22.sp, fontWeight = FontWeight.Bold)
                            }
                        }
                    }
                }
                if (span.plays == 0) item { ListeningEmpty() }
                if (span.artists.isNotEmpty()) item { SectionTitle(resources.getString(R.string.listening_artists)) }
                itemsIndexed(span.artists) { index, artist ->
                    Row(
                        Modifier.fillMaxWidth().clickable { app.open(Page.Artist(artist.uri)) }
                            .heightIn(min = 52.dp).padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(formatCount(index + 1), Modifier.widthIn(min = 32.dp), color = vc.textSecondary)
                        Text(artist.name, Modifier.weight(1f), color = vc.textPrimary, fontWeight = FontWeight.Medium)
                        Icon(Icons.Rounded.ChevronRight, null, tint = vc.textTertiary, modifier = Modifier.size(20.dp))
                    }
                }
                cards(resources.getString(R.string.listening_albums), span.albums) { app.open(pageOf(it.uri)) }
                if (span.songs.isNotEmpty()) item { SectionTitle(resources.getString(R.string.listening_songs)) }
                itemsIndexed(span.songs) { index, track ->
                    TrackRow(track, number = index + 1) { app.play(span.songs, index) }
                }
            }
        }
    }
}

private fun duration(ms: Long): String {
    val minutes = ms / 60000
    return when {
        minutes >= 60 -> resources.getString(R.string.listening_hours, minutes / 60, minutes % 60)
        minutes == 0L && ms > 0 -> resources.getString(R.string.listening_short)
        else -> resources.getString(R.string.listening_minutes, minutes)
    }
}

@Composable
private fun ListeningEmpty() {
    val vc = LocalVinylColors.current
    Column(Modifier.padding(VinylDimens.ScreenHorizontal)) {
        Text(resources.getString(R.string.listening_empty), color = vc.textPrimary, style = MaterialTheme.typography.titleLarge)
        Text(resources.getString(R.string.listening_hint, "MySpotify"), Modifier.padding(top = 8.dp), color = vc.textSecondary)
    }
}

@Composable
private fun ListeningCalendar(days: Map<String, Long>, month: YearMonth, change: (YearMonth) -> Unit) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val locale = Settings.locale
    val first = WeekFields.of(Resources.getSystem().configuration.locales[0]).firstDayOfWeek
    val offset = (month.atDay(1).dayOfWeek.value - first.value + 7) % 7
    val format = remember(locale) { DateTimeFormatter.ofPattern(DateFormat.getBestDateTimePattern(locale, "yMMMM"), locale) }
    Column(Modifier.fillMaxWidth().padding(horizontal = 12.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            val prev = month.minusMonths(1)
            val next = month.plusMonths(1)
            IconButton(onClick = { change(prev) }) { Icon(Icons.Rounded.ChevronLeft, prev.format(format), tint = vc.textPrimary) }
            Text(month.format(format), Modifier.weight(1f), textAlign = TextAlign.Center, color = vc.textPrimary, style = MaterialTheme.typography.titleLarge)
            IconButton(onClick = { change(next) }, enabled = next <= YearMonth.now()) {
                Icon(Icons.Rounded.ChevronRight, next.format(format), tint = if (next <= YearMonth.now()) vc.textPrimary else vc.textTertiary)
            }
        }
        Row {
            repeat(7) { i ->
                Text(first.plus(i.toLong()).getDisplayName(TextStyle.SHORT_STANDALONE, locale), Modifier.weight(1f).padding(vertical = 8.dp),
                    color = vc.textSecondary, fontSize = 13.sp, textAlign = TextAlign.Center)
            }
        }
        for (week in 0 until offset + month.lengthOfMonth() step 7) {
            Row {
                repeat(7) { i ->
                    val n = week + i - offset + 1
                    if (n !in 1..month.lengthOfMonth()) {
                        Spacer(Modifier.weight(1f))
                    } else {
                        val day = month.atDay(n).toString()
                        val ms = days[day] ?: 0L
                        val minutes = ms / 60000
                        val label = when {
                            ms == 0L -> ""
                            minutes == 0L -> "<1′"
                            minutes < 60 -> "$minutes′"
                            else -> "%d:%02d".format(locale, minutes / 60, minutes % 60)
                        }
                        Column(Modifier.weight(1f).padding(2.dp).clip(RoundedCornerShape(10.dp))
                            .background(if (ms > 0) vc.accent.copy(alpha = 0.16f) else vc.surfaceElevated)
                            .clickable(enabled = ms > 0) { app.open(Page.ListeningDay(day)) }.padding(vertical = 8.dp),
                            horizontalAlignment = Alignment.CenterHorizontally) {
                            Text("$n", color = if (ms > 0) vc.textPrimary else vc.textSecondary, fontWeight = FontWeight.SemiBold)
                            Text(label, color = vc.textPrimary, fontSize = 12.sp)
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun ListeningDayPage(day: String) {
    val app = LocalApp.current
    ListeningContent<List<Track>?>(day) { data ->
        val songs = data.orEmpty()
        val first = songs.indexOfFirst { !it.unplayable }
        fun replay(index: Int) {
            if (Vinyl.restoring) return
            if (Vinyl.profile == null) {
                app.signingIn = true
                return
            }
            if (Vinyl.playback.repeat == 2) Mobile.cycleRepeat()
            Vinyl.play(songs, index, shuffle = false)
        }
        LazyColumn(contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp)) {
            item { SectionTitle(resources.getString(R.string.listening_day)) }
            if (songs.isEmpty()) item { ListeningEmpty() }
            if (first >= 0) item {
                Button(onClick = { replay(first) }, modifier = Modifier.padding(horizontal = VinylDimens.ScreenHorizontal)) {
                    Text(resources.getString(R.string.play_all))
                }
            }
            itemsIndexed(songs) { index, track -> TrackRow(track, number = index + 1) { replay(index) } }
        }
    }
}

@Composable
fun ClearListeningRow() {
    val vc = LocalVinylColors.current
    val context = LocalContext.current.applicationContext
    var confirm by remember { mutableStateOf(false) }
    Text(resources.getString(R.string.listening_clear), Modifier.fillMaxWidth().clickable { confirm = true }.padding(16.dp), color = vc.error)
    if (confirm) AlertDialog(
        onDismissRequest = { confirm = false },
        title = { Text(resources.getString(R.string.listening_confirm)) },
        text = { Text(resources.getString(R.string.listening_warning)) },
        dismissButton = { TextButton(onClick = { confirm = false }) { Text(resources.getString(R.string.cancel)) } },
        confirmButton = {
            TextButton(onClick = {
                confirm = false
                Vinyl.runAction {
                    val message = try {
                        io { Mobile.clearListening() }
                        clearRevision++
                        R.string.listening_cleared
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        R.string.listening_failed
                    }
                    Toast.makeText(context, resources.getString(message), Toast.LENGTH_SHORT).show()
                }
            }) { Text(resources.getString(R.string.clear), color = vc.error) }
        },
    )
}
