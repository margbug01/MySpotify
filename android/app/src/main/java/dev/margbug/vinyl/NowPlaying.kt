package dev.margbug.vinyl

import dev.margbug.vinyl.Settings.resources
import androidx.compose.material.icons.rounded.Bedtime
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.fillMaxHeight
import kotlinx.coroutines.delay
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.geometry.Rect
import androidx.compose.runtime.withFrameMillis
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.State
import androidx.compose.foundation.interaction.DragInteraction
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.animation.fadeOut
import androidx.compose.animation.fadeIn
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.expandVertically
import androidx.compose.animation.AnimatedVisibility
import android.os.Build
import androidx.compose.animation.AnimatedVisibilityScope
import androidx.compose.animation.ExperimentalSharedTransitionApi
import androidx.compose.animation.SharedTransitionScope
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.gestures.drag
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.material.icons.rounded.DragHandle
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.customActions
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.FormatQuote
import androidx.compose.material.icons.rounded.MoreHoriz
import androidx.compose.material.icons.rounded.Radio
import androidx.compose.material.icons.rounded.Repeat
import androidx.compose.material.icons.rounded.RepeatOne
import androidx.compose.material.icons.rounded.Shuffle
import androidx.compose.material.icons.rounded.SkipNext
import androidx.compose.material.icons.rounded.SkipPrevious
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.BlurredEdgeTreatment
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil3.compose.AsyncImage
import coil3.request.ImageRequest
import coil3.request.crossfade
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.launch

// What a cover's light may come to behind the player. Over the colours of ArtworkColors at 0.3 it
// takes the deep ones no nearer to white than 7:1, and the pale ones no nearer to black.
private val DeepGlow = glow(0.35f, 0f)
private val PaleGlow = glow(0.3f, 0.7f)

private fun glow(scale: Float, floor: Float) = ColorFilter.colorMatrix(ColorMatrix(floatArrayOf(
    scale, 0f, 0f, 0f, floor * 255,
    0f, scale, 0f, 0f, floor * 255,
    0f, 0f, scale, 0f, floor * 255,
    0f, 0f, 0f, 1f, 0f,
)))

enum class NowPlayingView { Cover, Lyrics, Queue }

// The player grows out of the mini player: both are PlayerCard.
const val PlayerCard = "np-card"
val PlayerSpring = spring<Rect>(dampingRatio = 0.86f, stiffness = 320f)

// Pure swipe-down dismissal rule: dismiss when pulled past 22% of sheet height
// OR flung downward faster than 900 px/s with meaningful downward travel.
fun shouldDismissNowPlaying(
    offsetPx: Float,
    velocityPxPerSec: Float,
    containerHeightPx: Float,
): Boolean {
    if (offsetPx <= 0f || containerHeightPx <= 0f) return false
    val distanceThreshold = containerHeightPx * 0.22f
    return offsetPx >= distanceThreshold || (velocityPxPerSec >= 900f && offsetPx >= 48f)
}

// Pure seek target computation used when the user lifts their finger off the progress bar.
fun seekPositionMs(fraction: Float, durationMs: Long): Long {
    if (durationMs <= 0L) return 0L
    return (fraction.coerceIn(0f, 1f) * durationMs).toLong()
}

// Pure active lyric line lookup for a given playback position.
fun activeLyricIndex(lines: List<LyricLine>, positionMs: Long, synced: Boolean): Int {
    if (!synced || lines.isEmpty()) return -1
    return lines.indexOfLast { it.at <= positionMs }
}

// NowPlaying is the full-screen player on its cover's own colours, deep or pale,
// with the cover itself far out of focus through them: spring-scaling cover with shared-element
// transition, swipe-down dismiss, thick-on-scrub progress bar, centered bold lyrics,
// and Up next queue with shuffle & repeat toggles.
@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
fun SharedTransitionScope.NowPlaying(animatedVisibilityScope: AnimatedVisibilityScope) {
    val app = LocalApp.current
    val p = Vinyl.playback
    val cover = rememberArtworkColors(p.track?.album?.picUrl.orEmpty())
    // A video always lies on dark ones.
    val art = if (p.showsVideo) cover.deep else cover
    val accent = ThemePrefs.accent
    val colors = remember(accent, art.isLight) { coverColors(art.isLight, accent) }
    LaunchedEffect(art.isLight) { app.palePlayer = art.isLight }
    CompositionLocalProvider(LocalVinylColors provides colors) { PlayerSheet(art, animatedVisibilityScope) }
}

@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
private fun SharedTransitionScope.PlayerSheet(art: ArtworkColors, animatedVisibilityScope: AnimatedVisibilityScope) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val p = Vinyl.playback
    val t = p.track ?: return
    val top by animateColorAsState(art.top, tween(500), label = "top")
    val mid by animateColorAsState(art.mid, tween(500), label = "mid")
    val bottom by animateColorAsState(art.bottom, tween(500), label = "bottom")
    var fullscreen by rememberSaveable { mutableStateOf(false) }
    if (fullscreen && p.showsVideo) {
        FullscreenVideo(p) { fullscreen = false }
        return
    }
    LaunchedEffect(p.showsVideo) { if (!p.showsVideo) fullscreen = false }
    val scope = rememberCoroutineScope()
    // Wide enough, the lyrics or the queue stand beside the cover.
    val screen = LocalConfiguration.current
    val short = screen.screenHeightDp < 500
    val lyricsLabel = if (t.episode) resources.getString(R.string.transcript) else resources.getString(R.string.lyrics)
    val wide = isTwoPane() || (short && screen.screenWidthDp >= 560)

    var view by rememberSaveable { mutableStateOf(NowPlayingView.Cover) }
    BackHandler(enabled = !wide && view != NowPlayingView.Cover && app.nowPlaying && app.menu == null && app.addTo == null) {
        view = NowPlayingView.Cover
    }
    // The tablet's bar asks for the lyrics or the queue by name.
    LaunchedEffect(app.playerView) {
        app.playerView?.let { view = it; app.playerView = null }
    }
    var containerHeightPx by remember { mutableFloatStateOf(2000f) }
    var tucked by remember { mutableStateOf(false) }
    var touches by remember { mutableIntStateOf(0) }
    LaunchedEffect(view, p.playing, touches, wide, p.lyrics, Vinyl.lyrics.lines.isEmpty()) {
        tucked = false
        if (!wide && view == NowPlayingView.Lyrics && p.playing && p.lyrics && Vinyl.lyrics.lines.isNotEmpty()) {
            delay(4000)
            tucked = true
        }
    }
    val dragOffset = remember { Animatable(0f) }

    val highResUrl = remember(t.album.picUrl) {
        t.album.picUrl.replace("ab67616d00004851", "ab67616d0000b273")
    }
    // When dismissed via swipe, dragOffset smoothly drives the sheet downward;
    // when tapped closed, dragOffset stays 0 and SharedTransitionLayout shrinks the cover cleanly.
    val dragFraction = (dragOffset.value / containerHeightPx.coerceAtLeast(1f)).coerceIn(0f, 1f)
    val sheetCorner by animateDpAsState(if (dragOffset.value > 2f) 28.dp else 0.dp, label = "sheetCorner")

    Box(
        Modifier
            .fillMaxSize()
            .onSizeChanged { containerHeightPx = it.height.toFloat() }
            .background(Color.Black.copy(alpha = (1f - dragFraction) * 0.45f))
    ) {
        Box(
            Modifier
                .fillMaxSize()
                .graphicsLayer {
                    translationY = dragOffset.value
                    shape = RoundedCornerShape(sheetCorner)
                    clip = dragOffset.value > 2f
                }
                .sharedBounds(
                    sharedContentState = rememberSharedContentState(key = PlayerCard),
                    animatedVisibilityScope = animatedVisibilityScope,
                    enter = fadeIn(tween(200)),
                    exit = fadeOut(tween(200)),
                    boundsTransform = { _, _ -> PlayerSpring },
                    resizeMode = SharedTransitionScope.ResizeMode.RemeasureToBounds,
                    clipInOverlayDuringTransition = OverlayClip(RoundedCornerShape(28.dp)),
                )
                // The blurred cover would otherwise spill past the sheet as it closes.
                .clipToBounds()
                .drawBehind { drawRect(Brush.verticalGradient(0f to top, 0.45f to mid, 1f to bottom)) }
                .pointerInput(view, wide) {
                    // Whole-sheet swipe-down on Cover view; grabber/header swipe on Lyrics/Queue
                    // so vertical list scrolling inside Lyrics and Queue never conflicts.
                    if (wide || view != NowPlayingView.Cover) return@pointerInput
                    val tracker = VelocityTracker()
                    detectVerticalDragGestures(
                        onDragStart = { tracker.resetTracking() },
                        onVerticalDrag = { change, dragAmount ->
                            val next = (dragOffset.value + dragAmount).coerceAtLeast(0f)
                            if (next > 0f || dragAmount > 0f) {
                                change.consume()
                                tracker.addPosition(change.uptimeMillis, change.position)
                                scope.launch { dragOffset.snapTo(next) }
                            }
                        },
                        onDragCancel = {
                            scope.launch { dragOffset.animateTo(0f, spring(dampingRatio = 0.85f, stiffness = 420f)) }
                        },
                        onDragEnd = {
                            val vy = tracker.calculateVelocity().y
                            if (shouldDismissNowPlaying(dragOffset.value, vy, containerHeightPx)) {
                                app.nowPlaying = false
                            } else {
                                scope.launch { dragOffset.animateTo(0f, spring(dampingRatio = 0.85f, stiffness = 420f)) }
                            }
                        },
                    )
                }
        ) {
            // The cover's own light comes thinly through its colours, held down, or up for a
            // pale one, to where text still reads.
            if (t.album.picUrl.isNotEmpty() && Build.VERSION.SDK_INT >= 31) {
                val context = LocalContext.current
                AsyncImage(
                    model = ImageRequest.Builder(context)
                        .data(t.album.picUrl)
                        .size(240)
                        .crossfade(400)
                        .build(),
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    alpha = 0.3f,
                    colorFilter = if (art.isLight) PaleGlow else DeepGlow,
                    modifier = Modifier
                        .fillMaxSize()
                        .graphicsLayer { scaleX = 1.65f; scaleY = 1.65f }
                        .blur(74.dp, BlurredEdgeTreatment.Unbounded),
                )
            }

            Column(
                Modifier
                    .align(Alignment.TopCenter)
                    .fillMaxHeight()
                    .widthIn(max = if (wide) 1200.dp else 560.dp)
                    .fillMaxWidth()
                    .statusBarsPadding()
                    .navigationBarsPadding()
                    .padding(horizontal = if (wide && !short) 48.dp else 20.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                // Top drag grabber (always supports swipe-down even when viewing Lyrics/Queue)
                Box(
                    Modifier
                        .fillMaxWidth()
                        .pointerInput(Unit) {
                            val tracker = VelocityTracker()
                            detectVerticalDragGestures(
                                onDragStart = { tracker.resetTracking() },
                                onVerticalDrag = { change, dragAmount ->
                                    val next = (dragOffset.value + dragAmount).coerceAtLeast(0f)
                                    change.consume()
                                    tracker.addPosition(change.uptimeMillis, change.position)
                                    scope.launch { dragOffset.snapTo(next) }
                                },
                                onDragCancel = {
                                    scope.launch { dragOffset.animateTo(0f, spring(dampingRatio = 0.85f, stiffness = 420f)) }
                                },
                                onDragEnd = {
                                    val vy = tracker.calculateVelocity().y
                                    if (shouldDismissNowPlaying(dragOffset.value, vy, containerHeightPx)) {
                                        app.nowPlaying = false
                                    } else {
                                        scope.launch { dragOffset.animateTo(0f, spring(dampingRatio = 0.85f, stiffness = 420f)) }
                                    }
                                },
                            )
                        }
                        .clickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            onClick = { app.nowPlaying = false },
                        )
                        .padding(top = 10.dp, bottom = 10.dp)
                        .semantics { contentDescription = resources.getString(R.string.collapse_player) },
                    contentAlignment = Alignment.Center,
                ) {
                    Box(
                        Modifier
                            .width(40.dp)
                            .height(5.dp)
                            .clip(CircleShape)
                            .background(vc.textPrimary.copy(alpha = 0.34f))
                    )
                }

                val openArtist = {
                    if (t.episode) app.open(pageOf(t.album.id))
                    else t.artists.firstOrNull()?.let { app.open(Page.Artist(artistUri(it.id))) }
                    Unit
                }
                val error = @Composable {
                    if (p.remote) {
                        Text(p.outputLabel(), color = vc.accentOnBackdrop, fontSize = 13.sp,
                            maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.fillMaxWidth())
                    }
                    if (p.error.isNotEmpty()) {
                        Text(
                            p.error,
                            color = if (vc.dark) Color(0xFFFF8A80) else vc.error,
                            fontSize = 12.sp,
                            maxLines = 2,
                            modifier = Modifier.fillMaxWidth().padding(top = 6.dp),
                        )
                    }
                }
                val radio = @Composable {
                    if (p.hasVideo) VideoToggle(p) { view = NowPlayingView.Cover }
                    DeviceButton(p, onBackdrop = true)
                    BareToggle(Icons.Rounded.Bedtime, sleepLabel(p), p.sleepSeconds != 0, vc.accentOnBackdrop,
                        countdown = p.sleepSeconds.takeIf { it > 0 }?.let { clock(it * 1000L) }) {
                        app.sleepOpen = true
                    }
                    if (t.episode) EpisodeSpeed(p.rate)
                    if (p.radio.isNotEmpty()) {
                        TextButton(onClick = { Mobile.endRadio(); Vinyl.reread() }) {
                            Icon(Icons.Rounded.Radio, null, tint = vc.accentOnBackdrop, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(5.dp))
                            Text(resources.getString(R.string.stop_radio), color = vc.textPrimary, fontSize = 13.sp, fontWeight = FontWeight.Medium)
                        }
                    }
                }

                if (wide) {
                    Row(Modifier.weight(1f).fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(if (short) 20.dp else 56.dp)) {
                        Column(Modifier.weight(0.9f).fillMaxHeight(), verticalArrangement = Arrangement.Center) {
                            if (p.showsVideo) VideoCover(p, Modifier.weight(1f)) { fullscreen = true }
                            else if (!short) BigCover(t, p.playing, highResUrl, animatedVisibilityScope, Modifier.weight(1f))
                            TitleRow(t, vc.accentOnBackdrop, openArtist) { app.menu = TrackActions(t) }
                            error()
                            Spacer(Modifier.height(if (short) 2.dp else 12.dp))
                            AppleSeeker(p)
                            Spacer(Modifier.height(10.dp))
                            Transport(p)
                            Spacer(Modifier.height(16.dp))
                        }
                        // There is no cover to go back to: lyrics unless the queue is asked for.
                        Column(Modifier.weight(1.1f).fillMaxHeight()) {
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End, verticalAlignment = Alignment.CenterVertically) {
                                radio()
                                BareToggle(Icons.Rounded.FormatQuote, lyricsLabel, view != NowPlayingView.Queue, vc.accentOnBackdrop) {
                                    view = NowPlayingView.Lyrics
                                }
                                Spacer(Modifier.width(12.dp))
                                BareToggle(Icons.AutoMirrored.Rounded.QueueMusic, resources.getString(R.string.queue_short), view == NowPlayingView.Queue, vc.accentOnBackdrop) {
                                    view = NowPlayingView.Queue
                                }
                            }
                            Box(Modifier.weight(1f).fillMaxWidth()) {
                                if (view == NowPlayingView.Queue) QueueView(p = p, accent = vc.accentOnBackdrop)
                                else LyricsView(p, tucked = false, onTouch = {})
                            }
                        }
                    }
                } else {
                    // Compact header when in Lyrics or Queue mode so the center area maximizes content
                    if (view != NowPlayingView.Cover) {
                        CompactTrackHeader(
                            t = t,
                            accent = vc.accentOnBackdrop,
                            onTapCover = { view = NowPlayingView.Cover },
                            onTapArtist = openArtist,
                            onMenu = { app.menu = TrackActions(t) },
                            animatedVisibilityScope = animatedVisibilityScope,
                        )
                        Spacer(Modifier.height(10.dp))
                    }

                    // Center Content: Cover / Lyrics / Queue
                    when (view) {
                        NowPlayingView.Cover -> {
                            if (p.showsVideo) VideoCover(p, Modifier.weight(1f)) { fullscreen = true }
                            else if (!short) BigCover(t, p.playing, highResUrl, animatedVisibilityScope, Modifier.weight(1f))
                            else Spacer(Modifier.weight(1f))
                            TitleRow(t, vc.accentOnBackdrop, openArtist) { app.menu = TrackActions(t) }
                        }

                        NowPlayingView.Lyrics -> {
                            Box(Modifier.weight(1f).fillMaxWidth()) {
                                LyricsView(p, tucked, onTouch = { touches++ })
                            }
                        }

                        NowPlayingView.Queue -> {
                            Box(Modifier.weight(1f).fillMaxWidth()) {
                                QueueView(p = p, accent = vc.accentOnBackdrop)
                            }
                        }
                    }

                    error()

                    AnimatedVisibility(
                        visible = !tucked,
                        enter = expandVertically(spring(dampingRatio = 0.88f, stiffness = 300f)) + fadeIn(tween(200)),
                        exit = shrinkVertically(spring(dampingRatio = 0.88f, stiffness = 300f)) + fadeOut(tween(200)),
                    ) {
                        Column(Modifier.fillMaxWidth()) {
                            if (!short || view == NowPlayingView.Cover) {
                                if (!short) Spacer(Modifier.height(16.dp))
                                AppleSeeker(p)
                                if (!short) Spacer(Modifier.height(14.dp))
                                Transport(p)
                            }

                            // Bottom utility bar: Lyrics toggle, Radio status/end, Queue toggle
                            Row(
                                Modifier.fillMaxWidth().padding(top = if (short) 0.dp else 12.dp, bottom = if (short) 0.dp else 10.dp),
                                horizontalArrangement = Arrangement.SpaceEvenly,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                BareToggle(Icons.Rounded.FormatQuote, lyricsLabel, view == NowPlayingView.Lyrics, vc.accentOnBackdrop) {
                                    view = if (view == NowPlayingView.Lyrics) NowPlayingView.Cover else NowPlayingView.Lyrics
                                }
                                radio()
                                BareToggle(Icons.AutoMirrored.Rounded.QueueMusic, resources.getString(R.string.queue_short), view == NowPlayingView.Queue, vc.accentOnBackdrop) {
                                    view = if (view == NowPlayingView.Queue) NowPlayingView.Cover else NowPlayingView.Queue
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun EpisodeSpeed(rate: Double) {
    var expanded by remember { mutableStateOf(false) }
    fun label(value: Double) = java.text.NumberFormat.getNumberInstance(Settings.locale).format(value) + "×"
    Box {
        TextButton(onClick = { expanded = true }, modifier = Modifier.semantics { contentDescription = resources.getString(R.string.speed, label(rate)) }) {
            Text(label(rate), color = LocalVinylColors.current.textPrimary)
        }
        DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
            for (step in 2..12) {
                val speed = step / 4.0
                DropdownMenuItem(
                    text = { Text(label(speed), fontWeight = if (rate == speed) FontWeight.Bold else FontWeight.Normal) },
                    onClick = { expanded = false; Mobile.setRate(speed) },
                )
            }
        }
    }
}

// BigCover is the cover in the middle of the player, smaller while paused.
@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
private fun SharedTransitionScope.BigCover(
    t: Track,
    playing: Boolean,
    url: String,
    animatedVisibilityScope: AnimatedVisibilityScope,
    modifier: Modifier = Modifier,
) {
    val coverScale by animateFloatAsState(
        targetValue = if (playing) 1f else 0.89f,
        animationSpec = spring(dampingRatio = 0.68f, stiffness = 320f),
        label = "coverScale",
    )
    val coverShadow by animateDpAsState(
        targetValue = if (playing) 32.dp else 12.dp,
        animationSpec = spring(dampingRatio = 0.78f, stiffness = 320f),
        label = "coverShadow",
    )
    Box(modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
        CoverFill(
            url = url,
            placeholderUrl = t.album.picUrl,
            shape = RoundedCornerShape(VinylDimens.HeroSleeveRadius),
            elevation = coverShadow,
            shadowColor = Color.Black,
            // Square in whichever of the width and the height is the less.
            modifier = Modifier
                .padding(horizontal = 4.dp, vertical = 8.dp)
                .aspectRatio(1f)
                .graphicsLayer {
                    scaleX = coverScale
                    scaleY = coverScale
                }
                .sharedElement(
                    sharedContentState = rememberSharedContentState(key = "np-cover-${t.id}"),
                    animatedVisibilityScope = animatedVisibilityScope,
                    boundsTransform = { _, _ -> spring(dampingRatio = 0.88f, stiffness = 340f) },
                    clipInOverlayDuringTransition = OverlayClip(RoundedCornerShape(VinylDimens.HeroSleeveRadius)),
                ),
        )
    }
}

@Composable
private fun TitleRow(t: Track, accent: Color, onTapArtist: () -> Unit, onMenu: () -> Unit) {
    val vc = LocalVinylColors.current
    Row(Modifier.fillMaxWidth().padding(top = 14.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(
                t.name,
                fontSize = 22.sp,
                fontWeight = FontWeight.Bold,
                letterSpacing = (-0.4).sp,
                color = vc.textPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(2.dp))
            Text(
                if (t.episode) t.album.name else t.artistNames,
                fontSize = 18.sp,
                fontWeight = FontWeight.Medium,
                color = vc.textSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.clickable(onClick = onTapArtist),
            )
        }
        if (!t.episode) {
            Spacer(Modifier.width(6.dp))
            LikeButton(t, accent)
        }
        MoreButton(onMenu)
    }
}

@Composable
private fun Transport(p: Playback) {
    val ink = LocalVinylColors.current.textPrimary
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 20.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(56.dp).press(depth = 0.8f) { Vinyl.prev() }, contentAlignment = Alignment.Center) {
            Icon(Icons.Rounded.SkipPrevious, resources.getString(R.string.previous), tint = ink, modifier = Modifier.size(42.dp))
        }
        PlayButton(p, Modifier.size(68.dp), filled = false, tintOverride = ink, iconSize = 54.dp)
        Box(Modifier.size(56.dp).press(depth = 0.8f) { Vinyl.next() }, contentAlignment = Alignment.Center) {
            Icon(Icons.Rounded.SkipNext, resources.getString(R.string.next), tint = ink, modifier = Modifier.size(42.dp))
        }
    }
}

@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
private fun SharedTransitionScope.CompactTrackHeader(
    t: Track,
    accent: Color,
    onTapCover: () -> Unit,
    onTapArtist: () -> Unit,
    onMenu: () -> Unit,
    animatedVisibilityScope: AnimatedVisibilityScope,
) {
    val vc = LocalVinylColors.current
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Cover(
            url = t.album.picUrl,
            size = 48.dp,
            shape = RoundedCornerShape(VinylDimens.HeroSleeveRadius),
            modifier = Modifier
                .clickable(onClick = onTapCover)
                .semantics { contentDescription = resources.getString(R.string.back_cover) }
                .sharedElement(
                    sharedContentState = rememberSharedContentState(key = "np-cover-${t.id}"),
                    animatedVisibilityScope = animatedVisibilityScope,
                    boundsTransform = { _, _ -> spring(dampingRatio = 0.88f, stiffness = 340f) },
                    clipInOverlayDuringTransition = OverlayClip(RoundedCornerShape(VinylDimens.HeroSleeveRadius)),
                ),
        )
        Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
            Text(t.name, fontSize = 16.sp, fontWeight = FontWeight.Bold, color = vc.textPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(
                if (t.episode) t.album.name else t.artistNames,
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                color = vc.textSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.clickable(onClick = onTapArtist),
            )
        }
        if (!t.episode) LikeButton(t, accent)
        MoreButton(onMenu)
    }
}

@Composable
private fun LikeButton(t: Track, accent: Color) {
    val liked = t.likeId in Vinyl.liked
    val pop = popScale(liked)
    Box(
        Modifier
            .size(40.dp)
            .press(depth = 0.8f) { Vinyl.like(t, !liked) }
            .semantics { contentDescription = if (liked) resources.getString(R.string.unlike) else resources.getString(R.string.like) },
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            if (liked) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
            null,
            tint = if (liked) accent else LocalVinylColors.current.textPrimary,
            modifier = Modifier.size(24.dp).graphicsLayer { scaleX = pop; scaleY = pop },
        )
    }
}

@Composable
private fun MoreButton(onClick: () -> Unit) {
    Box(
        Modifier.size(40.dp).press(depth = 0.8f, onClick = onClick).semantics { contentDescription = resources.getString(R.string.more) },
        contentAlignment = Alignment.Center,
    ) {
        Icon(Icons.Rounded.MoreHoriz, null, tint = LocalVinylColors.current.textPrimary, modifier = Modifier.size(24.dp))
    }
}

// BareToggle is an icon alone: on, it takes the accent and a dot under it.
@Composable
private fun BareToggle(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    description: String,
    active: Boolean,
    accent: Color,
    countdown: String? = null,
    onClick: () -> Unit,
) {
    val tint by animateColorAsState(if (active) accent else LocalVinylColors.current.textSecondary, label = "toggle")
    val pop = popScale(active)
    Column(
        Modifier.size(44.dp).press(depth = 0.8f, onClick = onClick).semantics { contentDescription = description },
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Icon(icon, null, tint = tint, modifier = Modifier.size(24.dp).graphicsLayer { scaleX = pop; scaleY = pop })
        if (countdown != null) {
            Text(countdown, color = accent, fontSize = 10.sp, lineHeight = 12.sp, maxLines = 1)
        } else {
            Spacer(Modifier.height(3.dp))
            Box(Modifier.size(4.dp).clip(CircleShape).background(if (active) accent else Color.Transparent))
        }
    }
}

fun artistUri(id: String) = if (id.startsWith("spotify:")) id else "spotify:artist:$id"

// AppleSeeker is a thin capsule track at rest that thickens smoothly when held
// or dragged, seeking only on finger release.
@Composable
internal fun AppleSeeker(p: Playback) {
    val vc = LocalVinylColors.current
    val seek = LocalPlayerActions.current.seek
    var draggingFraction by remember { mutableStateOf<Float?>(null) }
    var trackWidthPx by remember { mutableFloatStateOf(1f) }
    val duration = p.durationMs.coerceAtLeast(1L)
    val progress = draggingFraction ?: (p.positionMs.toFloat() / duration).coerceIn(0f, 1f)
    val scrubbing = draggingFraction != null

    val trackHeight by animateDpAsState(
        targetValue = if (scrubbing) 10.dp else 5.dp,
        animationSpec = spring(dampingRatio = 0.75f, stiffness = 500f),
        label = "seekerHeight",
    )
    val times by animateColorAsState(if (scrubbing) vc.textPrimary else vc.textSecondary, label = "times")

    Column(Modifier.fillMaxWidth()) {
        Box(
            Modifier
                .fillMaxWidth()
                .height(28.dp)
                .onSizeChanged { trackWidthPx = it.width.toFloat().coerceAtLeast(1f) }
                .semantics { contentDescription = resources.getString(R.string.progress) }
                .pointerInput(duration) {
                    awaitEachGesture {
                        val down = awaitFirstDown(requireUnconsumed = false)
                        down.consume()
                        var latest = (down.position.x / trackWidthPx).coerceIn(0f, 1f)
                        draggingFraction = latest
                        while (true) {
                            val event = awaitPointerEvent()
                            val change = event.changes.firstOrNull { it.id == down.id } ?: break
                            if (!change.pressed) {
                                change.consume()
                                seek(seekPositionMs(latest, p.durationMs))
                                draggingFraction = null
                                break
                            }
                            latest = (change.position.x / trackWidthPx).coerceIn(0f, 1f)
                            draggingFraction = latest
                            change.consume()
                        }
                    }
                },
            contentAlignment = Alignment.CenterStart,
        ) {
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(trackHeight)
                    .clip(CircleShape)
                    .background(vc.textPrimary.copy(alpha = 0.2f))
            ) {
                Box(
                    Modifier
                        .fillMaxWidth(progress)
                        .height(trackHeight)
                        .clip(CircleShape)
                        .background(vc.textPrimary.copy(alpha = if (scrubbing) 1f else 0.88f))
                )
            }
        }
        val currentMs = seekPositionMs(progress, p.durationMs)
        val remainingMs = (p.durationMs - currentMs).coerceAtLeast(0L)
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(clock(currentMs), fontSize = 12.sp, fontWeight = FontWeight.Medium, color = times)
            Text("-${clock(remainingMs)}", fontSize = 12.sp, fontWeight = FontWeight.Medium, color = times)
        }
    }
}

// songPosition is where the song is, frame by frame: Go is asked only twice a
// second, too coarse to light words by.
@Composable
private fun songPosition(p: Playback): State<Long> {
    val position = remember { mutableLongStateOf(p.lyricPositionMs) }
    LaunchedEffect(p.lyricPositionMs, p.playing, p.loading, p.rate) {
        position.longValue = p.lyricPositionMs
        if (!p.playing || p.loading) return@LaunchedEffect
        val start = withFrameMillis { it }
        while (true) withFrameMillis { position.longValue = p.lyricPositionMs + ((it - start) * p.rate).toLong() }
    }
    return position
}

private const val Unsung = 0.32f

// lit is text with its first sung characters full and the rest dim, the one
// being sung in between.
private fun lit(text: String, sung: Float, ink: Color): AnnotatedString = buildAnnotatedString {
    var i = 0
    var n = 0
    while (i < text.length) {
        val width = Character.charCount(text.codePointAt(i))
        val on = (sung - n).coerceIn(0f, 1f)
        withStyle(SpanStyle(color = ink.copy(alpha = Unsung + (1 - Unsung) * on))) { append(text.substring(i, i + width)) }
        i += width
        n++
    }
}

private val FadeTop = 48.dp
private val FadeFoot = 60.dp

// fadedEnds fades what this draws out into whatever is behind it at both ends,
// which nothing painted over it could do.
private fun Modifier.fadedEnds() = graphicsLayer(compositingStrategy = CompositingStrategy.Offscreen).drawWithContent {
    drawContent()
    val height = size.height.coerceAtLeast((FadeTop + FadeFoot).toPx())
    drawRect(
        Brush.verticalGradient(
            0f to Color.Transparent, FadeTop.toPx() / height to Color.Black,
            1f - FadeFoot.toPx() / height to Color.Black, 1f to Color.Transparent,
        ),
        blendMode = BlendMode.DstIn,
    )
}

// LyricsView is the lines of the song: the one being sung bright, lighting up
// character by character, the list gliding to keep it high. A tap on a synced
// line seeks there; with the controls tucked away, it only brings them back.
@Composable
private fun LyricsView(p: Playback, tucked: Boolean, onTouch: () -> Unit) {
    val ink = LocalVinylColors.current.textPrimary
    val l = Vinyl.lyrics
    if (l.lines.isEmpty()) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            Text(
                if (p.track?.episode == true) {
                    if (p.lyrics) resources.getString(R.string.no_transcript) else resources.getString(R.string.loading_transcript)
                } else if (p.lyrics) resources.getString(R.string.no_lyrics) else resources.getString(R.string.loading_lyrics),
                fontSize = 18.sp,
                fontWeight = FontWeight.SemiBold,
                color = LocalVinylColors.current.textSecondary,
            )
        }
        return
    }
    val seek = LocalPlayerActions.current.seek
    val position = songPosition(p)
    val current by remember(l) { derivedStateOf { activeLyricIndex(l.lines, position.value, l.synced) } }
    val list = rememberLazyListState()
    var viewportHeight by remember { mutableIntStateOf(0) }

    // The height changes as the controls come and go; follow it too.
    LaunchedEffect(current, viewportHeight) {
        if (current >= 0 && viewportHeight > 0 && !list.isScrollInProgress) {
            list.animateScrollToItem(current, -(viewportHeight * 3 / 10))
        }
    }
    LaunchedEffect(list) {
        list.interactionSource.interactions.collect { if (it is DragInteraction.Start) onTouch() }
    }

    LazyColumn(
        Modifier
            .fillMaxSize()
            .fadedEnds()
            .pointerInput(Unit) { detectTapGestures { onTouch() } }
            .onSizeChanged { viewportHeight = it.height },
        state = list,
        // The first line rests clear of the fade; room enough below for the last
        // ones to ride as high as the rest.
        contentPadding = PaddingValues(top = FadeTop + 4.dp, bottom = with(LocalDensity.current) { (viewportHeight * 7 / 10).toDp() }),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
        itemsIndexed(l.lines, key = { i, line -> "$i:${line.at}" }) { i, line ->
            val active = i == current
            val alpha by animateFloatAsState(
                targetValue = when {
                    !l.synced -> 0.88f
                    active -> 1f
                    else -> Unsung
                },
                animationSpec = tween(260),
                label = "lyricAlpha",
            )
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .clickable {
                        if (l.synced && !tucked) seek(p.lyricSeekMs(line))
                        onTouch()
                    }
                    .padding(vertical = 4.dp),
            ) {
                val words = line.text.ifEmpty { "• • •" }
                val style = TextStyle(fontSize = 28.sp, lineHeight = 36.sp, fontWeight = FontWeight.Bold)
                if (active) {
                    // Read the position here alone, so only this line redraws with it.
                    val count = words.codePointCount(0, words.length)
                    val sung = sungChars(line.at, line.end, l.lines.getOrNull(i + 1)?.at, position.value, count)
                    Text(lit(words, sung, ink), style = style)
                } else {
                    Text(words, style = style, color = ink.copy(alpha = alpha))
                }
                if (line.translation.isNotEmpty()) {
                    Spacer(Modifier.height(4.dp))
                    Text(
                        line.translation,
                        fontSize = 16.sp,
                        lineHeight = 22.sp,
                        fontWeight = FontWeight.Medium,
                        color = ink.copy(alpha = if (active) 0.8f else alpha),
                    )
                }
            }
        }
    }
}

// QueueView shows Up next with Shuffle & Repeat toggles and the playable queue.
// Go inserts before a slot in the original order, including the dragged row.
internal fun queueInsertion(q: Queue, from: Int, target: Int): Int? {
    if (from <= q.at || target <= q.at || from == target || target !in q.tracks.indices) return null
    return if (target > from) target + 1 else target
}

@Composable
private fun QueueView(p: Playback, accent: Color) {
    val vc = LocalVinylColors.current
    val q = Vinyl.queue
    val list = rememberLazyListState()
    LaunchedEffect(q.tracks.isEmpty()) { if (q.at > 0) list.scrollToItem(q.at) }
    var from by remember(q) { mutableIntStateOf(-1) }
    var finger by remember(q) { mutableFloatStateOf(0f) }
    val target by remember(q, list) {
        derivedStateOf {
            if (from < 0) -1 else list.layoutInfo.visibleItemsInfo
                .filter { it.index > q.at }
                .minByOrNull { kotlin.math.abs(it.offset + it.size / 2f - finger) }?.index ?: from
        }
    }
    val edge = with(LocalDensity.current) { 32.dp.toPx() }
    LaunchedEffect(from) {
        if (from < 0) return@LaunchedEffect
        while (true) {
            withFrameMillis { }
            val end = list.layoutInfo.viewportEndOffset
            if (finger < edge && list.firstVisibleItemIndex > q.at + 1) list.scrollBy(-edge / 5)
            else if (finger > end - edge) list.scrollBy(edge / 5)
        }
    }
    fun move(source: Int, destination: Int): Boolean {
        val before = queueInsertion(q, source, destination) ?: return false
        Mobile.moveInQueue(source.toLong(), before.toLong())
        return true
    }

    Column(Modifier.fillMaxSize()) {
        Row(
            Modifier.fillMaxWidth().padding(vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                resources.getString(R.string.up_next),
                fontSize = 18.sp,
                fontWeight = FontWeight.Bold,
                color = vc.textPrimary,
                modifier = Modifier.weight(1f),
            )
            BareToggle(
                accent = accent,
                icon = Icons.Rounded.Shuffle,
                description = if (p.shuffle) resources.getString(R.string.disable_shuffle) else resources.getString(R.string.shuffle),
                active = p.shuffle,
                onClick = { Mobile.toggleShuffle(); Vinyl.reread() },
            )
            Spacer(Modifier.width(8.dp))
            BareToggle(
                accent = accent,
                icon = if (p.repeat == 2) Icons.Rounded.RepeatOne else Icons.Rounded.Repeat,
                description = when (p.repeat) { 1 -> resources.getString(R.string.repeat_all); 2 -> resources.getString(R.string.repeat_one); else -> resources.getString(R.string.repeat_off) },
                active = p.repeat != 0,
                onClick = { Mobile.cycleRepeat(); Vinyl.reread() },
            )
        }
        LazyColumn(
            Modifier.weight(1f).fillMaxWidth().pointerInput(q) {
                // The list keeps the gesture when its starting row scrolls off screen.
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    if (down.position.x < size.width - 52.dp.toPx()) return@awaitEachGesture
                    val row = list.layoutInfo.visibleItemsInfo.firstOrNull {
                        down.position.y >= it.offset && down.position.y < it.offset + it.size
                    } ?: return@awaitEachGesture
                    if (row.index <= q.at || q.tracks.lastIndex <= q.at + 1) return@awaitEachGesture
                    down.consume()
                    finger = down.position.y
                    from = row.index
                    try {
                        val dropped = drag(down.id) { change ->
                            change.consume()
                            finger = change.position.y
                        }
                        if (dropped) move(from, target)
                    } finally {
                        from = -1
                    }
                }
            },
            state = list,
            contentPadding = PaddingValues(bottom = 24.dp),
        ) {
            itemsIndexed(q.tracks, key = { k, t -> "$k:${t.id}" }) { k, t ->
                val now = k == q.at
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(when {
                            k == target -> accent.copy(alpha = 0.36f)
                            now || k == from -> vc.textPrimary.copy(alpha = if (vc.dark) 0.12f else 0.07f)
                            else -> Color.Transparent
                        })
                        .clickable { Vinyl.jumpTo(k) }
                        .padding(horizontal = 8.dp, vertical = 7.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Cover(t.album.picUrl, 44.dp, RoundedCornerShape(VinylDimens.SleeveRadius))
                    Column(Modifier.weight(1f).padding(start = 12.dp)) {
                        Text(
                            t.name,
                            fontSize = 15.sp,
                            fontWeight = if (now) FontWeight.Bold else FontWeight.Medium,
                            color = when {
                                now -> accent
                                k < q.at -> vc.textPrimary.copy(alpha = 0.5f)
                                else -> vc.textPrimary
                            },
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            if (t.episode) t.album.name else t.artistNames,
                            fontSize = 13.sp,
                            color = if (k < q.at) vc.textPrimary.copy(alpha = 0.5f) else vc.textSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    if (t.video) VideoMark(t.episode)
                    if (k > q.at && q.tracks.lastIndex > q.at + 1) {
                        Icon(Icons.Rounded.DragHandle, resources.getString(R.string.reorder), tint = vc.textSecondary,
                            modifier = Modifier.size(44.dp).padding(10.dp).semantics {
                                customActions = buildList {
                                    if (k > q.at + 1) add(CustomAccessibilityAction(resources.getString(R.string.move_up)) { move(k, k - 1) })
                                    if (k < q.tracks.lastIndex) add(CustomAccessibilityAction(resources.getString(R.string.move_down)) { move(k, k + 1) })
                                }
                            })
                    }
                }
            }
        }
    }
}
