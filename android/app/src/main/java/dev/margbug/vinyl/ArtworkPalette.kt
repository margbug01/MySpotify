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
import androidx.core.graphics.scale
import coil3.imageLoader
import coil3.request.ImageRequest
import coil3.request.SuccessResult
import coil3.request.allowHardware
import coil3.toBitmap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min

// ArtworkColors are the colours a page and the player take from a cover: top,
// mid and bottom run down it, deep enough for white text or, if isLight, pale
// enough for black; glow is the cover's own colour, to be laid thinly over a
// light page.
data class ArtworkColors(val top: Color, val mid: Color, val bottom: Color, val glow: Color, val isLight: Boolean = false) {
    // Dark whatever the cover, for a card in the dark and round a video.
    val deep: ArtworkColors get() = if (isLight) buildArtworkColors(glow, glow) else this

    companion object {
        // What stands before a cover is in, and for one without a colour of
        // its own: black, white, grey.
        val FallbackDark = ArtworkColors(
            top = hslToColor(220f, 0.06f, 0.27f),
            mid = hslToColor(220f, 0.06f, 0.19f),
            bottom = hslToColor(220f, 0.06f, 0.10f),
            glow = hslToColor(220f, 0.06f, 0.42f),
        )
    }
}

private val paletteCache = LruCache<String, ArtworkColors>(48)

// rememberArtworkColors loads a cover image off the main thread, extracts its
// colours once per URL, and returns ArtworkColors with contrast safety. Until
// another cover's are in, the last one's stay.
@Composable
fun rememberArtworkColors(url: String): ArtworkColors {
    val context = LocalContext.current
    var colors by remember {
        mutableStateOf(paletteCache.get(url) ?: ArtworkColors.FallbackDark)
    }
    LaunchedEffect(url, Pages.network) {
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
                val loader = context.imageLoader
                val req = ImageRequest.Builder(context)
                    .data(url)
                    .size(160)
                    .allowHardware(false)
                    .build()
                val result = loader.execute(req)
                val bmp = (result as? SuccessResult)?.image?.toBitmap()
                bmp?.let { extractArtworkColors(it) }
            } catch (_: Exception) {
                null
            }
        }
        if (extracted == null) {
            colors = ArtworkColors.FallbackDark
            return@LaunchedEffect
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
        l -= 0.01f
        candidate = hslToColor(h, s, l)
    }
    return candidate
}

// extractArtworkColors takes the colours of the cover's inside: a white or
// black frame round a sleeve is not its colour.
fun extractArtworkColors(bitmap: Bitmap): ArtworkColors {
    val n = 40
    val insetX = (bitmap.width * 0.12f).toInt()
    val insetY = (bitmap.height * 0.12f).toInt()
    val inside = Bitmap.createBitmap(bitmap, insetX, insetY, bitmap.width - insetX * 2, bitmap.height - insetY * 2)
    val pixels = IntArray(n * n)
    inside.scale(n, n).getPixels(pixels, 0, n, 0, 0, n, n)
    return artworkColorsOf(pixels)
}

// artworkColorsOf sorts the pixels into hues of 20 degrees and takes the
// strongest, and a second well away from it for the foot of the page. A speck
// of colour on a black and white sleeve does not make its page that colour. A
// sleeve pale for the most part has a haze of its own white instead.
internal fun artworkColorsOf(pixels: IntArray): ArtworkColors {
    class Hue(var weight: Float = 0f, var count: Int = 0, var r: Float = 0f, var g: Float = 0f, var b: Float = 0f) {
        val color get() = Color(r / weight, g / weight, b / weight)
    }
    val hues = List(18) { Hue() }
    // Those both bright to the eye and pale: vivid yellow is bright too, but no
    // pale sleeve.
    val pale = Hue()
    var luma = 0f
    for (pixel in pixels) {
        val c = Color(pixel)
        val (h, s, l) = rgbToHsl(c)
        val y = 0.2126f * c.red + 0.7152f * c.green + 0.0722f * c.blue
        luma += y
        if (y >= 0.7f && l >= 0.7f) pale.apply {
            weight++
            r += c.red
            g += c.green
            b += c.blue
        }
        if (s < 0.14f || l !in 0.10f..0.88f) continue
        val weight = max(c.red, max(c.green, c.blue)) - min(c.red, min(c.green, c.blue))
        hues[(h / 20f).toInt().coerceIn(0, 17)].apply {
            this.weight += weight
            count++
            r += c.red * weight
            g += c.green * weight
            b += c.blue * weight
        }
    }
    val ranked = hues.filter { it.count > pixels.size / 25 }.sortedByDescending { it.weight }
    val deep = ranked.firstOrNull()?.let { main ->
        val hue = rgbToHsl(main.color)[0]
        val other = ranked.drop(1).firstOrNull {
            val away = abs(rgbToHsl(it.color)[0] - hue)
            it.weight > main.weight / 4 && min(away, 360f - away) > 24f
        } ?: main
        buildArtworkColors(main.color, other.color)
    } ?: ArtworkColors.FallbackDark
    val light = luma / pixels.size >= 0.72f && pale.weight / pixels.size >= 0.6f
    return if (light) paleArtworkColors(pale.color, deep.glow) else deep
}

// paleArtworkColors is a haze of a pale sleeve's own white. Near white the
// least cast counts as strong colour, so its strength goes by how far red,
// green and blue are apart.
private fun paleArtworkColors(white: Color, glow: Color): ArtworkColors {
    val cast = max(white.red, max(white.green, white.blue)) - min(white.red, min(white.green, white.blue))
    val own = rgbToHsl(white)
    val hue = if (cast < 0.01f) 215f else own[0]
    val strength = if (cast < 0.01f) 0.12f else min(0.5f, min(own[1], cast * 12))
    return ArtworkColors(
        top = hslToColor(hue, strength, 0.89f),
        mid = hslToColor(hue, strength, 0.94f),
        bottom = hslToColor(hue, strength, 0.97f),
        glow = glow,
        isLight = true,
    )
}

// buildArtworkColors makes the stops a page runs down, each dark enough for
// white text, the smaller text at 76% of it too.
fun buildArtworkColors(primaryRaw: Color, secondaryRaw: Color): ArtworkColors {
    if (rgbToHsl(primaryRaw)[1] < 0.08f) return ArtworkColors.FallbackDark
    return ArtworkColors(
        top = clampForBackdrop(primaryRaw, targetMaxLightness = 0.36f, targetMinLightness = 0.22f, maxSaturation = 0.78f, minContrastAgainstWhite = 7f),
        mid = clampForBackdrop(primaryRaw, targetMaxLightness = 0.25f, targetMinLightness = 0.15f, maxSaturation = 0.72f, minContrastAgainstWhite = 9.5f),
        bottom = clampForBackdrop(secondaryRaw, targetMaxLightness = 0.15f, targetMinLightness = 0.09f, maxSaturation = 0.62f, minContrastAgainstWhite = 12.5f),
        glow = clampForBackdrop(primaryRaw, targetMaxLightness = 0.55f, targetMinLightness = 0.38f, maxSaturation = 1f, minContrastAgainstWhite = 1f),
    )
}
