package dev.margbug.vinyl

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.BitmapShader
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Shader
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.util.TypedValue
import android.view.View
import android.widget.RemoteViews
import androidx.annotation.OptIn
import androidx.compose.ui.graphics.toArgb
import androidx.core.graphics.scale
import androidx.lifecycle.lifecycleScope
import androidx.media3.common.util.UnstableApi
import androidx.media3.session.DefaultMediaNotificationProvider
import coil3.imageLoader
import coil3.request.ImageRequest
import coil3.request.SuccessResult
import coil3.request.allowHardware
import coil3.toBitmap
import dev.margbug.vinyl.mobile.Mobile
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString

private const val FLAGS = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
private val ready = MutableStateFlow<Playback?>(null)

// Only fields visible at home. A saved song never claims the process is playing.
@Serializable
private data class Song(
    val track: Track,
    val deviceId: String,
    val device: String,
    val liked: Boolean,
    val playing: Boolean = false,
)

internal fun AppState.openWidgetPlayer(activity: MainActivity) {
    activity.lifecycleScope.launch {
        val p = withTimeoutOrNull(30_000) { ready.filterNotNull().first { it.track != null || Vinyl.profile == null } }
        if (p?.track != null) {
            settings = false
            drawer = false
            menu = null
            devicesOpen = false
            addTo = null
            nowPlaying = true
        }
    }
}

class PlayerWidget : AppWidgetProvider() {
    override fun onEnabled(context: Context) {
        Vinyl.start(context.applicationContext)
    }

    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        display(context.applicationContext, ids)
    }

    override fun onAppWidgetOptionsChanged(context: Context, manager: AppWidgetManager, id: Int, options: Bundle) {
        display(context.applicationContext, intArrayOf(id))
    }

    override fun onDeleted(context: Context, removed: IntArray) {
        ids = ids.filterNot { it in removed }.toIntArray()
    }

    override fun onDisabled(context: Context) {
        loading?.cancel()
        cover = null
        ids = intArrayOf()
        prefs(context).edit().clear().apply()
        last?.let { artworkFile(context, it.track.album.picUrl).delete() }
    }

    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return
        if (action !in listOf("toggle", "skip_next", "skip_prev", "like")) {
            super.onReceive(context, intent)
            return
        }
        val app = context.applicationContext
        val song = current(app) ?: return
        if (song.deviceId != intent.getStringExtra("device")) return
        if (action != "like" && song.deviceId.isEmpty()) {
            // Start during the widget tap's background-start exemption, before restore or any IO.
            val request = Intent(app, PlaybackService::class.java).setAction(START)
            val id = ++sequence
            commands[id] = action
            try {
                app.startForegroundService(request.putExtra("request", id))
            } catch (e: IllegalStateException) {
                commands.remove(id)
                android.util.Log.w("Vinyl", "Widget playback start denied", e)
            }
            return
        }
        val pending = goAsync()
        scope.launch {
            try {
                Vinyl.start(app)
                Mobile.wakeConnect()
                withTimeoutOrNull(8_000) {
                    val p = ready.filterNotNull().first {
                        song.deviceId.isEmpty() || (it.clusterKnown && !it.connecting)
                    }
                    if (Vinyl.profile == null || p.deviceId != song.deviceId) return@withTimeoutOrNull
                    if (action == "like") {
                        if (p.track?.likeId == song.track.likeId) Vinyl.like(song.track, !song.liked).join()
                    } else {
                        Mobile.widgetCommand(song.deviceId, action)
                    }
                }
            } finally {
                pending.finish()
            }
        }
    }

    companion object {
        const val OPEN = "dev.margbug.vinyl.OPEN_PLAYER"
        private const val START = "dev.margbug.vinyl.WIDGET_PLAYBACK"
        private var sequence = 0
        private val commands = mutableMapOf<Int, String>()
        private var ids = intArrayOf()
        private var last: Song? = null
        private var cover: Bitmap? = null
        private var tint = ArtworkColors.FallbackDark.top.toArgb()
        private var loading: Job? = null
        private var locale = ""

        // PlaybackService is exported for Media3. Only the private receiver queues commands.
        @OptIn(UnstableApi::class)
        internal fun startPlayback(service: PlaybackService, intent: Intent?, startId: Int): Boolean {
            if (intent?.action != START) return false
            val action = commands.remove(intent.getIntExtra("request", -1)) ?: return true
            val channel = DefaultMediaNotificationProvider.DEFAULT_CHANNEL_ID
            val manager = service.getSystemService(NotificationManager::class.java)
            val label = Settings.resources.getString(R.string.playback)
            manager.createNotificationChannel(NotificationChannel(channel, label, NotificationManager.IMPORTANCE_LOW))
            val id = DefaultMediaNotificationProvider.DEFAULT_NOTIFICATION_ID
            val notification = manager.activeNotifications.firstOrNull { it.id == id }?.notification
                ?: Notification.Builder(service, channel).setSmallIcon(R.drawable.widget_play)
                    .setContentTitle(current(service)?.track?.name ?: label).build()
            service.startForeground(id, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK)
            scope.launch {
                val p = withTimeoutOrNull(30_000) { ready.filterNotNull().first() }
                if (p?.track != null && !p.remote && Vinyl.profile != null) {
                    Mobile.widgetCommand("", action)
                    Vinyl.reread()
                    // Connect can acknowledge a local resume asynchronously.
                    if (!p.playing && action == "toggle") withTimeoutOrNull(8_000) {
                        ready.filterNotNull().first { it.playing || it.remote || it.track == null || it.error.isNotEmpty() }
                    }
                }
                if (!Vinyl.playback.playing || Vinyl.playback.remote) {
                    val keep = Vinyl.playback.track != null && !Vinyl.playback.remote
                    service.stopForeground(if (keep) Service.STOP_FOREGROUND_DETACH else Service.STOP_FOREGROUND_REMOVE)
                    if (Vinyl.page.isEmpty() && Vinyl.videoUrl.isEmpty()) service.stopSelfResult(startId)
                }
            }
            return true
        }

        private fun prefs(context: Context) = context.getSharedPreferences("player_widget", Context.MODE_PRIVATE)

        private fun artworkFile(context: Context, url: String) = File(context.cacheDir, "widget-${url.hashCode()}.png")

        private fun current(context: Context): Song? = last ?: prefs(context).getString("song", null)?.let {
            runCatching { json.decodeFromString<Song>(it) }.getOrNull().also { saved -> last = saved }
        }

        internal fun observe(app: Context) {
            val manager = AppWidgetManager.getInstance(app)
            ids = manager.getAppWidgetIds(ComponentName(app, PlayerWidget::class.java))
            if (ids.isNotEmpty()) current(app)
            Vinyl.onChange {
                if (Vinyl.restoring) return@onChange
                val p = Vinyl.playback
                val track = p.track
                if (Vinyl.profile != null) {
                    if (p.remote && p.deviceId.isEmpty()) return@onChange
                    // RestoreSession may publish the phone's old queue before the first cluster.
                    if (last?.deviceId?.isNotEmpty() == true && !p.clusterKnown && !p.playing) return@onChange
                }
                ready.value = p
                val song = if (Vinyl.profile == null || track == null) null else
                    Song(track, p.deviceId, p.device, track.likeId in Vinyl.liked, p.playing)
                val language = Settings.locale.toLanguageTag()
                if (song == last && language == locale) return@onChange
                locale = language
                if (ids.isEmpty()) {
                    last = song
                    return@onChange
                }
                if (song?.track?.album?.picUrl != last?.track?.album?.picUrl) {
                    loading?.cancel()
                    cover = null
                    tint = ArtworkColors.FallbackDark.top.toArgb()
                    last?.let { artworkFile(app, it.track.album.picUrl).delete() }
                }
                if (song?.copy(playing = false) != last?.copy(playing = false)) {
                    save(app, song)
                }
                last = song
                display(app, ids)
            }
        }

        private fun save(app: Context, song: Song?) {
            prefs(app).edit().putString("song", song?.let { json.encodeToString(it.copy(playing = false)) }).apply()
        }

        private fun display(app: Context, widgets: IntArray) {
            val song = current(app)
            if (ids.isEmpty() && song != null) save(app, song)
            if (widgets !== ids) ids = (ids + widgets).distinct().toIntArray()
            val manager = AppWidgetManager.getInstance(app)
            for (id in widgets) {
                val options = manager.getAppWidgetOptions(id)
                fun view(w: String, h: String) = render(app, song, options.getInt(w), options.getInt(h))
                manager.updateAppWidget(id, RemoteViews(
                    view(AppWidgetManager.OPTION_APPWIDGET_MAX_WIDTH, AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT),
                    view(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH, AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT),
                ))
            }
            val url = song?.track?.album?.picUrl.orEmpty()
            if (cover != null || url.isEmpty() || loading?.isActive == true) return
            val file = artworkFile(app, url)
            val cachedOnly = locale.isEmpty()
            loading = scope.launch {
                val art = withContext(Dispatchers.IO) {
                    if (file.exists()) BitmapFactory.decodeFile(file.path)?.let { return@withContext it }
                    if (cachedOnly) return@withContext null
                    val image = ImageRequest.Builder(app).data(url).size(160).allowHardware(false).build()
                    val result = app.imageLoader.execute(image) as? SuccessResult ?: return@withContext null
                    val source = result.image.toBitmap().scale(160, 160)
                    Bitmap.createBitmap(160, 160, Bitmap.Config.ARGB_8888).also {
                        val paint = Paint(Paint.ANTI_ALIAS_FLAG)
                        paint.shader = BitmapShader(source, Shader.TileMode.CLAMP, Shader.TileMode.CLAMP)
                        Canvas(it).drawRoundRect(0f, 0f, 160f, 160f, 34f, 34f, paint)
                    }
                } ?: return@launch
                cover = art
                tint = extractArtworkColors(art).deep.top.toArgb()
                display(app, ids)
                if (!file.exists()) withContext(Dispatchers.IO) {
                    runCatching { file.outputStream().use { art.compress(Bitmap.CompressFormat.PNG, 100, it) } }
                }
            }
        }

        private fun render(app: Context, song: Song?, width: Int, height: Int): RemoteViews {
            val views = RemoteViews(app.packageName, R.layout.widget_player)
            val open = Intent(app, MainActivity::class.java).apply { if (song != null) action = OPEN }
            views.setOnClickPendingIntent(R.id.widget_root, PendingIntent.getActivity(app, 0, open, FLAGS))
            views.setInt(R.id.widget_tint, "setColorFilter", tint)
            views.removeAllViews(R.id.widget_body)
            fun show(id: Int, yes: Boolean) = views.setViewVisibility(id, if (yes) View.VISIBLE else View.GONE)
            show(R.id.widget_empty, song == null)
            show(R.id.widget_body, song != null)
            val strings = if (locale.isEmpty()) app.resources else Settings.resources
            if (song == null) {
                views.setTextViewText(R.id.widget_empty, strings.getString(R.string.widget_empty))
                return views
            }
            val tall = height >= 136
            val full = tall || width >= 304
            val layout = when {
                height >= 260 -> R.layout.widget_album
                tall -> R.layout.widget_tall
                else -> R.layout.widget_row
            }
            views.addView(R.id.widget_body, RemoteViews(app.packageName, layout))
            if (Build.VERSION.SDK_INT >= 31 && layout != R.layout.widget_album) {
                val size = if (tall) minOf(height - 66, width / 3, 156) else minOf(height - 22, width / 5, 72)
                val dp = TypedValue.COMPLEX_UNIT_DIP
                views.setViewLayoutWidth(R.id.widget_cover, size.coerceAtLeast(40).toFloat(), dp)
                views.setViewLayoutHeight(R.id.widget_cover, size.coerceAtLeast(40).toFloat(), dp)
                if (tall) {
                    views.setTextViewTextSize(R.id.widget_title, TypedValue.COMPLEX_UNIT_SP, 20f)
                    views.setTextViewTextSize(R.id.widget_artist, TypedValue.COMPLEX_UNIT_SP, 15f)
                    views.setInt(R.id.widget_title, "setMaxLines", if (height >= 170) 2 else 1)
                }
            }
            cover?.let { views.setImageViewBitmap(R.id.widget_cover, it) }
            views.setTextViewText(R.id.widget_title, song.track.name)
            views.setTextViewText(R.id.widget_artist, song.track.artistNames)
            views.setTextViewText(R.id.widget_device, song.device)
            show(R.id.widget_artist, full && (song.device.isEmpty() || height >= 68))
            show(R.id.widget_device, song.device.isNotEmpty())
            show(R.id.widget_prev, full)
            show(R.id.widget_like, full && !song.track.episode)
            fun button(id: Int, action: String, label: Int) {
                val tap = Intent(app, PlayerWidget::class.java).setAction(action)
                    .setData(Uri.fromParts("vinyl", song.deviceId.ifEmpty { "local" }, null))
                    .putExtra("device", song.deviceId)
                views.setOnClickPendingIntent(id, PendingIntent.getBroadcast(app, id, tap, FLAGS))
                views.setContentDescription(id, strings.getString(label))
            }
            views.setImageViewResource(R.id.widget_play, if (song.playing) R.drawable.widget_pause else R.drawable.widget_play)
            views.setImageViewResource(R.id.widget_like, if (song.liked) R.drawable.widget_liked else R.drawable.widget_like)
            button(R.id.widget_play, "toggle", if (song.playing) R.string.pause else R.string.play)
            button(R.id.widget_like, "like", if (song.liked) R.string.unlike else R.string.like)
            button(R.id.widget_prev, "skip_prev", R.string.previous)
            button(R.id.widget_next, "skip_next", R.string.next)
            return views
        }
    }
}
