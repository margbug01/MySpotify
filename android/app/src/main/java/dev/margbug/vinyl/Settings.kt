package dev.margbug.vinyl

import android.app.LocaleManager
import android.content.Context
import android.content.SharedPreferences
import android.content.res.Configuration
import android.content.res.Resources
import android.os.Build
import android.os.LocaleList
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.edit
import dev.margbug.vinyl.mobile.Mobile
import java.util.Locale

// Choose one language even when Android would fall through to a second system language.
internal fun languageTag(locale: Locale): String = when (locale.language) {
    "en", "es", "it", "ja" -> locale.language
    "zh" -> if (locale.script == "Hant" ||
        (locale.script.isEmpty() && locale.country in setOf("TW", "HK", "MO"))
    ) "zh-Hant" else "zh-Hans"
    else -> "zh-Hans"
}

// Settings are what the listener chose, kept between runs; setting one
// tells Go at once.
object Settings {
    private lateinit var prefs: SharedPreferences

    val languages = listOf("zh-Hans", "zh-Hant", "en", "es", "it", "ja")
    var language by mutableStateOf("")
        private set
    var locale by mutableStateOf(Locale.ROOT)
        private set
    private var localized by mutableStateOf<Context?>(null)
    val resources: Resources get() = checkNotNull(localized).resources

    fun readLanguage(app: Context): Boolean {
        val system = if (Build.VERSION.SDK_INT >= 33) {
            val manager = app.getSystemService(LocaleManager::class.java)
            val selected = manager.applicationLocales
            language = if (selected.isEmpty) "" else languageTag(selected[0])
            manager.systemLocales[0]
        } else {
            language = prefs.getString("language", "").orEmpty()
            Resources.getSystem().configuration.locales[0]
        }
        val tag = language.ifEmpty { languageTag(system) }
        val next = Locale.forLanguageTag(tag)
        if (locale == next) return false
        localized = app.createConfigurationContext(Configuration().apply { setLocale(next) })
        locale = next
        Mobile.setLanguage(tag)
        return true
    }

    fun chooseLanguage(context: Context, tag: String) {
        if (Build.VERSION.SDK_INT >= 33) {
            context.getSystemService(LocaleManager::class.java).applicationLocales = LocaleList.forLanguageTags(tag)
        } else {
            prefs.edit { putString("language", tag) }
        }
        // Following the system can leave the effective locale unchanged.
        Vinyl.languageChanged()
    }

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
