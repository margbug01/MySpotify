package dev.margbug.vinyl

import android.graphics.ColorMatrix
import android.graphics.ColorMatrixColorFilter
import android.graphics.RenderEffect
import android.graphics.RuntimeShader
import android.graphics.Shader
import android.os.Build
import androidx.annotation.RequiresApi
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.asComposeRenderEffect
import androidx.compose.ui.graphics.drawOutline
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.layer.GraphicsLayer
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.graphics.rememberGraphicsLayer
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

// The app's one material, liquid glass: what is behind it comes through
// blurred and a little richer in colour, bent at the edge as by a rounded
// slab, under a sheen and a bright rim.

// Backdrop is what glass over a page looks through to: the page as it was last
// drawn. The glass has to be beside the page, never in it, or the page would
// be drawing itself.
class Backdrop(val layer: GraphicsLayer) {
    var origin by mutableStateOf(Offset.Zero)
}

val LocalBackdrop = compositionLocalOf<Backdrop?> { null }

@Composable
fun rememberBackdrop(): Backdrop {
    val layer = rememberGraphicsLayer()
    return remember(layer) { Backdrop(layer) }
}

// recordedIn has b be what this draws. Before Android 12 nothing blurs it.
fun Modifier.recordedIn(b: Backdrop): Modifier = if (Build.VERSION.SDK_INT < 31) this else
    onGloballyPositioned { b.origin = it.positionInRoot() }
        .drawWithContent {
            b.layer.record { this@drawWithContent.drawContent() }
            drawLayer(b.layer)
        }

// LiquidGlass is glass floating over a page: the dock, the mini player, the
// buttons along the top. Before Android 12 it is nearly opaque instead, for
// what is on it to read.
@Composable
fun LiquidGlass(
    shape: Shape,
    modifier: Modifier = Modifier,
    backdrop: Backdrop? = LocalBackdrop.current,
    elevation: Dp = 14.dp,
    blur: Dp = 24.dp,
    content: @Composable () -> Unit,
) {
    val vc = LocalVinylColors.current
    var at by remember { mutableStateOf(Offset.Zero) }
    val cast = if (vc.dark) Color(0x80000000) else Color(0x331A1420)
    val direction = LocalLayoutDirection.current
    val seen = backdrop.takeIf { Build.VERSION.SDK_INT >= 31 }
    Box(
        modifier
            .shadow(elevation, shape, ambientColor = cast, spotColor = cast)
            .clip(shape)
            .onGloballyPositioned { at = it.positionInRoot() },
    ) {
        if (Build.VERSION.SDK_INT >= 31 && seen != null) {
            Box(
                Modifier
                    .matchParentSize()
                    .graphicsLayer {
                        val corner = (shape.createOutline(size, direction, this) as? Outline.Rounded)?.roundRect?.topLeftCornerRadius?.x ?: 0f
                        renderEffect = if (size.minDimension < 1f) null else seenThrough(size, corner, blur.toPx(), 14.dp.toPx()).asComposeRenderEffect()
                    }
                    .drawBehind {
                        val by = seen.origin - at
                        translate(by.x, by.y) { drawLayer(seen.layer) }
                    },
            )
        }
        val fill = if (seen != null) vc.glassFill else vc.glassFill.copy(alpha = 0.94f)
        Box(Modifier.matchParentSize().drawBehind { glass(shape, fill, vc) })
        content()
    }
}

// glass is the same material for what lies in a page and scrolls with it:
// there is only the page's own colour behind it, so nothing to blur.
fun Modifier.glass(shape: Shape, fill: Color? = null): Modifier = composed {
    val vc = LocalVinylColors.current
    clip(shape).drawBehind { glass(shape, fill ?: vc.glassPillActive, vc) }
}

// Drawn inside a clip to shape: the strokes show their inner half alone.
private fun DrawScope.glass(shape: Shape, fill: Color, vc: VinylColors) {
    val outline = shape.createOutline(size, layoutDirection, this)
    val white = { alpha: Float -> Color.White.copy(alpha = alpha) }
    val shine = if (vc.dark) 0.5f else 1f
    drawRect(fill)
    drawRect(Brush.verticalGradient(0f to white(0.20f * shine), 0.5f to Color.Transparent, 1f to white(0.08f * shine)))
    // Light comes from the top left: along a bar, simply from the top.
    val end = Offset(if (size.width < size.height * 1.5f) size.width else 0f, size.height)
    fun rim(width: Dp, vararg stops: Pair<Float, Color>) =
        drawOutline(outline, Brush.linearGradient(*stops, start = Offset.Zero, end = end), style = Stroke(width.toPx() * 2))
    rim(3.dp, 0f to white(0.22f * shine), 0.4f to Color.Transparent, 0.75f to Color.Transparent, 1f to white(0.12f * shine))
    val bright = vc.glassStroke
    rim(1.dp, 0f to bright, 0.45f to bright.copy(alpha = bright.alpha * 0.25f), 1f to bright.copy(alpha = bright.alpha * 0.55f))
    // On a white page a white rim alone would not show.
    if (!vc.dark) rim(0.5.dp, 0f to Color(0x14000000), 1f to Color(0x2B000000))
}

@RequiresApi(31)
private fun seenThrough(size: Size, corner: Float, blur: Float, bevel: Float): RenderEffect {
    val rich = RenderEffect.createColorFilterEffect(ColorMatrixColorFilter(ColorMatrix().apply { setSaturation(1.5f) }))
    val soft = RenderEffect.createBlurEffect(blur, blur, rich, Shader.TileMode.CLAMP)
    if (Build.VERSION.SDK_INT < 33) return soft
    val lens = RuntimeShader(LENS).apply {
        setFloatUniform("size", size.width, size.height)
        setFloatUniform("corner", corner)
        setFloatUniform("bevel", bevel)
    }
    return RenderEffect.createChainEffect(RenderEffect.createRuntimeShaderEffect(lens, "page"), soft)
}

// Within bevel of the edge, the page is seen from further in, the more so the
// nearer the edge, as through the rounded side of a slab.
private const val LENS = """
uniform shader page;
uniform float2 size;
uniform float corner;
uniform float bevel;
half4 main(float2 p) {
    float2 c = p - size / 2;
    float2 q = abs(c) - size / 2 + corner;
    float depth = corner - min(max(q.x, q.y), 0.0) - length(max(q, 0.0));
    if (depth >= bevel) return page.eval(p);
    float2 out_ = q.x > 0 && q.y > 0 ? normalize(q) : (q.x > q.y ? float2(1, 0) : float2(0, 1));
    float t = 1 - clamp(depth / bevel, 0.0, 1.0);
    float bend = (1 - sqrt(1 - t * t)) * bevel * 2.2;
    return page.eval(p - out_ * sign(c) * bend);
}
"""
