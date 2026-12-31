package dev.margbug.vinyl

import android.annotation.SuppressLint
import android.content.Context
import android.view.ViewGroup
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import dev.margbug.vinyl.mobile.Mobile

// PlaybackService owns the page. A cover or fullscreen host only borrows its view.
internal class VideoPage(private val context: Context, private val onClosed: () -> Unit = {}) {
    var view by mutableStateOf<WebView?>(null)
        private set

    @SuppressLint("SetJavaScriptEnabled")
    fun load(url: String) {
        if (url.isEmpty()) {
            if (view != null) {
                release()
                onClosed()
            }
            return
        }
        if (view?.url == url) return
        release()
        val next = WebView(context.applicationContext).apply {
            setBackgroundColor(android.graphics.Color.BLACK)
            settings.javaScriptEnabled = true
            settings.mediaPlaybackRequiresUserGesture = false
            setRendererPriorityPolicy(WebView.RENDERER_PRIORITY_IMPORTANT, false)
            webChromeClient = object : WebChromeClient() {
                override fun onPermissionRequest(request: PermissionRequest) {
                    val media = PermissionRequest.RESOURCE_PROTECTED_MEDIA_ID
                    if (media in request.resources) request.grant(arrayOf(media)) else request.deny()
                }
            }
            webViewClient = object : WebViewClient() {
                override fun onReceivedError(v: WebView, request: WebResourceRequest, error: WebResourceError) {
                    if (request.isForMainFrame) failed(v)
                }

                override fun onReceivedHttpError(v: WebView, request: WebResourceRequest, response: WebResourceResponse) {
                    if (request.isForMainFrame) failed(v)
                }

                override fun onRenderProcessGone(v: WebView, detail: RenderProcessGoneDetail): Boolean {
                    failed(v)
                    return true
                }
            }
        }
        view = next
        next.loadUrl(url)
    }

    private fun failed(failed: WebView) {
        if (view !== failed) return
        release()
        Mobile.videoError()
    }

    fun release() {
        val old = view ?: return
        view = null
        (old.parent as? ViewGroup)?.removeView(old)
        old.destroy()
    }
}
