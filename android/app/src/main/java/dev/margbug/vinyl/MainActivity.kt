package dev.margbug.vinyl

import android.Manifest
import android.content.pm.PackageManager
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
import androidx.compose.runtime.LaunchedEffect

class MainActivity : ComponentActivity() {
    private val askNotifications = registerForActivityResult(ActivityResultContracts.RequestPermission()) {}

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge(
            SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT),
            SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT),
        )
        ThemePrefs.init(this)
        Vinyl.start(this)
        setContent {
            val playing = Vinyl.playback.playing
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
            VinylTheme(dark = systemDark) {
                App(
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

    override fun onResume() {
        super.onResume()
        appVisible = true
    }

    override fun onStop() {
        Mobile.saveSession()
        super.onStop()
    }

    override fun onPause() {
        appVisible = false
        super.onPause()
    }
}
