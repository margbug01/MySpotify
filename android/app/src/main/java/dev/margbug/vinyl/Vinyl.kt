package dev.margbug.vinyl

import android.content.BroadcastReceiver
import android.content.ComponentCallbacks
import android.content.res.Configuration
import android.content.Context
import android.content.IntentFilter
import android.content.Intent
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.os.Handler
import android.os.Looper
import android.widget.Toast
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import dev.margbug.vinyl.mobile.Host
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.serializer

// Vinyl is the app's one Go side, for as long as the process lives: what
// the views and the playback service show, read on the main thread.
object Vinyl : Host {
    private val main = Handler(Looper.getMainLooper())
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private lateinit var app: Context
    private var started = false
    private var network: Network? = null
    private var appliedProxy: String? = null
    val connected get() = network != null
    private var lastError = ""

    var playback by mutableStateOf(Playback())
        private set
    var queue by mutableStateOf(Queue())
        private set
    var lyrics by mutableStateOf(Lyrics())
        private set
    var profile by mutableStateOf<Profile?>(null)
        private set
    var restoring by mutableStateOf(true)
        private set
    var liked by mutableStateOf<Set<String>>(emptySet())
        private set
    // The address of the page that plays, "" for none: the playback service
    // keeps it in its web view.
    var page = ""
        private set

    private val listeners = mutableListOf<() -> Unit>()
    private var pageListener: ((String) -> Unit)? = null
    private var lyricsOf = ""
    internal var videoUrl = ""
        private set
    internal var videoPage by mutableStateOf<VideoPage?>(null)
        private set

    internal fun onVideo(page: VideoPage?) {
        videoPage = page
        page?.load(videoUrl)
    }

    override fun loadVideo(url: String) {
        main.post {
            videoUrl = url
            if (url.isNotEmpty() && videoPage == null && appVisible) startLocalService()
            videoPage?.load(url)
        }
    }

    fun start(context: Context) {
        if (started) return
        started = true
        app = context.applicationContext
        Settings.init(app)
        Settings.readLanguage(app)
        updatePlaybackChannel(app)
        app.registerComponentCallbacks(object : ComponentCallbacks {
            override fun onConfigurationChanged(newConfig: Configuration) = languageChanged()
            override fun onLowMemory() {}
        })
        startLog(app)
        Mobile.start(app.filesDir.path, app.cacheDir.path, this)
        ConnectVolume.start(app, main)
        installArtwork(app)
        PlayerWidget.observe(app)
        Mobile.setCDNDirect(Settings.cdnDirect)
        Mobile.setHighQuality(Settings.highQuality)
        Mobile.setCache(Settings.cacheMb.toLong())
        // Spotify's requests go through the listener's proxy, else the one
        // the network has, as the web views' do, and follow it as it changes.
        val cm = app.getSystemService(ConnectivityManager::class.java)
        network = cm.activeNetwork
        applyProxy()
        app.registerReceiver(object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) { applyProxy() }
        }, IntentFilter(android.net.Proxy.PROXY_CHANGE_ACTION))
        cm.registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) { main.post { applyProxy() } }
            override fun onLost(network: Network) { main.post { applyProxy() } }

            // The network's own proxy may be none where the system has a
            // global one: defaultProxy is the one that holds for the app.
            override fun onLinkPropertiesChanged(network: Network, lp: LinkProperties) {
                main.post { applyProxy() }
            }
        })
        scope.launch {
            // The network failing on the first start, with nobody kept from
            // before, is tried again a while before it counts as signed out.
            for (wait in listOf(3_000L, 8_000L, 0L)) {
                try {
                    val restored = io { Mobile.restore() }
                    if (restored.isNotEmpty()) {
                        io { Mobile.restoreSession() }
                        reread()
                    }
                    signedIn(restored)
                    break
                } catch (e: Exception) {
                    e.userMessage()
                    if (failure(e.message.orEmpty()) == Failure.Limited) break
                    delay(wait)
                }
            }
            restoring = false
            changed()
        }
    }

    fun languageChanged() {
        if (!Settings.readLanguage(app)) return
        Pages.invalidate()
        if (lastError.isNotEmpty()) playback = playback.copy(error = errorText(lastError, "playback"))
        updatePlaybackChannel(app)
        changed()
    }

    // applyProxy has Go's requests take the listener's proxy, or the
    // network's. A proxy Go cannot read is said in Settings.
    fun applyProxy(): String? {
        val own = Settings.proxy
        val cm = app.getSystemService(ConnectivityManager::class.java)
        val p = cm.defaultProxy
        val proxy = own.ifEmpty { if (p == null || p.host.isNullOrEmpty() || p.port <= 0) "" else "${p.host}:${p.port}" }
        return try {
            val active = cm.activeNetwork
            if (proxy != appliedProxy || active != network) {
                Mobile.setProxy(proxy)
                if (appliedProxy != null) Pages.networkChanged()
                network = active
                appliedProxy = proxy
            }
            null
        } catch (e: Exception) {
            e.userMessage()
        }
    }

    private fun signedIn(profileJson: String) {
        profile = if (profileJson.isEmpty()) null else json.decodeFromString<Profile>(profileJson)
        val user = profile?.userId ?: return
        scope.launch { loadLiked(user) }
    }

    suspend fun signIn(cookies: String) = signedIn(readRemote { io { Mobile.signIn(cookies) } })

    fun signOut() {
        Mobile.signOut()
        playingFrom = ""
        playingTracks = emptyList()
        profile = null
        liked = emptySet()
        saved = emptySet()
        playback = Playback()
        queue = Queue()
        lyrics = Lyrics()
        changed()
    }

    private suspend fun loadLiked(user: String) {
        val ids = try {
            json.decodeFromString(ListSerializer(String.serializer()), readRemote { io { Mobile.likedIDs() } }).toSet()
        } catch (e: Exception) {
            e.userMessage()
            return
        }
        if (user == profile?.userId) {
            liked = ids
            changed()
        }
    }

    // like hearts t, or not, at once on the screen: Spotify's answer puts
    // it back if it failed.
    fun like(t: Track, on: Boolean): kotlinx.coroutines.Job {
        val id = t.likeId
        liked = if (on) liked + id else liked - id
        changed()
        return scope.launch {
            try {
                io { Mobile.like(id, on) }
                Pages.drop("tracks:spotify:collection:tracks")
            } catch (e: Exception) {
                liked = if (on) liked - id else liked + id
                changed()
                Toast.makeText(app, e.userMessage(), Toast.LENGTH_SHORT).show()
            }
        }
    }

    // The page whose songs were put on last, "" for none.
    private var playingFrom by mutableStateOf("")
    private var playingTracks by mutableStateOf<List<Track>>(emptyList())

    // isOn is whether what is on is from the page uri with those tracks. An
    // album's songs say so themselves, after the app was closed too.
    fun isOn(uri: String, tracks: List<Track>): Boolean {
        val t = playback.track ?: return false
        if (playingFrom == uri && playingTracks != tracks) return false
        val ofAlbum = playingFrom.isEmpty() && uriKind(uri) == "album" && t.album.id.substringAfterLast(':') == uri.substringAfterLast(':')
        return (playingFrom == uri || ofAlbum) && tracks.any { it.id == t.id }
    }

    fun isPlaying(uri: String, tracks: List<Track>) = playback.playing && isOn(uri, tracks)

    // play plays tracks from start, starting the playback service, which
    // keeps the page that plays while the app is out of sight; shuffled, if
    // shuffle says, from there on.
    fun play(tracks: List<Track>, start: Int, shuffle: Boolean? = null, from: String = "") {
        ensureService()
        playingFrom = from
        playingTracks = tracks
        scope.launch {
            io {
                val list = json.encodeToString(ListSerializer(Track.serializer()), tracks)
                Mobile.play(list, start.toLong())
                if (shuffle != null && json.decodeFromString<Playback>(Mobile.state()).shuffle != shuffle) Mobile.toggleShuffle()
            }
            reread()
        }
    }

    fun next() {
        ensureService()
        Mobile.next()
    }

    fun prev() {
        ensureService()
        Mobile.prev()
    }

    fun seek(ms: Long) {
        Mobile.seek(ms)
        reread()
    }

    fun jumpTo(k: Int) {
        ensureService()
        Mobile.jumpTo(k.toLong())
    }

    // The albums, playlists and podcasts the listener saved, and the artists
    // they follow, as the library last said.
    var saved by mutableStateOf<Set<String>>(emptySet())
        private set

    suspend fun library(): Library {
        val l = json.decodeFromString<Library>(io { Mobile.library() })
        saved = (l.saved.map { it.uri } + l.artists.map { it.uri }).toSet()
        return l
    }

    // save saves uri to the library, or follows an artist; or not. The
    // library page loads again, the next time it shows.
    suspend fun save(uri: String, on: Boolean) {
        io { Mobile.save(uri, on) }
        saved = if (on) saved + uri else saved - uri
        Pages.drop(libraryKey())
    }

    // A menu is dismissed as soon as the listener chooses an action. Its
    // coroutine scope would be cancelled before the answer could be shown.
    fun runAction(action: suspend () -> Unit) {
        scope.launch {
            try {
                action()
            } catch (e: Exception) {
                Toast.makeText(app, e.userMessage(), Toast.LENGTH_SHORT).show()
            }
        }
    }

    fun playlistChanged(uri: String) {
        Pages.drop("tracks:$uri")
        Pages.drop(libraryKey())
    }

    suspend fun addSong(list: Playlist, t: Track) {
        io { Mobile.addToPlaylist(list.uri, t.id) }
        playlistChanged(list.uri)
        Toast.makeText(app, Settings.resources.getString(R.string.added_playlist, list.name), Toast.LENGTH_SHORT).show()
    }

    fun libraryKey() = "library:${profile?.userId}"

    fun playNext(t: Track) {
        ensureService()
        Mobile.playNext(json.encodeToString(Track.serializer(), t))
    }

    fun addToQueue(t: Track) {
        ensureService()
        Mobile.addToQueue(json.encodeToString(Track.serializer(), t))
    }

    suspend fun startRadio(uri: String, label: String) {
        ensureService()
        io { Mobile.startRadio(uri, label) }
        playingFrom = ""
    }

    fun togglePlay() {
        ensureService()
        Mobile.togglePlay()
    }

    private fun ensureService() {
        if (!playback.remote) startLocalService()
    }

    internal fun startLocalService() {
        app.startService(Intent(app, PlaybackService::class.java))
    }

    // onChange has fn hear that playback or the queue changed.
    fun onChange(fn: () -> Unit) {
        listeners += fn
        fn()
    }

    fun offChange(fn: () -> Unit) {
        listeners -= fn
    }

    private fun changed() = listeners.toList().forEach { it() }

    // onPage has the playback service load the page Go asks for.
    fun onPage(fn: ((String) -> Unit)?) {
        pageListener = fn
        fn?.invoke(page)
    }

    // Called by Go on its goroutines.
    override fun loadPage(url: String) {
        main.post {
            if (url.isNotEmpty() && pageListener == null && appVisible) startLocalService()
            page = url
            pageListener?.invoke(url)
        }
    }

    override fun setDeviceVolume(fraction: Double) {
        main.post { ConnectVolume.set(fraction) }
    }

    var devicesChanged: (() -> Unit)? = null

    override fun changed(state: String) {
        val p = json.decodeFromString<Playback>(state)
        main.post {
            took(p)
            devicesChanged?.invoke()
        }
    }

    // refresh reads where playback is, which moves on without Changed, as
    // the lyrics coming in do.
    suspend fun refresh() {
        took(json.decodeFromString<Playback>(io { Mobile.state() }))
    }

    // reread reads where playback is now, on the main thread: Go answers at
    // once, the network aside.
    fun reread() = took(json.decodeFromString<Playback>(Mobile.state()))

    fun setSleep(minutes: Int) {
        if (!started) return
        Mobile.setSleep(minutes.toLong())
        reread()
    }

    private fun took(p: Playback) {
        if (profile == null && !restoring) return
        val before = playback
        if (p.videoFailed && !before.videoFailed) {
            Toast.makeText(app, Settings.resources.getString(R.string.video_unavailable), Toast.LENGTH_SHORT).show()
        }
        playback = when {
            p.error.isEmpty() -> p
            p.error == lastError -> p.copy(error = before.error)
            else -> p.copy(error = errorText(p.error, "playback"))
        }
        lastError = p.error
        if (p.queueKey != before.queueKey || p.at != before.at) {
            scope.launch {
                val updated = json.decodeFromString<Queue>(io { Mobile.queue() })
                if (playback.queueKey != p.queueKey || playback.at != p.at) return@launch
                queue = updated
                changed()
            }
        }
        val key = "${p.track?.id}:${p.lyrics}"
        if (key != lyricsOf) {
            lyricsOf = key
            scope.launch { lyrics = if (p.lyrics) json.decodeFromString(io { Mobile.lyrics() }) else Lyrics() }
        }
        changed()
    }
}

// io runs a call to Go that may wait on the network off the main thread.
suspend fun <T> io(block: () -> T): T = withContext(Dispatchers.IO) { block() }
