package dev.margbug.vinyl

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

// Shell is how the window lays the app out, by its width alone, so that a
// tablet split in two goes back to the phone's layout: the dock under the
// page on a phone, a column of icons or a sidebar beside it where there is
// room. The iPad goes by the same widths.
enum class Shell(val sideWidth: Dp) { Phone(0.dp), Rail(76.dp), Sidebar(260.dp) }

fun shellFor(widthDp: Int): Shell = when {
    widthDp >= 1000 -> Shell.Sidebar
    widthDp >= 600 -> Shell.Rail
    else -> Shell.Phone
}

// twoPane is whether there is room for two things side by side: the player's
// cover beside the lyrics, an album's cover beside its songs.
fun twoPane(widthDp: Int, heightDp: Int) = widthDp >= 900 && widthDp > heightDp

@Composable
fun isTwoPane(): Boolean {
    val c = LocalConfiguration.current
    return twoPane(c.screenWidthDp, c.screenHeightDp)
}

// The width pages have, beside the sidebar, and the room they leave under
// their last row for what floats over it.
val LocalContentWidth = compositionLocalOf { 400 }
val LocalDockHeight = compositionLocalOf { VinylDimens.FloatingDockHeight }

// columns is how many cards of at least min wide fit across the page, two at
// the least.
@Composable
fun columns(min: Int = 180, most: Int = 6): Int = (LocalContentWidth.current / min).coerceIn(2, most)

// SideNav stands where the dock does on a phone: the tabs, and with room for
// words, the listener's playlists under them.
@Composable
fun SideNav(shell: Shell, modifier: Modifier = Modifier) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val wide = shell == Shell.Sidebar
    Column(
        modifier
            .width(shell.sideWidth)
            .fillMaxHeight()
            .background(vc.surface)
            .statusBarsPadding()
            .navigationBarsPadding()
            .padding(horizontal = if (wide) 12.dp else 6.dp, vertical = 16.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Tab.entries.forEach { t ->
            val selected = app.tab == t
            val tint = if (selected) vc.accent else vc.textPrimary
            val item = Modifier
                .fillMaxWidth()
                .press(depth = 0.94f) { app.select(t) }
                .clip(RoundedCornerShape(12.dp))
                .background(if (selected) vc.glassPillActive else Color.Transparent)
                .semantics { contentDescription = t.label }
            if (wide) {
                Row(item.padding(horizontal = 12.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(t.icon, null, tint = tint, modifier = Modifier.size(24.dp))
                    Spacer(Modifier.width(14.dp))
                    Text(t.label, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, color = tint)
                }
            } else {
                Column(item.padding(vertical = 10.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Icon(t.icon, null, tint = tint, modifier = Modifier.size(26.dp))
                    Spacer(Modifier.height(3.dp))
                    Text(t.label, fontSize = 11.sp, fontWeight = FontWeight.Medium, color = tint)
                }
            }
        }
        if (wide && Vinyl.profile != null) SidePlaylists(Modifier.weight(1f))
    }
}

@Composable
private fun SidePlaylists(modifier: Modifier) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val library = remote(Vinyl.libraryKey()) { Vinyl.library() }
    val lists = (library as? Remote.Ok)?.value?.let { l -> shelved(l).filter { it.kind == "playlist" } }.orEmpty()
    val open = (app.stacks.getValue(app.tab).lastOrNull() as? Page.Tracks)?.uri
    Column(modifier) {
        Text(
            "我的歌单",
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold,
            color = vc.textSecondary,
            modifier = Modifier.padding(start = 12.dp, top = 16.dp, bottom = 6.dp),
        )
        LazyColumn {
            items(listOf(Playlist(uri = LIKED, name = "喜欢的歌曲")) + lists, key = { it.uri }) { p ->
                Row(
                    Modifier
                        .fillMaxWidth()
                        .press(depth = 0.96f) { app.show(Tab.Library, pageOf(p.uri)) }
                        .clip(RoundedCornerShape(10.dp))
                        .background(if (open == p.uri) vc.glassPillActive else Color.Transparent)
                        .padding(horizontal = 12.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (p.uri == LIKED) {
                        Box(Modifier.size(34.dp).clip(RoundedCornerShape(6.dp)).background(vc.accent), contentAlignment = Alignment.Center) {
                            Icon(Icons.Rounded.Favorite, null, tint = vc.onAccent, modifier = Modifier.size(18.dp))
                        }
                    } else {
                        Cover(p.cover, 34.dp)
                    }
                    Spacer(Modifier.width(12.dp))
                    Text(p.name, fontSize = 14.sp, color = vc.textPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
        }
    }
}
