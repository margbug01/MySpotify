package dev.margbug.vinyl

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.yield
import org.junit.Assert.assertEquals
import org.junit.Test

class LoadTest {
    // Two views ask for one page: cancelling the slower one leaves the first's answer. The home
    // page showed "coroutine was canceled" once the sidebar asked for it too (2026-12-27).
    @Test
    fun aCancelledLoadKeepsWhatIsThere() = runBlocking {
        val slow = launch { load("two-askers") { CompletableDeferred<String>().await() } }
        yield()
        load("two-askers") { "home" }
        slow.cancelAndJoin()
        assertEquals(Remote.Ok("home"), Pages.loaded["two-askers"])
    }
}
