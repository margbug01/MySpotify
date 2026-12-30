package dev.margbug.vinyl

import androidx.compose.foundation.layout.widthIn
import android.annotation.SuppressLint
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.key
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import kotlinx.coroutines.launch

// Where signing in starts, and the page whose cookies it leaves.
private const val SIGN_IN = "https://accounts.spotify.com/login?continue=https%3A%2F%2Fopen.spotify.com%2F"
private const val WEB_PLAYER = "https://open.spotify.com"

// SignIn shows Spotify's own sign-in page, over everything, and signs in
// with the cookies it leaves once it lands on the web player.
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun SignIn() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val scope = rememberCoroutineScope()
    var busy by remember { mutableStateOf(false) }
    var problem by remember(Pages.network) { mutableStateOf<String?>(null) }
    var retried by remember(Pages.network) { mutableStateOf(false) }

    Surface(Modifier.fillMaxSize(), color = vc.background) {
        Column(Modifier.fillMaxSize().statusBarsPadding()) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                IconButton(onClick = { app.signingIn = false }) {
                    Icon(Icons.Rounded.Close, "取消登录", tint = vc.textPrimary)
                }
                Text("登录 Spotify", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = vc.textPrimary)
            }
            if (busy) LinearProgressIndicator(Modifier.fillMaxWidth(), color = vc.accent)
            val message = problem
            if (message == Failure.Unreachable.text && !retried) {
                LinearProgressIndicator(Modifier.fillMaxWidth(), color = vc.accent)
                LaunchedEffect(Unit) {
                    kotlinx.coroutines.delay(650)
                    retried = true
                    problem = null
                }
            } else if (message != null) {
                LoadError(message) { retried = false; problem = null }
            } else key(Pages.network) {
                AndroidView(
                    modifier = Modifier.fillMaxSize().navigationBarsPadding().imePadding(),
                    onRelease = { it.destroy() },
                    factory = { ctx ->
                        WebView(ctx).apply {
                            layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                            settings.javaScriptEnabled = true
                            settings.domStorageEnabled = true
                            var handed = false
                            webViewClient = object : WebViewClient() {
                                override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
                                    if (request.isForMainFrame) {
                                        problem = if (Vinyl.connected) Failure.Unreachable.text else Failure.Offline.text
                                        android.util.Log.w("Vinyl", "Sign-in WebView: ${error.errorCode}")
                                    }
                                }

                                override fun onReceivedHttpError(view: WebView, request: WebResourceRequest, response: WebResourceResponse) {
                                    if (request.isForMainFrame) problem = errorText(response.statusCode.toString(), "WebView")
                                }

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
                                            retried = true
                                            problem = e.userMessage()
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
}

private val cacheSizes = listOf(0 to "不缓存", 512 to "512 MB", 1024 to "1 GB", 2048 to "2 GB", 4096 to "4 GB")

// SettingsPage uses Apple-style grouped inset cards for Account, Appearance
// (accent color switcher), Playback, Network proxy, and About.
@Composable
fun SettingsPage() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val context = LocalContext.current
    var proxy by remember { mutableStateOf(Settings.proxy) }
    var proxyError by remember { mutableStateOf<String?>(null) }
    val focus = LocalFocusManager.current
    val saveProxy = {
        proxyError = Settings.chooseProxy(proxy)?.let { "代理格式不对：要有主机和端口，如 127.0.0.1:7890 或 socks5://127.0.0.1:1080" }
        if (proxyError == null) {
            focus.clearFocus()
            Toast.makeText(context, if (proxy.isBlank()) "已改回跟随系统代理" else "代理已保存", Toast.LENGTH_SHORT).show()
        }
    }

    val groupedBg = if (vc.dark) vc.background else vc.surface
    Surface(Modifier.fillMaxSize(), color = groupedBg) {
        Box(contentAlignment = Alignment.TopCenter) {
        Column(
            Modifier
                .widthIn(max = 640.dp)
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                .imePadding()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = VinylDimens.ScreenHorizontal),
        ) {
            Row(
                Modifier.fillMaxWidth().padding(top = 12.dp, bottom = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircleChromeButton(
                    icon = Icons.Rounded.KeyboardArrowDown,
                    description = "收起",
                    onClick = { app.settings = false },
                )
                Spacer(Modifier.width(12.dp))
                Text("设置", fontSize = 28.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.6).sp, color = vc.textPrimary)
            }

            SettingsHeading("账号")
            SettingsCard {
                val p = Vinyl.profile
                Row(Modifier.fillMaxWidth().padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
                    if (p != null) {
                        Avatar(p, 52.dp)
                        Column(Modifier.weight(1f).padding(start = 14.dp, end = 8.dp)) {
                            Text(p.name, fontSize = 17.sp, fontWeight = FontWeight.SemiBold, color = vc.textPrimary, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                            Text(p.userId, fontSize = 13.sp, color = vc.textSecondary, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                        }
                        CapsuleActionButton(
                            label = "退出登录",
                            icon = null,
                            container = vc.surface,
                            content = vc.accent,
                            onClick = {
                                Vinyl.signOut()
                                app.returnHome()
                                CookieManager.getInstance().removeAllCookies(null)
                                Pages.loaded.clear()
                            },
                            modifier = Modifier.height(38.dp),
                        )
                    } else {
                        Text("还没有登录 Spotify", fontSize = 15.sp, color = vc.textPrimary, modifier = Modifier.weight(1f))
                        CapsuleActionButton(
                            label = "登录",
                            icon = null,
                            container = vc.accent,
                            content = vc.onAccent,
                            onClick = { app.signingIn = true },
                            modifier = Modifier.height(38.dp),
                        )
                    }
                }
            }

            SettingsHeading("外观")
            SettingsCard {
                Column(Modifier.fillMaxWidth().padding(16.dp)) {
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                        Text("强调色", fontSize = 16.sp, fontWeight = FontWeight.Medium, color = vc.textPrimary)
                        Text(ThemePrefs.accent.label, fontSize = 14.sp, fontWeight = FontWeight.Medium, color = vc.accent)
                    }
                    Spacer(Modifier.height(12.dp))
                    LazyRow(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        items(AccentOption.entries) { opt ->
                            val selected = ThemePrefs.accent == opt
                            val swatch = if (vc.dark) opt.dark else opt.light
                            Column(
                                horizontalAlignment = Alignment.CenterHorizontally,
                                modifier = Modifier
                                    .clickable { ThemePrefs.chooseAccent(opt) }
                                    .semantics { contentDescription = "强调色 ${opt.label}" },
                            ) {
                                Box(
                                    Modifier
                                        .size(38.dp)
                                        .clip(CircleShape)
                                        .background(swatch)
                                        .border(
                                            width = if (selected) 2.5.dp else 0.5.dp,
                                            color = if (selected) vc.textPrimary else vc.hairline,
                                            shape = CircleShape,
                                        ),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    if (selected) {
                                        Icon(Icons.Rounded.Check, null, tint = opt.on, modifier = Modifier.size(18.dp))
                                    }
                                }
                                Spacer(Modifier.height(4.dp))
                                Text(
                                    opt.label,
                                    fontSize = 11.sp,
                                    color = if (selected) vc.textPrimary else vc.textSecondary,
                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                )
                            }
                        }
                    }
                    Spacer(Modifier.height(10.dp))
                    Text("浅色与深色模式自动跟随系统设置", fontSize = 12.sp, color = vc.textSecondary)
                }
            }

            SettingsHeading("播放")
            SettingsCard {
                Column(Modifier.fillMaxWidth()) {
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f)) {
                            Text("高音质", fontSize = 16.sp, fontWeight = FontWeight.Medium, color = vc.textPrimary)
                            Text("需要 Premium；免费账号会自动用普通音质", fontSize = 12.sp, color = vc.textSecondary)
                        }
                        Switch(
                            modifier = Modifier.semantics { contentDescription = "高音质" },
                            checked = Settings.highQuality,
                            onCheckedChange = { Settings.chooseHighQuality(it) },
                            colors = SwitchDefaults.colors(
                                checkedThumbColor = Color.White,
                                checkedTrackColor = vc.accent,
                            ),
                        )
                    }
                    HorizontalDivider(Modifier.padding(horizontal = 16.dp), 0.5.dp, vc.divider)
                    Column(Modifier.fillMaxWidth().padding(vertical = 12.dp)) {
                        Text("缓存上限", fontSize = 16.sp, fontWeight = FontWeight.Medium, color = vc.textPrimary, modifier = Modifier.padding(horizontal = 16.dp))
                        Text(
                            "听过的歌存在手机上，再听时不用重新下载",
                            fontSize = 12.sp,
                            color = vc.textSecondary,
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 2.dp),
                        )
                        LazyRow(
                            modifier = Modifier.padding(top = 10.dp),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            contentPadding = PaddingValues(horizontal = 16.dp),
                        ) {
                            items(cacheSizes) { (mb, label) ->
                                val selected = Settings.cacheMb == mb
                                Box(
                                    Modifier
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(if (selected) vc.accent else vc.surface)
                                        .clickable { Settings.chooseCacheMb(mb) }
                                        .padding(horizontal = 14.dp, vertical = 8.dp),
                                ) {
                                    Text(
                                        label,
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = if (selected) vc.onAccent else vc.textPrimary,
                                    )
                                }
                            }
                        }
                    }
                }
            }

            SettingsHeading("网络")
            SettingsCard {
                Column(Modifier.fillMaxWidth().padding(16.dp)) {
                    Row(
                        Modifier.fillMaxWidth().toggleable(Settings.cdnDirect, role = Role.Switch, onValueChange = Settings::chooseCDNDirect),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("歌曲和图片不走代理", Modifier.weight(1f), fontSize = 16.sp, color = vc.textPrimary)
                        Switch(
                            checked = Settings.cdnDirect,
                            onCheckedChange = null,
                            colors = SwitchDefaults.colors(checkedThumbColor = Color.White, checkedTrackColor = vc.accent),
                        )
                    }
                    Spacer(Modifier.height(8.dp))
                    OutlinedTextField(
                        value = proxy,
                        onValueChange = { proxy = it; proxyError = null },
                        label = { Text("代理") },
                        placeholder = { Text("留空则跟随系统，如 127.0.0.1:7890") },
                        supportingText = { Text(proxyError ?: "支持 http://、https://、socks5://，或直接写 主机:端口") },
                        isError = proxyError != null,
                        singleLine = true,
                        shape = RoundedCornerShape(12.dp),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedBorderColor = vc.accent,
                            focusedLabelColor = vc.accent,
                            cursorColor = vc.accent,
                        ),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, autoCorrectEnabled = false, imeAction = ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = { saveProxy() }),
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Spacer(Modifier.height(8.dp))
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                        val dirty = proxy.trim() != Settings.proxy
                        CapsuleActionButton(
                            label = "保存代理",
                            icon = null,
                            container = if (dirty) vc.accent else vc.surface,
                            content = if (dirty) vc.onAccent else vc.textTertiary,
                            enabled = dirty,
                            onClick = saveProxy,
                            modifier = Modifier.height(40.dp),
                        )
                    }
                }
            }

            SettingsHeading("关于")
            SettingsCard {
                val version = remember { context.packageManager.getPackageInfo(context.packageName, 0).versionName }
                Row(
                    Modifier.fillMaxWidth().padding(16.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("MySpotify for Android", fontSize = 15.sp, color = vc.textPrimary)
                    Text("v$version", fontSize = 14.sp, color = vc.textSecondary)
                }
            }
            Spacer(Modifier.height(36.dp))
        }
    }
    }
}

@Composable
private fun SettingsHeading(text: String) {
    val vc = LocalVinylColors.current
    Text(
        text,
        fontSize = 13.sp,
        fontWeight = FontWeight.SemiBold,
        color = vc.textSecondary,
        modifier = Modifier.padding(start = 6.dp, top = 18.dp, bottom = 6.dp),
    )
}

@Composable
private fun SettingsCard(content: @Composable () -> Unit) {
    val vc = LocalVinylColors.current
    val shape = RoundedCornerShape(16.dp)
    Box(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(vc.surfaceElevated)
            .border(0.5.dp, vc.hairline, shape)
    ) {
        content()
    }
}
