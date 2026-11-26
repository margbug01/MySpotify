package dev.margbug.vinyl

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
import androidx.compose.foundation.gestures.awaitEachGesture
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
import androidx.compose.material3.IconButton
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
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil3.compose.AsyncImage
import coil3.request.ImageRequest
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.launch

private enum class NowPlayingView { Cover, Lyrics, Queue }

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

// NowPlaying is the full-screen player (Plan C Vinyl Craft): zoomed blurred artwork
// blended with Palette atmospheric colors, spring-scaling LP cover with shared-element
// transition, swipe-down dismiss, thick-on-scrub progress bar, centered bold lyrics,
// and "接下来播放" queue with shuffle & repeat toggles.
@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
fun SharedTransitionScope.NowPlaying(animatedVisibilityScope: AnimatedVisibilityScope) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val p = Vinyl.playback
    val t = p.track ?: return
    val scope = rememberCoroutineScope()

    var view by rememberSaveable { mutableStateOf(NowPlayingView.Cover) }
    var containerHeightPx by remember { mutableFloatStateOf(2000f) }
    val dragOffset = remember { Animatable(0f) }

    val highResUrl = remember(t.album.picUrl) {
        t.album.picUrl.replace("ab67616d00004851", "ab67616d0000b273")
    }
    val palette = rememberArtworkColors(t.album.picUrl)
    val topColor by animateColorAsState(palette.top, tween(500), label = "npTop")
    val midColor by animateColorAsState(palette.mid, tween(500), label = "npMid")
    val bottomColor by animateColorAsState(palette.bottom, tween(500), label = "npBottom")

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
                .background(bottomColor)
                .pointerInput(view) {
                    // Whole-sheet swipe-down on Cover view; grabber/header swipe on Lyrics/Queue
                    // so vertical list scrolling inside Lyrics and Queue never conflicts.
                    if (view != NowPlayingView.Cover) return@pointerInput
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
            // Plan C Vinyl Craft backdrop: zoomed blurred cover + Palette vignette gradient
            if (t.album.picUrl.isNotEmpty() && Build.VERSION.SDK_INT >= 31) {
                val context = LocalContext.current
                AsyncImage(
                    model = ImageRequest.Builder(context)
                        .data(t.album.picUrl)
                        .size(240)
                        .build(),
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier
                        .fillMaxSize()
                        .graphicsLayer { scaleX = 1.65f; scaleY = 1.65f }
                        .blur(74.dp, BlurredEdgeTreatment.Unbounded),
                )
            }
            Box(
                Modifier
                    .fillMaxSize()
                    .background(
                        Brush.verticalGradient(
                            0f to topColor.copy(alpha = if (Build.VERSION.SDK_INT >= 31) 0.54f else 0.94f),
                            0.55f to midColor.copy(alpha = if (Build.VERSION.SDK_INT >= 31) 0.74f else 0.97f),
                            1f to bottomColor.copy(alpha = 0.94f),
                        )
                    )
            )

            Column(
                Modifier
                    .fillMaxSize()
                    .statusBarsPadding()
                    .navigationBarsPadding()
                    .padding(horizontal = 24.dp),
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
                        .semantics { contentDescription = "收起播放页" },
                    contentAlignment = Alignment.Center,
                ) {
                    Box(
                        Modifier
                            .width(40.dp)
                            .height(5.dp)
                            .clip(CircleShape)
                            .background(Color.White.copy(alpha = 0.34f))
                    )
                }

                // Compact header when in Lyrics or Queue mode so the center area maximizes content
                if (view != NowPlayingView.Cover) {
                    CompactTrackHeader(
                        t = t,
                        accent = vc.accentOnDarkBackdrop,
                        onTapCover = { view = NowPlayingView.Cover },
                        onTapArtist = {
                            if (t.episode) app.open(pageOf(t.album.id))
                            else t.artists.firstOrNull()?.let { app.open(Page.Artist(artistUri(it.id))) }
                        },
                        onMenu = { app.menu = t },
                        animatedVisibilityScope = animatedVisibilityScope,
                    )
                    Spacer(Modifier.height(10.dp))
                }

                // Center Content: Cover / Lyrics / Queue
                when (view) {
                    NowPlayingView.Cover -> {
                        val coverScale by animateFloatAsState(
                            targetValue = if (p.playing) 1f else 0.84f,
                            animationSpec = spring(dampingRatio = 0.68f, stiffness = 320f),
                            label = "coverScale",
                        )
                        val coverShadow by animateDpAsState(
                            targetValue = if (p.playing) 32.dp else 12.dp,
                            animationSpec = spring(dampingRatio = 0.78f, stiffness = 320f),
                            label = "coverShadow",
                        )
                        Box(
                            Modifier.weight(1f).fillMaxWidth(),
                            contentAlignment = Alignment.Center,
                        ) {
                            CoverFill(
                                url = highResUrl,
                                placeholderUrl = t.album.picUrl,
                                shape = RoundedCornerShape(VinylDimens.HeroSleeveRadius),
                                elevation = coverShadow,
                                shadowColor = Color.Black,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 4.dp)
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

                        // Track Title + Accent Artist + Like + More
                        Row(
                            Modifier.fillMaxWidth().padding(top = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(Modifier.weight(1f)) {
                                Text(
                                    t.name,
                                    fontSize = 22.sp,
                                    fontWeight = FontWeight.Bold,
                                    letterSpacing = (-0.4).sp,
                                    color = Color.White,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Spacer(Modifier.height(2.dp))
                                Text(
                                    if (t.episode) t.album.name else t.artistNames,
                                    fontSize = 18.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = vc.accentOnDarkBackdrop,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.clickable {
                                        if (t.episode) app.open(pageOf(t.album.id))
                                        else t.artists.firstOrNull()?.let { app.open(Page.Artist(artistUri(it.id))) }
                                    },
                                )
                            }
                            if (!t.episode) {
                                val liked = t.likeId in Vinyl.liked
                                Spacer(Modifier.width(10.dp))
                                Box(
                                    Modifier
                                        .size(36.dp)
                                        .clip(CircleShape)
                                        .background(Color.White.copy(alpha = 0.16f))
                                        .clickable { Vinyl.like(t, !liked) }
                                        .semantics { contentDescription = if (liked) "取消喜欢" else "喜欢" },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Icon(
                                        if (liked) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                                        null,
                                        tint = if (liked) vc.accentOnDarkBackdrop else Color.White,
                                        modifier = Modifier.size(19.dp),
                                    )
                                }
                            }
                            Spacer(Modifier.width(10.dp))
                            Box(
                                Modifier
                                    .size(36.dp)
                                    .clip(CircleShape)
                                    .background(Color.White.copy(alpha = 0.16f))
                                    .clickable { app.menu = t }
                                    .semantics { contentDescription = "更多" },
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(Icons.Rounded.MoreHoriz, null, tint = Color.White, modifier = Modifier.size(20.dp))
                            }
                        }
                    }

                    NowPlayingView.Lyrics -> {
                        Box(Modifier.weight(1f).fillMaxWidth()) {
                            LyricsView(p)
                        }
                    }

                    NowPlayingView.Queue -> {
                        Box(Modifier.weight(1f).fillMaxWidth()) {
                            QueueView(p = p, accent = vc.accentOnDarkBackdrop)
                        }
                    }
                }

                if (p.error.isNotEmpty()) {
                    Text(
                        p.error,
                        color = Color(0xFFFF8A80),
                        fontSize = 12.sp,
                        maxLines = 2,
                        modifier = Modifier.fillMaxWidth().padding(top = 6.dp),
                    )
                }

                Spacer(Modifier.height(16.dp))
                AppleSeeker(p)
                Spacer(Modifier.height(14.dp))

                // Transport controls
                Row(
                    Modifier.fillMaxWidth().padding(horizontal = 20.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    IconButton(onClick = { Vinyl.prev() }, modifier = Modifier.size(56.dp)) {
                        Icon(Icons.Rounded.SkipPrevious, "上一首", tint = Color.White, modifier = Modifier.size(42.dp))
                    }
                    PlayButton(p, Modifier.size(68.dp), filled = false, tintOverride = Color.White, iconSize = 54.dp)
                    IconButton(onClick = { Vinyl.next() }, modifier = Modifier.size(56.dp)) {
                        Icon(Icons.Rounded.SkipNext, "下一首", tint = Color.White, modifier = Modifier.size(42.dp))
                    }
                }

                // Bottom utility bar: Lyrics toggle, Radio status/end, Queue toggle
                Row(
                    Modifier
                        .fillMaxWidth()
                        .padding(top = 12.dp, bottom = 10.dp),
                    horizontalArrangement = Arrangement.SpaceEvenly,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    ModePillButton(
                        icon = Icons.Rounded.FormatQuote,
                        description = "歌词",
                        active = view == NowPlayingView.Lyrics,
                        onClick = { view = if (view == NowPlayingView.Lyrics) NowPlayingView.Cover else NowPlayingView.Lyrics },
                    )
                    if (p.radio.isNotEmpty()) {
                        TextButton(onClick = { Mobile.endRadio(); Vinyl.reread() }) {
                            Icon(Icons.Rounded.Radio, null, tint = vc.accentOnDarkBackdrop, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(5.dp))
                            Text("结束电台", color = Color.White.copy(alpha = 0.9f), fontSize = 13.sp, fontWeight = FontWeight.Medium)
                        }
                    }
                    ModePillButton(
                        icon = Icons.AutoMirrored.Rounded.QueueMusic,
                        description = "队列",
                        active = view == NowPlayingView.Queue,
                        onClick = { view = if (view == NowPlayingView.Queue) NowPlayingView.Cover else NowPlayingView.Queue },
                    )
                }
            }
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
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Cover(
            url = t.album.picUrl,
            size = 48.dp,
            shape = RoundedCornerShape(VinylDimens.HeroSleeveRadius),
            modifier = Modifier
                .clickable(onClick = onTapCover)
                .sharedElement(
                    sharedContentState = rememberSharedContentState(key = "np-cover-${t.id}"),
                    animatedVisibilityScope = animatedVisibilityScope,
                    boundsTransform = { _, _ -> spring(dampingRatio = 0.88f, stiffness = 340f) },
                    clipInOverlayDuringTransition = OverlayClip(RoundedCornerShape(VinylDimens.HeroSleeveRadius)),
                ),
        )
        Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
            Text(t.name, fontSize = 16.sp, fontWeight = FontWeight.Bold, color = Color.White, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(
                if (t.episode) t.album.name else t.artistNames,
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                color = accent,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.clickable(onClick = onTapArtist),
            )
        }
        Box(
            Modifier
                .size(34.dp)
                .clip(CircleShape)
                .background(Color.White.copy(alpha = 0.16f))
                .clickable(onClick = onMenu)
                .semantics { contentDescription = "更多" },
            contentAlignment = Alignment.Center,
        ) {
            Icon(Icons.Rounded.MoreHoriz, null, tint = Color.White, modifier = Modifier.size(19.dp))
        }
    }
}

@Composable
private fun ModePillButton(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    description: String,
    active: Boolean,
    onClick: () -> Unit,
) {
    val bg = if (active) Color.White else Color.Transparent
    val tint = if (active) Color(0xFF151311) else Color.White.copy(alpha = 0.72f)
    Box(
        Modifier
            .size(40.dp)
            .clip(RoundedCornerShape(10.dp))
            .background(bg)
            .clickable(onClick = onClick)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, description, tint = tint, modifier = Modifier.size(23.dp))
    }
}

fun artistUri(id: String) = if (id.startsWith("spotify:")) id else "spotify:artist:$id"

// AppleSeeker is a thin capsule track at rest that thickens smoothly when held
// or dragged, seeking only on finger release.
@Composable
private fun AppleSeeker(p: Playback) {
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
    val timeAlpha by animateFloatAsState(if (scrubbing) 0.96f else 0.66f, label = "timeAlpha")

    Column(Modifier.fillMaxWidth()) {
        Box(
            Modifier
                .fillMaxWidth()
                .height(28.dp)
                .onSizeChanged { trackWidthPx = it.width.toFloat().coerceAtLeast(1f) }
                .semantics { contentDescription = "进度" }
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
                                Vinyl.seek(seekPositionMs(latest, p.durationMs))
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
                    .background(Color.White.copy(alpha = 0.22f))
            ) {
                Box(
                    Modifier
                        .fillMaxWidth(progress)
                        .height(trackHeight)
                        .clip(CircleShape)
                        .background(Color.White.copy(alpha = if (scrubbing) 1f else 0.88f))
                )
            }
        }
        val currentMs = seekPositionMs(progress, p.durationMs)
        val remainingMs = (p.durationMs - currentMs).coerceAtLeast(0L)
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(clock(currentMs), fontSize = 12.sp, fontWeight = FontWeight.Medium, color = Color.White.copy(alpha = timeAlpha))
            Text("-${clock(remainingMs)}", fontSize = 12.sp, fontWeight = FontWeight.Medium, color = Color.White.copy(alpha = timeAlpha))
        }
    }
}

// LyricsView renders Apple-Music-style large bold lyrics: active line full bright,
// others translucent, centered auto-scroll, tap any synced line to seek.
@Composable
private fun LyricsView(p: Playback) {
    val l = Vinyl.lyrics
    if (l.lines.isEmpty()) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            Text(
                if (p.lyrics) "这首歌暂时没有歌词" else "歌词加载中…",
                fontSize = 18.sp,
                fontWeight = FontWeight.SemiBold,
                color = Color.White.copy(alpha = 0.62f),
            )
        }
        return
    }
    val current = activeLyricIndex(l.lines, p.positionMs, l.synced)
    val list = rememberLazyListState()
    var viewportHeight by remember { mutableIntStateOf(0) }

    LaunchedEffect(current, viewportHeight) {
        if (current >= 0 && viewportHeight > 0 && !list.isScrollInProgress) {
            list.animateScrollToItem(current, -(viewportHeight / 3))
        }
    }

    LazyColumn(
        Modifier
            .fillMaxSize()
            .onSizeChanged { viewportHeight = it.height },
        state = list,
        contentPadding = PaddingValues(top = 48.dp, bottom = 140.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        itemsIndexed(l.lines, key = { i, line -> "$i:${line.at}" }) { i, line ->
            val active = i == current
            val alpha by animateFloatAsState(
                targetValue = when {
                    !l.synced -> 0.88f
                    active -> 1f
                    else -> 0.34f
                },
                animationSpec = tween(260),
                label = "lyricAlpha",
            )
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .clickable(enabled = l.synced) { Vinyl.seek(line.at) }
                    .padding(vertical = 4.dp),
            ) {
                Text(
                    line.text.ifEmpty { "• • •" },
                    fontSize = 25.sp,
                    lineHeight = 32.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = (-0.4).sp,
                    color = Color.White.copy(alpha = alpha),
                )
                if (line.translation.isNotEmpty()) {
                    Spacer(Modifier.height(4.dp))
                    Text(
                        line.translation,
                        fontSize = 16.sp,
                        lineHeight = 22.sp,
                        fontWeight = FontWeight.Medium,
                        color = Color.White.copy(alpha = alpha * 0.78f),
                    )
                }
            }
        }
    }
}

// QueueView shows "接下来播放" with Shuffle & Repeat toggles and the playable queue.
@Composable
private fun QueueView(p: Playback, accent: Color) {
    val q = Vinyl.queue
    val list = rememberLazyListState()
    LaunchedEffect(Unit) { if (q.at > 0) list.scrollToItem(q.at) }

    Column(Modifier.fillMaxSize()) {
        Row(
            Modifier.fillMaxWidth().padding(vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                "接下来播放",
                fontSize = 18.sp,
                fontWeight = FontWeight.Bold,
                color = Color.White,
                modifier = Modifier.weight(1f),
            )
            QueueModeToggle(
                icon = Icons.Rounded.Shuffle,
                description = if (p.shuffle) "关闭随机播放" else "随机播放",
                active = p.shuffle,
                onClick = { Mobile.toggleShuffle(); Vinyl.reread() },
            )
            Spacer(Modifier.width(8.dp))
            QueueModeToggle(
                icon = if (p.repeat == 2) Icons.Rounded.RepeatOne else Icons.Rounded.Repeat,
                description = when (p.repeat) { 1 -> "列表循环"; 2 -> "单曲循环"; else -> "不循环" },
                active = p.repeat != 0,
                onClick = { Mobile.cycleRepeat(); Vinyl.reread() },
            )
        }
        LazyColumn(
            Modifier.weight(1f).fillMaxWidth(),
            state = list,
            contentPadding = PaddingValues(bottom = 24.dp),
        ) {
            itemsIndexed(q.tracks, key = { k, t -> "$k:${t.id}" }) { k, t ->
                val now = k == q.at
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(if (now) Color.White.copy(alpha = 0.12f) else Color.Transparent)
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
                                k < q.at -> Color.White.copy(alpha = 0.45f)
                                else -> Color.White
                            },
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            t.artistNames,
                            fontSize = 13.sp,
                            color = Color.White.copy(alpha = if (k < q.at) 0.36f else 0.68f),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun QueueModeToggle(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    description: String,
    active: Boolean,
    onClick: () -> Unit,
) {
    Box(
        Modifier
            .height(34.dp)
            .width(46.dp)
            .clip(RoundedCornerShape(10.dp))
            .background(if (active) Color.White else Color.White.copy(alpha = 0.16f))
            .clickable(onClick = onClick)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            icon,
            description,
            tint = if (active) Color(0xFF151311) else Color.White,
            modifier = Modifier.size(20.dp),
        )
    }
}
