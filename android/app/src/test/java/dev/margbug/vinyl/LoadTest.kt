package dev.margbug.vinyl

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.yield
import org.junit.Assert.assertEquals
import org.junit.Test

class LoadTest {
    // A failed Go request used to show its entire URL, including the query, on the page.
    @Test
    fun separatesNetworkOutagesFromThrottling() {
        val detail = "Get https://example.org/path?q=private: dial tcp: i/o timeout"
        assertEquals(Failure.Offline, failure(detail, connected = false))
        assertEquals(Failure.Unreachable, failure(detail))
        assertEquals(Failure.Limited, failure("spotify: too many requests, again in 1m"))
        assertEquals(Failure.Other, failure("spotify: unexpected response"))
    }

    // A page recovers on its own from a dropped connection, but respects Spotify's rate limit.
    @Test
    fun retriesOnlyTransientReads() = runBlocking {
        var calls = 0
        val result = readRemote {
            if (++calls == 1) error("connection reset by peer")
            "home"
        }
        assertEquals("home", result)
        calls = 0
        runCatching { readRemote { calls++; error("429 Too Many Requests") } }
        assertEquals(1, calls)
    }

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
