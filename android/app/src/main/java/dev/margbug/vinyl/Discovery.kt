package dev.margbug.vinyl

import dev.margbug.vinyl.Settings.resources
import androidx.compose.foundation.layout.FlowRow
import android.os.Build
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
import androidx.compose.foundation.layout.heightIn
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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.BlurredEdgeTreatment
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil3.compose.AsyncImage
import coil3.request.ImageRequest
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.serialization.builtins.ListSerializer
import android.icu.text.DateFormat
import java.util.Date

// Spotify's personalized Made For You hub (Daily Mix 1–6, Discover Weekly, Release Radar, Daylist).
const val MADE_FOR_YOU_URI = "spotify:page:0JQ5DAt0tbjZptfcdMSKl3"

// parseHexColor converts Spotify's "#rrggbb" tile color to Compose Color with a safe fallback.
fun parseHexColor(hex: String, fallback: Color = Color(0xFF3A3A44)): Color {
    val clean = hex.trim().removePrefix("#")
    if (clean.length != 6) return fallback
    val rgb = clean.toLongOrNull(16) ?: return fallback
    return Color((0xFF000000L or rgb).toInt())
}

// madeForYouLists flattens personalized mix playlists from Made For You shelves once each.
fun madeForYouLists(page: CategoryPage, excludeUri: String = ""): List<Playlist> {
    val seen = HashSet<String>()
    if (excludeUri.isNotEmpty()) seen.add(excludeUri)
    val out = ArrayList<Playlist>()
    for (shelf in page.shelves) {
        for (pl in shelf.lists) {
            if (pl.uri.isNotEmpty() && seen.add(pl.uri)) {
                out.add(pl)
            }
        }
    }
    return out
}

// Daily mixes often include several tracks by the same artist.
fun dailyArtists(tracks: List<Track>): List<String> = tracks.asSequence()
    .flatMap { it.artists.asSequence() }
    .map { it.name.trim() }
    .filter { it.isNotEmpty() }
    .distinct()
    .take(3)
    .toList()

// DailyMixCard leads the Home screen with the listener's Spotify Daily Mix
// (or falls back to the top personalized Made For You playlist such as daylist
// on newer accounts that don't have a Daily Mix yet).
@Composable
fun DailyMixCard(dailyUri: String, fallbackTitle: String? = null, modifier: Modifier = Modifier) {
    val app = LocalApp.current
    val key = "tracks:$dailyUri"
    val detail = remote(key) { json.decodeFromString<Playlist>(io { Mobile.detail(dailyUri) }) }
    val pl = (detail as? Remote.Ok)?.value
    val tracks = pl?.tracks.orEmpty()
    val first = tracks.indexOfFirst { !it.unplayable }
    val coverUrl = tracks.firstOrNull()?.album?.picUrl?.ifEmpty { null } ?: pl?.cover.orEmpty()
    val palette = rememberArtworkColors(coverUrl)
    val todayLabel = remember(Settings.locale) {
        val date = DateFormat.getInstanceForSkeleton("MMMd", Settings.locale).format(Date())
        resources.getString(R.string.daily_date, date)
    }
    val heading = if (fallbackTitle == null) resources.getString(R.string.daily) else pl?.name?.ifEmpty { null } ?: fallbackTitle
    val subtitle = remember(tracks, pl, Settings.locale) {
        val head = dailyArtists(tracks).joinToString(artistSeparator)
        when {
            tracks.isEmpty() -> pl?.description?.let { plain(it) }?.ifEmpty { null } ?: resources.getString(R.string.daily_hint)
            head.isEmpty() -> resources.getQuantityString(R.plurals.daily_count, tracks.size, tracks.size)
            else -> resources.getQuantityString(R.plurals.daily_artists, tracks.size, tracks.size, head)
        }
    }
    val shape = RoundedCornerShape(18.dp)

    Box(
        modifier
            .fillMaxWidth()
            .padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 6.dp)
            .press(depth = 0.97f) { app.open(Page.Tracks(dailyUri)) }
            .shadow(14.dp, shape, ambientColor = palette.top.copy(alpha = 0.45f), spotColor = palette.top.copy(alpha = 0.45f))
            .clip(shape)
            .background(palette.bottom)
    ) {
        if (coverUrl.isNotEmpty() && Build.VERSION.SDK_INT >= 31) {
            val context = LocalContext.current
            AsyncImage(
                model = ImageRequest.Builder(context).data(coverUrl).size(200).build(),
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier
                    .matchParentSize()
                    .graphicsLayer { scaleX = 1.5f; scaleY = 1.5f }
                    .blur(48.dp, BlurredEdgeTreatment.Unbounded),
            )
        }
        Box(
            Modifier
                .matchParentSize()
                .background(
                    Brush.horizontalGradient(
                        0f to palette.bottom.copy(alpha = 0.88f),
                        0.6f to palette.mid.copy(alpha = 0.72f),
                        1f to palette.top.copy(alpha = 0.56f),
                    )
                )
        )
        Row(
            Modifier
                .fillMaxWidth()
                .padding(16.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                Text(
                    todayLabel,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = Color.White.copy(alpha = 0.78f),
                    letterSpacing = 0.3.sp,
                )
                Spacer(Modifier.height(4.dp))
                Text(
                    heading,
                    fontSize = 23.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = (-0.4).sp,
                    color = Color.White,
                )
                Spacer(Modifier.height(3.dp))
                Text(
                    subtitle,
                    fontSize = 13.sp,
                    lineHeight = 18.sp,
                    color = Color.White.copy(alpha = 0.82f),
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(14.dp))
                FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Row(
                        Modifier
                            .clip(CircleShape)
                            .background(LocalVinylColors.current.accent)
                            .clickable(enabled = first >= 0) { app.play(tracks, first) }
                            .padding(horizontal = 14.dp, vertical = 7.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(Icons.Rounded.PlayArrow, null, tint = LocalVinylColors.current.onAccent, modifier = Modifier.size(17.dp))
                        Spacer(Modifier.width(4.dp))
                        Text(resources.getString(R.string.play_now), fontSize = 13.sp, fontWeight = FontWeight.Bold, color = LocalVinylColors.current.onAccent)
                    }
                    Text(
                        resources.getString(R.string.view_playlist),
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        color = Color.White.copy(alpha = 0.78f),
                    )
                }
            }
            Spacer(Modifier.width(14.dp))
            Cover(
                url = coverUrl,
                size = if (LocalContentWidth.current < 380) 72.dp else 110.dp,
                shape = RoundedCornerShape(VinylDimens.HeroSleeveRadius),
                elevation = 16.dp,
                shadowColor = Color.Black,
            )
        }
    }
}

// MadeForYouShelf displays Daily Mix 1–6, Discover Weekly, Release Radar, etc.
// right on Home, with its title opening the full Made For You category page.
@Composable
fun MadeForYouShelf(excludeDailyUri: String) {
    val app = LocalApp.current
    val key = "category:$MADE_FOR_YOU_URI:${Vinyl.profile?.userId}"
    val r = remote(key) { json.decodeFromString<CategoryPage>(io { Mobile.category(MADE_FOR_YOU_URI) }) }
    val page = (r as? Remote.Ok)?.value ?: return
    val lists = remember(page, excludeDailyUri) { madeForYouLists(page, excludeUri = excludeDailyUri) }
    if (lists.isEmpty()) return

    Column(Modifier.fillMaxWidth()) {
        SectionTitle(
            text = page.name.ifEmpty { resources.getString(R.string.made_for_you) },
            showChevron = true,
            onClick = { app.open(Page.Category(MADE_FOR_YOU_URI, page.name.ifEmpty { resources.getString(R.string.made_for_you) })) },
        )
        LazyRow(
            contentPadding = PaddingValues(horizontal = VinylDimens.ScreenHorizontal),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            items(lists.take(12), key = { it.uri }) { pl ->
                Card(pl.name, pl.byline.ifEmpty { plain(pl.description) }, pl.cover) {
                    app.open(pageOf(pl.uri))
                }
            }
        }
    }
}

// BrowseCategoriesSection renders the 2-column colorful genre/mood tiles on
// SearchPage when no search query has been submitted (matching reference #5).
@Composable
fun BrowseCategoriesSection() {
    val app = LocalApp.current
    val across = columns()
    val key = "categories:${Vinyl.profile?.userId}"
    val r = remote(key) { json.decodeFromString(ListSerializer(Category.serializer()), io { Mobile.categories() }) }

    Column(Modifier.fillMaxWidth()) {
        SectionTitle(resources.getString(R.string.categories))
        Loaded(key, r) { cats ->
            Column(
                Modifier.fillMaxWidth().padding(horizontal = VinylDimens.ScreenHorizontal),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                cats.chunked(across).forEach { pair ->
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        pair.forEach { cat ->
                            BrowseCategoryTile(cat, Modifier.weight(1f)) {
                                app.open(Page.Category(cat.id, cat.name))
                            }
                        }
                        repeat(across - pair.size) { Spacer(Modifier.weight(1f)) }
                    }
                }
            }
        }
    }
}

@Composable
private fun BrowseCategoryTile(cat: Category, modifier: Modifier, onClick: () -> Unit) {
    val compact = Settings.locale.language != "zh" && LocalContentWidth.current / columns() < 210
    val bg = remember(cat.color) { parseHexColor(cat.color) }
    val shape = RoundedCornerShape(14.dp)
    Box(
        modifier
            .heightIn(min = 104.dp)
            .press(onClick = onClick)
            .clip(shape)
            .background(bg)
    ) {
        if (cat.image.isNotEmpty()) {
            AsyncImage(
                model = cat.image,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier
                    .size(if (compact) 52.dp else 72.dp)
                    .align(Alignment.BottomEnd)
                    .graphicsLayer {
                        rotationZ = 18f
                        translationX = 16f
                        translationY = 12f
                    }
                    .clip(RoundedCornerShape(8.dp)),
            )
        }
        Box(
            Modifier
                .matchParentSize()
                .background(
                    Brush.verticalGradient(
                        0f to Color.Black.copy(alpha = 0.08f),
                        1f to Color.Black.copy(alpha = 0.36f),
                    )
                )
        )
        Text(
            cat.name,
            fontSize = 16.sp,
            fontWeight = FontWeight.Bold,
            color = Color.White,
            lineHeight = 20.sp,
            modifier = Modifier
                .align(Alignment.TopStart)
                .padding(start = 13.dp, top = 12.dp, end = if (compact) 12.dp else 68.dp, bottom = if (compact) 54.dp else 12.dp),
        )
    }
}

// CategoryDetailPage displays a browse category or the full Made For You hub.
@Composable
fun CategoryDetailPage(uri: String, initialTitle: String = "") {
    val app = LocalApp.current
    val across = columns()
    val vc = LocalVinylColors.current
    val key = "category:$uri:${Vinyl.profile?.userId}"
    val r = remote(key) { json.decodeFromString<CategoryPage>(io { Mobile.category(uri) }) }
    val page = (r as? Remote.Ok)?.value
    val title = page?.name?.ifEmpty { null } ?: initialTitle.ifEmpty { resources.getString(R.string.browse) }
    val listState = rememberLazyListState()
    val collapse = rememberCollapseFraction(listState)
    val accentWash = remember(page?.color) {
        if (page?.color.isNullOrEmpty()) null else parseHexColor(page!!.color)
    }

    Box(Modifier.fillMaxSize().background(vc.background)) {
        Loaded(key, r) { cat ->
            LazyColumn(
                state = listState,
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp),
            ) {
                item(key = "cat-hero") {
                    val topColor = accentWash?.copy(alpha = if (vc.dark) 0.34f else 0.14f) ?: vc.background
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .background(Brush.verticalGradient(listOf(topColor, vc.background)))
                            .statusBarsPadding()
                            .padding(top = 60.dp, start = VinylDimens.ScreenHorizontal, end = VinylDimens.ScreenHorizontal, bottom = 12.dp),
                    ) {
                        Text(title, style = MaterialTheme.typography.displaySmall, color = vc.textPrimary)
                    }
                }
                if (cat.shelves.all { it.lists.isEmpty() && it.tiles.isEmpty() }) {
                    item(key = "empty") {
                        if (uri == MADE_FOR_YOU_URI && Vinyl.profile == null) {
                            SignInPrompt(resources.getString(R.string.login_made_for_you))
                        } else {
                            Text(resources.getString(R.string.empty), color = vc.textSecondary, modifier = Modifier.padding(24.dp))
                        }
                    }
                }
                cat.shelves.forEachIndexed { idx, shelf ->
                    if (shelf.lists.isNotEmpty()) {
                        if (shelf.title.isNotEmpty()) {
                            item(key = "shelf-title:$idx") { SectionTitle(shelf.title) }
                        }
                        item(key = "shelf-row:$idx") {
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = VinylDimens.ScreenHorizontal),
                                horizontalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                items(shelf.lists.distinctBy { it.uri }, key = { it.uri }) { pl ->
                                    Card(pl.name, pl.byline.ifEmpty { plain(pl.description) }, pl.cover) {
                                        app.open(pageOf(pl.uri))
                                    }
                                }
                            }
                        }
                    }
                    if (shelf.tiles.isNotEmpty()) {
                        if (shelf.title.isNotEmpty()) {
                            item(key = "tile-title:$idx") { SectionTitle(shelf.title) }
                        }
                        item(key = "tile-grid:$idx") {
                            Column(
                                Modifier.fillMaxWidth().padding(horizontal = VinylDimens.ScreenHorizontal),
                                verticalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                shelf.tiles.chunked(across).forEach { pair ->
                                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                        pair.forEach { t ->
                                            BrowseCategoryTile(t, Modifier.weight(1f)) {
                                                app.open(Page.Category(t.id, t.name))
                                            }
                                        }
                                        repeat(across - pair.size) { Spacer(Modifier.weight(1f)) }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
        FloatingPageTopBar(
            title = title,
            collapseFraction = collapse,
            onBack = { app.back() },
            modifier = Modifier.align(Alignment.TopCenter),
        )
    }
}

// HomeSectionPage opens when tapping a Home section header's `>` to show all cards in a 2-column grid.
@Composable
fun HomeSectionPage(uri: String, facet: String) {
    val home = (rememberHome(facet) as? Remote.Ok)?.value
    val title = home?.sections?.firstOrNull { it.uri == uri }?.title.orEmpty()
    val app = LocalApp.current
    val across = columns()
    val vc = LocalVinylColors.current
    val key = "section:$uri"
    val r = remote(key) { json.decodeFromString(ListSerializer(HomeItem.serializer()), io { Mobile.homeSection(uri) }) }
    val listState = rememberLazyListState()
    val collapse = rememberCollapseFraction(listState)
    val open = { item: HomeItem ->
        when {
            item.list != null -> app.open(pageOf(item.list.uri))
            item.artist != null -> app.open(Page.Artist(item.artist.uri))
            item.episode != null -> app.play(listOf(item.episode), 0)
        }
    }

    Box(Modifier.fillMaxSize().background(vc.background)) {
        Loaded(key, r) { itemsList ->
            LazyColumn(
                state = listState,
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp),
            ) {
                item(key = "sec-header") {
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .statusBarsPadding()
                            .padding(top = 60.dp, start = VinylDimens.ScreenHorizontal, end = VinylDimens.ScreenHorizontal, bottom = 10.dp),
                    ) {
                        Text(title, style = MaterialTheme.typography.displaySmall, color = vc.textPrimary)
                    }
                }
                if (itemsList.isEmpty()) {
                    item(key = "empty") {
                        Text(resources.getString(R.string.empty), color = vc.textSecondary, modifier = Modifier.padding(24.dp))
                    }
                }
                val rows = itemsList.chunked(across)
                itemsIndexed(rows, key = { idx, _ -> "sec-row:$idx" }) { _, pair ->
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 8.dp),
                        horizontalArrangement = Arrangement.spacedBy(14.dp),
                    ) {
                        pair.forEach { item ->
                            HomeItemGridCell(item, Modifier.weight(1f)) { open(item) }
                        }
                        repeat(across - pair.size) { Spacer(Modifier.weight(1f)) }
                    }
                }
            }
        }
        FloatingPageTopBar(
            title = title,
            collapseFraction = collapse,
            onBack = { app.back() },
            modifier = Modifier.align(Alignment.TopCenter),
        )
    }
}

@Composable
private fun HomeItemGridCell(item: HomeItem, modifier: Modifier, onClick: () -> Unit) {
    val vc = LocalVinylColors.current
    val (name, sub, img, round) = when {
        item.list != null -> Quad(item.list.name, item.list.byline, item.list.cover, false)
        item.artist != null -> Quad(item.artist.name, resources.getString(R.string.artist), item.artist.avatar, true)
        item.episode != null -> Quad(item.episode.name, item.episode.album.name, item.episode.album.picUrl, false)
        else -> Quad("", "", "", false)
    }
    Column(
        modifier.press(onClick = onClick),
        horizontalAlignment = if (round) Alignment.CenterHorizontally else Alignment.Start,
    ) {
        CoverFill(
            url = img,
            shape = if (round) CircleShape else RoundedCornerShape(VinylDimens.SleeveRadius),
            elevation = if (vc.dark) 8.dp else 10.dp,
            shadowColor = if (vc.dark) Color.Black else Color(0x38000000),
            modifier = Modifier.fillMaxWidth().aspectRatio(1f),
        )
        Spacer(Modifier.height(7.dp))
        Text(name, fontSize = 14.sp, fontWeight = FontWeight.Medium, color = vc.textPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
        if (sub.isNotEmpty()) {
            Text(sub, fontSize = 12.sp, color = vc.textSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

private data class Quad<A, B, C, D>(val a: A, val b: B, val c: C, val d: D)
