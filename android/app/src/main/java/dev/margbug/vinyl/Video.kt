package dev.margbug.vinyl

import android.content.pm.ActivityInfo
import android.graphics.drawable.GradientDrawable
import android.view.ViewGroup
import android.widget.FrameLayout
import androidx.activity.compose.BackHandler
import androidx.activity.compose.LocalActivity
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Fullscreen
import androidx.compose.material.icons.rounded.FullscreenExit
import androidx.compose.material.icons.rounded.SmartDisplay
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.delay

internal class PlayerActions(
    val video: (Boolean) -> Unit = Mobile::setVideo,
    val toggle: () -> Unit = Vinyl::togglePlay,
    val seek: (Long) -> Unit = Vinyl::seek,
)

internal val LocalPlayerActions = staticCompositionLocalOf { PlayerActions() }

private fun videoLabel(episode: Boolean) = if (episode) resources.getString(R.string.video) else "MV"

@Composable
internal fun VideoMark(episode: Boolean, tint: Color = LocalVinylColors.current.textSecondary) {
    Icon(Icons.Rounded.SmartDisplay, videoLabel(episode), tint = tint,
        modifier = Modifier.padding(horizontal = 6.dp).size(16.dp))
}

@Composable
internal fun VideoToggle(p: Playback, showCover: () -> Unit) {
    val actions = LocalPlayerActions.current
    val vc = LocalVinylColors.current
    Box(Modifier.height(48.dp).widthIn(min = 48.dp).clip(CircleShape).toggleable(p.videoOn, role = Role.Switch) {
        if (it) showCover()
        actions.video(it)
    }, contentAlignment = Alignment.Center) {
        Text(videoLabel(p.track?.episode == true), fontSize = 13.sp, fontWeight = FontWeight.Bold,
            color = if (p.videoOn) vc.onPill else vc.textPrimary,
            modifier = Modifier.background(if (p.videoOn) vc.accentOnBackdrop else vc.textPrimary.copy(alpha = if (vc.dark) 0.16f else 0.1f), CircleShape)
                .padding(horizontal = 10.dp, vertical = 5.dp))
    }
}

@Composable
private fun VideoSurface(p: Playback, rounded: Boolean) {
    val web = Vinyl.videoPage?.view ?: return
    key(web) {
        AndroidView(
            modifier = Modifier.fillMaxSize(),
            factory = { context ->
                FrameLayout(context).apply {
                    if (rounded) {
                        background = GradientDrawable().apply {
                            setColor(android.graphics.Color.BLACK)
                            cornerRadius = VinylDimens.HeroSleeveRadius.value * context.resources.displayMetrics.density
                        }
                        clipToOutline = true
                    }
                    (web.parent as? ViewGroup)?.removeView(web)
                    addView(web, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                }
            },
            update = { it.keepScreenOn = p.playing },
            onRelease = { it.removeAllViews() },
        )
    }
}

@Composable
internal fun VideoCover(p: Playback, modifier: Modifier, expand: () -> Unit) {
    Box(modifier.fillMaxWidth().padding(vertical = 8.dp), contentAlignment = Alignment.Center) {
        Box(Modifier.aspectRatio(16f / 9f).clip(RoundedCornerShape(VinylDimens.HeroSleeveRadius)).background(Color.Black)) {
            VideoSurface(p, rounded = true)
            Box(Modifier.matchParentSize().clickable(onClick = expand)) {
                Icon(Icons.Rounded.Fullscreen, resources.getString(R.string.fullscreen), tint = Color.White,
                    modifier = Modifier.align(Alignment.BottomEnd).padding(8.dp).background(Color.Black.copy(alpha = 0.45f), CircleShape).padding(5.dp))
            }
        }
    }
}

@Composable
internal fun FullscreenVideo(p: Playback, exit: () -> Unit) {
    val activity = LocalActivity.current ?: return
    BackHandler(onBack = exit)
    val orientation = rememberSaveable { activity.requestedOrientation }
    DisposableEffect(activity) {
        val window = activity.window
        val bars = WindowCompat.getInsetsController(window, window.decorView)
        val behavior = bars.systemBarsBehavior
        activity.requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
        bars.systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        bars.hide(WindowInsetsCompat.Type.systemBars())
        onDispose {
            bars.show(WindowInsetsCompat.Type.systemBars())
            bars.systemBarsBehavior = behavior
            activity.requestedOrientation = orientation
        }
    }
    var controls by remember { mutableStateOf(true) }
    var touching by remember { mutableStateOf(false) }
    LaunchedEffect(controls, touching, p.playing) {
        if (controls && !touching && p.playing) {
            delay(3500)
            controls = false
        }
    }
    Box(Modifier.fillMaxSize().background(Color.Black).pointerInput(Unit) {
        awaitEachGesture {
            awaitFirstDown(requireUnconsumed = false, pass = PointerEventPass.Initial)
            touching = true
            while (awaitPointerEvent(PointerEventPass.Initial).changes.any { it.pressed }) Unit
            touching = false
        }
    }) {
        VideoSurface(p, rounded = false)
        Box(Modifier.matchParentSize().clickable(interactionSource = null, indication = null) { controls = !controls })
        val lyrics = Vinyl.lyrics
        val line = lyrics.lines.getOrNull(activeLyricIndex(lyrics.lines, p.lyricPositionMs, lyrics.synced))
        if (line != null && line.text.isNotBlank()) {
            Text(line.text, color = Color.White, fontSize = 18.sp, fontWeight = FontWeight.SemiBold,
                maxLines = 1, overflow = TextOverflow.Ellipsis,
                modifier = Modifier.align(Alignment.BottomCenter).padding(horizontal = 32.dp, vertical = if (controls) 78.dp else 18.dp)
                    .background(Color.Black.copy(alpha = 0.62f), RoundedCornerShape(6.dp)).padding(horizontal = 12.dp, vertical = 5.dp))
        }
        AnimatedVisibility(controls, enter = fadeIn(), exit = fadeOut()) {
            Box(Modifier.fillMaxSize().background(Brush.verticalGradient(listOf(Color.Black.copy(alpha = 0.48f),
                Color.Transparent, Color.Transparent, Color.Black.copy(alpha = 0.75f)))).displayCutoutPadding().padding(12.dp)) {
                IconButton(onClick = exit) {
                    Icon(Icons.Rounded.FullscreenExit, resources.getString(R.string.exit_fullscreen), tint = Color.White)
                }
                PlayButton(p, Modifier.align(Alignment.Center).size(64.dp).background(Color.Black.copy(alpha = 0.52f), CircleShape),
                    tintOverride = Color.White, iconSize = 42.dp)
                Box(Modifier.align(Alignment.BottomCenter).padding(horizontal = 18.dp)) { AppleSeeker(p) }
            }
        }
    }
}
