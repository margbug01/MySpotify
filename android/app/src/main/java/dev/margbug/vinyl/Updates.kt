package dev.margbug.vinyl

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.content.pm.PackageInstaller.SessionParams
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.edit
import dev.margbug.vinyl.Settings.resources
import dev.margbug.vinyl.mobile.APKDownload
import dev.margbug.vinyl.mobile.AndroidUpdate
import dev.margbug.vinyl.mobile.Mobile
import kotlinx.coroutines.*
import java.io.File
import java.text.DateFormat
import java.util.Date

private enum class Stage { Idle, Checking, Downloading, Permission, Installing }

// The download outlives the settings page and never holds its Activity.
internal object Updates {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private lateinit var app: Context
    private val prefs by lazy { app.getSharedPreferences("updates", Context.MODE_PRIVATE) }
    private val apk by lazy { File(app.cacheDir, "update.apk") }
    private val installed by lazy { app.packageManager.getPackageInfo(app.packageName, PackageManager.GET_SIGNING_CERTIFICATES) }
    private var stage by mutableStateOf(Stage.Idle)
    private var found by mutableStateOf<AndroidUpdate?>(null)
    private var checked by mutableLongStateOf(0L)
    private var automatic by mutableStateOf(true)
    private var error by mutableIntStateOf(0)
    private var percent by mutableIntStateOf(0)
    private var download: APKDownload? = null
    private var confirmation by mutableStateOf<Intent?>(null)
    val available get() = found != null

    fun start(context: Context) {
        if (::app.isInitialized) return
        app = context
        automatic = prefs.getBoolean("auto", true)
        scope.launch {
            delay(10_000)
            while (true) {
                if (automatic) check(false)
                delay(12 * 60 * 60 * 1000L)
            }
        }
    }

    private fun check(manual: Boolean) {
        if (stage != Stage.Idle) return
        stage = Stage.Checking
        scope.launch {
            try {
                found = io { Mobile.checkAndroidUpdate(installed.longVersionCode, Build.VERSION.SDK_INT.toLong()) }
                checked = System.currentTimeMillis()
                error = 0
            } catch (e: Exception) {
                if (manual) error = if (e.message == "invalid") R.string.update_invalid else R.string.update_network
            }
            stage = Stage.Idle
        }
    }

    private fun fetch(update: AndroidUpdate) {
        stage = Stage.Downloading
        error = 0
        percent = 0
        val task = Mobile.newAPKDownload()
        download = task
        scope.launch {
            val result = io {
                task.fetch(update, apk.path) { value ->
                    scope.launch { if (download === task) percent = value.toInt() }
                }
            }
            val cancelled = download == null
            download = null
            when {
                cancelled -> fail(R.string.update_cancelled)
                result == "space" -> fail(R.string.update_space)
                result == "invalid" -> fail(R.string.update_invalid)
                result.isNotEmpty() -> fail(R.string.update_network)
                else -> install(update.version, update.versionCode)
            }
        }
    }

    private fun verify(version: String, code: Long): Int {
        val pkg = app.packageManager.getPackageArchiveInfo(apk.path, PackageManager.GET_SIGNING_CERTIFICATES)
            ?: return R.string.update_invalid
        if (pkg.packageName != app.packageName || pkg.longVersionCode <= installed.longVersionCode ||
            pkg.longVersionCode != code || pkg.versionName != version
        ) return R.string.update_invalid
        val signers = installed.signingInfo?.apkContentsSigners?.toSet()
        if (signers.isNullOrEmpty() || pkg.signingInfo?.apkContentsSigners?.toSet() != signers) return R.string.update_signature
        return 0
    }

    private fun install(version: String, code: Long) {
        stage = Stage.Installing
        scope.launch {
            try {
                val problem = io { verify(version, code) }
                when {
                    problem != 0 -> fail(problem)
                    !app.packageManager.canRequestPackageInstalls() -> stage = Stage.Permission
                    apk.usableSpace < apk.length() -> fail(R.string.update_space)
                    else -> io { commit() }
                }
            } catch (e: Exception) {
                fail(if (e.message.orEmpty().contains("ENOSPC")) R.string.update_space else R.string.update_failed)
            }
        }
    }

    private fun commit() {
        val installer = app.packageManager.packageInstaller
        val params = SessionParams(SessionParams.MODE_FULL_INSTALL).apply {
            setAppPackageName(app.packageName)
            setSize(apk.length())
            if (Build.VERSION.SDK_INT >= 31) setRequireUserAction(SessionParams.USER_ACTION_NOT_REQUIRED)
        }
        val id = installer.createSession(params)
        try {
            installer.openSession(id).use { session ->
                session.openWrite("base.apk", 0, apk.length()).use { out ->
                    apk.inputStream().use { it.copyTo(out) }
                    session.fsync(out)
                }
                // Android fills in the status and possibly a confirmation intent.
                val flags = if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0
                val result = PendingIntent.getBroadcast(app, id, Intent(app, UpdateResult::class.java), flags)
                Mobile.saveSession()
                session.commit(result.intentSender)
            }
        } catch (e: Exception) {
            runCatching { installer.abandonSession(id) }
            throw e
        }
        apk.delete()
    }

    private fun fail(message: Int) {
        if (::app.isInitialized) apk.delete()
        error = message
        stage = Stage.Idle
    }

    fun result(intent: Intent) {
        when (intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                confirmation = intent.getParcelableExtra(Intent.EXTRA_INTENT) ?: return fail(R.string.update_failed)
            }
            PackageInstaller.STATUS_SUCCESS -> stage = Stage.Idle
            PackageInstaller.STATUS_FAILURE_ABORTED -> fail(R.string.update_cancelled)
            PackageInstaller.STATUS_FAILURE_STORAGE -> fail(R.string.update_space)
            PackageInstaller.STATUS_FAILURE_INVALID -> fail(R.string.update_invalid)
            else -> fail(R.string.update_failed)
        }
    }

    @Composable
    fun Installer() {
        // Android can reclaim the process while its settings page is open.
        var version by rememberSaveable { mutableStateOf("") }
        var code by rememberSaveable { mutableLongStateOf(0L) }
        val permission = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
            if (app.packageManager.canRequestPackageInstalls()) install(version, code) else fail(R.string.update_cancelled)
        }
        if (stage == Stage.Permission) {
            AlertDialog(
                onDismissRequest = { fail(R.string.update_cancelled) },
                text = { Text(resources.getString(R.string.update_permission)) },
                confirmButton = {
                    TextButton(onClick = {
                        try {
                            val update = found ?: return@TextButton
                            version = update.version
                            code = update.versionCode
                            val uri = Uri.parse("package:${app.packageName}")
                            permission.launch(Intent(android.provider.Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, uri))
                        } catch (_: Exception) { fail(R.string.update_failed) }
                    }) { Text(resources.getString(R.string.settings)) }
                },
                dismissButton = { TextButton(onClick = { fail(R.string.update_cancelled) }) { Text(resources.getString(R.string.cancel)) } },
            )
        }
        // Some makers' installers say nothing when swiped away, which would leave no way to try again.
        val installer = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
            scope.launch {
                delay(10_000)
                if (stage == Stage.Installing) stage = Stage.Idle
            }
        }
        LaunchedEffect(confirmation, appVisible) {
            val intent = confirmation ?: return@LaunchedEffect
            if (appVisible) {
                confirmation = null
                try {
                    Mobile.saveSession()
                    installer.launch(intent)
                } catch (_: Exception) { fail(R.string.update_failed) }
            }
        }
    }

    @Composable
    fun Rows() {
        val vc = LocalVinylColors.current
        Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp).padding(bottom = 16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                val release = found
                val status = when {
                    stage == Stage.Checking -> resources.getString(R.string.update_checking)
                    release != null -> resources.getString(R.string.update_available, release.version)
                    checked != 0L -> resources.getString(R.string.update_latest)
                    else -> resources.getString(R.string.update_never)
                }
                Column(Modifier.weight(1f)) {
                    Text(status, color = vc.textPrimary, fontSize = 15.sp)
                    if (checked != 0L) {
                        val date = DateFormat.getDateTimeInstance(DateFormat.SHORT, DateFormat.SHORT, Settings.locale).format(Date(checked))
                        Text(resources.getString(R.string.update_checked, date), color = vc.textSecondary, fontSize = 12.sp)
                    }
                }
                TextButton(onClick = { check(true) }, enabled = stage == Stage.Idle) { Text(resources.getString(R.string.update_check)) }
            }
            if (error != 0) Text(resources.getString(error), color = MaterialTheme.colorScheme.error)
            found?.let { update ->
                when (stage) {
                    Stage.Downloading -> {
                        LinearProgressIndicator(progress = { percent / 100f }, modifier = Modifier.fillMaxWidth())
                        TextButton(onClick = {
                            download?.cancel()
                            download = null
                        }) { Text("${resources.getString(R.string.cancel)} · $percent%") }
                    }
                    Stage.Installing, Stage.Permission -> Text(resources.getString(R.string.update_installing), color = vc.textSecondary)
                    else -> Button(onClick = { fetch(update) }, enabled = stage == Stage.Idle) {
                        Text(resources.getString(if (error == 0) R.string.update_install else R.string.retry))
                    }
                }
                Text(update.notes, color = vc.textSecondary, fontSize = 14.sp, lineHeight = 20.sp)
            }
            Row(Modifier.fillMaxWidth().padding(top = 12.dp).toggleable(automatic, role = Role.Switch) {
                automatic = it
                prefs.edit { putBoolean("auto", automatic) }
            }, verticalAlignment = Alignment.CenterVertically) {
                Text(resources.getString(R.string.update_auto), Modifier.weight(1f), color = vc.textPrimary)
                Switch(checked = automatic, onCheckedChange = null)
            }
            Text(resources.getString(R.string.update_hint), color = vc.textSecondary, fontSize = 13.sp)
        }
    }
}

class UpdateResult : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = Updates.result(intent)
}

@Composable
internal fun BoxScope.UpdateDot() {
    if (Updates.available) {
        Box(Modifier.align(Alignment.TopEnd).padding(4.dp).size(9.dp).background(LocalVinylColors.current.accent, CircleShape))
    }
}
