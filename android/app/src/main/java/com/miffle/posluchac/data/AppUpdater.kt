package com.miffle.posluchac.data

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.util.concurrent.TimeUnit

@Serializable
data class GitHubAsset(
    val name: String = "",
    @SerialName("browser_download_url") val downloadUrl: String = "",
    val size: Long = 0L
)

@Serializable
data class GitHubRelease(
    @SerialName("tag_name") val tagName: String = "",
    val body: String = "",
    val draft: Boolean = false,
    val prerelease: Boolean = false,
    val assets: List<GitHubAsset> = emptyList()
)

data class AppUpdateInfo(
    val currentVersion: String,
    val latestVersion: String,
    val hasUpdate: Boolean,
    val releaseNotes: String,
    val downloadUrl: String,
    val assetName: String,
    val assetSize: Long = 0L
)

object AppUpdater {
    private const val RELEASES_LATEST_API = "https://api.github.com/repos/Miffle/Posluchac/releases/latest"
    private const val RELEASES_LIST_API = "https://api.github.com/repos/Miffle/Posluchac/releases?per_page=10"
    private val json = Json { ignoreUnknownKeys = true }
    private val client = OkHttpClient.Builder()
        .connectTimeout(8, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .build()

    fun getCurrentVersion(context: Context): String {
        return runCatching {
            @Suppress("DEPRECATION")
            val info = context.packageManager.getPackageInfo(context.packageName, 0)
            info.versionName?.trimStart('v') ?: "1.5.0"
        }.getOrDefault("1.5.0")
    }

    suspend fun checkForUpdates(context: Context, includePrerelease: Boolean = false): Result<AppUpdateInfo> = withContext(Dispatchers.IO) {
        runCatching {
            val current = getCurrentVersion(context)
            val targetUrl = if (includePrerelease) RELEASES_LIST_API else RELEASES_LATEST_API
            val req = Request.Builder()
                .url(targetUrl)
                .header("Accept", "application/vnd.github+json")
                .header("User-Agent", "Posluchac-Android/$current")
                .get()
                .build()

            client.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) error("GitHub API HTTP ${resp.code}")
                val raw = resp.body?.string() ?: error("Пустой ответ GitHub")
                val release = if (includePrerelease) {
                    json.decodeFromString<List<GitHubRelease>>(raw)
                        .firstOrNull { !it.draft }
                        ?: error("Релизы не найдены")
                } else {
                    json.decodeFromString<GitHubRelease>(raw)
                }
                val latest = release.tagName.trimStart('v', 'V').trim()

                val apkAssets = release.assets.filter { it.name.endsWith(".apk", ignoreCase = true) }
                val primaryAbi = Build.SUPPORTED_ABIS.firstOrNull().orEmpty()
                val chosenAsset = apkAssets.firstOrNull { primaryAbi.isNotBlank() && it.name.contains(primaryAbi, ignoreCase = true) }
                    ?: apkAssets.firstOrNull { it.name.contains("universal", ignoreCase = true) }
                    ?: apkAssets.firstOrNull()

                val hasUpdate = isNewerVersion(latest, current) && chosenAsset != null

                AppUpdateInfo(
                    currentVersion = current,
                    latestVersion = latest,
                    hasUpdate = hasUpdate,
                    releaseNotes = release.body,
                    downloadUrl = chosenAsset?.downloadUrl.orEmpty(),
                    assetName = chosenAsset?.name.orEmpty(),
                    assetSize = chosenAsset?.size ?: 0L
                )
            }
        }
    }

    suspend fun downloadApk(
        context: Context,
        downloadUrl: String,
        assetName: String,
        expectedSize: Long,
        onProgress: (Float) -> Unit
    ): Result<File> = withContext(Dispatchers.IO) {
        runCatching {
            val updatesDir = File(context.cacheDir, "updates").apply { mkdirs() }
            val safeFileName = assetName.ifBlank { "Posluchac-update.apk" }
            val outFile = File(updatesDir, safeFileName)

            // Reuse already-downloaded APK if file size matches GitHub asset size
            if (outFile.exists() && expectedSize > 0L && outFile.length() == expectedSize) {
                onProgress(1f)
                return@runCatching outFile
            }

            // Clean up older cached APKs
            updatesDir.listFiles()?.forEach { f ->
                if (f.name != safeFileName) f.delete()
            }

            val req = Request.Builder()
                .url(downloadUrl)
                .header("User-Agent", "Posluchac-Android/${getCurrentVersion(context)}")
                .get()
                .build()

            client.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) error("Ошибка скачивания HTTP ${resp.code}")
                val body = resp.body ?: error("Пустой файл обновления")
                val total = body.contentLength()

                body.byteStream().use { input ->
                    outFile.outputStream().use { output ->
                        val buf = ByteArray(16 * 1024)
                        var downloaded = 0L
                        while (true) {
                            val read = input.read(buf)
                            if (read <= 0) break
                            output.write(buf, 0, read)
                            downloaded += read
                            if (total > 0L) {
                                onProgress((downloaded.toFloat() / total.toFloat()).coerceIn(0f, 1f))
                            }
                        }
                    }
                }
            }
            outFile
        }
    }

    fun installApk(context: Context, apkFile: File): Boolean {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
            !context.packageManager.canRequestPackageInstalls()
        ) {
            val permIntent = Intent(
                Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                Uri.parse("package:${context.packageName}")
            ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            context.startActivity(permIntent)
            return false
        }

        val uri = FileProvider.getUriForFile(
            context,
            "${context.packageName}.fileprovider",
            apkFile
        )
        val installIntent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, "application/vnd.android.package-archive")
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        context.startActivity(installIntent)
        return true
    }

    internal fun isNewerVersion(latest: String, current: String): Boolean {
        val lClean = latest.trim().trimStart('v', 'V')
        val cClean = current.trim().trimStart('v', 'V')

        val lParts = lClean.substringBefore('-').split('.').map { it.toIntOrNull() ?: 0 }
        val cParts = cClean.substringBefore('-').split('.').map { it.toIntOrNull() ?: 0 }
        val maxLen = maxOf(lParts.size, cParts.size)
        for (i in 0 until maxLen) {
            val l = lParts.getOrElse(i) { 0 }
            val c = cParts.getOrElse(i) { 0 }
            if (l > c) return true
            if (l < c) return false
        }

        val lPre = lClean.substringAfter('-', "").trim()
        val cPre = cClean.substringAfter('-', "").trim()
        if (lPre.isEmpty() && cPre.isNotEmpty()) return true
        if (lPre.isNotEmpty() && cPre.isEmpty()) return false
        if (lPre.isNotEmpty() && cPre.isNotEmpty()) {
            return comparePrerelease(lPre, cPre) > 0
        }
        return false
    }

    private fun comparePrerelease(a: String, b: String): Int {
        val aParts = a.lowercase().split('.')
        val bParts = b.lowercase().split('.')
        val maxLen = maxOf(aParts.size, bParts.size)
        for (i in 0 until maxLen) {
            if (i >= aParts.size) return -1
            if (i >= bParts.size) return 1
            val ap = aParts[i]
            val bp = bParts[i]
            val ai = ap.toIntOrNull()
            val bi = bp.toIntOrNull()
            if (ai != null && bi != null) {
                if (ai != bi) return ai.compareTo(bi)
            } else if (ap != bp) {
                return ap.compareTo(bp)
            }
        }
        return 0
    }
}
