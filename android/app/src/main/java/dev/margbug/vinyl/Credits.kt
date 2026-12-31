package dev.margbug.vinyl

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
internal data class Credits(
    @SerialName("Groups") val groups: List<CreditGroup> = emptyList(),
    @SerialName("Sources") val sources: List<String> = emptyList(),
)

@Serializable
internal data class CreditGroup(
    @SerialName("Name") val name: String = "",
    @SerialName("People") val people: List<Credit> = emptyList(),
)

@Serializable
internal data class Credit(
    @SerialName("Name") val name: String = "",
    @SerialName("Artist") val artist: String = "",
    @SerialName("Roles") val roles: List<String> = emptyList(),
)

@Composable
internal fun CreditsPanel(id: String) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val key = "credits:$id"
    val result = remote(key) { json.decodeFromString<Credits>(io { Mobile.trackCredits(id) }) }
    SectionTitle(resources.getString(R.string.credits), above = 4.dp)
    Loaded(key, result) { credits ->
        val groups = credits.groups.filter { it.people.isNotEmpty() }
        if (groups.isEmpty() && credits.sources.isEmpty()) {
            Text(resources.getString(R.string.no_credits), Modifier.padding(16.dp), color = vc.textSecondary)
        }
        groups.forEach { group ->
            Text(group.name, Modifier.padding(horizontal = 16.dp, vertical = 10.dp), color = vc.textSecondary, fontWeight = FontWeight.SemiBold)
            Column(Modifier.fillMaxWidth().glass(RoundedCornerShape(20.dp))) {
                group.people.forEachIndexed { index, person ->
                    if (index > 0) HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = vc.divider)
                    val link = if (person.artist.isBlank()) Modifier else Modifier.clickable {
                        app.open(Page.Artist(artistUri(person.artist)))
                    }
                    Row(Modifier.fillMaxWidth().then(link).padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(person.name, color = vc.textPrimary, fontWeight = FontWeight.SemiBold, fontSize = 16.sp)
                            if (person.roles.isNotEmpty()) {
                                Text(person.roles.joinToString(artistSeparator), color = vc.textSecondary, fontSize = 13.sp)
                            }
                        }
                        if (person.artist.isNotBlank()) Icon(Icons.Rounded.ChevronRight, null, Modifier.size(20.dp), tint = vc.textSecondary)
                    }
                }
            }
        }
        if (credits.sources.isNotEmpty()) {
            Text(resources.getString(R.string.credit_source), Modifier.padding(start = 16.dp, top = 18.dp), color = vc.textSecondary, fontSize = 13.sp)
            Text(credits.sources.joinToString(artistSeparator), Modifier.padding(horizontal = 16.dp, vertical = 4.dp), color = vc.textPrimary)
        }
    }
}
