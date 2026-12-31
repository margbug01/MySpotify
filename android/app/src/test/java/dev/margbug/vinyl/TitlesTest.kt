package dev.margbug.vinyl

import org.junit.Assert.assertEquals
import org.junit.Test

class TitlesTest {
    // A concert's name, place and year fold into "(Live)"; who else sings, which version it is, and
    // names that only sound like a concert stay. The cases are the iPhone app's (ios/tests/check_titles.swift).
    @Test
    fun concertSuffixesFoldAndEverythingElseStays() {
        val hins = "Hins Live in Passion 張敬軒演唱會 2014"
        data class Case(val track: String, val album: String, val name: String, val live: Boolean)
        val cases = listOf(
            Case("櫻花樹下 - Live at Hong Kong Coliseum / 2014", hins, "櫻花樹下", true),
            Case("櫻花樹下 (Hins Live in Passion 張敬軒演唱會 2014 Live)", hins, "櫻花樹下", true),
            Case("披星戴月 - Hins Live in Passion 2014", hins, "披星戴月", true),
            Case("披星戴月 - Hins in Passion", hins, "披星戴月", true),
            Case("Medley - 井 / 留白 (Hins Live in Passion 張敬軒演唱會 2014)", hins, "Medley - 井 / 留白", true),
            Case("Overture (Live)", "The Next 20 HINS LIVE IN HONG KONG 張敬軒演唱會 (Live)", "Overture", true),
            Case("迷失表參道 - Live", "酷愛張敬軒演唱會 (Live)", "迷失表參道", true),
            Case("Hot Summer - Live 88", "張國榮演唱會'88", "Hot Summer", true),
            Case("Overture - Live in Hong Kong/2000", "張國榮熱.情演唱會", "Overture", true),
            Case("Who Wants to Live Forever - Live At Wembley Stadium / July 1986", "Live at Wembley Stadium", "Who Wants to Live Forever", true),
            Case("晴天（现场版）", "2004无与伦比演唱会", "晴天", true),
            Case("Fix You - Live in Buenos Aires (2017)", "Live in Buenos Aires", "Fix You", true),
            Case("櫻花樹下 (feat. XXX) - XXX演唱會 2014 Live", hins, "櫻花樹下 (feat. XXX)", true),
            Case("青春常駐 (feat. 譚玉瑛) (Hins Live in Passion 張敬軒演唱會 2014)", hins, "青春常駐 (feat. 譚玉瑛)", true),
            Case("Heroes - Live - 2017 Remaster", "Stage", "Heroes - 2017 Remaster", true),
            Case("迷失表參道 (Live in Passion 2014 Studio Edition) (Hins Live in Passion 張敬軒演唱會 2014)", hins, "迷失表參道 (Live in Passion 2014 Studio Edition)", true),
            Case("HATE THAT I LOVE YOU (粵)", hins, "HATE THAT I LOVE YOU (粵)", false),
            Case("MY WAY (國)", "張敬軒UNPLUGGED第一樂章音樂會", "MY WAY (國)", false),
            Case("Overture - 春秋 (演奏版)", "張敬軒X香港中樂團《盛樂》演唱會", "Overture - 春秋 (演奏版)", false),
            Case("Hotel California - 2013 Remaster", "Hotel California (2013 Remaster)", "Hotel California - 2013 Remaster", false),
            Case("Live Forever", "Definitely Maybe", "Live Forever", false),
            Case("Living on a Prayer", "Slippery When Wet", "Living on a Prayer", false),
            Case("Alive", "Ten", "Alive", false),
            Case("Live and Let Die", "Live and Let Die", "Live and Let Die", false),
            Case("What For (I Live For You)", "Songs", "What For (I Live For You)", false),
            Case("Today (Live in the Moment)", "Songs", "Today (Live in the Moment)", false),
            Case("1999", "1999", "1999", false),
            Case("(Live)", "Live", "(Live)", false),
            Case("", "", "", false),
        )
        for (c in cases) assertEquals(c.track, TrackTitle(c.name, c.live), displayTrackTitle(c.track, c.album))
    }

    // Each disc counts its songs from one, but a tap on one plays from its place on the whole album.
    @Test
    fun discsKeepTheirPlaceOnTheAlbum() {
        val album = listOf(1, 1, 2, 2, 2, 3).mapIndexed { i, disc -> Track(id = "$i", discNumber = disc) }
        assertEquals(listOf(Triple(1, 0, 2), Triple(2, 2, 3), Triple(3, 5, 1)), discs(album).map { Triple(it.number, it.first, it.tracks.size) })
        assertEquals(listOf(0), discs(album.take(2)).map { it.number })
    }
}
