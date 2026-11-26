package dev.margbug.vinyl

import org.junit.Assert.assertEquals
import org.junit.Test

class ShelvedTest {
    // Spotify lists the liked songs among what the listener made: shown again
    // after the library's own row for them, the key repeated and the app
    // crashed as the library opened.
    @Test
    fun theLikedSongsAndAListMadeAndSavedShowOnce() {
        val mine = Playlist(uri = "spotify:playlist:a")
        val l = Library(
            made = listOf(Playlist(uri = LIKED), mine),
            saved = listOf(mine, Playlist(uri = "spotify:album:b")),
        )
        assertEquals(listOf("spotify:playlist:a", "spotify:album:b"), shelved(l).map { it.uri })
    }
}
