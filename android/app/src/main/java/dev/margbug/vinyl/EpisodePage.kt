package dev.margbug.vinyl

import androidx.compose.runtime.Composable
import dev.margbug.vinyl.mobile.Mobile

@Composable
internal fun EpisodePage(id: String) {
    val key = "episode:$id"
    val result = remote(key) {
        TrackPage(json.decodeFromString<Track>(io { Mobile.episodeDetail(id) }))
    }
    TrackDetailPage(key, result)
}
