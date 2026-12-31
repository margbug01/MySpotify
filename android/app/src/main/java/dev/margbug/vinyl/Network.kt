package dev.margbug.vinyl

import android.content.Context
import android.util.Log
import coil3.ImageLoader
import coil3.SingletonImageLoader
import coil3.network.NetworkClient
import coil3.network.NetworkFetcher
import coil3.network.NetworkRequest
import coil3.network.NetworkResponse
import coil3.network.NetworkResponseBody
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import okio.Buffer

internal enum class Failure(val text: Int) {
    Offline(R.string.offline),
    Unreachable(R.string.unreachable),
    Limited(R.string.rate_limited),
    Other(R.string.generic_error),
}

// Go errors can contain signed URLs, credentials and response bodies. Only
// keep a known diagnostic phrase or status code, even in logcat.
private val limited = Regex("too many requests|rate limit|\\b429\\b", RegexOption.IGNORE_CASE)
private val offline = Regex("network is unreachable|no route to host|network is down|offline", RegexOption.IGNORE_CASE)
private val unreachable = Regex(
    "timeout|timed out|deadline exceeded|no such host|dial tcp|lookup |proxyconnect|socks[45]|connection refused|connection reset|broken pipe|tls handshake|unexpected eof|\\beof\\b|\\b50[0-4]\\b|err_(?:connection|name|proxy|tunnel)",
    RegexOption.IGNORE_CASE,
)

internal fun failure(detail: String, connected: Boolean = true) = when {
    limited.containsMatchIn(detail) -> Failure.Limited
    !connected || offline.containsMatchIn(detail) -> Failure.Offline
    unreachable.containsMatchIn(detail) -> Failure.Unreachable
    else -> Failure.Other
}

internal fun diagnose(detail: String, source: String): Failure {
    val kind = failure(detail, Vinyl.connected)
    val diagnostic = sequenceOf(limited, offline, unreachable).firstNotNullOfOrNull { it.find(detail)?.value }
    Log.w("Vinyl", "$source: ${diagnostic ?: kind.name}")
    return kind
}

internal fun errorText(detail: String, source: String) = Settings.resources.getString(diagnose(detail, source).text)

internal fun Exception.userMessage(): String {
    if (this is CancellationException) throw this
    return errorText(message.orEmpty(), javaClass.simpleName)
}

// Only retry reads. Replaying a timed-out edit can add the same song twice.
internal suspend fun <T> readRemote(fetch: suspend () -> T): T {
    try {
        return fetch()
    } catch (e: Exception) {
        if (e is CancellationException || failure(e.message.orEmpty()) != Failure.Unreachable) throw e
        delay(650)
        return fetch()
    }
}

// Coil still owns disk and memory caching. Go chooses the route on every
// network miss so the CDN rules and supported proxy schemes cannot diverge.
internal fun installArtwork(context: Context) {
    SingletonImageLoader.setSafe {
        ImageLoader.Builder(context)
            .components { add(NetworkFetcher.Factory(networkClient = { ArtworkClient })) }
            .build()
    }
}

private object ArtworkClient : NetworkClient {
    override suspend fun <T> executeRequest(request: NetworkRequest, block: suspend (NetworkResponse) -> T): T {
        val bytes = readRemote { io { Mobile.coverBytes(request.url) } }
        return NetworkResponseBody(Buffer().write(bytes)).use { body ->
            block(NetworkResponse(code = 200, body = body))
        }
    }
}
