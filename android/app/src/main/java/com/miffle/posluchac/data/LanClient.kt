package com.miffle.posluchac.data

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.Environment
import androidx.documentfile.provider.DocumentFile
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.io.File
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.SocketTimeoutException
import java.net.URLEncoder
import java.util.concurrent.TimeUnit

object LanClient {
    private val json = Json { ignoreUnknownKeys = true; coerceInputValues = true }
    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()

    val httpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(5, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .writeTimeout(15, TimeUnit.SECONDS)
        .pingInterval(10, TimeUnit.SECONDS)
        .build()

    fun isWifiConnected(context: Context): Boolean {
        val cm = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return false
        val network = cm.activeNetwork ?: return false
        val caps = cm.getNetworkCapabilities(network) ?: return false
        return caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) ||
            caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
    }

    suspend fun discoverHosts(timeoutMs: Int = 1200): List<DiscoveredHost> = withContext(Dispatchers.IO) {
        val found = linkedMapOf<String, DiscoveredHost>()
        runCatching {
            DatagramSocket().use { socket ->
                socket.broadcast = true
                socket.soTimeout = timeoutMs
                val probe = "POSLUCHAC_DISCOVER".toByteArray(Charsets.UTF_8)
                val packet = DatagramPacket(
                    probe,
                    probe.size,
                    InetAddress.getByName("255.255.255.255"),
                    8766
                )
                socket.send(packet)

                val buf = ByteArray(1024)
                val deadline = System.currentTimeMillis() + timeoutMs
                while (System.currentTimeMillis() < deadline) {
                    val recv = DatagramPacket(buf, buf.size)
                    try {
                        socket.receive(recv)
                        val body = String(recv.data, 0, recv.length, Charsets.UTF_8)
                        val host = json.decodeFromString<DiscoveredHost>(body)
                        val ip = recv.address.hostAddress ?: continue
                        found[ip] = host.copy(ip = ip)
                    } catch (_: SocketTimeoutException) {
                        break
                    }
                }
            }
        }
        found.values.toList()
    }

    suspend fun ping(host: String, port: Int): DiscoveredHost? = withContext(Dispatchers.IO) {
        runCatching {
            val req = Request.Builder()
                .url("http://$host:$port/api/ping")
                .get()
                .build()
            httpClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) return@runCatching null
                val body = resp.body?.string() ?: return@runCatching null
                json.decodeFromString<DiscoveredHost>(body).copy(ip = host)
            }
        }.getOrNull()
    }

    fun connectWebSocket(
        host: String,
        port: Int,
        pin: String,
        onStatus: (RemoteStatus) -> Unit,
        onClosed: (String?) -> Unit
    ): WebSocket? {
        val req = runCatching {
            val encodedPin = URLEncoder.encode(pin, "UTF-8")
            Request.Builder()
                .url("ws://$host:$port/api/remote/ws?pin=$encodedPin")
                .build()
        }.getOrElse { err ->
            onClosed(err.message ?: "Некорректный адрес ПК")
            return null
        }

        return httpClient.newWebSocket(req, object : WebSocketListener() {
            override fun onMessage(webSocket: WebSocket, text: String) {
                runCatching { json.decodeFromString<RemoteStatus>(text) }
                    .onSuccess(onStatus)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                val msg = if (response?.code == 401) "Неверный PIN-код" else t.message
                onClosed(msg)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                onClosed(reason.ifBlank { null })
            }
        })
    }

    suspend fun postRemoteAction(host: String, port: Int, pin: String, action: String): Boolean =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("http://$host:$port/api/remote/$action")
                    .header("X-Posluchac-Pin", pin)
                    .post("{}".toRequestBody(jsonMediaType))
                    .build()
                httpClient.newCall(req).execute().use { it.isSuccessful }
            }.getOrDefault(false)
        }

    suspend fun seekRemote(host: String, port: Int, pin: String, seconds: Double): Boolean =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("http://$host:$port/api/remote/seek")
                    .header("X-Posluchac-Pin", pin)
                    .post("""{"seconds":$seconds}""".toRequestBody(jsonMediaType))
                    .build()
                httpClient.newCall(req).execute().use { it.isSuccessful }
            }.getOrDefault(false)
        }

    suspend fun setVolumeRemote(host: String, port: Int, pin: String, volume: Double): Boolean =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("http://$host:$port/api/remote/volume")
                    .header("X-Posluchac-Pin", pin)
                    .post("""{"volume":$volume}""".toRequestBody(jsonMediaType))
                    .build()
                httpClient.newCall(req).execute().use { it.isSuccessful }
            }.getOrDefault(false)
        }

    suspend fun fetchRemoteLyrics(host: String, port: Int, pin: String): LyricsResult? =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("http://$host:$port/api/remote/lyrics")
                    .header("X-Posluchac-Pin", pin)
                    .get()
                    .build()
                httpClient.newCall(req).execute().use { resp ->
                    if (!resp.isSuccessful) return@runCatching null
                    val body = resp.body?.string() ?: return@runCatching null
                    json.decodeFromString<LyricsResult>(body)
                }
            }.getOrNull()
        }

    suspend fun fetchPlaylists(host: String, port: Int, pin: String): Result<List<PlaylistSummary>> =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("http://$host:$port/api/sync/playlists")
                    .header("X-Posluchac-Pin", pin)
                    .get()
                    .build()
                httpClient.newCall(req).execute().use { resp ->
                    if (resp.code == 401) error("Неверный PIN-код")
                    if (!resp.isSuccessful) error("HTTP ${resp.code}")
                    val body = resp.body?.string() ?: "[]"
                    json.decodeFromString<List<PlaylistSummary>>(body)
                }
            }
        }

    suspend fun fetchPlaylistTracks(host: String, port: Int, pin: String, playlistId: Long): Result<List<PcTrack>> =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("http://$host:$port/api/sync/playlists/$playlistId/tracks")
                    .header("X-Posluchac-Pin", pin)
                    .get()
                    .build()
                httpClient.newCall(req).execute().use { resp ->
                    if (!resp.isSuccessful) error("HTTP ${resp.code}")
                    val body = resp.body?.string() ?: "[]"
                    json.decodeFromString<List<PcTrack>>(body)
                }
            }
        }

    suspend fun fetchPcLibrary(host: String, port: Int, pin: String): Result<List<PcTrack>> =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("http://$host:$port/api/sync/library")
                    .header("X-Posluchac-Pin", pin)
                    .get()
                    .build()
                httpClient.newCall(req).execute().use { resp ->
                    if (resp.code == 401) error("Неверный PIN-код")
                    if (!resp.isSuccessful) error("HTTP ${resp.code}")
                    val body = resp.body?.string() ?: "[]"
                    json.decodeFromString<List<PcTrack>>(body)
                }
            }
        }

    suspend fun downloadTrackFromPc(
        context: Context,
        host: String,
        port: Int,
        pin: String,
        track: PcTrack,
        customTreeUri: String? = null
    ): Result<LocalTrack> = withContext(Dispatchers.IO) {
        runCatching {
            val safeName = (track.fileName.ifBlank { "${track.id}.mp3" })
                .replace(Regex("[\\\\/:*?\"<>|]"), "_")
            val artistDirName = track.artist.ifBlank { "Unknown Artist" }
                .replace(Regex("[\\\\/:*?\"<>|]"), "_")
                .trim()
                .ifBlank { "Unknown Artist" }
            val targetFileName = "${track.id}_$safeName"

            val localPath: String = if (!customTreeUri.isNullOrBlank()) {
                val treeUri = Uri.parse(customTreeUri)
                val rootDoc = DocumentFile.fromTreeUri(context, treeUri)
                    ?: error("Нет доступа к выбранной папке")
                val artistDoc = rootDoc.listFiles().firstOrNull {
                    it.isDirectory && it.name.equals(artistDirName, ignoreCase = true)
                } ?: rootDoc.createDirectory(artistDirName)
                    ?: error("Не удалось создать папку исполнителя")

                val existing = artistDoc.findFile(targetFileName)
                val destDoc = existing ?: artistDoc.createFile("audio/*", targetFileName)
                    ?: error("Не удалось создать файл в выбранной папке")
                if (existing == null || existing.length() == 0L) {
                    val req = Request.Builder()
                        .url("http://$host:$port/api/sync/tracks/${track.id}/file")
                        .header("X-Posluchac-Pin", pin)
                        .get()
                        .build()
                    httpClient.newCall(req).execute().use { resp ->
                        if (!resp.isSuccessful) error("Download failed: HTTP ${resp.code}")
                        val body = resp.body ?: error("Empty body")
                        context.contentResolver.openOutputStream(destDoc.uri)?.use { out ->
                            body.byteStream().copyTo(out)
                        } ?: error("Не удалось открыть поток записи")
                    }
                }
                destDoc.uri.toString()
            } else {
                val musicRoot = File(
                    context.getExternalFilesDir(Environment.DIRECTORY_MUSIC) ?: context.filesDir,
                    "Posluchac"
                )
                val artistDir = File(musicRoot, artistDirName).apply { mkdirs() }
                val destFile = File(artistDir, targetFileName)

                if (!destFile.exists() || destFile.length() == 0L) {
                    val req = Request.Builder()
                        .url("http://$host:$port/api/sync/tracks/${track.id}/file")
                        .header("X-Posluchac-Pin", pin)
                        .get()
                        .build()
                    httpClient.newCall(req).execute().use { resp ->
                        if (!resp.isSuccessful) error("Download failed: HTTP ${resp.code}")
                        val body = resp.body ?: error("Empty body")
                        destFile.outputStream().use { out ->
                            body.byteStream().copyTo(out)
                        }
                    }
                }
                destFile.absolutePath
            }

            // Best-effort cover download
            var localCoverPath = ""
            if (track.coverPath.isNotBlank()) {
                val coversDir = File(context.filesDir, "covers").apply { mkdirs() }
                val coverFile = File(coversDir, "track_${track.id}.jpg")
                if (!coverFile.exists()) {
                    runCatching {
                        val coverReq = Request.Builder()
                            .url("http://$host:$port/api/sync/tracks/${track.id}/cover")
                            .header("X-Posluchac-Pin", pin)
                            .get()
                            .build()
                        httpClient.newCall(coverReq).execute().use { cResp ->
                            if (cResp.isSuccessful) {
                                cResp.body?.byteStream()?.use { input ->
                                    coverFile.outputStream().use { output -> input.copyTo(output) }
                                }
                            }
                        }
                    }
                }
                if (coverFile.exists() && coverFile.length() > 0L) {
                    localCoverPath = coverFile.absolutePath
                }
            }

            LocalTrack(
                id = "pc_${track.id}",
                title = track.title.ifBlank { safeName.substringBeforeLast('.') },
                artist = track.artist,
                album = track.album,
                durationSec = track.durationSec,
                localPath = localPath,
                coverPath = localCoverPath,
                source = "pc_sync"
            )
        }
    }

    fun buildRemoteCoverUrl(host: String, port: Int, pin: String, coverPath: String): String {
        val encPath = URLEncoder.encode(coverPath, "UTF-8")
        val encPin = URLEncoder.encode(pin, "UTF-8")
        return "http://$host:$port/api/remote/cover?path=$encPath&pin=$encPin"
    }

    private val lyricsCache = mutableMapOf<String, LyricsResult>()
    private val lyricsHttpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(4, TimeUnit.SECONDS)
        .readTimeout(6, TimeUnit.SECONDS)
        .callTimeout(8, TimeUnit.SECONDS)
        .build()

    suspend fun fetchLrclibLyrics(
        artist: String,
        title: String,
        album: String,
        durationSec: Double
    ): LyricsResult = withContext(Dispatchers.IO) {
        if (title.isBlank()) return@withContext LyricsResult(found = false)
        val cacheKey = "${artist.lowercase()}|${title.lowercase()}|${album.lowercase()}"
        lyricsCache[cacheKey]?.let { return@withContext it }

        val res = runCatching {
            val qArtist = URLEncoder.encode(artist, "UTF-8")
            val qTitle = URLEncoder.encode(title, "UTF-8")
            val qAlbum = URLEncoder.encode(album, "UTF-8")
            val durPart = if (durationSec > 0) "&duration=${durationSec.toInt()}" else ""
            val url = "https://lrclib.net/api/get?artist_name=$qArtist&track_name=$qTitle&album_name=$qAlbum$durPart"
            val req = Request.Builder()
                .url(url)
                .header("User-Agent", "Posluchac-Android/1.4.2")
                .get()
                .build()
            lyricsHttpClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) return@runCatching LyricsResult(found = false)
                val body = resp.body?.string() ?: return@runCatching LyricsResult(found = false)
                val parsed = json.decodeFromString<LyricsResult>(body)
                parsed.copy(found = parsed.plainLyrics.isNotBlank() || parsed.syncedLyrics.isNotBlank() || parsed.instrumental)
            }
        }.getOrDefault(LyricsResult(found = false))

        lyricsCache[cacheKey] = res
        res
    }
}
