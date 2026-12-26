package dev.margbug.vinyl

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MotionTest {
    private fun DockScroll.drag(dy: Float, left: Float = 0f, source: NestedScrollSource = NestedScrollSource.UserInput) {
        onPostScroll(Offset(0f, dy), Offset(0f, left), source)
    }

    // Scrolling a page down folds the dock, and scrolling back or pulling at the top opens it.
    @Test
    fun dockFollowsTheFinger() {
        val dock = DockScroll(threshold = 50f)
        dock.drag(-30f)
        assertFalse(dock.folded)
        dock.drag(-30f)
        assertTrue(dock.folded)
        dock.drag(20f)
        assertTrue(dock.folded)
        dock.drag(40f)
        assertFalse(dock.folded)
        dock.drag(-60f)
        dock.drag(0f, left = 5f)
        assertFalse(dock.folded)
    }

    // A list moving on its own, such as to the current song, leaves the dock alone.
    @Test
    fun dockIgnoresScrollsNobodyDragged() {
        val dock = DockScroll(threshold = 50f)
        dock.drag(-500f, source = NestedScrollSource.SideEffect)
        assertFalse(dock.folded)
    }

    // Lyric characters light up across the line's time, and a line before an interlude does not crawl.
    @Test
    fun lyricCharactersShareTheLinesTime() {
        assertEquals(5f, sungChars(at = 1000, end = 3000, nextAt = 9000, positionMs = 2000, chars = 10), 0.01f)
        assertEquals(0f, sungChars(at = 1000, end = 0, nextAt = 3000, positionMs = 900, chars = 10), 0.01f)
        assertEquals(10f, sungChars(at = 1000, end = 0, nextAt = 3000, positionMs = 2900, chars = 10), 0.01f)
        assertEquals(10f, sungChars(at = 1000, end = 0, nextAt = 60_000, positionMs = 5100, chars = 10), 0.01f)
    }
}
