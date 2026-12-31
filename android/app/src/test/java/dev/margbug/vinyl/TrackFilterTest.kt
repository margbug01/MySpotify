package dev.margbug.vinyl

import org.junit.Assert.assertEquals
import org.junit.Test

class TrackFilterTest {
    // Words can match different fields, and reversing a sort keeps ties and the original row numbers.
    @Test
    fun filteredQueueKeepsSourcePositions() {
        val guest = Artist(name = "Guest")
        val song = Track(name = "Light", artists = listOf(Artist(name = "Z"), guest), album = Album(name = "Sky"))
        val songs = listOf(song.copy(id = "a"), Track(id = "b"), song.copy(id = "c", duration = 10), song.copy(id = "d"))
        val index = TrackIndex(songs)
        val rows = index.select("  SKY guest  lig ", TrackOrder.Duration, true)
        assertEquals(listOf("c", "a", "d"), rows.tracks.map { it.id })
        assertEquals(listOf(3, 1, 4), rows.numbers)
        assertEquals(emptyList<Track>(), index.select("missing", TrackOrder.Duration, true).tracks)
        assertEquals(songs, index.select("", TrackOrder.Original, false).tracks)
    }
}
