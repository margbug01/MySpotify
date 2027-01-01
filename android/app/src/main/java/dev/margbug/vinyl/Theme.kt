package dev.margbug.vinyl

import android.content.Context
import android.content.SharedPreferences
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.edit

// AccentOption lists the selectable app accents shown in Settings.
// Default is Spotify's green, as on iOS; black reads on it, white on the rest.
// ink is dark enough for a pale cover's colours.
enum class AccentOption(val key: String, val label: Int, val light: Color, val dark: Color, val onDarkBackdrop: Color, val ink: Color, val on: Color = Color.White) {
    Green("green", R.string.spotify_green, Color(0xFF1DB954), Color(0xFF1ED760), Color(0xFF1ED760), Color(0xFF0A6A2D), on = Color.Black),
    Rose("rose", R.string.rose, Color(0xFFE92C45), Color(0xFFFF4660), Color(0xFFFF6B81), Color(0xFFB0122B)),
    Pink("pink", R.string.pink, Color(0xFFFA2D58), Color(0xFFFF4D73), Color(0xFFFF7A96), Color(0xFFB01040)),
    Amber("amber", R.string.amber, Color(0xFFD96B1A), Color(0xFFFF8F3D), Color(0xFFFFA866), Color(0xFF8F4000)),
    Cobalt("cobalt", R.string.cobalt, Color(0xFF256CE6), Color(0xFF4F92FF), Color(0xFF7CB0FF), Color(0xFF1B52B8)),
    Iris("iris", R.string.iris, Color(0xFF8446D9), Color(0xFFA770FF), Color(0xFFC29BFF), Color(0xFF6E2FC0)),
    ;

    companion object {
        fun fromKey(key: String?): AccentOption = entries.firstOrNull { it.key == key } ?: Green
    }
}

// ThemePrefs persists UI-only appearance preferences separately from Settings
// so playback/network/cache behavior in Settings.kt remains completely untouched.
object ThemePrefs {
    private var prefs: SharedPreferences? = null

    var accent by mutableStateOf(AccentOption.Green)
        private set

    fun init(context: Context) {
        if (prefs != null) return
        val p = context.applicationContext.getSharedPreferences("ui_theme", Context.MODE_PRIVATE)
        prefs = p
        accent = AccentOption.fromKey(p.getString("accent", AccentOption.Green.key))
    }

    fun chooseAccent(option: AccentOption) {
        accent = option
        prefs?.edit { putString("accent", option.key) }
    }
}

@Immutable
data class VinylColors(
    val dark: Boolean,
    val background: Color,
    val surface: Color,
    val surfaceElevated: Color,
    val textPrimary: Color,
    val textSecondary: Color,
    val textTertiary: Color,
    val divider: Color,
    val hairline: Color,
    val accent: Color,
    val onAccent: Color,
    val accentOnBackdrop: Color,
    val glassFill: Color,
    val glassStroke: Color,
    val glassPillActive: Color,
    val error: Color,
)

val LocalVinylColors = staticCompositionLocalOf { vinylColorsFor(dark = false, accent = AccentOption.Green) }

fun vinylColorsFor(dark: Boolean, accent: AccentOption): VinylColors = if (dark) {
    VinylColors(
        dark = true,
        background = Color(0xFF000000),
        surface = Color(0xFF1C1C1E),
        surfaceElevated = Color(0xFF262629),
        textPrimary = Color(0xFFFFFFFF),
        textSecondary = Color(0x99EBEBF5),
        textTertiary = Color(0x5CEBEBF5),
        divider = Color(0x26FFFFFF),
        hairline = Color(0x28FFFFFF),
        accent = accent.dark,
        onAccent = accent.on,
        accentOnBackdrop = accent.onDarkBackdrop,
        glassFill = Color(0x992A2A2E),
        glassStroke = Color(0x66FFFFFF),
        glassPillActive = Color(0x1CFFFFFF),
                error = Color(0xFFFF6961),
    )
} else {
    VinylColors(
        dark = false,
        background = Color(0xFFFFFFFF),
        surface = Color(0xFFF2F2F7),
        surfaceElevated = Color(0xFFFFFFFF),
        textPrimary = Color(0xFF111114),
        textSecondary = Color(0x993C3C43),
        textTertiary = Color(0x593C3C43),
        divider = Color(0x1C000000),
        hairline = Color(0x18000000),
        accent = accent.light,
        onAccent = accent.on,
        accentOnBackdrop = accent.onDarkBackdrop,
        glassFill = Color(0x8CFAFAFC),
        glassStroke = Color(0xF2FFFFFF),
        glassPillActive = Color(0x14000000),
                error = Color(0xFFD93025),
    )
}

// deepColors are for what stands on a cover's own dark colours, in light mode
// too: the small text is brighter than on black, the glass clearer.
fun deepColors(accent: AccentOption): VinylColors = vinylColorsFor(dark = true, accent).copy(
    textSecondary = Color(0xC2FFFFFF),
    textTertiary = Color(0x80FFFFFF),
    divider = Color(0x24FFFFFF),
    glassFill = Color(0x66303038),
)

// paleColors are for what stands on a pale cover's own colours, in dark mode too.
fun paleColors(accent: AccentOption): VinylColors = vinylColorsFor(dark = false, accent).copy(
    textSecondary = Color(0xCC111114),
    textTertiary = Color(0x99111114),
    divider = Color(0x1A000000),
    accent = accent.ink,
    onAccent = Color.White,
    accentOnBackdrop = accent.ink,
    glassPillActive = Color(0x8CFFFFFF),
    error = Color(0xFFB3261E),
)

fun coverColors(light: Boolean, accent: AccentOption) = if (light) paleColors(accent) else deepColors(accent)

// A page's play button on a cover's colours stands out most in black or white.
val VinylColors.pill get() = if (dark) Color.White else Color(0xFF1B1B1F)
val VinylColors.onPill get() = if (dark) Color.Black else Color.White

object VinylDimens {
    val SleeveRadius = 6.dp
    val HeroSleeveRadius = 8.dp
    val CardRadius = 14.dp
    val MiniPlayerRadius = 28.dp
    val ScreenHorizontal = 20.dp
    val FloatingDockHeight = 154.dp
}

private val VinylTypography = Typography(
    displaySmall = TextStyle(fontSize = 34.sp, lineHeight = 40.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.8).sp),
    headlineSmall = TextStyle(fontSize = 22.sp, lineHeight = 28.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.4).sp),
    titleLarge = TextStyle(fontSize = 21.sp, lineHeight = 26.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.3).sp),
    titleMedium = TextStyle(fontSize = 17.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold, letterSpacing = (-0.2).sp),
    titleSmall = TextStyle(fontSize = 15.sp, lineHeight = 20.sp, fontWeight = FontWeight.SemiBold),
    bodyLarge = TextStyle(fontSize = 16.sp, lineHeight = 22.sp, fontWeight = FontWeight.Normal),
    bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 19.sp, fontWeight = FontWeight.Normal),
    bodySmall = TextStyle(fontSize = 12.sp, lineHeight = 16.sp, fontWeight = FontWeight.Normal),
    labelLarge = TextStyle(fontSize = 15.sp, lineHeight = 20.sp, fontWeight = FontWeight.SemiBold),
    labelSmall = TextStyle(fontSize = 11.sp, lineHeight = 14.sp, fontWeight = FontWeight.Medium),
)

@Composable
fun VinylTheme(
    dark: Boolean = isSystemInDarkTheme(),
    accent: AccentOption = ThemePrefs.accent,
    content: @Composable () -> Unit,
) {
    val vc = vinylColorsFor(dark, accent)
    val m3 = if (dark) {
        darkColorScheme(
            primary = vc.accent,
            onPrimary = vc.onAccent,
            background = vc.background,
            onBackground = vc.textPrimary,
            surface = vc.surface,
            onSurface = vc.textPrimary,
            surfaceVariant = vc.surfaceElevated,
            onSurfaceVariant = vc.textSecondary,
            surfaceContainer = vc.surface,
            outline = vc.divider,
            error = vc.error,
        )
    } else {
        lightColorScheme(
            primary = vc.accent,
            onPrimary = vc.onAccent,
            background = vc.background,
            onBackground = vc.textPrimary,
            surface = vc.surface,
            onSurface = vc.textPrimary,
            surfaceVariant = vc.surfaceElevated,
            onSurfaceVariant = vc.textSecondary,
            surfaceContainer = vc.surface,
            outline = vc.divider,
            error = vc.error,
        )
    }
    CompositionLocalProvider(LocalVinylColors provides vc) {
        MaterialTheme(colorScheme = m3, typography = VinylTypography, content = content)
    }
}
