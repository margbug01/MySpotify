package dev.margbug.vinyl

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class NowPlayingBehaviorTest {
    // The MV intro delays synced lyrics, and tapping a line seeks past the same intro.
    @Test
    fun lyricsAndSeekingFollowVideoLead() {
        val p = json.decodeFromString<Playback>("""{"positionMs":3000,"videoLeadMs":5000,"showsVideo":true}""")
        val lines = listOf(LyricLine(at = 0), LyricLine(at = 9000))
        assertEquals(-1, activeLyricIndex(lines, p.lyricPositionMs, true))
        val target = p.lyricSeekMs(lines[1])
        assertEquals(14000L, target)
        assertEquals(1, activeLyricIndex(lines, p.copy(positionMs = target).lyricPositionMs, true))
        assertEquals(9000L, Playback().lyricSeekMs(lines[1]))
    }

    // Dropping below the last song appends it, and dragging across the playing song never rewrites history.
    @Test
    fun droppingUpcomingSongsUsesTheOriginalQueueSlots() {
        val queue = Queue(at = 1, tracks = List(5) { Track(id = "$it") })
        assertEquals(5, queueInsertion(queue, 2, 4))
        assertEquals(2, queueInsertion(queue, 4, 2))
        assertEquals(null, queueInsertion(queue, 3, 1))
        assertEquals(null, queueInsertion(queue, 0, 4))
    }

    // Swiping down Now Playing must dismiss past the distance threshold or on a
    // fast downward fling, while snapping back on short slow drags or upward swipes.
    @Test
    fun swipeDownDismissesOnDistanceOrVelocityAndSnapsBackOtherwise() {
        val h = 2000f
        assertFalse(shouldDismissNowPlaying(offsetPx = 0f, velocityPxPerSec = 0f, containerHeightPx = h))
        assertFalse(shouldDismissNowPlaying(offsetPx = -100f, velocityPxPerSec = 1500f, containerHeightPx = h))
        assertFalse(shouldDismissNowPlaying(offsetPx = 180f, velocityPxPerSec = 200f, containerHeightPx = h))
        assertFalse(shouldDismissNowPlaying(offsetPx = 20f, velocityPxPerSec = 1500f, containerHeightPx = h))
        assertTrue(shouldDismissNowPlaying(offsetPx = 450f, velocityPxPerSec = 0f, containerHeightPx = h))
        assertTrue(shouldDismissNowPlaying(offsetPx = 120f, velocityPxPerSec = 1100f, containerHeightPx = h))
    }

    // Releasing the progress bar clamps out-of-bounds drag fractions so seeking
    // past the track edges never sends negative or past-end timestamps.
    @Test
    fun seekPositionOnReleaseClampsFractionToTrackBounds() {
        assertEquals(0L, seekPositionMs(-0.25f, 200_000L))
        assertEquals(100_000L, seekPositionMs(0.5f, 200_000L))
        assertEquals(200_000L, seekPositionMs(1.4f, 200_000L))
        assertEquals(0L, seekPositionMs(0.5f, 0L))
    }

    // Active lyric selection tracks the latest synced line at or before the current
    // position and stays -1 for unsynced lyrics.
    @Test
    fun activeLyricTracksSyncedPositionAndIgnoresUnsynced() {
        val lines = listOf(
            LyricLine(at = 10_000, text = "first"),
            LyricLine(at = 25_000, text = "second"),
            LyricLine(at = 40_000, text = "third"),
        )
        assertEquals(-1, activeLyricIndex(lines, 5_000, synced = true))
        assertEquals(0, activeLyricIndex(lines, 10_000, synced = true))
        assertEquals(1, activeLyricIndex(lines, 39_999, synced = true))
        assertEquals(2, activeLyricIndex(lines, 60_000, synced = true))
        assertEquals(-1, activeLyricIndex(lines, 30_000, synced = false))
    }
}
