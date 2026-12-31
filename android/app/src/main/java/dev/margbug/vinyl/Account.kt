package dev.margbug.vinyl

import dev.margbug.vinyl.Settings.resources
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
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
import androidx.compose.foundation.layout.FlowRow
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
    var problem by remember(Pages.network) { mutableStateOf<Failure?>(null) }
    var retried by remember(Pages.network) { mutableStateOf(false) }

    Surface(Modifier.fillMaxSize(), color = vc.background) {
        Column(Modifier.fillMaxSize().statusBarsPadding()) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                IconButton(onClick = { app.signingIn = false }) {
                    Icon(Icons.Rounded.Close, resources.getString(R.string.cancel_login), tint = vc.textPrimary)
                }
                Text(resources.getString(R.string.spotify_login), fontSize = 18.sp, fontWeight = FontWeight.Bold, color = vc.textPrimary)
            }
            if (busy) LinearProgressIndicator(Modifier.fillMaxWidth(), color = vc.accent)
            val message = problem
            if (message == Failure.Unreachable && !retried) {
                LinearProgressIndicator(Modifier.fillMaxWidth(), color = vc.accent)
                LaunchedEffect(Unit) {
                    kotlinx.coroutines.delay(650)
                    retried = true
                    problem = null
                }
            } else if (message != null) {
                LoadError(resources.getString(message.text)) { retried = false; problem = null }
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
                                        problem = if (Vinyl.connected) Failure.Unreachable else Failure.Offline
                                        android.util.Log.w("Vinyl", "Sign-in WebView: ${error.errorCode}")
                                    }
                                }

                                override fun onReceivedHttpError(view: WebView, request: WebResourceRequest, response: WebResourceResponse) {
                                    if (request.isForMainFrame) problem = diagnose(response.statusCode.toString(), "WebView")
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
                                            if (e is kotlinx.coroutines.CancellationException) throw e
                                            problem = diagnose(e.message.orEmpty(), e.javaClass.simpleName)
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

private val cacheSizes = listOf(0, 512, 1024, 2048, 4096)

// SettingsPage uses Apple-style grouped inset cards for Account, Appearance
// (accent color switcher), Playback, Network proxy, and About.
@Composable
fun SettingsPage() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val context = LocalContext.current
    var proxy by remember { mutableStateOf(Settings.proxy) }
    var proxyError by remember(Settings.locale) { mutableStateOf<String?>(null) }
    val focus = LocalFocusManager.current
    val saveProxy = {
        proxyError = Settings.chooseProxy(proxy)?.let { resources.getString(R.string.proxy_invalid) }
        if (proxyError == null) {
            focus.clearFocus()
            Toast.makeText(context, if (proxy.isBlank()) resources.getString(R.string.proxy_system) else resources.getString(R.string.proxy_saved), Toast.LENGTH_SHORT).show()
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
                    description = resources.getString(R.string.collapse),
                    onClick = { app.settings = false },
                )
                Spacer(Modifier.width(12.dp))
                Text(resources.getString(R.string.settings), fontSize = 28.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.6).sp, color = vc.textPrimary)
            }

            SettingsHeading(resources.getString(R.string.account))
            SettingsCard {
                val p = Vinyl.profile
                val profileLink = if (p != null && p.userId.isNotBlank()) {
                    Modifier.clickable { app.open(Page.User(p.userId)) }
                } else Modifier
                Row(Modifier.fillMaxWidth().then(profileLink).padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
                    if (p != null) {
                        Avatar(p, 52.dp)
                        Column(Modifier.weight(1f).padding(start = 14.dp, end = 8.dp)) {
                            Text(p.name, fontSize = 17.sp, fontWeight = FontWeight.SemiBold, color = vc.textPrimary, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                            Text(p.userId, fontSize = 13.sp, color = vc.textSecondary, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                        }
                        CapsuleActionButton(
                            label = resources.getString(R.string.sign_out),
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
                        Text(resources.getString(R.string.signed_out), fontSize = 15.sp, color = vc.textPrimary, modifier = Modifier.weight(1f).padding(end = 8.dp))
                        CapsuleActionButton(
                            label = resources.getString(R.string.sign_in),
                            icon = null,
                            container = vc.accent,
                            content = vc.onAccent,
                            onClick = { app.signingIn = true },
                            modifier = Modifier.height(38.dp),
                        )
                    }
                }
            }

            SettingsHeading(resources.getString(R.string.language))
            SettingsCard {
                var expanded by remember { mutableStateOf(false) }
                val labels = listOf(resources.getString(R.string.system_language)) + resources.getStringArray(R.array.languages)
                val selected = Settings.languages.indexOf(Settings.language) + 1
                Box {
                    Text(
                        labels[selected],
                        Modifier.fillMaxWidth().clickable { expanded = true }.padding(16.dp),
                        fontSize = 16.sp, color = vc.accent,
                    )
                    DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
                        labels.forEachIndexed { index, label ->
                            DropdownMenuItem(
                                text = { Text(label) },
                                trailingIcon = { if (selected == index) Icon(Icons.Rounded.Check, null) },
                                onClick = {
                                    expanded = false
                                    Settings.chooseLanguage(context, Settings.languages.getOrNull(index - 1).orEmpty())
                                },
                            )
                        }
                    }
                }
            }

            SettingsHeading(resources.getString(R.string.appearance))
            SettingsCard {
                Column(Modifier.fillMaxWidth().padding(16.dp)) {
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                        Text(resources.getString(R.string.accent), fontSize = 16.sp, fontWeight = FontWeight.Medium, color = vc.textPrimary)
                        Text(resources.getString(ThemePrefs.accent.label), fontSize = 14.sp, fontWeight = FontWeight.Medium, color = vc.accent)
                    }
                    Spacer(Modifier.height(12.dp))
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        AccentOption.entries.forEach { opt ->
                            val selected = ThemePrefs.accent == opt
                            val swatch = if (vc.dark) opt.dark else opt.light
                            Column(
                                horizontalAlignment = Alignment.CenterHorizontally,
                                modifier = Modifier
                                    .clickable { ThemePrefs.chooseAccent(opt) }
                                    .semantics { contentDescription = resources.getString(R.string.accent_name, resources.getString(opt.label)) },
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
                                    resources.getString(opt.label),
                                    fontSize = 11.sp,
                                    color = if (selected) vc.textPrimary else vc.textSecondary,
                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                )
                            }
                        }
                    }
                    Spacer(Modifier.height(10.dp))
                    Text(resources.getString(R.string.theme_hint), fontSize = 12.sp, color = vc.textSecondary)
                }
            }

            SettingsHeading(resources.getString(R.string.playback))
            SettingsCard {
                Column(Modifier.fillMaxWidth()) {
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f).padding(end = 10.dp)) {
                            Text(resources.getString(R.string.high_quality), fontSize = 16.sp, fontWeight = FontWeight.Medium, color = vc.textPrimary)
                            Text(resources.getString(R.string.quality_hint), fontSize = 12.sp, color = vc.textSecondary)
                        }
                        Switch(
                            modifier = Modifier.semantics { contentDescription = resources.getString(R.string.high_quality) },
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
                        Text(resources.getString(R.string.cache_limit), fontSize = 16.sp, fontWeight = FontWeight.Medium, color = vc.textPrimary, modifier = Modifier.padding(horizontal = 16.dp))
                        Text(
                            resources.getString(R.string.cache_hint),
                            fontSize = 12.sp,
                            color = vc.textSecondary,
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 2.dp),
                        )
                        FlowRow(
                            modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 10.dp),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            cacheSizes.forEach { mb ->
                                val selected = Settings.cacheMb == mb
                                Box(
                                    Modifier
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(if (selected) vc.accent else vc.surface)
                                        .clickable { Settings.chooseCacheMb(mb) }
                                        .padding(horizontal = 14.dp, vertical = 8.dp),
                                ) {
                                    Text(
                                        when (mb) {
                                            0 -> resources.getString(R.string.cache_off)
                                            512 -> resources.getString(R.string.cache_mb, mb)
                                            else -> resources.getString(R.string.cache_gb, mb / 1024)
                                        },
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

            if (Vinyl.profile != null) {
                SettingsHeading(resources.getString(R.string.listening))
                SettingsCard { ClearListeningRow() }
            }

            SettingsHeading(resources.getString(R.string.network))
            SettingsCard {
                Column(Modifier.fillMaxWidth().padding(16.dp)) {
                    Row(
                        Modifier.fillMaxWidth().toggleable(Settings.cdnDirect, role = Role.Switch, onValueChange = Settings::chooseCDNDirect),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(resources.getString(R.string.bypass_proxy), Modifier.weight(1f).padding(end = 10.dp), fontSize = 16.sp, color = vc.textPrimary)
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
                        label = { Text(resources.getString(R.string.proxy)) },
                        placeholder = { Text(resources.getString(R.string.proxy_placeholder)) },
                        supportingText = { Text(proxyError ?: resources.getString(R.string.proxy_hint)) },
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
                            label = resources.getString(R.string.save_proxy),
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

            AboutSettings()
            Spacer(Modifier.height(36.dp))
        }
    }
    }
}

@Composable
internal fun AboutSettings() {
    val context = LocalContext.current
    val vc = LocalVinylColors.current
    SettingsHeading(resources.getString(R.string.about))
    SettingsCard {
        Column {
            val version = remember { context.packageManager.getPackageInfo(context.packageName, 0).versionName }
            Row(
                Modifier.fillMaxWidth().padding(16.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(resources.getString(R.string.android_app), Modifier.weight(1f), fontSize = 15.sp, color = vc.textPrimary)
                Text("v$version", fontSize = 14.sp, color = vc.textSecondary)
            }
            Updates.Rows()
            ExportLogRow()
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
