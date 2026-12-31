package dev.margbug.vinyl

import android.annotation.SuppressLint
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ContextWrapper
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.media.AudioManager
import android.net.Uri
import android.net.wifi.WifiManager
import android.os.Looper
import android.os.PowerManager
import android.util.Log
import android.view.ViewGroup
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.PlaybackParameters
import androidx.media3.common.Player
import androidx.media3.common.SimpleBasePlayer
import androidx.media3.common.util.UnstableApi
import androidx.media3.session.DefaultMediaNotificationProvider
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSessionService
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import dev.margbug.vinyl.mobile.Mobile

// Media3 creates the channel on first playback. Keep its ID and the listener's settings.
@OptIn(UnstableApi::class)
internal fun updatePlaybackChannel(context: Context) {
    val manager = context.getSystemService(NotificationManager::class.java)
    val channel = manager.getNotificationChannel(DefaultMediaNotificationProvider.DEFAULT_CHANNEL_ID) ?: return
    channel.name = Settings.resources.getString(R.string.playback)
    manager.createNotificationChannel(channel)
}

// PlaybackService keeps the page that plays (player.html, in a web view of
// its own) while the app is out of sight or the screen is off, and shows the
// system what plays: the notification, the lock screen, headphones' keys.
class PlaybackService : MediaSessionService() {
    private lateinit var player: GoPlayer
    private lateinit var session: MediaSession
    private var web: WebView? = null
    private lateinit var wake: PowerManager.WakeLock
    private lateinit var wifi: WifiManager.WifiLock
    private var playing = false
    private var noisyOn = false
    private var stopWatchingCalls: (() -> Unit)? = null

    private val listener = { followPlayback() }

    @OptIn(UnstableApi::class)
    override fun onCreate() {
        super.onCreate()
        Vinyl.start(this)
        val localized = object : ContextWrapper(this) {
            override fun getResources() = Settings.resources
        }
        setMediaNotificationProvider(
            DefaultMediaNotificationProvider.Builder(localized).setChannelName(R.string.playback).build(),
        )
        wake = getSystemService(PowerManager::class.java)
            .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "MySpotify:playback")
            .apply { setReferenceCounted(false) }
        @Suppress("DEPRECATION")
        wifi = getSystemService(WifiManager::class.java)
            .createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "MySpotify:playback")
            .apply { setReferenceCounted(false) }

        player = GoPlayer(Looper.getMainLooper())
        session = MediaSession.Builder(this, player)
            .setSessionActivity(
                PendingIntent.getActivity(
                    this, 0, Intent(this, MainActivity::class.java),
                    PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
                ),
            )
            .build()
        // Started by the app rather than by a controller: the session is the
        // service's from the first, for its notification.
        addSession(session)
        Vinyl.onChange(listener)
        Vinyl.onPage(::loadPage)
    }

    override fun onGetSession(info: MediaSession.ControllerInfo) = session

    override fun onTaskRemoved(rootIntent: Intent?) {
        // Swiped away paused, nothing is left to keep; playing, it goes on.
        Mobile.saveSession()
        if (Vinyl.playback.remote || !Vinyl.playback.playing) stopSelf()
    }

    override fun onDestroy() {
        Mobile.saveSession()
        Vinyl.onPage(null)
        Vinyl.offChange(listener)
        Mobile.release()
        stopHolding()
        session.release()
        player.release()
        web?.destroy()
        web = null
        super.onDestroy()
    }

    // loadPage has the web view load the page Go serves, or leave it.
    @SuppressLint("SetJavaScriptEnabled")
    private fun loadPage(url: String) {
        if (url.isEmpty()) {
            val had = web ?: return
            had.destroy()
            web = null
            // Go let go of its page (signed out, or paused a long while):
            // nothing plays, nor will without the app, and the service ends.
            // Before any page, as it starts, it waits for one.
            if (Vinyl.playback.remote || !Vinyl.playback.playing) stopSelf()
            return
        }
        val view = web ?: WebView(this).also { web = it }.apply {
            layoutParams = ViewGroup.LayoutParams(1, 1)
            settings.javaScriptEnabled = true
            settings.mediaPlaybackRequiresUserGesture = false
            // Out of sight the page's process would be frozen, and the song
            // with it: it stays as important as the service.
            setRendererPriorityPolicy(WebView.RENDERER_PRIORITY_IMPORTANT, false)
            webChromeClient = object : WebChromeClient() {
                // Widevine asks for protected media, which the page needs.
                override fun onPermissionRequest(request: PermissionRequest) = request.grant(request.resources)
            }
            webViewClient = object : WebViewClient() {
                override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                    // The page is gone, and what played with it: Go lets go
                    // of it, and the next play loads one anew.
                    Log.w("Vinyl", "the page's process ended (crashed ${detail.didCrash()})")
                    if (web === view) web = null
                    view.destroy()
                    Mobile.release()
                    return true
                }
            }
        }
        if (view.url != url) view.loadUrl(url)
    }

    // followPlayback shows the system what plays, and holds what playing
    // needs while it does: the CPU and Wi-Fi awake, headphones pulled out
    // heard. The sound itself the web view asks the system for as the page
    // plays, and gives up, pausing, for a call or another app: the page tells
    // Go, as of any pause it did not ask for. A request of the app's own
    // would only take the sound from the web view, which pauses then.
    private fun followPlayback() {
        player.update()
        val now = Vinyl.playback.playing && !Vinyl.playback.remote
        if (now == playing) return
        playing = now
        if (now) {
            wake.acquire(4 * 60 * 60 * 1000L)
            wifi.acquire()
            if (!noisyOn) {
                registerReceiver(noisy, IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY))
                noisyOn = true
                if (android.os.Build.VERSION.SDK_INT >= 31) {
                    val audio = getSystemService(AudioManager::class.java)
                    val calls = AudioManager.OnModeChangedListener { mode ->
                        if (mode == AudioManager.MODE_IN_CALL || mode == AudioManager.MODE_IN_COMMUNICATION ||
                            mode == AudioManager.MODE_RINGTONE) Mobile.pauseLocal()
                    }
                    audio.addOnModeChangedListener(mainExecutor, calls)
                    stopWatchingCalls = { audio.removeOnModeChangedListener(calls) }
                }
            }
        } else {
            stopHolding()
        }
    }

    private fun stopHolding() {
        if (wake.isHeld) wake.release()
        if (wifi.isHeld) wifi.release()
        if (noisyOn) {
            stopWatchingCalls?.invoke()
            stopWatchingCalls = null
            unregisterReceiver(noisy)
            noisyOn = false
        }
    }

    // Headphones pulled out: it pauses, rather than playing out loud.
    private val noisy = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            if (intent.action == AudioManager.ACTION_AUDIO_BECOMING_NOISY) Mobile.pauseLocal()
        }
    }
}

// GoPlayer is Go's player as media3 sees it: the queue in the order it
// plays, the one playing, and where it is. What the system asks of it, Go
// does.
@OptIn(UnstableApi::class)
class GoPlayer(looper: Looper) : SimpleBasePlayer(looper) {
    fun update() = invalidateState()

    override fun getState(): State {
        val p = Vinyl.playback
        val commands = Player.Commands.Builder().addAll(
            COMMAND_PLAY_PAUSE, COMMAND_STOP, COMMAND_PREPARE,
            COMMAND_SEEK_IN_CURRENT_MEDIA_ITEM, COMMAND_SEEK_TO_MEDIA_ITEM,
            COMMAND_SEEK_TO_NEXT, COMMAND_SEEK_TO_NEXT_MEDIA_ITEM,
            COMMAND_SEEK_TO_PREVIOUS, COMMAND_SEEK_TO_PREVIOUS_MEDIA_ITEM,
            COMMAND_SET_REPEAT_MODE, COMMAND_GET_CURRENT_MEDIA_ITEM, COMMAND_GET_TIMELINE,
            COMMAND_GET_METADATA, COMMAND_RELEASE,
        ).build()
        // A remote song must not keep a local foreground media service alive.
        val track = p.track?.takeUnless { p.remote } ?: return State.Builder()
            .setAvailableCommands(commands)
            .setPlaybackState(STATE_IDLE)
            .build()
        // The queue comes after the state that changed it: until it has, the
        // track playing is all there is.
        val q = Vinyl.queue
        val list = if (p.at in q.tracks.indices && q.tracks[p.at].id == track.id) q.tracks else listOf(track)
        val at = if (list.size == 1) 0 else p.at
        val items = list.mapIndexed { i, t ->
            val ms = if (i == at && p.durationMs > 0) p.durationMs else t.duration
            MediaItemData.Builder("$i:${t.id}")
                .setMediaItem(MediaItem.Builder().setMediaId(t.uri).setMediaMetadata(metadata(t)).build())
                .setDurationUs(if (ms > 0) ms * 1000 else C.TIME_UNSET)
                .build()
        }
        val moving = p.playing && !p.loading
        return State.Builder()
            .setAvailableCommands(commands)
            .setPlaylist(items)
            .setCurrentMediaItemIndex(at)
            .setPlayWhenReady(p.playing, PLAY_WHEN_READY_CHANGE_REASON_USER_REQUEST)
            .setPlaybackState(if (p.loading) STATE_BUFFERING else STATE_READY)
            .setRepeatMode(
                when (p.repeat) {
                    1 -> REPEAT_MODE_ALL
                    2 -> REPEAT_MODE_ONE
                    else -> REPEAT_MODE_OFF
                },
            )
            .setPlaybackParameters(PlaybackParameters(p.rate.toFloat()))
            .setContentPositionMs(
                if (moving) PositionSupplier.getExtrapolating(p.positionMs, p.rate.toFloat())
                else PositionSupplier.getConstant(p.positionMs),
            )
            .build()
    }

    private fun metadata(t: Track) = MediaMetadata.Builder()
        .setTitle(t.name)
        .setArtist(t.artistNames)
        .setAlbumTitle(t.album.name)
        .setArtworkUri(t.album.picUrl.takeIf { it.isNotEmpty() }?.let(Uri::parse))
        .build()

    // done reads where Go is now, the request carried out.
    private fun done(): ListenableFuture<*> {
        Vinyl.reread()
        return Futures.immediateVoidFuture()
    }

    override fun handleSetPlayWhenReady(playWhenReady: Boolean): ListenableFuture<*> {
        Mobile.setPlaying(playWhenReady)
        return done()
    }

    override fun handlePrepare(): ListenableFuture<*> = Futures.immediateVoidFuture()

    override fun handleStop(): ListenableFuture<*> {
        Mobile.pauseLocal()
        return done()
    }

    override fun handleRelease(): ListenableFuture<*> = Futures.immediateVoidFuture()

    override fun handleSeek(mediaItemIndex: Int, positionMs: Long, seekCommand: Int): ListenableFuture<*> {
        when (seekCommand) {
            COMMAND_SEEK_TO_NEXT, COMMAND_SEEK_TO_NEXT_MEDIA_ITEM -> Mobile.next()
            // Go's own: past the first seconds, back to the start.
            COMMAND_SEEK_TO_PREVIOUS, COMMAND_SEEK_TO_PREVIOUS_MEDIA_ITEM -> Mobile.prev()
            else -> if (mediaItemIndex == currentMediaItemIndex) {
                Mobile.seek(if (positionMs == C.TIME_UNSET) 0 else positionMs)
            } else {
                Mobile.jumpTo(mediaItemIndex.toLong())
            }
        }
        return done()
    }

    override fun handleSetRepeatMode(repeatMode: Int): ListenableFuture<*> {
        val want = when (repeatMode) {
            REPEAT_MODE_ALL -> 1
            REPEAT_MODE_ONE -> 2
            else -> 0
        }
        // Go cycles off, the queue, the track.
        repeat(3) {
            if (Vinyl.playback.repeat != want) {
                Mobile.cycleRepeat()
                Vinyl.reread()
            }
        }
        return Futures.immediateVoidFuture()
    }
}
