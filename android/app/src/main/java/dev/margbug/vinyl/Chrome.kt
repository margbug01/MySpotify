package dev.margbug.vinyl

import androidx.compose.material.icons.rounded.SkipPrevious
import androidx.compose.animation.fadeOut
import androidx.compose.animation.fadeIn
import androidx.compose.animation.core.tween
import androidx.compose.ui.unit.lerp
import androidx.compose.foundation.layout.windowInsetsTopHeight
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.animation.core.animateFloatAsState
import android.os.Build
import androidx.compose.animation.AnimatedVisibilityScope
import androidx.compose.animation.ExperimentalSharedTransitionApi
import androidx.compose.animation.SharedTransitionScope
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.SkipNext
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.BlurredEdgeTreatment
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.layer.GraphicsLayer
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

// FrostedSurface samples an explicitly passed sibling GraphicsLayer (never an
// ancestor layer, which would create a RenderNode cycle) and applies GPU blur
// on Android 12+ (API 31+), falling back to a rich translucent surface otherwise.
@Composable
fun FrostedSurface(
    shape: Shape,
    modifier: Modifier = Modifier,
    backdropLayer: GraphicsLayer? = null,
    fillColor: Color = LocalVinylColors.current.glassFill,
    strokeColor: Color = LocalVinylColors.current.glassStroke,
    elevation: Dp = 14.dp,
    blurRadius: Dp = 26.dp,
    content: @Composable () -> Unit,
) {
    val vc = LocalVinylColors.current
    var pos by remember { mutableStateOf(Offset.Zero) }
    val shadowTint = if (vc.dark) Color(0x70000000) else Color(0x2A1A140E)

    Box(
        modifier
            .then(
                if (elevation > 0.dp) {
                    Modifier.shadow(elevation, shape, ambientColor = shadowTint, spotColor = shadowTint)
                } else Modifier
            )
            .clip(shape)
            .onGloballyPositioned { pos = it.positionInRoot() }
    ) {
        if (Build.VERSION.SDK_INT >= 31 && backdropLayer != null) {
            Box(
                Modifier
                    .matchParentSize()
                    .blur(blurRadius, BlurredEdgeTreatment.Unbounded)
                    .drawWithContent {
                        drawContext.canvas.save()
                        drawContext.canvas.translate(-pos.x, -pos.y)
                        drawLayer(backdropLayer)
                        drawContext.canvas.restore()
                    }
            )
        }
        val effectiveFill = if (Build.VERSION.SDK_INT >= 31 && backdropLayer != null) {
            fillColor
        } else {
            fillColor.copy(alpha = (fillColor.alpha + 0.14f).coerceAtMost(0.96f))
        }
        Box(
            Modifier
                .matchParentSize()
                .background(effectiveFill)
                .then(
                    if (elevation > 0.dp) {
                        Modifier.border(
                            0.9.dp,
                            Brush.verticalGradient(listOf(strokeColor, strokeColor.copy(alpha = 0.14f))),
                            shape,
                        )
                    } else Modifier
                )
        )
        content()
    }
}

// Compute 0f..1f collapse progress for a LazyColumn whose first item is the large title header.
@Composable
fun rememberCollapseFraction(listState: LazyListState, thresholdDp: Dp = 52.dp): Float {
    val thresholdPx = with(LocalDensity.current) { thresholdDp.toPx() }
    val fraction by remember(listState, thresholdPx) {
        derivedStateOf {
            when {
                listState.firstVisibleItemIndex > 0 -> 1f
                else -> (listState.firstVisibleItemScrollOffset / thresholdPx).coerceIn(0f, 1f)
            }
        }
    }
    return fraction
}

// LargeTitleRow sits as the first scrollable item of a root tab page.
@Composable
fun LargeTitleRow(
    title: String,
    collapseFraction: Float,
    trailing: @Composable () -> Unit = { AccountButton() },
) {
    val vc = LocalVinylColors.current
    val titleAlpha = (1f - collapseFraction * 1.45f).coerceIn(0f, 1f)
    Row(
        Modifier
            .fillMaxWidth()
            .statusBarsPadding()
            .padding(start = VinylDimens.ScreenHorizontal, end = 12.dp, top = 16.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            title,
            style = MaterialTheme.typography.displaySmall,
            color = vc.textPrimary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f).alpha(titleAlpha),
        )
        Box(Modifier.alpha(titleAlpha)) { trailing() }
    }
}

// StatusBarFill keeps a tab's page from running under the clock: the page's own
// colour, no blur or haze.
@Composable
fun StatusBarFill(modifier: Modifier = Modifier) {
    Box(modifier.fillMaxWidth().windowInsetsTopHeight(WindowInsets.statusBars).background(LocalVinylColors.current.background))
}

// FloatingPageTopBar overlays sub-pages (Album/Playlist/Artist/Category),
// providing a circular frosted back button and a title that fades in on scroll.
@Composable
fun FloatingPageTopBar(
    title: String,
    collapseFraction: Float,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    actions: @Composable () -> Unit = {},
) {
    val vc = LocalVinylColors.current
    val bgAlpha = ((collapseFraction - 0.2f) / 0.8f).coerceIn(0f, 1f)
    Box(modifier.fillMaxWidth()) {
        Box(Modifier.matchParentSize().background(vc.background.copy(alpha = bgAlpha)))
        Column(Modifier.fillMaxWidth().statusBarsPadding()) {
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(54.dp)
                    .padding(horizontal = 14.dp),
            ) {
                CircleChromeButton(
                    icon = Icons.AutoMirrored.Rounded.ArrowBack,
                    description = "返回",
                    onClick = onBack,
                    modifier = Modifier.align(Alignment.CenterStart),
                )
                if (bgAlpha > 0.05f) {
                    Text(
                        title,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold,
                        color = vc.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier
                            .align(Alignment.Center)
                            .padding(horizontal = 96.dp)
                            .alpha(bgAlpha),
                    )
                }
                Row(
                    Modifier.align(Alignment.CenterEnd),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) { actions() }
            }
        }
    }
}

@Composable
fun CircleChromeButton(
    icon: ImageVector,
    description: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    tint: Color = LocalVinylColors.current.textPrimary,
) {
    val vc = LocalVinylColors.current
    val shadowTint = if (vc.dark) Color.Transparent else Color(0x20000000)
    Box(
        modifier
            .size(38.dp)
            .shadow(if (vc.dark) 0.dp else 4.dp, CircleShape, ambientColor = shadowTint, spotColor = shadowTint)
            .clip(CircleShape)
            .background(vc.chromeButtonFill)
            .border(0.5.dp, vc.hairline, CircleShape)
            .clickable(onClick = onClick)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, description, tint = tint, modifier = Modifier.size(20.dp))
    }
}

// FloatingBottomDock is the mini player over the 3-tab bar. Folded, as a page
// is scrolled down, it is one row: the current tab, the mini player, search.
@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
fun SharedTransitionScope.FloatingBottomDock(
    playback: Playback,
    activeTab: Tab,
    folded: Boolean,
    onUnfold: () -> Unit,
    onSelectTab: (Tab) -> Unit,
    onOpenNowPlaying: () -> Unit,
    backdropLayer: GraphicsLayer?,
    animatedVisibilityScope: AnimatedVisibilityScope,
    modifier: Modifier = Modifier,
) {
    val vc = LocalVinylColors.current
    val p by animateFloatAsState(
        if (folded) 1f else 0f,
        spring(dampingRatio = 0.82f, stiffness = 320f),
        label = "dockFold",
    )
    // The spring overshoots a little: sizes may, opacity may not.
    val q = p.coerceIn(0f, 1f)
    val playing = playback.track != null
    Box(
        modifier
            .fillMaxWidth()
            .navigationBarsPadding()
            .padding(horizontal = 14.dp, vertical = 10.dp)
            .height(lerp(if (playing) 135.dp else 68.dp, FoldedSize, p).coerceAtLeast(FoldedSize)),
    ) {
        if (q < 0.99f) {
            FrostedSurface(
                shape = RoundedCornerShape(VinylDimens.TabBarRadius),
                backdropLayer = backdropLayer,
                elevation = 16.dp * (1f - q),
                modifier = Modifier.align(Alignment.BottomCenter).fillMaxWidth().height(68.dp).alpha(1f - q),
            ) {
                Row(
                    Modifier.fillMaxSize().padding(horizontal = 6.dp, vertical = 5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Tab.entries.forEach { t ->
                        val selected = activeTab == t
                        val tint = if (selected) vc.accent else vc.textPrimary.copy(alpha = 0.84f)
                        Box(
                            Modifier
                                .weight(1f)
                                .fillMaxSize()
                                .clip(RoundedCornerShape(VinylDimens.TabBarRadius - 4.dp))
                                .background(if (selected) vc.glassPillActive else Color.Transparent)
                                .press(depth = 0.9f) { onSelectTab(t) }
                                .semantics { contentDescription = t.label },
                            contentAlignment = Alignment.Center,
                        ) {
                            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                Icon(t.icon, null, tint = tint, modifier = Modifier.size(28.dp))
                                Spacer(Modifier.height(2.dp))
                                Text(
                                    t.label,
                                    fontSize = 11.sp,
                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                    color = tint,
                                )
                            }
                        }
                    }
                }
            }
        }
        if (q > 0.01f) {
            DockCircle(activeTab.icon, "展开标签栏", vc.accent, backdropLayer, Modifier.align(Alignment.BottomStart).alpha(q), onUnfold)
            DockCircle(Icons.Rounded.Search, "打开搜索", vc.textPrimary, backdropLayer, Modifier.align(Alignment.BottomEnd).alpha(q)) {
                onSelectTab(Tab.Search)
            }
        }
        if (playing) {
            val side = lerp(0.dp, FoldedSize + 8.dp, p).coerceAtLeast(0.dp)
            Box(Modifier.align(Alignment.TopCenter).fillMaxWidth().padding(horizontal = side)) {
                MiniPlayer(
                    p = playback,
                    open = onOpenNowPlaying,
                    backdropLayer = backdropLayer,
                    animatedVisibilityScope = animatedVisibilityScope,
                    compact = folded,
                )
            }
        }
    }
}

private val FoldedSize = 58.dp

@Composable
private fun DockCircle(
    icon: ImageVector,
    description: String,
    tint: Color,
    backdropLayer: GraphicsLayer?,
    modifier: Modifier,
    onClick: () -> Unit,
) {
    FrostedSurface(shape = CircleShape, backdropLayer = backdropLayer, elevation = 12.dp, modifier = modifier.size(FoldedSize)) {
        Box(
            Modifier.fillMaxSize().press(depth = 0.85f, onClick = onClick).semantics { contentDescription = description },
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, null, tint = tint, modifier = Modifier.size(26.dp))
        }
    }
}

// MiniPlayer is the warm frosted floating bar over the tabs; tapped, its cover
// expands into NowPlaying via SharedTransitionLayout.
@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
fun SharedTransitionScope.MiniPlayer(
    p: Playback,
    open: () -> Unit,
    backdropLayer: GraphicsLayer?,
    animatedVisibilityScope: AnimatedVisibilityScope,
    compact: Boolean = false,
    bar: Boolean = false,
) {
    val t = p.track ?: return
    val vc = LocalVinylColors.current
    val coverKey = "np-cover-${t.id}"
    FrostedSurface(
        shape = RoundedCornerShape(VinylDimens.MiniPlayerRadius),
        backdropLayer = backdropLayer,
        elevation = 14.dp,
        modifier = Modifier
            .sharedBounds(
                sharedContentState = rememberSharedContentState(key = PlayerCard),
                animatedVisibilityScope = animatedVisibilityScope,
                enter = fadeIn(tween(200)),
                exit = fadeOut(tween(120)),
                boundsTransform = { _, _ -> PlayerSpring },
                resizeMode = SharedTransitionScope.ResizeMode.RemeasureToBounds,
                clipInOverlayDuringTransition = OverlayClip(RoundedCornerShape(VinylDimens.MiniPlayerRadius)),
            )
            .fillMaxWidth()
            .height(58.dp)
            .semantics { contentDescription = "正在播放 ${t.name}" },
    ) {
        Box(Modifier.fillMaxSize().clickable(onClick = open)) {
            Row(
                Modifier.fillMaxSize().padding(start = 10.dp, end = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Cover(
                    url = t.album.picUrl,
                    size = 40.dp,
                    shape = RoundedCornerShape(VinylDimens.HeroSleeveRadius),
                    modifier = Modifier.sharedElement(
                        sharedContentState = rememberSharedContentState(key = coverKey),
                        animatedVisibilityScope = animatedVisibilityScope,
                        boundsTransform = { _, _ -> spring(dampingRatio = 0.88f, stiffness = 340f) },
                        clipInOverlayDuringTransition = OverlayClip(RoundedCornerShape(VinylDimens.HeroSleeveRadius)),
                    ),
                )
                Column(Modifier.weight(1f).padding(start = 11.dp, end = 4.dp)) {
                    Text(
                        t.name,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = vc.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        p.error.ifEmpty { if (t.episode) t.album.name else t.artistNames },
                        fontSize = 12.sp,
                        color = if (p.error.isNotEmpty()) vc.error else vc.textSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                // A tablet's bar has room to go back a track too.
                if (bar) {
                    IconButton(onClick = { Vinyl.prev() }, modifier = Modifier.size(44.dp)) {
                        Icon(Icons.Rounded.SkipPrevious, "上一首", tint = vc.textPrimary.copy(alpha = 0.88f), modifier = Modifier.size(28.dp))
                    }
                }
                PlayButton(p, Modifier.size(44.dp), iconSize = 30.dp)
                // Folded, there is room for play alone.
                if (!compact) {
                    IconButton(onClick = { Vinyl.next() }, modifier = Modifier.size(44.dp)) {
                        Icon(Icons.Rounded.SkipNext, "下一首", tint = vc.textPrimary.copy(alpha = 0.88f), modifier = Modifier.size(28.dp))
                    }
                }
            }
            // Subtle thin progress whisper along the bottom edge of the floating bar
            if (p.durationMs > 0) {
                val frac = (p.positionMs.toFloat() / p.durationMs).coerceIn(0f, 1f)
                Box(
                    Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp)
                        .height(2.dp)
                        .align(Alignment.BottomCenter)
                        .clip(CircleShape)
                        .background(vc.textPrimary.copy(alpha = 0.08f))
                ) {
                    Box(
                        Modifier
                            .fillMaxWidth(frac)
                            .height(2.dp)
                            .clip(CircleShape)
                            .background(vc.accent.copy(alpha = 0.85f))
                    )
                }
            }
        }
    }
}
