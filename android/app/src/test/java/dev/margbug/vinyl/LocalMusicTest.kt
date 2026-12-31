package dev.margbug.vinyl

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LocalMusicTest {
    // A file named "Artist - Title" is read as its artist and title, a plain
    // name is only a title, and a bitrate suffix is left out either way.
    @Test
    fun namesSplitIntoTitleAndArtist() {
        assertEquals("One More Time" to "Daft Punk", splitLocalName("Daft Punk - One More Time.mp3"))
        assertEquals(
            "Decadence [Official Audio]" to "Disturbed",
            splitLocalName("Disturbed - Decadence [Official Audio] (128 kbps).mp3"),
        )
        assertEquals("B - C" to "A", splitLocalName("A - B - C.flac"))
        assertEquals("intro" to "", splitLocalName("intro.flac"))
        assertEquals("intro" to "", splitLocalName("intro (128 kbps).mp3"))
    }

    // Audio is recognised by its MIME type or by its extension, whatever the case.
    @Test
    fun audioFilesAreRecognised() {
        assertTrue(isAudio("audio/mpeg", "track.bin"))
        assertTrue(isAudio("", "Song.FLAC"))
        assertTrue(isAudio("application/octet-stream", "voice.opus"))
        assertFalse(isAudio("image/jpeg", "cover.jpg"))
        assertFalse(isAudio("", "notes.txt"))
    }

    // The same file always gets the same local ID, and different files get
    // different ones.
    @Test
    fun idsFollowTheFileUri() {
        val a = localID("content://tree/music/a.mp3")
        assertEquals(a, localID("content://tree/music/a.mp3"))
        assertTrue(a.startsWith("local-"))
        assertEquals("local-".length + 16, a.length)
        assertFalse(a == localID("content://tree/music/b.mp3"))
    }
}
