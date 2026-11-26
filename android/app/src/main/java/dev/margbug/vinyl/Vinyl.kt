package dev.margbug.vinyl

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.ProxyInfo
import android.util.Log
import android.os.Handler
import android.os.Looper
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import dev.margbug.vinyl.mobile.Host
import dev.margbug.vinyl.mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject

data class Track(
    val id: String,
    val name: String,
    val artists: String,
    val cover: String,
    val durationMs: Long,
    val unplayable: Boolean,
)

data class Playback(
    val track: Track? = null,
    val playing: Boolean = false,
    val loading: Boolean = false,
    val positionMs: Long = 0,
    val durationMs: Long = 0,
    val error: String = "",
)

data class Profile(val name: String, val avatar: String)

// Results are the tracks a search found, with the JSON they came as, which
// Play takes back as it is.
class Results(val json: String, val tracks: List<Track>)

fun parseTrack(o: JSONObject): Track {
    val artists = o.optJSONArray("artists") ?: JSONArray()
    return Track(
        id = o.optString("id"),
        name = o.optString("name"),
        artists = (0 until artists.length()).joinToString(", ") { artists.getJSONObject(it).optString("name") },
        cover = o.optJSONObject("album")?.optString("picUrl").orEmpty(),
        durationMs = o.optLong("duration"),
        unplayable = o.optBoolean("unplayable"),
    )
}

fun parseResults(json: String): Results {
    val a = JSONArray(json)
    return Results(json, (0 until a.length()).map { parseTrack(a.getJSONObject(it)) })
}

fun parsePlayback(json: String): Playback {
    val o = JSONObject(json)
    return Playback(
        track = o.optJSONObject("track")?.let(::parseTrack),
        playing = o.optBoolean("playing"),
        loading = o.optBoolean("loading"),
        positionMs = o.optLong("positionMs"),
        durationMs = o.optLong("durationMs"),
        error = o.optString("error"),
    )
}

fun parseProfile(json: String): Profile? {
    if (json.isEmpty()) return null
    val o = JSONObject(json)
    return Profile(o.optString("nickname").ifEmpty { o.optString("userId") }, o.optString("avatarUrl"))
}

// Vinyl is the app's one Go side, for as long as the process lives: the
// state the views show, and the address of the page that plays, which the
// activity's hidden web view loads.
object Vinyl : Host {
    private val main = Handler(Looper.getMainLooper())
    private var started = false

    var playback by mutableStateOf(Playback())
        private set
    var page by mutableStateOf("")
        private set

    fun start(context: Context) {
        if (started) return
        started = true
        Mobile.start(context.applicationContext.filesDir.path, this)
        // Spotify's requests go through the proxy the network has, as the
        // web views' do, and follow it as it changes.
        val cm = context.getSystemService(ConnectivityManager::class.java)
        useProxy(cm.defaultProxy)
        cm.registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
            // The network's own proxy may be none where the system has a
            // global one: defaultProxy is the one that holds for the app.
            override fun onLinkPropertiesChanged(network: Network, lp: LinkProperties) = useProxy(cm.defaultProxy)
        })
    }

    private fun useProxy(p: ProxyInfo?) {
        val proxy = if (p == null || p.host.isNullOrEmpty() || p.port <= 0) "" else "${p.host}:${p.port}"
        try {
            Mobile.setProxy(proxy)
        } catch (e: Exception) {
            Log.w("Vinyl", "proxy $proxy: ${e.message}")
        }
    }

    // Called by Go on its goroutines: the views read it on the main thread.
    override fun loadPage(url: String) {
        main.post { page = url }
    }

    override fun changed(state: String) {
        val p = parsePlayback(state)
        main.post { playback = p }
    }

    // refresh reads where playback is, which moves on without Changed.
    fun refresh() {
        val p = parsePlayback(Mobile.state())
        main.post { playback = p }
    }
}
