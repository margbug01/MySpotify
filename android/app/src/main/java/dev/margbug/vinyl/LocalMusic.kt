package dev.margbug.vinyl

import android.content.Context
import android.content.Intent
import android.content.SharedPreferences
import android.media.MediaMetadataRetriever
import android.net.Uri
import androidx.core.content.edit
import androidx.documentfile.provider.DocumentFile
import kotlinx.serialization.Serializable
import java.security.MessageDigest
import java.util.Locale

// LocalTrack is one audio file of the folder of the phone picked for local
// playback: its title and artist, where it is (a content URI), the folder it
// sits in, and how long it runs.
@Serializable
data class LocalTrack(
    val id: String = "",
    val uri: String = "",
    val title: String = "",
    val artist: String = "",
    val folder: String = "",
    val durationMs: Long = 0,
)

// LocalFolder is what a listing of the picked folder gives: its name and its
// tracks, sorted by folder and file name.
@Serializable
data class LocalFolder(
    val name: String = "",
    val tracks: List<LocalTrack> = emptyList(),
)

// LocalMusic reads the music of a folder of the phone the listener picked (a
// document tree, kept across launches by its persisted permission), for the
// app to queue and play. The folder is chosen with ACTION_OPEN_DOCUMENT_TREE
// by the UI; its files play where they are, through their content URIs:
// nothing is copied.
object LocalMusic {
    private const val PREFS = "myspotify-local"
    private const val KEY = "tree"
    internal val AUDIO = setOf("mp3", "flac", "m4a", "aac", "ogg", "oga", "opus", "wav", "wma", "mka", "mp4")
    internal val BITRATE = Regex("""(?i)\s*[\[(]\s*\d+\s*kbps\s*[\])]""")

    private fun prefs(ctx: Context): SharedPreferences = ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    /** saved is the tree picked before, or null for none. */
    fun saved(ctx: Context): Uri? {
        val tree = prefs(ctx).getString(KEY, "").orEmpty()
        return if (tree.isEmpty()) null else Uri.parse(tree)
    }

    /** remember keeps the tree the listener just picked, readable across launches. */
    fun remember(ctx: Context, tree: Uri) {
        try {
            ctx.contentResolver.takePersistableUriPermission(tree, Intent.FLAG_GRANT_READ_URI_PERMISSION)
        } catch (_: SecurityException) {
        }
        prefs(ctx).edit { putString(KEY, tree.toString()) }
    }

    /** forget drops the folder picked before. */
    fun forget(ctx: Context) {
        val tree = saved(ctx) ?: return
        try {
            ctx.contentResolver.releasePersistableUriPermission(tree, Intent.FLAG_GRANT_READ_URI_PERMISSION)
        } catch (_: SecurityException) {
        }
        prefs(ctx).edit { remove(KEY) }
    }

    /** readable reports whether the permission kept on tree is still granted. */
    fun readable(ctx: Context, tree: Uri): Boolean =
        ctx.contentResolver.persistedUriPermissions.any { it.uri == tree && it.isReadPermission }

    /**
     * list reads the folder tree: every audio file under it, in subfolders
     * too, sorted by folder and file name. It reads files and metadata, so
     * call it off the main thread.
     */
    fun list(ctx: Context, tree: Uri): LocalFolder {
        val root = try {
            DocumentFile.fromTreeUri(ctx, tree)
        } catch (_: SecurityException) {
            null
        } ?: return LocalFolder()
        val files = ArrayList<Triple<String, String, DocumentFile>>()
        fun walk(dir: DocumentFile, rel: String) {
            val children = try {
                dir.listFiles()
            } catch (_: SecurityException) {
                emptyArray()
            }
            for (d in children) {
                val name = d.name ?: continue
                if (d.isDirectory) {
                    walk(d, if (rel.isEmpty()) name else "$rel/$name")
                } else if (d.isFile && isAudio(d.type.orEmpty(), name)) {
                    files.add(Triple(rel, name, d))
                }
            }
        }
        walk(root, "")
        files.sortWith(compareBy({ it.first.lowercase(Locale.ROOT) }, { it.second.lowercase(Locale.ROOT) }))
        val tracks = files.map { (folder, name, d) ->
            val (title, artist) = splitLocalName(name)
            LocalTrack(
                id = localID(d.uri.toString()),
                uri = d.uri.toString(),
                title = title,
                artist = artist,
                folder = folder,
                durationMs = duration(ctx, d.uri),
            )
        }
        return LocalFolder(name = root.name.orEmpty(), tracks = tracks)
    }

    private fun duration(ctx: Context, uri: Uri): Long {
        val r = MediaMetadataRetriever()
        return try {
            r.setDataSource(ctx, uri)
            r.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)?.toLongOrNull() ?: 0L
        } catch (_: Exception) {
            0L
        } finally {
            try {
                r.release()
            } catch (_: Exception) {
            }
        }
    }
}

/**
 * splitLocalName reads a file's name as its title, and its artist when it is
 * named "Artist - Title"; a bitrate suffix such as " (128 kbps)" is left out
 * of the title.
 */
internal fun splitLocalName(fileName: String): Pair<String, String> {
    var name = fileName
    val dot = name.lastIndexOf('.')
    if (dot > 0) name = name.substring(0, dot)
    name = name.trim()
    val sep = name.indexOf(" - ")
    if (sep > 0) {
        val artist = name.substring(0, sep).trim()
        val title = name.substring(sep + 3).trim()
        if (artist.isNotEmpty() && title.isNotEmpty()) {
            return title.replace(LocalMusic.BITRATE, "").trim() to artist
        }
    }
    return name.replace(LocalMusic.BITRATE, "").trim() to ""
}

/** isAudio reports whether a file is audio, by its MIME type or its extension. */
internal fun isAudio(type: String, name: String): Boolean {
    if (type.startsWith("audio/")) return true
    val ext = name.substringAfterLast('.', "").lowercase(Locale.ROOT)
    return ext in LocalMusic.AUDIO
}

/**
 * localID is the ID of the local track at uri: a hash of the URI, so the same
 * file is the same track across launches. Go's player sees it as
 * "spotify:track:<id>" and resolves it without asking Spotify.
 */
internal fun localID(uri: String): String {
    val sum = MessageDigest.getInstance("SHA-1").digest(uri.toByteArray(Charsets.UTF_8))
    return "local-" + sum.take(8).joinToString("") { "%02x".format(it.toInt() and 0xff) }
}
