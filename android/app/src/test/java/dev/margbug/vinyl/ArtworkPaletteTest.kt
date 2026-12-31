package dev.margbug.vinyl

import androidx.compose.ui.graphics.Color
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
}
