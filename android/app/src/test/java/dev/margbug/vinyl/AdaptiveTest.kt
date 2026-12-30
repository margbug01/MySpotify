package dev.margbug.vinyl

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AdaptiveTest {
    // A narrow window or a phone on its side gets the phone's layout, and two panes need a wide, tall, landscape one.
    @Test
    fun layoutFollowsTheWindow() {
        assertEquals(Shell.Phone, shellFor(411, 915))
        assertEquals(Shell.Phone, shellFor(915, 411))
        assertEquals(Shell.Drawer, shellFor(800, 1280))
        assertEquals(Shell.Sidebar, shellFor(1280, 800))
        assertTrue(twoPane(1280, 800))
        assertFalse(twoPane(800, 1280))
        assertFalse(twoPane(915, 411))
    }

    // Back walks what was visited, forward goes there again, and opening something new drops what was ahead.
    @Test
    fun backAndForwardWalkTheHistory() {
        val app = AppState()
        app.open(Page.Charts)
        app.open(Page.Charts)
        app.open(Page.Recent)
        app.back()
        assertEquals(Page.Charts, app.current)
        assertTrue(app.canGoForward)
        app.goForward()
        assertEquals(Page.Recent, app.current)
        app.back()
        app.back()
        assertEquals(null, app.current)
        app.goForward()
        app.open(Page.Browse)
        assertFalse(app.canGoForward)
    }
}
