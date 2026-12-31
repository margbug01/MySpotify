package dev.margbug.vinyl

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.Settings.resources

private fun endLabel(p: Playback) = resources.getString(
    if (p.track?.episode == true) R.string.sleep_episode else R.string.sleep_track,
)

internal fun sleepLabel(p: Playback): String {
    val title = resources.getString(R.string.sleep_timer)
    return when (p.sleepSeconds) {
        0 -> title
        -1 -> "$title · ${endLabel(p)}"
        else -> "$title · ${clock(p.sleepSeconds * 1000L)}"
    }
}

@Composable
internal fun SleepSheet() {
    val app = LocalApp.current
    val p = Vinyl.playback
    val vc = LocalVinylColors.current
    GlassSheet(onDismiss = { app.sleepOpen = false }, whole = true) {
        Column(Modifier.navigationBarsPadding().verticalScroll(rememberScrollState()).padding(vertical = 16.dp)) {
            Text(sleepLabel(p), Modifier.padding(horizontal = 20.dp, vertical = 8.dp),
                color = vc.textPrimary, fontSize = 20.sp, fontWeight = FontWeight.Bold)
            for (minutes in listOf(15, 30, 45, 60, -1, 0)) {
                if (minutes == 0 && p.sleepSeconds == 0) continue
                val enabled = minutes != -1 || !p.remote && p.track != null
                val label = when (minutes) {
                    0 -> resources.getString(R.string.sleep_cancel)
                    -1 -> endLabel(p)
                    else -> resources.getString(R.string.listening_minutes, minutes)
                }
                Text(label, Modifier.fillMaxWidth().clickable(enabled = enabled) {
                    app.sleepOpen = false
                    Vinyl.setSleep(minutes)
                }.padding(horizontal = 20.dp, vertical = 15.dp), fontSize = 16.sp,
                    color = when {
                        !enabled -> vc.textTertiary
                        minutes == 0 || minutes == -1 && p.sleepSeconds == -1 -> vc.accent
                        else -> vc.textPrimary
                    })
            }
        }
    }
}
