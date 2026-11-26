package dev.margbug.vinyl

import android.graphics.Bitmap
import android.util.LruCache
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.platform.LocalContext
import androidx.palette.graphics.Palette
import coil3.ImageLoader
import coil3.request.ImageRequest
import coil3.request.SuccessResult
import coil3.request.allowHardware
import coil3.toBitmap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min

// ArtworkColors holds cover-extracted atmospheric colors that always keep
// white foreground text and controls legible on Now Playing.
data class ArtworkColors(
    val top: Color,
    val mid: Color,
    val bottom: Color,
    val glow: Color,
    val onSurface: Color = Color.White,
) {
    companion object {
        val FallbackDark = ArtworkColors(
            top = Color(0xFF2B2825),
            mid = Color(0xFF1C1A18),
            bottom = Color(0xFF100F0E),
            glow = Color(0xFF423D38),
            onSurface = Color.White,
        )
    }
}

private val paletteCache = LruCache<String, ArtworkColors>(48)

// rememberArtworkColors loads a cover image off the main thread, extracts its
// Palette swatches once per URL, and returns ArtworkColors with contrast safety.
@Composable
fun rememberArtworkColors(url: String): ArtworkColors {
    val context = LocalContext.current
    var colors by remember(url) {
        mutableStateOf(paletteCache.get(url) ?: ArtworkColors.FallbackDark)
    }
    LaunchedEffect(url) {
        if (url.isEmpty()) {
            colors = ArtworkColors.FallbackDark
            return@LaunchedEffect
        }
        paletteCache.get(url)?.let {
            colors = it
            return@LaunchedEffect
        }
        val extracted = withContext(Dispatchers.IO) {
            try {
                val loader = ImageLoader(context)
                val req = ImageRequest.Builder(context)
                    .data(url)
                    .size(160)
                    .allowHardware(false)
                    .build()
                val result = loader.execute(req)
                val bmp = (result as? SuccessResult)?.image?.toBitmap()
                if (bmp != null) extractArtworkColors(bmp) else ArtworkColors.FallbackDark
            } catch (_: Exception) {
                ArtworkColors.FallbackDark
            }
        }
        paletteCache.put(url, extracted)
        colors = extracted
    }
    return colors
}

// Contrast ratio per WCAG 2.1 (1.0 .. 21.0).
fun contrastRatio(a: Color, b: Color): Float {
    val la = a.luminance()
    val lb = b.luminance()
    val hi = max(la, lb)
    val lo = min(la, lb)
    return (hi + 0.05f) / (lo + 0.05f)
}

internal fun rgbToHsl(c: Color): FloatArray {
    val r = c.red
    val g = c.green
    val b = c.blue
    val maxC = max(r, max(g, b))
    val minC = min(r, min(g, b))
    val l = (maxC + minC) / 2f
    if (maxC == minC) return floatArrayOf(0f, 0f, l)
    val d = maxC - minC
    val s = if (l > 0.5f) d / (2f - maxC - minC) else d / (maxC + minC)
    val h = when (maxC) {
        r -> ((g - b) / d + (if (g < b) 6f else 0f)) * 60f
        g -> ((b - r) / d + 2f) * 60f
        else -> ((r - g) / d + 4f) * 60f
    }
    return floatArrayOf(h, s, l)
}

internal fun hslToColor(h: Float, s: Float, l: Float): Color {
    val hue = ((h % 360f) + 360f) % 360f
    val sat = s.coerceIn(0f, 1f)
    val lig = l.coerceIn(0f, 1f)
    val c = (1f - abs(2f * lig - 1f)) * sat
    val x = c * (1f - abs((hue / 60f) % 2f - 1f))
    val m = lig - c / 2f
    val (r, g, b) = when {
        hue < 60f -> Triple(c, x, 0f)
        hue < 120f -> Triple(x, c, 0f)
        hue < 180f -> Triple(0f, c, x)
        hue < 240f -> Triple(0f, x, c)
        hue < 300f -> Triple(x, 0f, c)
        else -> Triple(c, 0f, x)
    }
    return Color(r + m, g + m, b + m, 1f)
}

// clampForBackdrop shifts a swatch into a rich atmospheric range whose contrast
// against white text meets at least minContrastAgainstWhite (default 4.8:1).
fun clampForBackdrop(
    raw: Color,
    targetMaxLightness: Float,
    targetMinLightness: Float,
    maxSaturation: Float = 0.72f,
    minContrastAgainstWhite: Float = 4.8f,
): Color {
    val hsl = rgbToHsl(raw)
    val h = hsl[0]
    val s = if (hsl[1] < 0.08f) hsl[1] * 0.5f else hsl[1].coerceAtMost(maxSaturation)
    var l = hsl[2].coerceIn(targetMinLightness, targetMaxLightness)
    var candidate = hslToColor(h, s, l)
    while (contrastRatio(Color.White, candidate) < minContrastAgainstWhite && l > 0.06f) {
        l -= 0.025f
        candidate = hslToColor(h, s, l)
    }
    return candidate
}

// extractArtworkColors pulls atmospheric swatches from the interior of a cover
// (ignoring outer 12% borders so Polaroid/white-framed sleeves still pick real
// artwork hues) and enforces contrast guarantees for readability.
fun extractArtworkColors(bitmap: Bitmap): ArtworkColors {
    val w = bitmap.width
    val h = bitmap.height
    val insetX = (w * 0.12f).toInt().coerceAtMost(w / 4)
    val insetY = (h * 0.12f).toInt().coerceAtMost(h / 4)
    val palette = Palette.from(bitmap)
        .maximumColorCount(16)
        .apply {
            if (w - insetX * 2 > 8 && h - insetY * 2 > 8) {
                setRegion(insetX, insetY, w - insetX, h - insetY)
            }
        }
        .generate()

    val swatches = listOfNotNull(
        palette.vibrantSwatch,
        palette.darkVibrantSwatch,
        palette.mutedSwatch,
        palette.darkMutedSwatch,
        palette.lightVibrantSwatch,
        palette.dominantSwatch,
    )
    val primaryRaw = swatches.firstOrNull { sw ->
        val hsl = rgbToHsl(Color(sw.rgb))
        hsl[1] >= 0.14f && hsl[2] in 0.10f..0.88f
    }?.let { Color(it.rgb) }
        ?: swatches.firstOrNull()?.let { Color(it.rgb) }
        ?: return ArtworkColors.FallbackDark

    val secondaryRaw = swatches
        .map { Color(it.rgb) }
        .firstOrNull { candidate ->
            val h1 = rgbToHsl(primaryRaw)[0]
            val h2 = rgbToHsl(candidate)[0]
            val diff = abs(h1 - h2).let { min(it, 360f - it) }
            diff > 24f && rgbToHsl(candidate)[1] >= 0.14f
        }
        ?: palette.darkMutedSwatch?.let { Color(it.rgb) }
        ?: primaryRaw

    return buildArtworkColors(primaryRaw, secondaryRaw)
}

// buildArtworkColors maps extracted swatches into contrast-safe backdrop stops.
// Separated from Bitmap/Palette so JVM unit tests verify contrast guarantees directly.
fun buildArtworkColors(primaryRaw: Color, secondaryRaw: Color): ArtworkColors {
    val hsl = rgbToHsl(primaryRaw)
    if (hsl[1] < 0.08f) {
        val tintHue = 220f
        val top = hslToColor(tintHue, 0.05f, 0.24f)
        val mid = hslToColor(tintHue, 0.05f, 0.15f)
        val bottom = hslToColor(tintHue, 0.05f, 0.09f)
        val glow = hslToColor(tintHue, 0.07f, 0.33f)
        return ArtworkColors(top = top, mid = mid, bottom = bottom, glow = glow, onSurface = Color.White)
    }

    val top = clampForBackdrop(primaryRaw, targetMaxLightness = 0.32f, targetMinLightness = 0.18f, maxSaturation = 0.68f, minContrastAgainstWhite = 4.8f)
    val mid = clampForBackdrop(secondaryRaw, targetMaxLightness = 0.22f, targetMinLightness = 0.11f, maxSaturation = 0.60f, minContrastAgainstWhite = 6.5f)
    val bottom = clampForBackdrop(secondaryRaw, targetMaxLightness = 0.12f, targetMinLightness = 0.06f, maxSaturation = 0.50f, minContrastAgainstWhite = 10.0f)
    val glow = clampForBackdrop(primaryRaw, targetMaxLightness = 0.42f, targetMinLightness = 0.26f, maxSaturation = 0.78f, minContrastAgainstWhite = 3.5f)
    return ArtworkColors(top = top, mid = mid, bottom = bottom, glow = glow, onSurface = Color.White)
}
