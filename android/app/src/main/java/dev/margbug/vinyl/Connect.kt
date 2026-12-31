package dev.margbug.vinyl

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.serialization.Serializable

@Serializable
private data class DeviceList(
    val devices: List<Device> = emptyList(),
    val connecting: Boolean = false,
    val error: String = "",
)

@Serializable
private data class Device(
    val id: String,
    val name: String,
    val type: String = "",
    val local: Boolean = false,
    val active: Boolean = false,
    val volume: Float = 0f,
    val adjustable: Boolean = false,
) {
    val icon get() = when (type.lowercase()) {
        "computer", "desktop" -> Icons.Rounded.Computer
        "smartphone", "phone" -> Icons.Rounded.Smartphone
        "tablet" -> Icons.Rounded.TabletMac
        "speaker", "avr", "audio_dongle" -> Icons.Rounded.Speaker
        "tv", "stb", "cast_video" -> Icons.Rounded.Tv
        "automobile", "car" -> Icons.Rounded.DirectionsCar
        "game_console", "gameconsole" -> Icons.Rounded.SportsEsports
        else -> Icons.Rounded.Devices
    }
}

internal fun Playback.outputLabel() = when {
    connecting -> resources.getString(R.string.connecting_device)
    remote && device.isNotBlank() -> resources.getString(R.string.playing_on, device)
    else -> ""
}

@Composable
internal fun DeviceButton(p: Playback, onBackdrop: Boolean = false) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val tint = when {
        onBackdrop && p.remote -> vc.accentOnDarkBackdrop
        onBackdrop -> androidx.compose.ui.graphics.Color.White.copy(alpha = 0.7f)
        p.remote -> vc.accent
        else -> vc.textSecondary
    }
    IconButton(onClick = {
        if (Vinyl.profile == null) app.signingIn = true else app.devicesOpen = true
    }) {
        Icon(Icons.Rounded.Devices, resources.getString(R.string.connect_devices), tint = tint)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun DeviceSheet() {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    var list by remember { mutableStateOf(DeviceList(connecting = true)) }
    DisposableEffect(Unit) {
        val refresh = { list = json.decodeFromString<DeviceList>(Mobile.devices()) }
        Vinyl.devicesChanged = refresh
        refresh()
        onDispose { Vinyl.devicesChanged = null }
    }
    ModalBottomSheet(
        onDismissRequest = { app.devicesOpen = false },
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = if (vc.dark) vc.background else vc.surface,
    ) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(horizontal = 24.dp).padding(bottom = 24.dp)) {
            Text(resources.getString(R.string.connect_devices), color = vc.textPrimary,
                fontSize = 21.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(bottom = 12.dp))
            if (list.error.isNotEmpty() || (!list.connecting && list.devices.isEmpty())) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(resources.getString(R.string.connect_failed), color = vc.error, modifier = Modifier.weight(1f))
                    TextButton(onClick = { Mobile.retryConnect() }) {
                        Text(resources.getString(R.string.retry), color = vc.accent)
                    }
                }
            } else if (list.connecting) {
                Text(resources.getString(R.string.connecting_device), color = vc.textSecondary)
            }
            for (device in list.devices.sortedByDescending { it.local }) {
                val tint = if (device.active) vc.accent else vc.textPrimary
                Row(
                    Modifier.fillMaxWidth().clickable(enabled = !device.active && !list.connecting) {
                        if (device.local) Vinyl.startLocalService()
                        Mobile.transfer(device.id)
                    }.heightIn(min = 64.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(16.dp),
                ) {
                    Icon(device.icon, null, tint = tint)
                    Column(Modifier.weight(1f)) {
                        Text(device.name, color = tint, fontSize = 16.sp, fontWeight = FontWeight.Medium,
                            maxLines = 2, overflow = TextOverflow.Ellipsis)
                        if (device.local) Text(resources.getString(R.string.this_device), color = vc.textSecondary, fontSize = 13.sp)
                    }
                    if (device.active) Icon(Icons.Rounded.Check, resources.getString(R.string.active_device), tint = tint)
                }
                if (device.active && !device.local && device.adjustable && !list.connecting) {
                    key(device.id) { RemoteVolume(device) }
                }
            }
        }
    }
}

@Composable
private fun RemoteVolume(device: Device) {
    val vc = LocalVinylColors.current
    var dragging by remember { mutableStateOf<Float?>(null) }
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(16.dp)) {
        Icon(Icons.Rounded.VolumeUp, null, tint = vc.textSecondary)
        Slider(
            value = dragging ?: device.volume,
            onValueChange = { dragging = it },
            onValueChangeFinished = {
                dragging?.let {
                    Mobile.remoteVolume(it.toDouble())
                    Vinyl.devicesChanged?.invoke()
                }
                dragging = null
            },
            colors = SliderDefaults.colors(thumbColor = vc.accent, activeTrackColor = vc.accent, inactiveTrackColor = vc.divider),
            modifier = Modifier.semantics { contentDescription = resources.getString(R.string.device_volume) },
        )
    }
}
