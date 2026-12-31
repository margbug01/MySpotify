package dev.margbug.vinyl

import android.graphics.Bitmap
import android.graphics.Canvas
import android.util.Base64
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.remember
import java.io.ByteArrayOutputStream

// Supply a local player page over adb reverse, or use a still for offline screenshots.
internal fun MockActivity.showVideoMock(episode: Boolean) {
    val bars = SystemBarStyle.dark(android.graphics.Color.TRANSPARENT)
    enableEdgeToEdge(bars, bars)
    ThemePrefs.init(this)
    Settings.init(this)
    Settings.readLanguage(this)
    val image = if (episode) R.drawable.mock_tide else R.drawable.mock_dusk
    val track = Track(
        id = "mock-video", name = if (episode) "After the Tide" else "Last Light",
        artists = listOf(Artist("mira", "Mira Lake"), Artist("kai", "Kai Lin")),
        album = Album("show", "Window Seat", "android.resource://$packageName/$image"),
        duration = 214000, episode = episode, video = true,
    )
    val state = AppState().apply { nowPlaying = true }
    setMockState("playback", Playback(track = track, playing = true, positionMs = 72000, durationMs = track.duration,
        hasVideo = true, videoOn = true, showsVideo = true, videoLeadMs = 4000, lyrics = true))
    setMockState("queue", Queue(0, listOf(track, track.copy(id = "mock-audio", name = "Northbound", video = false))))
    setMockState("lyrics", Lyrics(true, listOf("The ferry leaves at half past four", "A paper cup rolls down the shore",
        "I watch the harbor lights turn blue", "And save the window seat for you", "The last light slips beneath the pier")
        .mapIndexed { i, text -> LyricLine(i * 30000L, text = text) }))
    val actions = PlayerActions(
        video = { setMockState("playback", Vinyl.playback.copy(videoOn = it, showsVideo = it, videoLeadMs = if (it) 4000 else 0)) },
        toggle = { setMockState("playback", Vinyl.playback.copy(playing = !Vinyl.playback.playing)) },
        seek = { setMockState("playback", Vinyl.playback.copy(positionMs = it)) },
    )
    val localPage = intent.getStringExtra("videoURL")?.takeIf { it.startsWith("http://127.0.0.1:") }
    val url = localPage ?: run {
        val frame = Bitmap.createBitmap(960, 540, Bitmap.Config.ARGB_8888)
        getDrawable(image)!!.apply {
            setBounds(0, -210, 960, 750)
            draw(Canvas(frame))
        }
        val bytes = ByteArrayOutputStream()
        frame.compress(Bitmap.CompressFormat.PNG, 100, bytes)
        "data:image/png;base64," + Base64.encodeToString(bytes.toByteArray(), Base64.NO_WRAP)
    }
    setContent {
        val page = remember { VideoPage(applicationContext) }
        DisposableEffect(page) {
            Vinyl.onVideo(page)
            page.load(url)
            if (localPage == null) page.view?.settings?.apply {
                useWideViewPort = true
                loadWithOverviewMode = true
            }
            onDispose {
                if (Vinyl.videoPage === page) Vinyl.onVideo(null)
                page.release()
            }
        }
        CompositionLocalProvider(LocalPlayerActions provides actions) {
            VinylTheme(dark = isSystemInDarkTheme()) { App(state) {} }
        }
    }
}
