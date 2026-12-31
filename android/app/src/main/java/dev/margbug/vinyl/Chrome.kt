package dev.margbug.vinyl

import dev.margbug.vinyl.Settings.resources
import androidx.compose.animation.fadeOut
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.wrapContentWidth
import androidx.compose.material.icons.rounded.MoreHoriz
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.semantics.selected
import androidx.compose.animation.fadeIn
import androidx.compose.animation.core.tween
import androidx.compose.ui.unit.lerp
import androidx.compose.foundation.layout.windowInsetsTopHeight
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.animation.core.animateFloatAsState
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
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

// rememberCollapseFraction is how far a page's first item, its header, has gone:
// 0f until it is scrolled by from, 1f from threshold on.
@Composable
fun rememberCollapseFraction(listState: LazyListState, thresholdDp: Dp = 52.dp, from: Dp = 0.dp): Float {
    val (fromPx, thresholdPx) = with(LocalDensity.current) { from.toPx() to thresholdDp.toPx() }
    val fraction by remember(listState, fromPx, thresholdPx) {
        derivedStateOf {
            when {
                listState.firstVisibleItemIndex > 0 -> 1f
                else -> ((listState.firstVisibleItemScrollOffset - fromPx) / (thresholdPx - fromPx)).coerceIn(0f, 1f)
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
            modifier = Modifier.weight(1f).alpha(titleAlpha),
        )
        Box(Modifier.alpha(titleAlpha)) { trailing() }
    }
}

// StatusBarFill keeps a tab's page from running under the clock: the page's own
// colour, no blur or haze.
@Composable
fun StatusBarFill(modifier: Modifier = Modifier) {
    if (LocalShell.current != Shell.Phone) return
    Box(modifier.fillMaxWidth().windowInsetsTopHeight(WindowInsets.statusBars).background(LocalVinylColors.current.background))
}

// barHeight is how much of the page the bar along its top covers.
@Composable
fun barHeight(): Dp {
    val clock = if (LocalShell.current == Shell.Phone) WindowInsets.statusBars.getTop(LocalDensity.current) else 0
    return with(LocalDensity.current) { clock.toDp() } + TopBarHeight
}

private val TopBarHeight = 54.dp

// rememberHeaderGone is whether a page's header is under the bar down to its
// play button, which has below blank under it.
@Composable
fun rememberHeaderGone(listState: LazyListState, below: Dp = 0.dp): Boolean {
    val bar = with(LocalDensity.current) { (barHeight() + below).toPx() }
    val gone by remember(listState, bar) {
        derivedStateOf {
            val header = listState.layoutInfo.visibleItemsInfo.firstOrNull() ?: return@derivedStateOf false
            header.index > 0 || header.offset + header.size < bar
        }
    }
    return gone
}

// FloatingPageTopBar lies over a page opened on a tab's own: a glass back
// button, and the title, which fades in once the page's own is gone. veil is
// the page's colour at its top, which comes in under the bar as the page
// scrolls and fades out below it, with no edge.
@Composable
fun FloatingPageTopBar(
    title: String,
    collapseFraction: Float,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    backdrop: Backdrop? = null,
    veil: Color = LocalVinylColors.current.background,
    titleFraction: Float = collapseFraction,
    actions: @Composable () -> Unit = {},
) {
    val vc = LocalVinylColors.current
    Column(
        modifier
            .fillMaxWidth()
            .drawBehind {
                if (collapseFraction == 0f) return@drawBehind
                val foot = size.height + 14.dp.toPx()
                drawRect(
                    Brush.verticalGradient(0f to veil, (size.height - 6.dp.toPx()) / foot to veil, 1f to veil.copy(alpha = 0f), endY = foot),
                    size = Size(size.width, foot),
                    alpha = collapseFraction,
                )
            }
            .statusBarsPadding(),
    ) {
        CompositionLocalProvider(LocalBackdrop provides backdrop) {
            Row(
                Modifier.fillMaxWidth().height(TopBarHeight).padding(horizontal = 14.dp),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                // A tablet's back arrow is in the bar above.
                if (LocalShell.current == Shell.Phone) {
                    CircleChromeButton(Icons.AutoMirrored.Rounded.ArrowBack, resources.getString(R.string.go_back), onBack)
                }
                Box(Modifier.weight(1f)) {
                    if (titleFraction > 0f) {
                        Text(
                            title,
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.Bold,
                            color = vc.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.alpha(titleFraction),
                        )
                    }
                }
                actions()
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
    LiquidGlass(CircleShape, modifier.size(40.dp), elevation = 5.dp) {
        Box(
            Modifier.fillMaxSize().clickable(onClick = onClick).semantics { contentDescription = description },
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, null, tint = tint, modifier = Modifier.size(21.dp))
        }
    }
}

// GlassDisc is a round glass button in a page, beside its play button.
@Composable
fun GlassDisc(icon: ImageVector, description: String, tint: Color, size: Dp = 44.dp, loading: Boolean = false, onClick: () -> Unit) {
    Box(
        Modifier
            .size(size)
            .press(depth = 0.88f, enabled = !loading, onClick = onClick)
            .glass(CircleShape)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        if (loading) Spinner(tint) else Icon(icon, null, tint = tint, modifier = Modifier.size(size / 2))
    }
}

// BarPlay stands in the top bar for a page's play button once that has
// scrolled away.
@Composable
fun BarPlay(visible: Boolean, playing: Boolean, container: Color, content: Color, onClick: () -> Unit) {
    AnimatedVisibility(
        visible,
        enter = scaleIn(spring(dampingRatio = 0.8f, stiffness = 500f), initialScale = 0.5f) + fadeIn(tween(180)),
        exit = scaleOut(tween(150), targetScale = 0.5f) + fadeOut(tween(150)),
    ) {
        Box(
            Modifier
                .size(40.dp)
                .press(depth = 0.88f, onClick = onClick)
                .semantics { contentDescription = resources.getString(if (playing) R.string.pause else R.string.play) },
            contentAlignment = Alignment.Center,
        ) {
            Box(Modifier.size(32.dp).background(container, CircleShape), contentAlignment = Alignment.Center) {
                Icon(if (playing) Icons.Rounded.Pause else Icons.Rounded.PlayArrow, null, tint = content, modifier = Modifier.size(23.dp))
            }
        }
    }
}

// MoreAction is a line of a page's menu.
class MoreAction(val icon: ImageVector, val label: String, val run: () -> Unit)

// MoreButton holds what a page can do beyond its own buttons.
@Composable
fun MoreButton(actions: List<MoreAction>) {
    if (actions.isEmpty()) return
    val vc = LocalVinylColors.current
    var open by remember { mutableStateOf(false) }
    Box {
        CircleChromeButton(Icons.Rounded.MoreHoriz, resources.getString(R.string.more), { open = true })
        DropdownMenu(
            expanded = open,
            onDismissRequest = { open = false },
            shape = RoundedCornerShape(20.dp),
            containerColor = vc.surfaceElevated.copy(alpha = 0.985f),
            border = BorderStroke(0.75.dp, if (vc.dark) vc.glassStroke.copy(alpha = 0.25f) else vc.hairline),
        ) {
            actions.forEach { a ->
                DropdownMenuItem(
                    text = { Text(a.label, fontSize = 16.sp, color = vc.textPrimary) },
                    leadingIcon = { Icon(a.icon, null, tint = vc.textPrimary, modifier = Modifier.size(21.dp)) },
                    onClick = {
                        open = false
                        a.run()
                    },
                )
            }
        }
    }
}

// FloatingBottomDock is the mini player over a glass bar with Home and Library
// and, on its own, search. Folded, as a page is scrolled down, it is one row:
// the current tab, the mini player, search.
@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
fun SharedTransitionScope.FloatingBottomDock(
    playback: Playback,
    activeTab: Tab,
    folded: Boolean,
    onUnfold: () -> Unit,
    onSelectTab: (Tab) -> Unit,
    onOpenNowPlaying: () -> Unit,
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
    val height = lerp(BarSize, FoldedSize, p)
    BoxWithConstraints(
        modifier
            .fillMaxWidth()
            .navigationBarsPadding()
            .padding(horizontal = 14.dp, vertical = 10.dp)
            .height(lerp(if (playing) BarSize + 8.dp + MiniSize else BarSize, FoldedSize, p).coerceAtLeast(FoldedSize)),
    ) {
        val whole = maxWidth - BarSize - 10.dp
        // Drawn in ahead of the mini player coming down, which takes its place.
        val width = lerp(whole, FoldedSize, (p * 1.5f).coerceAtMost(1f)).coerceAtLeast(FoldedSize)
        LiquidGlass(CircleShape, Modifier.align(Alignment.BottomStart).size(width, height)) {
            if (q < 0.6f) {
                TabPair(activeTab, onSelectTab, Modifier.wrapContentWidth(Alignment.Start, unbounded = true).width(whole).alpha((1f - q * 2f).coerceAtLeast(0f)))
            }
            if (q > 0.4f) {
                // Search has its own circle: there, home stands for the bar.
                val shown = if (activeTab == Tab.Search) Tab.Home else activeTab
                DockIcon(shown.icon, resources.getString(R.string.expand_tabs), if (shown == activeTab) vc.accent else vc.textPrimary, Modifier.alpha((q * 2f - 1f).coerceAtLeast(0f)), onUnfold)
            }
        }
        LiquidGlass(CircleShape, Modifier.align(Alignment.BottomEnd).size(height)) {
            DockIcon(Icons.Rounded.Search, resources.getString(R.string.open_search), if (activeTab == Tab.Search) vc.accent else vc.textPrimary) {
                onSelectTab(Tab.Search)
            }
        }
        if (playing) {
            val side = lerp(0.dp, FoldedSize + 8.dp, p).coerceAtLeast(0.dp)
            Box(Modifier.align(Alignment.TopCenter).fillMaxWidth().padding(horizontal = side)) {
                MiniPlayer(
                    p = playback,
                    open = onOpenNowPlaying,
                    animatedVisibilityScope = animatedVisibilityScope,
                    compact = folded,
                )
            }
        }
    }
}

private val BarSize = 62.dp
private val MiniSize = 56.dp
private val FoldedSize = MiniSize

// TabPair is Home and Library, with a pill of clearer glass that slides to the
// one shown.
@Composable
private fun TabPair(activeTab: Tab, onSelectTab: (Tab) -> Unit, modifier: Modifier) {
    val vc = LocalVinylColors.current
    val tabs = listOf(Tab.Home, Tab.Library)
    val at by animateFloatAsState(tabs.indexOf(activeTab).coerceAtLeast(0).toFloat(), spring(dampingRatio = 0.8f, stiffness = 420f), label = "tab")
    BoxWithConstraints(modifier.fillMaxHeight().padding(4.dp)) {
        val each = maxWidth / tabs.size
        if (activeTab in tabs) Box(Modifier.offset { IntOffset((each * at).roundToPx(), 0) }.width(each).fillMaxHeight().glass(CircleShape))
        Row(Modifier.fillMaxSize()) {
            tabs.forEach { t ->
                val selected = activeTab == t
                val tint = if (selected) vc.accent else vc.textPrimary
                Column(
                    Modifier
                        .weight(1f)
                        .fillMaxHeight()
                        .press(depth = 0.9f) { onSelectTab(t) }
                        .semantics(mergeDescendants = true) { this.selected = selected },
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.Center,
                ) {
                    Icon(t.icon, null, tint = tint, modifier = Modifier.size(26.dp))
                    Text(
                        resources.getString(t.label),
                        fontSize = 11.sp,
                        lineHeight = 14.sp,
                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                        color = tint,
                        maxLines = 1,
                    )
                }
            }
        }
    }
}

@Composable
private fun DockIcon(icon: ImageVector, description: String, tint: Color, modifier: Modifier = Modifier, onClick: () -> Unit) {
    Box(
        modifier.fillMaxSize().press(depth = 0.85f, onClick = onClick).semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, null, tint = tint, modifier = Modifier.size(27.dp))
    }
}

// MiniPlayer is the glass bar over the tabs; tapped, its cover
// expands into NowPlaying via SharedTransitionLayout.
@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
fun SharedTransitionScope.MiniPlayer(
    p: Playback,
    open: () -> Unit,
    animatedVisibilityScope: AnimatedVisibilityScope,
    compact: Boolean = false,
) {
    val t = p.track ?: return
    val vc = LocalVinylColors.current
    val coverKey = "np-cover-${t.id}"
    LiquidGlass(
        shape = RoundedCornerShape(VinylDimens.MiniPlayerRadius),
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
            .height(MiniSize)
            .semantics { contentDescription = resources.getString(R.string.playing_track, t.name) },
    ) {
        Box(Modifier.fillMaxSize().clickable(onClick = open)) {
            Row(
                Modifier.fillMaxSize().padding(start = 14.dp, end = 8.dp),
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
                        p.error.ifEmpty { p.outputLabel().ifEmpty { if (t.episode) t.album.name else t.artistNames } },
                        fontSize = 12.sp,
                        color = if (p.error.isNotEmpty()) vc.error else if (p.remote) vc.accent else vc.textSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                PlayButton(p, Modifier.size(44.dp), iconSize = 30.dp)
                // Folded, there is room for play alone.
                if (!compact) {
                    IconButton(onClick = { Vinyl.next() }, modifier = Modifier.size(44.dp)) {
                        Icon(Icons.Rounded.SkipNext, resources.getString(R.string.next), tint = vc.textPrimary.copy(alpha = 0.88f), modifier = Modifier.size(28.dp))
                    }
                }
            }
            // Subtle thin progress whisper along the bottom edge of the floating bar
            if (p.durationMs > 0) {
                val frac = (p.positionMs.toFloat() / p.durationMs).coerceIn(0f, 1f)
                Box(
                    Modifier
                        .align(Alignment.BottomCenter)
                        .fillMaxWidth()
                        .padding(start = 26.dp, end = 26.dp, bottom = 2.5.dp)
                        .height(2.dp)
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
