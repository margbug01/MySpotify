package dev.margbug.vinyl

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import android.os.Build
import dev.margbug.vinyl.Settings.resources
import android.widget.Toast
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
import androidx.compose.material.icons.rounded.RemoveCircleOutline
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.mobile.Mobile

// TrackMenu shows a preview card and grouped Apple-style action sheet when a
// song or episode is long-pressed or opened via ⋯.
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TrackMenu(entry: TrackActions) {
    val t = entry.track
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val context = LocalContext.current
    val toast = { s: String -> Toast.makeText(context, s, Toast.LENGTH_SHORT).show() }
    val signedIn = { what: () -> Unit ->
        if (Vinyl.profile == null) {
            app.menu = null
            app.signingIn = true
        } else {
            what()
        }
    }

    GlassSheet(onDismiss = { app.menu = null }, whole = true) {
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
                    .glass(RoundedCornerShape(20.dp), Color.White.copy(alpha = if (vc.dark) 0.08f else 0.55f))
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
                            if (liked) resources.getString(R.string.unlike) else resources.getString(R.string.like),
                        ) {
                            signedIn {
                                Vinyl.like(t, !liked)
                                app.menu = null
                            }
                        }
                    )
                    add(
                        Triple(Icons.AutoMirrored.Rounded.PlaylistAdd, resources.getString(R.string.add_playlist)) {
                            signedIn {
                                app.menu = null
                                app.addTo = t
                            }
                        }
                    )
                }
                if (entry.playlist != null && !t.uid.isNullOrBlank()) {
                    add(Triple(Icons.Rounded.RemoveCircleOutline, resources.getString(R.string.remove_playlist_track)) {
                        app.menu = null
                        Vinyl.runAction {
                            io { Mobile.removeFromPlaylist(entry.playlist, t.uid) }
                            Vinyl.playlistChanged(entry.playlist)
                            toast(resources.getString(R.string.removed_playlist_track))
                        }
                    })
                }
                add(
                    Triple(Icons.AutoMirrored.Rounded.PlaylistPlay, resources.getString(R.string.play_next)) {
                        signedIn {
                            Vinyl.playNext(t)
                            app.menu = null
                            toast(resources.getString(R.string.queued_next))
                        }
                    }
                )
                add(
                    Triple(Icons.AutoMirrored.Rounded.QueueMusic, resources.getString(R.string.add_queue)) {
                        signedIn {
                            Vinyl.addToQueue(t)
                            app.menu = null
                            toast(resources.getString(R.string.added_queue))
                        }
                    }
                )
                if (!t.episode) {
                    add(
                        Triple(Icons.Rounded.Radio, resources.getString(R.string.song_radio)) {
                            signedIn {
                                app.menu = null
                                toast(resources.getString(R.string.starting_radio))
                                Vinyl.runAction { Vinyl.startRadio(t.uri, t.name) }
                            }
                        }
                    )
                    t.artists.filter { it.id.isNotEmpty() }.forEach { a ->
                        add(
                            Triple(Icons.Rounded.Person, resources.getString(R.string.view_artist, a.name)) {
                                app.open(Page.Artist(artistUri(a.id)))
                            }
                        )
                    }
                }
                if (t.album.id.isNotEmpty()) {
                    add(
                        Triple(Icons.Rounded.Album, if (t.episode) resources.getString(R.string.view_podcast) else resources.getString(R.string.view_album)) {
                            app.open(pageOf(t.album.id))
                        }
                    )
                }
            }

            Column(
                Modifier
                    .fillMaxWidth()
                    .glass(RoundedCornerShape(20.dp), Color.White.copy(alpha = if (vc.dark) 0.08f else 0.55f))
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

// GlassSheet comes up from the foot of the screen. App blurs what is behind
// it from Android 12 on, so it can be clear; before that it is all but opaque.
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun GlassSheet(onDismiss: () -> Unit, whole: Boolean = false, content: @Composable () -> Unit) {
    val vc = LocalVinylColors.current
    val shape = RoundedCornerShape(topStart = 30.dp, topEnd = 30.dp)
    val fill = if (vc.dark) Color(0xFF1C1C20) else Color(0xFFF6F6F9)
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = whole),
        shape = shape,
        containerColor = Color.Transparent,
        scrimColor = Color.Black.copy(alpha = 0.22f),
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0) },
    ) {
        Box(Modifier.fillMaxWidth().glass(shape, fill.copy(alpha = if (Build.VERSION.SDK_INT >= 31) 0.66f else 0.96f))) { content() }
    }
}

@Composable
fun MenuItem(icon: ImageVector, label: String, onClick: () -> Unit) {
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
        )
    }
}

// AddToPlaylist picks one of the listener's own playlists for t.
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AddToPlaylist(t: Track) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val key = Vinyl.libraryKey()
    val lib = remote(key) { Vinyl.library() }

    GlassSheet(onDismiss = { app.addTo = null }) {
        Column(
            Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(top = 12.dp, bottom = 16.dp),
        ) {
            Text(
                resources.getString(R.string.add_playlist),
                fontSize = 20.sp,
                fontWeight = FontWeight.Bold,
                color = vc.textPrimary,
                modifier = Modifier.padding(horizontal = VinylDimens.ScreenHorizontal, vertical = 8.dp),
            )
            NewPlaylistButton()
            Loaded(key, lib) { l ->
                val mine = l.made.distinctBy { it.uri }.filter { it.kind == "playlist" && (it.owner.isEmpty() || it.owner == Vinyl.profile?.userId) }
                LazyColumn(Modifier.heightIn(max = 420.dp)) {
                    items(mine, key = { it.uri }) { p ->
                        ListRow(p.name, if (p.trackCount > 0) resources.getQuantityString(R.plurals.song_count, p.trackCount, p.trackCount) else "", p.cover) {
                            app.addTo = null
                            Vinyl.runAction { Vinyl.addSong(p, t) }
                        }
                    }
                }
            }
        }
    }
}
