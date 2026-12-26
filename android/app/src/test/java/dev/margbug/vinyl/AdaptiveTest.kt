package dev.margbug.vinyl

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AdaptiveTest {
    // A narrow window gets the phone's layout even on a tablet, and two panes need a wide, landscape one.
    @Test
    fun layoutFollowsTheWindow() {
        assertEquals(Shell.Phone, shellFor(411))
        assertEquals(Shell.Phone, shellFor(599))
        assertEquals(Shell.Rail, shellFor(800))
        assertEquals(Shell.Sidebar, shellFor(1280))
        assertTrue(twoPane(1280, 800))
        assertFalse(twoPane(800, 1280))
        assertFalse(twoPane(890, 411))
    }
}
