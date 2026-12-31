package dev.margbug.vinyl

import android.content.Context
import android.content.SharedPreferences
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.edit
import dev.margbug.vinyl.mobile.Mobile

// Settings are what the listener chose, kept between runs; setting one
// tells Go at once.
object Settings {
    private lateinit var prefs: SharedPreferences

    var highQuality by mutableStateOf(false)
        private set
    var cdnDirect by mutableStateOf(false)
        private set
    var cacheMb by mutableStateOf(1024)
        private set
    // The listener's own proxy, host:port or a URL; "" goes by the network's.
    var proxy by mutableStateOf("")
        private set

    fun init(context: Context) {
        prefs = context.getSharedPreferences("settings", Context.MODE_PRIVATE)
        highQuality = prefs.getBoolean("highQuality", false)
        cdnDirect = prefs.getBoolean("cdnDirect", false)
        cacheMb = prefs.getInt("cacheMb", 1024)
        proxy = prefs.getString("proxy", "").orEmpty()
    }

    fun chooseHighQuality(on: Boolean) {
        highQuality = on
        prefs.edit { putBoolean("highQuality", on) }
        Mobile.setHighQuality(on)
    }

    fun chooseCDNDirect(on: Boolean) {
        cdnDirect = on
        prefs.edit { putBoolean("cdnDirect", on) }
        Mobile.setCDNDirect(on)
        Pages.networkChanged()
    }

    fun chooseCacheMb(mb: Int) {
        cacheMb = mb
        prefs.edit { putInt("cacheMb", mb) }
        Mobile.setCache(mb.toLong())
    }

    // setProxy keeps p if Go can read it, and returns why not otherwise.
    fun chooseProxy(p: String): String? {
        val before = proxy
        proxy = p.trim()
        val err = Vinyl.applyProxy()
        if (err != null) {
            proxy = before
            Vinyl.applyProxy()
            return err
        }
        prefs.edit { putString("proxy", proxy) }
        return null
    }
}
