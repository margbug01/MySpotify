package dev.margbug.vinyl

import android.content.Context
import android.database.ContentObserver
import android.media.AudioManager
import android.media.AudioManager.STREAM_MUSIC
import android.os.Build
import android.os.Handler
import android.os.UserManager
import dev.margbug.vinyl.mobile.Mobile
import kotlin.math.roundToInt

// The application owns this observer for as long as Go can receive volume commands.
internal object ConnectVolume {
    private lateinit var audio: AudioManager
    private var steps = 0
    private var last = -1

    fun start(context: Context, main: Handler) {
        audio = context.getSystemService(AudioManager::class.java)
        val users = context.getSystemService(UserManager::class.java)
        if (!audio.isVolumeFixed && !users.hasUserRestriction(UserManager.DISALLOW_ADJUST_VOLUME)) {
            steps = audio.getStreamMaxVolume(STREAM_MUSIC)
        }
        val tablet = context.resources.configuration.smallestScreenWidthDp >= 600
        Mobile.configureConnect("MySpotify · ${Build.MODEL}", tablet, steps.toLong())
        if (steps == 0) return
        context.contentResolver.registerContentObserver(
            android.provider.Settings.System.CONTENT_URI, true, object : ContentObserver(main) {
                override fun onChange(selfChange: Boolean) = report()
            },
        )
        report()
    }

    fun set(fraction: Double) {
        if (steps == 0 || !fraction.isFinite()) return
        try {
            audio.setStreamVolume(STREAM_MUSIC, (fraction.coerceIn(0.0, 1.0) * steps).roundToInt(), 0)
        } catch (_: SecurityException) {
            steps = 0
            Mobile.disableDeviceVolume()
            return
        }
        last = -1
        report()
    }

    fun report() {
        if (steps == 0) return
        val actual = audio.getStreamVolume(STREAM_MUSIC)
        if (actual == last) return
        last = actual
        Mobile.deviceVolume(actual.toDouble() / steps)
    }
}
