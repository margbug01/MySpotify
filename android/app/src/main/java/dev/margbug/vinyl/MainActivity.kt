package dev.margbug.vinyl

import android.Manifest
import android.content.Intent
import android.widget.Toast
import androidx.compose.runtime.snapshotFlow
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import dev.margbug.vinyl.mobile.Mobile
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.unit.LayoutDirection

open class MainActivity : ComponentActivity() {
    protected val state = AppState()
    private val askNotifications = registerForActivityResult(ActivityResultContracts.RequestPermission()) {}

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge(
            SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT),
            SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT),
        )
        state.nowPlaying = savedInstanceState?.getBoolean("nowPlaying") == true && Vinyl.playback.track != null
        ThemePrefs.init(this)
        Vinyl.start(this)
        if (savedInstanceState == null) openWidget(intent)
        Updates.start(applicationContext)
        if (savedInstanceState == null) openLink(intent)
        setContent {
            val playing = Vinyl.playback.playing && !Vinyl.playback.remote
            LaunchedEffect(playing, appVisible) {
                if (playing && appVisible && Build.VERSION.SDK_INT >= 33 &&
                    checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED &&
                    !getPreferences(MODE_PRIVATE).getBoolean("askedNotifications", false)
                ) {
                    getPreferences(MODE_PRIVATE).edit().putBoolean("askedNotifications", true).apply()
                    askNotifications.launch(Manifest.permission.POST_NOTIFICATIONS)
                }
            }
            val systemDark = isSystemInDarkTheme()
            val screen = LocalConfiguration.current
            val configuration = remember(screen, Settings.locale) {
                Configuration(screen).apply { setLocale(Settings.locale) }
            }
            CompositionLocalProvider(
                LocalConfiguration provides configuration,
                LocalResources provides Settings.resources,
                LocalLayoutDirection provides LayoutDirection.Ltr,
            ) {
                VinylTheme(dark = systemDark) {
                    Updates.Installer()
                    App(
                        state,
                        onSystemBarLightIcons = { forceDarkBars ->
                            val style = if (forceDarkBars || systemDark) {
                                SystemBarStyle.dark(Color.TRANSPARENT)
                            } else {
                                SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
                            }
                            enableEdgeToEdge(style, style)
                        },
                    )
                }
            }
        }
    }

    private fun openWidget(intent: android.content.Intent) {
        if (intent.action == PlayerWidget.OPEN) state.openWidgetPlayer(this)
    }

    override fun onSaveInstanceState(outState: Bundle) {
        outState.putBoolean("nowPlaying", state.nowPlaying)
        super.onSaveInstanceState(outState)
    }

    private var opening: Job? = null

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        openWidget(intent)
        openLink(intent)
    }

    private fun openLink(intent: Intent) {
        val text = intent.sharedText() ?: return
        opening?.cancel()
        opening = lifecycleScope.launch {
            val page = try {
                resolvePage(text)
            } catch (e: Exception) {
                Toast.makeText(this@MainActivity, e.userMessage(), Toast.LENGTH_SHORT).show()
                return@launch
            }
            if (page == null) {
                if (intent.action == Intent.ACTION_VIEW) return@launch
                Toast.makeText(this@MainActivity, Settings.resources.getString(R.string.invalid_spotify_link), Toast.LENGTH_SHORT).show()
                return@launch
            }
            snapshotFlow { Vinyl.restoring }.first { !it }
            state.addTo = null
            state.edit = null
            state.devicesOpen = false
            state.signingIn = false
            state.open(page)
        }
    }

    override fun onResume() {
        super.onResume()
        appVisible = true
        Mobile.setVideoBackground(false)
        if ((Vinyl.page.isNotEmpty() || Vinyl.videoUrl.isNotEmpty()) && !Vinyl.playback.remote) Vinyl.startLocalService()
        Mobile.wakeConnect()
        ConnectVolume.report()
        Vinyl.languageChanged()
    }

    override fun onStop() {
        if (!isChangingConfigurations) Mobile.setVideoBackground(true)
        Vinyl.runAction { io { Mobile.flushListening() } }
        Mobile.saveSession()
        super.onStop()
    }

    override fun onPause() {
        appVisible = false
        super.onPause()
    }
}
