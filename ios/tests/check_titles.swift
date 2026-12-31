// Checks what an album's page makes of its songs' names. Run it from ios/:
//   swiftc -o build/check_titles Titles.swift tests/check_titles.swift && build/check_titles
import Foundation

@main enum Titles {
    static func main() {
        let hins = "Hins Live in Passion 張敬軒演唱會 2014"
        let cases: [(String, String, String, Bool)] = [
            // Concerts, in Chinese and English, in brackets and after a dash.
            ("櫻花樹下 - Live at Hong Kong Coliseum / 2014", hins, "櫻花樹下", true),
            ("櫻花樹下 (Hins Live in Passion 張敬軒演唱會 2014 Live)", hins, "櫻花樹下", true),
            ("披星戴月 - Hins Live in Passion 2014", hins, "披星戴月", true),
            ("披星戴月 - Hins in Passion", hins, "披星戴月", true),
            ("Medley - 井 / 留白 (Hins Live in Passion 張敬軒演唱會 2014)", hins, "Medley - 井 / 留白", true),
            ("Overture (Live)", "The Next 20 HINS LIVE IN HONG KONG 張敬軒演唱會 (Live)", "Overture", true),
            ("迷失表參道 - Live", "酷愛張敬軒演唱會 (Live)", "迷失表參道", true),
            ("Hot Summer - Live 88", "張國榮演唱會'88", "Hot Summer", true),
            ("Overture - Live in Hong Kong/2000", "張國榮熱.情演唱會", "Overture", true),
            ("Who Wants to Live Forever - Live At Wembley Stadium / July 1986", "Live at Wembley Stadium", "Who Wants to Live Forever", true),
            ("晴天（现场版）", "2004无与伦比演唱会", "晴天", true),
            ("Fix You - Live in Buenos Aires (2017)", "Live in Buenos Aires", "Fix You", true),
            // Who else sings and which version it is stay.
            ("櫻花樹下 (feat. XXX) - XXX演唱會 2014 Live", hins, "櫻花樹下 (feat. XXX)", true),
            ("青春常駐 (feat. 譚玉瑛) (Hins Live in Passion 張敬軒演唱會 2014)", hins, "青春常駐 (feat. 譚玉瑛)", true),
            ("Heroes - Live - 2017 Remaster", "Stage", "Heroes - 2017 Remaster", true),
            ("迷失表參道 (Live in Passion 2014 Studio Edition) (Hins Live in Passion 張敬軒演唱會 2014)", hins, "迷失表參道 (Live in Passion 2014 Studio Edition)", true),
            ("HATE THAT I LOVE YOU (粵)", hins, "HATE THAT I LOVE YOU (粵)", false),
            ("MY WAY (國)", "張敬軒UNPLUGGED第一樂章音樂會", "MY WAY (國)", false),
            ("Overture - 春秋 (演奏版)", "張敬軒X香港中樂團《盛樂》演唱會", "Overture - 春秋 (演奏版)", false),
            ("Hotel California - 2013 Remaster", "Hotel California (2013 Remaster)", "Hotel California - 2013 Remaster", false),
            // Names that only sound like it.
            ("Live Forever", "Definitely Maybe", "Live Forever", false),
            ("Living on a Prayer", "Slippery When Wet", "Living on a Prayer", false),
            ("Alive", "Ten", "Alive", false),
            ("Live and Let Die", "Live and Let Die", "Live and Let Die", false),
            ("What For (I Live For You)", "Songs", "What For (I Live For You)", false),
            ("Today (Live in the Moment)", "Songs", "Today (Live in the Moment)", false),
            ("1999", "1999", "1999", false),
            ("(Live)", "Live", "(Live)", false),
            ("", "", "", false),
        ]
        var failed = 0
        for (track, album, name, live) in cases {
            let got = displayTrackTitle(trackName: track, albumName: album), want = TrackTitle(name: name, live: live)
            if got != want { failed += 1; print("FAIL \(track)\n  got  \(got)\n  want \(want)") }
        }
        print("\(cases.count - failed) of \(cases.count) passed")
        exit(failed == 0 ? 0 : 1)
    }
}
