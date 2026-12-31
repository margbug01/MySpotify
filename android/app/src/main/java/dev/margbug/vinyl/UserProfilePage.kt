package dev.margbug.vinyl

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
internal data class UserPage(
    @SerialName("ID") val id: String,
    @SerialName("Name") val name: String = "",
    @SerialName("Image") val image: String = "",
    @SerialName("Color") val color: Int = 0,
    @SerialName("Followers") val followers: Int = 0,
    @SerialName("Following") val following: Int = 0,
    @SerialName("Playlists") val playlists: List<Playlist> = emptyList(),
    @SerialName("Total") val total: Int = 0,
)

@Composable
internal fun UserProfilePage(username: String) {
    val app = LocalApp.current
    val vc = LocalVinylColors.current
    val key = "user:$username"
    val result = remote(key) { json.decodeFromString<UserPage>(io { Mobile.userProfile(username) }) }
    val state = rememberLazyListState()
    val backdrop = rememberBackdrop()
    Box(Modifier.fillMaxSize()) {
        Loaded(key, result) { user ->
            val profile = Profile(user.id, user.name, user.image, user.color)
            val across = (LocalContentWidth.current / 280).coerceIn(1, 3)
            LazyColumn(
                Modifier.fillMaxSize().recordedIn(backdrop).statusBarsPadding(), state = state,
                contentPadding = PaddingValues(bottom = LocalDockHeight.current + 24.dp),
            ) {
                item {
                    Column(Modifier.fillMaxWidth().padding(horizontal = VinylDimens.ScreenHorizontal).padding(top = 62.dp),
                        horizontalAlignment = Alignment.CenterHorizontally) {
                        Avatar(profile, 116.dp)
                        Text(profile.name, Modifier.padding(top = 14.dp), color = vc.textPrimary, fontSize = 26.sp,
                            fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
                        val followers = resources.getString(R.string.profile_followers, formatCount(user.followers))
                        val following = resources.getString(R.string.profile_following, formatCount(user.following))
                        Text("$followers · $following", Modifier.padding(top = 8.dp).glass(RoundedCornerShape(24.dp))
                            .padding(horizontal = 16.dp, vertical = 10.dp), color = vc.textSecondary, textAlign = TextAlign.Center, fontSize = 14.sp)
                    }
                }
                if (user.playlists.isEmpty()) {
                    item { Text(resources.getString(R.string.no_public_playlists), Modifier.fillMaxWidth().padding(32.dp), color = vc.textSecondary, textAlign = TextAlign.Center) }
                } else {
                    item { SectionTitle(resources.getString(R.string.public_playlists)) }
                    items(user.playlists.chunked(across)) { row ->
                        Row(Modifier.fillMaxWidth()) {
                            row.forEach { playlist ->
                                Box(Modifier.weight(1f)) {
                                    ListRow(playlist.name, playlist.byline, playlist.cover) { app.open(pageOf(playlist.uri)) }
                                }
                            }
                            repeat(across - row.size) { Spacer(Modifier.weight(1f)) }
                        }
                    }
                    val remaining = user.total - user.playlists.size
                    if (remaining > 0) item {
                        Text(resources.getString(R.string.more_public_playlists, formatCount(remaining)), Modifier.padding(20.dp), color = vc.textSecondary)
                    }
                }
            }
        }
        FloatingPageTopBar(
            title = (result as? Remote.Ok)?.value?.name.orEmpty().ifBlank { username },
            collapseFraction = rememberCollapseFraction(state, 166.dp, 126.dp),
            onBack = { app.back() }, backdrop = backdrop,
        )
    }
}
