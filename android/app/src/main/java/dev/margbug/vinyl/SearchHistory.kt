package dev.margbug.vinyl

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.History
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

internal class SearchHistory {
    private val lock = Mutex()
    var mock: List<String>? = null
    var requestFocus by mutableStateOf(false)
    var focused by mutableStateOf(false)
    private var owner by mutableStateOf<String?>(null)
    private var saved by mutableStateOf<List<String>>(emptyList())
    val terms get() = if (owner == Vinyl.profile?.userId) saved else emptyList()

    fun clear() {
        owner = null
        saved = emptyList()
        focused = false
    }

    fun update(note: String? = null, forget: String? = null) {
        if (note != null && note.isBlank()) return
        val user = Vinyl.profile?.userId
        Vinyl.runAction {
            lock.withLock {
                if (user != Vinyl.profile?.userId) return@withLock
                val fake = mock
                val result = if (fake != null) {
                    when {
                        note != null -> listOf(note) + (fake - note)
                        forget == "" -> emptyList()
                        forget != null -> fake - forget
                        else -> fake
                    }.also { mock = it }
                } else io {
                    if (note != null) Mobile.noteSearch(note)
                    if (forget != null) Mobile.forgetSearch(forget)
                    json.decodeFromString<List<String>>(Mobile.recentSearches())
                }
                if (user == Vinyl.profile?.userId) {
                    owner = user
                    saved = result.distinct()
                }
            }
        }
    }
}

@Composable
internal fun Modifier.searchFocus(): Modifier {
    val app = LocalApp.current
    val history = app.history
    val requester = remember { FocusRequester() }
    val user = Vinyl.profile?.userId
    LaunchedEffect(user, history.focused) {
        if (history.focused) history.update()
    }
    LaunchedEffect(requester, history.requestFocus) {
        if (history.requestFocus) {
            withFrameNanos { }
            history.requestFocus = false
            requester.requestFocus()
        }
    }
    DisposableEffect(history) { onDispose { history.focused = false } }
    return focusRequester(requester).onFocusChanged { history.focused = it.isFocused }
}

internal fun AppState.submitSearch(term: String = search.text.toString()) {
    query = term.trim()
    if (!isLinkText(query)) history.update(note = query)
}

internal fun LazyListScope.recentSearches(app: AppState, sidebar: Boolean) {
    val history = app.history
    val pad = if (sidebar) 0.dp else VinylDimens.ScreenHorizontal
    item(key = "recent-heading") {
        val vc = LocalVinylColors.current
        FlowRow(Modifier.fillMaxWidth().padding(horizontal = pad), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(resources.getString(R.string.search_recent), color = vc.textPrimary, fontSize = 17.sp,
                fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(vertical = 12.dp))
            TextButton(onClick = { history.update(forget = "") }) {
                Text(resources.getString(R.string.search_clear), color = vc.accent, fontSize = 13.sp)
            }
        }
    }
    items(history.terms, key = { "history:$it" }) { term ->
        val vc = LocalVinylColors.current
        val focus = LocalFocusManager.current
        Row(Modifier.fillMaxWidth().clickable {
            app.search.setTextAndPlaceCursorAtEnd(term)
            app.submitSearch(term)
            focus.clearFocus()
            if (sidebar) app.open(Page.Search)
        }.padding(start = pad, end = pad), verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Rounded.History, null, Modifier.size(20.dp), tint = vc.textSecondary)
            Text(term, Modifier.weight(1f).padding(start = 10.dp), color = vc.textPrimary,
                maxLines = 1, overflow = TextOverflow.Ellipsis)
            IconButton({ history.update(forget = term) }) {
                Icon(Icons.Rounded.Close, resources.getString(R.string.search_forget), Modifier.size(18.dp), tint = vc.textSecondary)
            }
        }
    }
}
