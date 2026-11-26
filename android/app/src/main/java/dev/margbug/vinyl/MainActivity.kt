package dev.margbug.vinyl

import android.annotation.SuppressLint
import android.os.Bundle
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.PermissionRequest
import android.webkit.WebChromeClient
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.SkipNext
import androidx.compose.material.icons.rounded.SkipPrevious
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import coil3.compose.AsyncImage
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

// Where signing in starts, and the page whose cookies it leaves.
private const val SIGN_IN = "https://accounts.spotify.com/login?continue=https%3A%2F%2Fopen.spotify.com%2F"
private const val WEB_PLAYER = "https://open.spotify.com"

private val colors = darkColorScheme(
    primary = Color(0xFF7FD4A0),
    background = Color(0xFF121214),
    surface = Color(0xFF1C1C1F),
    surfaceVariant = Color(0xFF26262A),
)

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Vinyl.start(this)
        setContent {
            MaterialTheme(colorScheme = colors) {
                Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
                    Box {
                        PlayerPage(Vinyl.page)
                        App()
                    }
                }
            }
        }
    }
}

// PlayerPage is the web view the page that plays (player.html) runs in: out
// of sight, one pixel, as playback needs no picture.
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun PlayerPage(url: String) {
    AndroidView(
        modifier = Modifier.size(1.dp),
        factory = { context ->
            WebView(context).apply {
                layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                settings.javaScriptEnabled = true
                settings.mediaPlaybackRequiresUserGesture = false
                // Widevine asks for protected media, which the page needs.
                webChromeClient = object : WebChromeClient() {
                    override fun onPermissionRequest(request: PermissionRequest) {
                        request.grant(request.resources)
                    }
                }
            }
        },
        update = { view ->
            val want = url.ifEmpty { "about:blank" }
            if (view.tag != want) {
                view.tag = want
                view.loadUrl(want)
            }
        },
    )
}

@Composable
fun App() {
    val scope = rememberCoroutineScope()
    var profile by remember { mutableStateOf<Profile?>(null) }
    var restoring by remember { mutableStateOf(true) }
    var signingIn by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }

    LaunchedEffect(Unit) {
        try {
            profile = parseProfile(withContext(Dispatchers.IO) { Mobile.restore() })
        } catch (e: Exception) {
            error = e.message.orEmpty()
        }
        restoring = false
    }

    if (signingIn) {
        BackHandler { signingIn = false }
        SignIn(
            onCookies = { cookies ->
                scope.launch {
                    try {
                        profile = parseProfile(withContext(Dispatchers.IO) { Mobile.signIn(cookies) })
                        signingIn = false
                    } catch (e: Exception) {
                        error = e.message.orEmpty()
                        signingIn = false
                    }
                }
            },
            onCancel = { signingIn = false },
        )
        return
    }

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        topBar = {
            Account(
                profile = profile,
                restoring = restoring,
                onSignIn = { error = ""; signingIn = true },
                onSignOut = {
                    Mobile.signOut()
                    CookieManager.getInstance().removeAllCookies(null)
                    profile = null
                },
            )
        },
        bottomBar = { Vinyl.playback.track?.let { NowPlaying(Vinyl.playback) } },
    ) { padding ->
        Column(Modifier.padding(padding)) {
            if (error.isNotEmpty()) {
                Text(error, color = MaterialTheme.colorScheme.error, modifier = Modifier.padding(horizontal = 16.dp))
            }
            // A visitor's identity browses but cannot play: playing signs in first.
            SearchPage(onPlay = { play -> if (profile == null) { error = ""; signingIn = true } else play() })
        }
    }
}

@Composable
fun Account(profile: Profile?, restoring: Boolean, onSignIn: () -> Unit, onSignOut: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(start = 16.dp, end = 8.dp, top = 40.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("MySpotify", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
        when {
            restoring -> CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
            profile == null -> TextButton(onClick = onSignIn) { Text("登录") }
            else -> Row(verticalAlignment = Alignment.CenterVertically) {
                AsyncImage(
                    model = profile.avatar,
                    contentDescription = null,
                    modifier = Modifier.size(28.dp).clip(CircleShape).background(MaterialTheme.colorScheme.surfaceVariant),
                )
                Spacer(Modifier.width(8.dp))
                Text(profile.name, style = MaterialTheme.typography.bodyMedium)
                TextButton(onClick = onSignOut) { Text("退出") }
            }
        }
    }
}

// SignIn shows Spotify's own sign-in page, and hands over the cookies it
// leaves once it lands on the web player, signed in.
// A web view in Compose draws nothing but its background unless its layout
// params fill it: both web views here set MATCH_PARENT.
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun SignIn(onCookies: (String) -> Unit, onCancel: () -> Unit) {
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth().padding(top = 36.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onCancel) { Icon(Icons.Rounded.Close, contentDescription = "取消登录") }
            Text("登录 Spotify", style = MaterialTheme.typography.titleMedium)
        }
        AndroidView(
            modifier = Modifier.fillMaxSize(),
            factory = { context ->
                WebView(context).apply {
                    layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                    settings.javaScriptEnabled = true
                    settings.domStorageEnabled = true
                    var handed = false
                    webViewClient = object : WebViewClient() {
                        override fun onPageFinished(view: WebView, url: String) {
                            if (handed || !url.startsWith(WEB_PLAYER)) return
                            val cookies = CookieManager.getInstance().getCookie(WEB_PLAYER).orEmpty()
                            if ("sp_dc=" in cookies) {
                                handed = true
                                CookieManager.getInstance().flush()
                                onCookies(cookies)
                            }
                        }
                    }
                    loadUrl(SIGN_IN)
                }
            },
        )
    }
}

@Composable
fun SearchPage(onPlay: (play: () -> Unit) -> Unit) {
    val scope = rememberCoroutineScope()
    var query by remember { mutableStateOf("") }
    var results by remember { mutableStateOf<Results?>(null) }
    var searching by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }

    fun search() {
        val q = query.trim()
        if (q.isEmpty()) return
        searching = true
        error = ""
        scope.launch {
            try {
                results = parseResults(withContext(Dispatchers.IO) { Mobile.search(q) })
            } catch (e: Exception) {
                error = e.message.orEmpty()
            }
            searching = false
        }
    }

    Column {
        OutlinedTextField(
            value = query,
            onValueChange = { query = it },
            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp).semantics { contentDescription = "搜索" },
            placeholder = { Text("歌曲、艺人") },
            leadingIcon = { Icon(Icons.Rounded.Search, contentDescription = null) },
            singleLine = true,
            shape = RoundedCornerShape(24.dp),
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            keyboardActions = KeyboardActions(onSearch = { search() }),
        )
        when {
            searching -> Box(Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
            error.isNotEmpty() -> Text(error, color = MaterialTheme.colorScheme.error, modifier = Modifier.padding(16.dp))
            else -> results?.let { r ->
                LazyColumn(Modifier.fillMaxSize()) {
                    itemsIndexed(r.tracks, key = { i, t -> "$i:${t.id}" }) { i, t ->
                        TrackRow(t, current = Vinyl.playback.track?.id == t.id) {
                            onPlay { scope.launch(Dispatchers.IO) { Mobile.play(r.json, i.toLong()) } }
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun TrackRow(t: Track, current: Boolean, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clickable(enabled = !t.unplayable, onClick = onClick).padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        AsyncImage(
            model = t.cover,
            contentDescription = null,
            contentScale = ContentScale.Crop,
            modifier = Modifier.size(48.dp).clip(RoundedCornerShape(6.dp)).background(MaterialTheme.colorScheme.surfaceVariant),
        )
        Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
            Text(
                t.name, maxLines = 1, overflow = TextOverflow.Ellipsis,
                color = if (current) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onBackground.copy(alpha = if (t.unplayable) 0.4f else 1f),
            )
            Text(t.artists, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Text(clock(t.durationMs), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

// NowPlaying is the bar under the page: what plays, how far, and its keys.
@Composable
fun NowPlaying(p: Playback) {
    val t = p.track ?: return
    // Where it is moves on as it plays, which Go does not call back about.
    LaunchedEffect(p.playing) {
        while (p.playing) {
            withContext(Dispatchers.IO) { Vinyl.refresh() }
            delay(500)
        }
    }
    Surface(color = MaterialTheme.colorScheme.surface) {
        Column(Modifier.padding(bottom = 24.dp)) {
            LinearProgressIndicator(
                progress = { if (p.durationMs > 0) (p.positionMs.toFloat() / p.durationMs).coerceIn(0f, 1f) else 0f },
                modifier = Modifier.fillMaxWidth(),
                drawStopIndicator = {},
            )
            Row(Modifier.padding(horizontal = 12.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                AsyncImage(
                    model = t.cover, contentDescription = null, contentScale = ContentScale.Crop,
                    modifier = Modifier.size(44.dp).clip(RoundedCornerShape(6.dp)),
                )
                Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
                    Text(t.name, maxLines = 1, overflow = TextOverflow.Ellipsis, fontWeight = FontWeight.SemiBold)
                    Text(
                        if (p.error.isNotEmpty()) p.error else "${t.artists} · ${clock(p.positionMs)} / ${clock(p.durationMs)}",
                        maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall,
                        color = if (p.error.isNotEmpty()) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Row(horizontalArrangement = Arrangement.spacedBy(0.dp)) {
                    IconButton(onClick = { Mobile.prev() }) { Icon(Icons.Rounded.SkipPrevious, contentDescription = "上一首") }
                    IconButton(onClick = { Mobile.togglePlay() }) {
                        when {
                            p.loading && !p.playing -> CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp)
                            p.playing -> Icon(Icons.Rounded.Pause, contentDescription = "暂停")
                            else -> Icon(Icons.Rounded.PlayArrow, contentDescription = "播放")
                        }
                    }
                    IconButton(onClick = { Mobile.next() }) { Icon(Icons.Rounded.SkipNext, contentDescription = "下一首") }
                }
            }
        }
    }
}

fun clock(ms: Long): String {
    val s = ms / 1000
    return "%d:%02d".format(s / 60, s % 60)
}
