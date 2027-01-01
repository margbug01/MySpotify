package dev.margbug.vinyl

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.toArgb
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ArtworkPaletteTest {
    // White text, and the smaller text that is white let through a little, reads on the page of
    // any cover: bright yellow, neon, light paper, plain black or white.
    @Test
    fun backdropStopsKeepWhiteTextLegibleAcrossExtremeCovers() {
        val cases = listOf(
            "white border" to Color(0xFFF4F3EF),
            "bright yellow" to Color(0xFFEBE000),
            "dark neon cyan" to Color(0xFF00D8FF),
            "light paper" to Color(0xFFE8E6E1),
            "black and white" to Color(0xFF8C8C8C),
            "pure black" to Color(0xFF050505),
            "solid vivid green" to Color(0xFF20C950),
            "crimson typography" to Color(0xFFC81E24),
        )
        val small = deepColors(AccentOption.Green).textSecondary.alpha
        for ((name, raw) in cases) {
            val colors = buildArtworkColors(raw, raw)
            for (ground in listOf(colors.top, colors.mid, colors.bottom)) {
                val white = contrastRatio(Color.White, ground)
                assertTrue("$name: white was $white", white >= 4.8f)
                val dim = Color(
                    ground.red + (1 - ground.red) * small,
                    ground.green + (1 - ground.green) * small,
                    ground.blue + (1 - ground.blue) * small,
                )
                assertTrue("$name: small text was ${contrastRatio(dim, ground)}", contrastRatio(dim, ground) >= 4.5f)
            }
        }
    }

    // A black sleeve with a thin rainbow across it stays grey: the Palette library, which leaves
    // black pixels out of its count, made the page the rainbow's colour.
    @Test
    fun aSpeckOfColourDoesNotColourThePage() {
        val pixels = IntArray(1600) { Color.Black.toArgb() }
        for (i in 0 until 50) pixels[i] = Color.Red.toArgb()
        assertEquals(ArtworkColors.FallbackDark, artworkColorsOf(pixels))
        for (i in 0 until 400) pixels[i] = Color.Red.toArgb()
        val red = artworkColorsOf(pixels).top
        assertTrue("$red", red.red > red.green * 2 && red.red > red.blue * 2)
    }

    // A sleeve pale for the most part has pale colours that keep its cast, on which dark text, the
    // smaller text and every accent read; any other has deep ones, vivid yellow and half white too.
    @Test
    fun aPaleSleeveGetsPaleColoursAndDarkText() {
        fun sleeve(main: Long, other: Long = main, part: Int = 0) =
            IntArray(1600) { Color(if (it < part) other else main).toArgb() }
        val cases = listOf(
            Triple("snow, faintly blue", sleeve(0xFFF1F4F9, 0xFF8FA6BC, 100), true),
            Triple("plain white", sleeve(0xFFFFFFFF), true),
            Triple("cream", sleeve(0xFFF3EAD8), true),
            Triple("pale pink", sleeve(0xFFF8D7DA), true),
            Triple("half white, half black", sleeve(0xFFFFFFFF, 0xFF000000, 800), false),
            Triple("vivid yellow", sleeve(0xFFEBE000), false),
            Triple("wine", sleeve(0xFF7A1230, 0xFFE8B0C0, 150), false),
            Triple("deep blue", sleeve(0xFF12337A), false),
            Triple("black", sleeve(0xFF050505), false),
        )
        for ((name, pixels, light) in cases) {
            val colors = artworkColorsOf(pixels)
            assertEquals(name, light, colors.isLight)
            for (ground in listOf(colors.top, colors.mid, colors.bottom)) {
                for (accent in AccentOption.entries) {
                    val on = coverColors(light, accent)
                    assertTrue("$name: text", contrastRatio(on.textPrimary, ground) >= 7f)
                    if (!light) continue
                    assertTrue("$name: small text", contrastRatio(on.textSecondary.compositeOver(ground), ground) >= 7f)
                    assertTrue("$name: $accent was ${contrastRatio(on.accent, ground)}", contrastRatio(on.accent, ground) >= 4.5f)
                }
            }
            assertTrue("$name: deep", !colors.deep.isLight && contrastRatio(Color.White, colors.deep.top) >= 7f)
        }
        val snow = artworkColorsOf(sleeve(0xFFF1F4F9)).top
        assertTrue("$snow", snow.blue > snow.red)
        val cream = artworkColorsOf(sleeve(0xFFF3EAD8)).top
        assertTrue("$cream", cream.red > cream.blue)
    }
}
