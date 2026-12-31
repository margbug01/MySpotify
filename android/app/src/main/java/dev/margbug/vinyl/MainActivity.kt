package dev.margbug.vinyl

import android.Manifest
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
        ThemePrefs.init(this)
        Vinyl.start(this)
        Updates.start(applicationContext)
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

    override fun onResume() {
        super.onResume()
        if (Vinyl.page.isNotEmpty() && !Vinyl.playback.remote) Vinyl.startLocalService()
        Mobile.wakeConnect()
        ConnectVolume.report()
        Vinyl.languageChanged()
        appVisible = true
    }

    override fun onStop() {
        Vinyl.runAction { io { Mobile.flushListening() } }
        Mobile.saveSession()
        super.onStop()
    }

    override fun onPause() {
        appVisible = false
        super.onPause()
    }
}
