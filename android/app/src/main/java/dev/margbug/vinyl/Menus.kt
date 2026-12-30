package dev.margbug.vinyl

import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.automirrored.rounded.PlaylistPlay
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.Person
import androidx.compose.material.icons.rounded.Radio
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.launch

// TrackMenu shows a preview card and grouped Apple-style action sheet when a
// song or episode is long-pressed or opened via ⋯.
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TrackMenu(t: Track) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val toast = { s: String -> Toast.makeText(context, s, Toast.LENGTH_SHORT).show() }
    val signedIn = { what: () -> Unit ->
        if (Vinyl.profile == null) {
            app.menu = null
            app.signingIn = true
        } else {
            what()
        }
    }

    val sheetBg = if (vc.dark) vc.background else vc.surface
    ModalBottomSheet(
        onDismissRequest = { app.menu = null },
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = sheetBg,
        dragHandle = null,
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .navigationBarsPadding()
                .padding(horizontal = 16.dp, vertical = 16.dp),
        ) {
            // Preview Card
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(vc.surfaceElevated)
                    .border(0.5.dp, vc.hairline, RoundedCornerShape(16.dp))
                    .padding(14.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Cover(
                    url = t.album.picUrl,
                    size = 56.dp,
                    shape = RoundedCornerShape(VinylDimens.HeroSleeveRadius),
                    elevation = 10.dp,
                    shadowColor = Color.Black.copy(alpha = 0.35f),
                )
                Column(Modifier.weight(1f).padding(start = 14.dp)) {
                    Text(
                        t.name,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.Bold,
                        color = vc.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(2.dp))
                    Text(
                        if (t.episode) t.album.name else t.artistNames,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Medium,
                        color = vc.accent,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (!t.episode && t.album.name.isNotEmpty()) {
                        Text(
                            t.album.name,
                            fontSize = 12.sp,
                            color = vc.textSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }

            Spacer(Modifier.height(12.dp))

            // Grouped Action Menu Card
            val actions = buildList<Triple<ImageVector, String, () -> Unit>> {
                if (!t.episode) {
                    val liked = t.likeId in Vinyl.liked
                    add(
                        Triple(
                            if (liked) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                            if (liked) "取消喜欢" else "喜欢",
                        ) {
                            signedIn {
                                Vinyl.like(t, !liked)
                                app.menu = null
                            }
                        }
                    )
                    add(
                        Triple(Icons.AutoMirrored.Rounded.PlaylistAdd, "添加到歌单") {
                            signedIn {
                                app.menu = null
                                app.addTo = t
                            }
                        }
                    )
                }
                add(
                    Triple(Icons.AutoMirrored.Rounded.PlaylistPlay, "下一首播放") {
                        signedIn {
                            Vinyl.playNext(t)
                            app.menu = null
                            toast("会在这首之后播放")
                        }
                    }
                )
                add(
                    Triple(Icons.AutoMirrored.Rounded.QueueMusic, "添加到播放队列") {
                        signedIn {
                            Vinyl.addToQueue(t)
                            app.menu = null
                            toast("已添加到播放队列")
                        }
                    }
                )
                if (!t.episode) {
                    add(
                        Triple(Icons.Rounded.Radio, "歌曲电台") {
                            signedIn {
                                app.menu = null
                                toast("电台准备中…")
                                scope.launch {
                                    try {
                                        Vinyl.startRadio(t.uri, t.name)
                                    } catch (e: Exception) {
                                        toast("电台没能开始：${e.message}")
                                    }
                                }
                            }
                        }
                    )
                    t.artists.filter { it.id.isNotEmpty() }.forEach { a ->
                        add(
                            Triple(Icons.Rounded.Person, "查看艺人：${a.name}") {
                                app.open(Page.Artist(artistUri(a.id)))
                            }
                        )
                    }
                }
                if (t.album.id.isNotEmpty()) {
                    add(
                        Triple(Icons.Rounded.Album, if (t.episode) "查看播客" else "查看专辑") {
                            app.open(pageOf(t.album.id))
                        }
                    )
                }
            }

            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(vc.surfaceElevated)
                    .border(0.5.dp, vc.hairline, RoundedCornerShape(16.dp))
            ) {
                actions.forEachIndexed { idx, (icon, label, action) ->
                    MenuItem(icon = icon, label = label, onClick = action)
                    if (idx < actions.lastIndex) {
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 52.dp, end = 16.dp),
                            thickness = 0.5.dp,
                            color = vc.divider,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun MenuItem(icon: ImageVector, label: String, onClick: () -> Unit) {
    val vc = LocalVinylColors.current
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, null, tint = vc.accent, modifier = Modifier.size(22.dp))
        Text(
            label,
            fontSize = 16.sp,
            color = vc.textPrimary,
            modifier = Modifier.padding(start = 14.dp),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

// AddToPlaylist picks one of the listener's own playlists for t.
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AddToPlaylist(t: Track) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val key = Vinyl.libraryKey()
    val lib = remote(key) { Vinyl.library() }

    ModalBottomSheet(
        onDismissRequest = { app.addTo = null },
        containerColor = vc.background,
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(bottom = 16.dp),
        ) {
            Text(
                "添加到歌单",
                fontSize = 20.sp,
                fontWeight = FontWeight.Bold,
                color = vc.textPrimary,
                modifier = Modifier.padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 8.dp),
            )
            Loaded(key, lib) { l ->
                val mine = l.made.distinctBy { it.uri }.filter { it.kind == "playlist" && (it.owner.isEmpty() || it.owner == Vinyl.profile?.userId) }
                if (mine.isEmpty()) {
                    Text(
                        "你还没有自己建的歌单，可以先在 Spotify 里建一个。",
                        color = vc.textSecondary,
                        modifier = Modifier.padding(VinylDimens.ScreenHorizontal),
                    )
                    return@Loaded
                }
                LazyColumn(Modifier.heightIn(max = 420.dp)) {
                    items(mine, key = { it.uri }) { p ->
                        ListRow(p.name, if (p.trackCount > 0) "${p.trackCount} 首" else "", p.cover) {
                            app.addTo = null
                            scope.launch {
                                try {
                                    io { Mobile.addToPlaylist(p.uri, t.id) }
                                    Pages.drop("tracks:${p.uri}")
                                    Toast.makeText(context, "已添加到「${p.name}」", Toast.LENGTH_SHORT).show()
                                } catch (e: Exception) {
                                    Toast.makeText(context, "没能添加：${e.message}", Toast.LENGTH_SHORT).show()
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
