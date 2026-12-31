package dev.margbug.vinyl

import android.content.Intent
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.unit.dp
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.serialization.Serializable

@Serializable
private data class SpotifyLink(val kind: String, val id: String)

internal fun Intent.sharedText(): String? = when (action) {
    Intent.ACTION_VIEW -> dataString?.takeIf { data?.scheme in setOf("https", "spotify") && it.none(Char::isWhitespace) }
    Intent.ACTION_SEND -> if (type == "text/plain") getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString() else null
    else -> null
}?.takeIf { it.isNotBlank() }

internal fun isLinkText(text: String) = text.contains("spotify:", ignoreCase = true) ||
    text.contains("open.spotify.com/", ignoreCase = true) || text.contains("spotify.link/", ignoreCase = true)

internal suspend fun resolvePage(text: String): Page? = io {
    val raw = Mobile.resolveLink(text)
    if (raw.isBlank()) return@io null
    val (kind, id) = json.decodeFromString<SpotifyLink>(raw)
    if (id.isBlank()) return@io null
    when (kind) {
        "track" -> Page.Song(id)
        "episode" -> Page.Episode(id)
        "user" -> Page.User(id)
        "album", "playlist", "artist", "show" -> pageOf("spotify:$kind:$id")
        else -> null
    }
}

@Composable
internal fun SpotifyLinkResult(text: String) {
    val app = LocalApp.current
    val focus = LocalFocusManager.current
    val key = "link:$text"
    val result = remote(key) { resolvePage(text) }
    Loaded(key, result) { page ->
        if (page == null) {
            Text(resources.getString(R.string.invalid_spotify_link), Modifier.padding(16.dp), color = LocalVinylColors.current.textSecondary)
        } else {
            MenuItem(Icons.Rounded.Link, resources.getString(R.string.open_spotify_link)) {
                focus.clearFocus()
                app.open(page)
            }
        }
    }
}
