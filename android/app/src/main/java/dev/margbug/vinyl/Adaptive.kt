package dev.margbug.vinyl

import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

// Shell is how the window lays the app out, by its size alone, so that a
// tablet split in two goes back to the phone's layout. A phone turned on its
// side is wide but low, and keeps the phone's layout too. With room, the app
// is laid out as on the desktop: the sidebar beside the pages, or tucked in a
// drawer. The iPad goes by the same sizes.
enum class Shell(val sideWidth: Dp) { Phone(0.dp), Drawer(0.dp), Sidebar(232.dp) }

fun shellFor(widthDp: Int, heightDp: Int): Shell = when {
    widthDp < 600 || heightDp < 500 -> Shell.Phone
    widthDp >= 1000 -> Shell.Sidebar
    else -> Shell.Drawer
}

// twoPane is whether there is room for two things side by side: the player's
// cover beside the lyrics, an album's cover beside its songs.
fun twoPane(widthDp: Int, heightDp: Int) = widthDp >= 900 && widthDp > heightDp && heightDp >= 500

@Composable
fun isTwoPane(): Boolean {
    val c = LocalConfiguration.current
    return twoPane(c.screenWidthDp, c.screenHeightDp)
}

val LocalShell = compositionLocalOf { Shell.Phone }

// The width pages have, beside the sidebar, and the room they leave under
// their last row for what floats over it.
val LocalContentWidth = compositionLocalOf { 400 }
val LocalDockHeight = compositionLocalOf { VinylDimens.FloatingDockHeight }

// columns is how many cards of at least min wide fit across the page, two at
// the least.
@Composable
fun columns(min: Int = 180, most: Int = 6): Int = (LocalContentWidth.current / min).coerceIn(2, most)

// The desktop's two palettes (ui_kit.go), which a tablet wears; the accent
// stays the listener's.
fun deskColors(phone: VinylColors): VinylColors = if (phone.dark) {
    phone.copy(
        background = Color(0xFF141416),
        surface = Color(0xFF1C1C1F),
        surfaceElevated = Color(0xFF242428),
        textPrimary = Color(0xFFF5F5F7),
        textSecondary = Color(0x8FEBEBF5),
        textTertiary = Color(0x4DEBEBF5),
        divider = Color(0x12FFFFFF),
        hairline = Color(0x12FFFFFF),
        glassPillActive = Color(0x1AFFFFFF),
        chromeButtonFill = Color(0x0FFFFFFF),
    )
} else {
    phone.copy(
        background = Color(0xFFFFFFFF),
        surface = Color(0xFFF4F4F6),
        surfaceElevated = Color(0xFFFFFFFF),
        textPrimary = Color(0xFF1D1D1F),
        textSecondary = Color(0x9E3C3C43),
        textTertiary = Color(0x523C3C43),
        divider = Color(0x12000000),
        hairline = Color(0x12000000),
        glassPillActive = Color(0x14000000),
        chromeButtonFill = Color(0x0A000000),
    )
}
