package dev.margbug.vinyl

import androidx.compose.runtime.Composable
import dev.margbug.vinyl.mobile.Mobile

@Composable
internal fun EpisodePage(page: Page.Episode) {
    val id = page.id
    val key = "episode:$id"
    val result = remote(key) {
        TrackPage(json.decodeFromString<Track>(io { Mobile.episodeDetail(id) }))
    }
    TrackDetailPage(page, key, result)
}
