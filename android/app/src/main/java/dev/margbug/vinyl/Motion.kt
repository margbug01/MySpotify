package dev.margbug.vinyl

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource

// The motion pieces shared by the pages and the player.

// press is a click that sinks what it is on under the finger and springs it
// back, instead of a ripple: for cards, tiles and buttons.
@OptIn(ExperimentalFoundationApi::class)
fun Modifier.press(
    depth: Float = 0.95f,
    enabled: Boolean = true,
    onClick: () -> Unit,
) = composed {
    val source = remember { MutableInteractionSource() }
    val down by source.collectIsPressedAsState()
    val scale by animateFloatAsState(
        if (down) depth else 1f,
        if (down) spring(dampingRatio = 1f, stiffness = 1400f) else spring(dampingRatio = 0.5f, stiffness = 500f),
        label = "press",
    )
    graphicsLayer { scaleX = scale; scaleY = scale }
        .combinedClickable(interactionSource = source, indication = null, enabled = enabled, onClick = onClick)
}

// popScale pops something just switched: small, then springing back to size.
// The first time it shows it stays still.
@androidx.compose.runtime.Composable
fun popScale(on: Boolean): Float {
    val scale = remember { Animatable(1f) }
    val first = remember { booleanArrayOf(true) }
    LaunchedEffect(on) {
        if (first[0]) {
            first[0] = false
            return@LaunchedEffect
        }
        scale.snapTo(0.6f)
        scale.animateTo(1f, spring(dampingRatio = 0.4f, stiffness = 500f))
    }
    return scale.value
}

// DockScroll folds the bottom dock as a page is scrolled down and opens it
// again on the way back up. It watches every page's list from above, so a
// page does nothing for it. threshold is how far, in pixels, a finger has to
// travel one way before the dock answers.
class DockScroll(private val threshold: Float) : NestedScrollConnection {
    var folded by mutableStateOf(false)
        private set
    private var travel = 0f

    fun open() {
        folded = false
        travel = 0f
    }

    override fun onPostScroll(consumed: Offset, available: Offset, source: NestedScrollSource): Offset {
        if (source != NestedScrollSource.UserInput) return Offset.Zero
        // Pulled further than the top of the page: open.
        if (available.y > 0f) {
            open()
            return Offset.Zero
        }
        val dy = consumed.y
        if (dy == 0f) return Offset.Zero
        travel = if (travel * dy < 0f) dy else travel + dy
        if (travel < -threshold) folded = true else if (travel > threshold) folded = false
        return Offset.Zero
    }
}

// sungChars is how much of a lyric line has been sung at positionMs, in
// characters with a fraction for the one being sung. Spotify times lines, not
// words, so the characters share the line's time evenly: up to the line's own
// end where it has one, else up to the next line, at no slower than one
// character in 400 ms so a line before an interlude does not crawl.
fun sungChars(at: Long, end: Long, nextAt: Long?, positionMs: Long, chars: Int): Float {
    if (chars <= 0) return 0f
    val slowest = chars * 400L
    val duration = when {
        end > at -> end - at
        nextAt != null && nextAt > at -> minOf((nextAt - at) * 9 / 10, slowest)
        else -> slowest
    }.coerceAtLeast(1L)
    return ((positionMs - at).toFloat() / duration).coerceIn(0f, 1f) * chars
}
