package dev.margbug.vinyl

import android.annotation.SuppressLint
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import kotlinx.coroutines.launch

// Where signing in starts, and the page whose cookies it leaves.
private const val SIGN_IN = "https://accounts.spotify.com/login?continue=https%3A%2F%2Fopen.spotify.com%2F"
private const val WEB_PLAYER = "https://open.spotify.com"

// SignIn shows Spotify's own sign-in page, over everything, and signs in
// with the cookies it leaves once it lands on the web player.
// A web view in Compose draws nothing but its background unless its layout
// params fill it: it sets MATCH_PARENT.
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun SignIn() {
    val app = LocalApp.current
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var busy by remember { mutableStateOf(false) }
    Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Column(Modifier.fillMaxSize().statusBarsPadding()) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                IconButton(onClick = { app.signingIn = false }) { Icon(Icons.Rounded.Close, "取消登录") }
                Text("登录 Spotify", style = MaterialTheme.typography.titleMedium)
            }
            if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
            AndroidView(
                modifier = Modifier.fillMaxSize(),
                factory = { ctx ->
                    WebView(ctx).apply {
                        layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                        settings.javaScriptEnabled = true
                        settings.domStorageEnabled = true
                        var handed = false
                        webViewClient = object : WebViewClient() {
                            override fun onPageFinished(view: WebView, url: String) {
                                if (handed || !url.startsWith(WEB_PLAYER)) return
                                val cookies = CookieManager.getInstance().getCookie(WEB_PLAYER).orEmpty()
                                if ("sp_dc=" !in cookies) return
                                handed = true
                                busy = true
                                CookieManager.getInstance().flush()
                                scope.launch {
                                    try {
                                        Vinyl.signIn(cookies)
                                        app.signingIn = false
                                    } catch (e: Exception) {
                                        handed = false
                                        Toast.makeText(context, "登录失败：${e.message}", Toast.LENGTH_LONG).show()
                                    }
                                    busy = false
                                }
                            }
                        }
                        loadUrl(SIGN_IN)
                    }
                },
            )
        }
    }
}

private val cacheSizes = listOf(0 to "不缓存", 512 to "512 MB", 1024 to "1 GB", 2048 to "2 GB", 4096 to "4 GB")

// SettingsPage is the listener's account and what they chose.
@Composable
fun SettingsPage() {
    val app = LocalApp.current
    val context = LocalContext.current
    var proxy by remember { mutableStateOf(Settings.proxy) }
    var proxyError by remember { mutableStateOf<String?>(null) }
    val focus = LocalFocusManager.current
    val saveProxy = {
        // Go turns down only an address it cannot read (spotify.ErrBadProxy).
        proxyError = Settings.chooseProxy(proxy)?.let { "代理格式不对：要有主机和端口，如 127.0.0.1:7890 或 socks5://127.0.0.1:1080" }
        if (proxyError == null) {
            focus.clearFocus()
            Toast.makeText(context, if (proxy.isBlank()) "已改回跟随系统代理" else "代理已保存", Toast.LENGTH_SHORT).show()
        }
    }
    Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Column(Modifier.fillMaxSize().statusBarsPadding().imePadding().verticalScroll(rememberScrollState())) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                IconButton(onClick = { app.settings = false }) { Icon(Icons.Rounded.KeyboardArrowDown, "收起") }
                Text("设置", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
            }
            Heading("账号")
            val p = Vinyl.profile
            Row(Modifier.padding(horizontal = 20.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                if (p != null) {
                    Avatar(p, 56.dp)
                    Column(Modifier.weight(1f).padding(start = 16.dp)) {
                        Text(p.name, style = MaterialTheme.typography.titleMedium)
                        Text(p.userId, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    OutlinedButton(onClick = {
                        Vinyl.signOut()
                        CookieManager.getInstance().removeAllCookies(null)
                        Pages.loaded.clear()
                    }) { Text("退出登录") }
                } else {
                    Text("还没有登录", modifier = Modifier.weight(1f))
                    Button(onClick = { app.signingIn = true }) { Text("登录") }
                }
            }
            Heading("播放")
            Row(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text("高音质")
                    Text("需要 Premium；免费账号会自动用普通音质", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Switch(checked = Settings.highQuality, onCheckedChange = { Settings.chooseHighQuality(it) })
            }
            Text("缓存", modifier = Modifier.padding(start = 20.dp, top = 8.dp))
            Text(
                "听过的歌存在手机上，再听时不用重新下载",
                style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 20.dp),
            )
            LazyRow(Modifier.padding(vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 20.dp)) {
                items(cacheSizes) { (mb, label) ->
                    FilterChip(selected = Settings.cacheMb == mb, onClick = { Settings.chooseCacheMb(mb) }, label = { Text(label) })
                }
            }
            Heading("网络")
            OutlinedTextField(
                value = proxy,
                onValueChange = { proxy = it; proxyError = null },
                label = { Text("代理") },
                placeholder = { Text("留空则跟随系统，如 127.0.0.1:7890") },
                supportingText = { Text(proxyError ?: "支持 http://、https://、socks5://，或直接写 主机:端口") },
                isError = proxyError != null,
                singleLine = true,
                // An address: no corrections, no suggestions turning it into words.
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, autoCorrectEnabled = false, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { saveProxy() }),
                modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp),
            )
            Row(Modifier.padding(horizontal = 20.dp)) {
                Spacer(Modifier.weight(1f))
                Button(enabled = proxy.trim() != Settings.proxy, onClick = saveProxy) { Text("保存代理") }
            }
            Heading("关于")
            val version = remember { context.packageManager.getPackageInfo(context.packageName, 0).versionName }
            Text("MySpotify for Android $version", modifier = Modifier.padding(horizontal = 20.dp))
            Spacer(Modifier.height(32.dp))
        }
    }
}

@Composable
private fun Heading(text: String) {
    Box(Modifier.padding(start = 20.dp, top = 20.dp, bottom = 4.dp)) {
        Text(text, color = MaterialTheme.colorScheme.primary, style = MaterialTheme.typography.labelLarge)
    }
    Spacer(Modifier.width(0.dp))
}
