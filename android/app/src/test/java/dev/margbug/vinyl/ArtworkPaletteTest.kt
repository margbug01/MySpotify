package dev.margbug.vinyl

import androidx.compose.ui.graphics.Color
import org.junit.Assert.assertTrue
import org.junit.Test

class ArtworkPaletteTest {
    // Bright yellow, white-border, light-paper, neon, B&W, and pure saturated
    // covers must all yield Now Playing backdrop stops that keep white text
    // above WCAG AA (4.5:1) so controls never wash out.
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
        for ((name, raw) in cases) {
            val colors = buildArtworkColors(raw, raw)
            val topContrast = contrastRatio(Color.White, colors.top)
            val midContrast = contrastRatio(Color.White, colors.mid)
            val bottomContrast = contrastRatio(Color.White, colors.bottom)
            assertTrue("$name top contrast was $topContrast", topContrast >= 4.5f)
            assertTrue("$name mid contrast was $midContrast", midContrast >= 6.0f)
            assertTrue("$name bottom contrast was $bottomContrast", bottomContrast >= 9.0f)
        }
    }
}
