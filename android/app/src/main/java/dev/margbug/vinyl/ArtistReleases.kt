package dev.margbug.vinyl

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile

enum class ReleaseKind(val key: String, val label: Int) {
    Albums("albums", R.string.albums), Singles("singles", R.string.singles),
    Compilations("compilations", R.string.compilations)
}

internal fun LazyListScope.releaseShelf(app: AppState, artist: ArtistPage, kind: ReleaseKind, releases: Releases) {
    if (releases.items.isEmpty() && releases.total == 0) return
    val open = { app.open(Page.Discography(artist.uri, artist.name, kind)) }
    item(key = "title:${kind.key}") {
        Row(Modifier.fillMaxWidth().padding(top = 12.dp, end = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.weight(1f)) { SectionTitle(resources.getString(kind.label), above = 8.dp, below = 8.dp, onClick = open) }
            TextButton(onClick = open) { Text(resources.getString(R.string.list_all), color = LocalVinylColors.current.accent) }
        }
    }
    item(key = "row:${kind.key}") {
        LazyRow(contentPadding = PaddingValues(horizontal = VinylDimens.ScreenHorizontal), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            items(releases.items.distinctBy { it.uri }, key = { it.uri }) { p ->
                Card(p.name, p.note.ifEmpty { p.byline }, p.cover) { app.open(pageOf(p.uri)) }
            }
        }
    }
}

@Composable
internal fun DiscographyPage(page: Page.Discography) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val state = rememberLazyListState()
    val key = "releases:${page.uri}:${page.kind.key}"
    val data = remote(key) { io { json.decodeFromString<Releases>(Mobile.artistReleases(page.uri, page.name, page.kind.key)) } }
    val title = resources.getString(page.kind.label)
    val backdrop = rememberBackdrop()
    Box(Modifier.fillMaxSize().background(vc.background)) {
        Loaded(key, data) { releases ->
            LazyColumn(Modifier.fillMaxSize().recordedIn(backdrop).background(vc.background), state = state,
                contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp)) {
                item {
                    Column(Modifier.statusBarsPadding().padding(top = 56.dp, start = VinylDimens.ScreenHorizontal, bottom = 12.dp)) {
                        Text(title, style = MaterialTheme.typography.displaySmall, color = vc.textPrimary)
                        Text(page.name, color = vc.textSecondary)
                    }
                }
                if (releases.items.isEmpty()) item { Text(resources.getString(R.string.empty), Modifier.padding(24.dp), color = vc.textSecondary) }
                items(releases.items) { p ->
                    val note = p.note.ifEmpty { p.year.takeIf { it > 0 }?.toString() ?: p.byline }
                    ListRow(p.name, note, p.cover) { app.open(pageOf(p.uri)) }
                }
            }
        }
        FloatingPageTopBar(title, rememberCollapseFraction(state), { app.back() }, backdrop = backdrop)
    }
}
