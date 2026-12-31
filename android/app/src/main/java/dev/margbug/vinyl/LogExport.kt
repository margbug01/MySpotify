package dev.margbug.vinyl

import android.content.ClipData
import android.content.Context
import android.content.Intent
import android.database.Cursor
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.widget.Toast
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.Mobile
import java.io.File
import java.nio.file.Files
import java.nio.file.StandardCopyOption.ATOMIC_MOVE
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

private const val LOG_NAME = "MySpotify.log"
private var currentLog: File? = null

internal fun startLog(context: Context) {
    val file = File(context.noBackupFilesDir, LOG_NAME)
    try {
        Mobile.logTo(file.path)
        currentLog = file
    } catch (_: Exception) {
        android.util.Log.w("Vinyl", "Cannot start diagnostic log")
    }
}

private fun Context.snapshot(): File {
    val file = File(cacheDir.canonicalFile, "shared-log/$LOG_NAME")
    if (file.canonicalFile != file) throw SecurityException()
    return file
}

class LogProvider : FileProvider() {
    private fun logFile(uri: Uri): File {
        if (uri.encodedPath != "/logs/$LOG_NAME") throw SecurityException()
        return requireNotNull(context).snapshot()
    }

    override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor {
        if (mode != "r") throw SecurityException()
        return ParcelFileDescriptor.open(logFile(uri), ParcelFileDescriptor.MODE_READ_ONLY)
    }

    override fun getType(uri: Uri): String {
        logFile(uri)
        return "text/plain"
    }

    override fun query(uri: Uri, projection: Array<out String>?, selection: String?,
        selectionArgs: Array<out String>?, sortOrder: String?): Cursor {
        logFile(uri)
        return super.query(uri, projection, selection, selectionArgs, sortOrder)
    }

    override fun delete(uri: Uri, selection: String?, selectionArgs: Array<out String>?): Int = 0
}

private suspend fun exportLog(context: Context) {
    try {
        val log = checkNotNull(currentLog)
        val uri = io {
            val file = context.snapshot()
            file.parentFile!!.mkdirs()
            val temp = File.createTempFile("log", ".tmp", context.cacheDir)
            try {
                log.inputStream().use { input -> temp.outputStream().use { input.copyTo(it) } }
                Files.move(temp.toPath(), file.toPath(), ATOMIC_MOVE)
            } finally {
                temp.delete()
            }
            FileProvider.getUriForFile(context, "${context.packageName}.logs", file)
        }
        val send = Intent(Intent.ACTION_SEND).apply {
            type = "text/plain"
            putExtra(Intent.EXTRA_STREAM, uri)
            clipData = ClipData.newRawUri(LOG_NAME, uri)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        context.startActivity(Intent.createChooser(send, resources.getString(R.string.export_log)))
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        Toast.makeText(context, resources.getString(R.string.export_failed), Toast.LENGTH_SHORT).show()
    }
}

@Composable
internal fun ExportLogRow() {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    Text(resources.getString(R.string.export_log),
        Modifier.fillMaxWidth().clickable { scope.launch { exportLog(context) } }.padding(16.dp),
        fontSize = 15.sp, color = LocalVinylColors.current.accent)
}
