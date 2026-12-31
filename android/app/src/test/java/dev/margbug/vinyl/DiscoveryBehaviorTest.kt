package dev.margbug.vinyl

import androidx.compose.ui.graphics.Color
import org.junit.Assert.assertEquals
import org.junit.Test

class DiscoveryBehaviorTest {
    // Spotify category tile colors arrive as "#rrggbb" or empty strings;
    // malformed values must fall back instead of crashing the browse grid.
    @Test
    fun parseHexColorHandlesValidAndMalformedInputs() {
        val fallback = Color(0xFF123456)
        assertEquals(Color(0xFF1DB954), parseHexColor("#1db954", fallback))
        assertEquals(Color(0xFFFA2D48), parseHexColor("FA2D48", fallback))
        assertEquals(fallback, parseHexColor("", fallback))
        assertEquals(fallback, parseHexColor("#xyz", fallback))
    }

    // Made For You shelves often repeat the same Daily Mix across sections;
    // flattening must deduplicate URIs and omit the hero Daily Mix already shown above.
    @Test
    fun madeForYouListsDeduplicatesAndExcludesHeroDaily() {
        val daily = Playlist(uri = "spotify:playlist:daily1", name = "Daily Mix 1")
        val dw = Playlist(uri = "spotify:playlist:dw", name = "Discover Weekly")
        val rr = Playlist(uri = "spotify:playlist:rr", name = "Release Radar")
        val page = CategoryPage(
            name = "Made For You",
            shelves = listOf(
                Shelf(title = "Mixes", lists = listOf(daily, dw)),
                Shelf(title = "More", lists = listOf(dw, rr)),
            ),
        )
        assertEquals(
            listOf("spotify:playlist:dw", "spotify:playlist:rr"),
            madeForYouLists(page, excludeUri = daily.uri).map { it.uri },
        )
    }

    // Regional Chinese and unsupported system languages must agree with Spotify's request language.
    @Test
    fun selectsScriptAndFallsBackToSimplifiedChinese() {
        for (tag in listOf("zh-TW", "zh-HK", "zh-MO", "zh-Hant")) {
            assertEquals("zh-Hant", languageTag(java.util.Locale.forLanguageTag(tag)))
        }
        assertEquals("zh-Hans", languageTag(java.util.Locale.forLanguageTag("zh-Hans-HK")))
        assertEquals("zh-Hans", languageTag(java.util.Locale.FRENCH))
        assertEquals("es", languageTag(java.util.Locale.forLanguageTag("es-MX")))
    }

    // The daily mix lists up to three distinct artists.
    @Test
    fun dailyArtistsSummaryDeduplicatesAndCapsArtists() {
        val tracks = listOf(
            Track(id = "1", artists = listOf(Artist("a", "YOASOBI"))),
            Track(id = "2", artists = listOf(Artist("a", "YOASOBI"), Artist("b", "Ado"))),
            Track(id = "3", artists = listOf(Artist("c", "米津玄師"))),
            Track(id = "4", artists = listOf(Artist("d", "Taylor Swift"))),
        )
        assertEquals(listOf("YOASOBI", "Ado", "米津玄師"), dailyArtists(tracks))
        assertEquals(emptyList<String>(), dailyArtists(emptyList()))
    }

    // The mix the card at the top of Home shows is not a shortcut under it too, and leaves its place to the next.
    @Test
    fun shortcutsLeaveOutTheMixAlreadyShown() {
        val home = Home(shortcuts = List(16) { HomeItem(list = Playlist(uri = "spotify:playlist:$it")) })
        assertEquals((1..6).map { "spotify:playlist:$it" }, homeShortcuts(home, 6, except = "spotify:playlist:0").map { it.list?.uri })
    }

    // The greeting turns at five, noon and six, and stays evening past midnight.
    @Test
    fun greetingFollowsTheClock() {
        assertEquals(
            listOf(R.string.good_evening, R.string.good_morning, R.string.good_morning, R.string.good_afternoon, R.string.good_afternoon, R.string.good_evening, R.string.good_evening),
            listOf(4, 5, 11, 12, 17, 18, 0).map(::greeting),
        )
    }
}
