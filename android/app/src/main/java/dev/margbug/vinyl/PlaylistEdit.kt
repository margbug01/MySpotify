package dev.margbug.vinyl

import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import dev.margbug.vinyl.mobile.Mobile

// A queue entry may still have a uid from a playlist. Only offer removal
// when the menu was opened from that playlist's own row.
data class TrackActions(val track: Track, val playlist: String? = null)

sealed interface PlaylistEdit {
    data class Create(val song: Track? = null) : PlaylistEdit
    data class Rename(val list: Playlist) : PlaylistEdit
    data class Delete(val list: Playlist) : PlaylistEdit
}

@Composable
fun NewPlaylistButton() {
    val app = LocalApp.current
    MenuItem(Icons.Rounded.Add, "新建歌单") {
        app.edit = PlaylistEdit.Create(app.addTo)
        app.addTo = null
        app.drawer = false
    }
}

@Composable
fun PlaylistDialog(edit: PlaylistEdit) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val original = (edit as? PlaylistEdit.Rename)?.list?.name.orEmpty()
    var name by remember(edit) { mutableStateOf(original) }
    var saving by remember(edit) { mutableStateOf(false) }
    val title = when (edit) {
        is PlaylistEdit.Create -> "新建歌单"
        is PlaylistEdit.Rename -> "重命名歌单"
        is PlaylistEdit.Delete -> "删除歌单"
    }
    val cancel = { if (!saving) app.edit = null }
    AlertDialog(
        onDismissRequest = cancel,
        title = { Text(title) },
        text = {
            if (edit is PlaylistEdit.Delete) {
                Text("确定从音乐库删除「${edit.list.name}」吗？")
            } else {
                OutlinedTextField(value = name, onValueChange = { name = it }, label = { Text("歌单名称") },
                    singleLine = true, enabled = !saving)
            }
        },
        dismissButton = { TextButton(onClick = cancel, enabled = !saving) { Text("取消") } },
        confirmButton = {
            TextButton(
                enabled = !saving && (edit is PlaylistEdit.Delete || name.isNotBlank() && name.trim() != original),
                onClick = {
                    saving = true
                    Vinyl.runAction {
                        try {
                            when (edit) {
                                is PlaylistEdit.Create -> {
                                    val made = json.decodeFromString<Playlist>(io { Mobile.createPlaylist(name.trim()) })
                                    Pages.drop(Vinyl.libraryKey())
                                    // Creation succeeded even if adding fails. Never offer to create it twice.
                                    app.edit = null
                                    if (edit.song != null) Vinyl.addSong(made, edit.song)
                                    else app.open(Page.Tracks(made.uri))
                                }
                                is PlaylistEdit.Rename -> {
                                    io { Mobile.renamePlaylist(edit.list.uri, name.trim()) }
                                    Vinyl.playlistChanged(edit.list.uri)
                                }
                                is PlaylistEdit.Delete -> {
                                    io { Mobile.deletePlaylist(edit.list.uri) }
                                    app.forgetPlaylist(edit.list.uri)
                                    Vinyl.playlistChanged(edit.list.uri)
                                }
                            }
                            if (app.edit === edit) app.edit = null
                        } finally {
                            saving = false
                        }
                    }
                },
            ) {
                if (edit is PlaylistEdit.Delete) Text("删除", color = vc.error) else Text("保存")
            }
        },
    )
}
