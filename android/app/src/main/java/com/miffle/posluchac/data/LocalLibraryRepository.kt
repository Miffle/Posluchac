package com.miffle.posluchac.data

import android.content.Context
import android.media.MediaMetadataRetriever
import android.net.Uri
import android.os.Environment
import androidx.documentfile.provider.DocumentFile
import kotlinx.serialization.json.Json
import java.io.File

class LocalLibraryRepository(private val context: Context) {
    private val json = Json { ignoreUnknownKeys = true; prettyPrint = true }
    private val prefs = context.getSharedPreferences("posluchac_prefs", Context.MODE_PRIVATE)
    private val indexFile: File
        get() = File(context.filesDir, "local_library.json")

    private val audioExtensions = setOf("mp3", "flac", "ogg", "wav", "opus", "m4a", "aac")

    fun getCustomFolderUri(): String? = prefs.getString("custom_music_tree_uri", null)

    fun setCustomFolderUri(uri: Uri?) {
        if (uri == null) {
            prefs.edit().remove("custom_music_tree_uri").apply()
        } else {
            prefs.edit().putString("custom_music_tree_uri", uri.toString()).apply()
        }
    }

    fun loadCachedFast(): LocalLibraryIndex {
        return readRawIndex()
    }

    private fun readRawIndex(): LocalLibraryIndex {
        return runCatching {
            if (indexFile.exists()) {
                json.decodeFromString<LocalLibraryIndex>(indexFile.readText())
            } else {
                LocalLibraryIndex()
            }
        }.getOrDefault(LocalLibraryIndex())
    }

    private fun trackExists(localPath: String): Boolean {
        return if (localPath.startsWith("content://")) {
            runCatching {
                DocumentFile.fromSingleUri(context, Uri.parse(localPath))?.exists() == true
            }.getOrDefault(false)
        } else {
            File(localPath).exists()
        }
    }

    private fun normalizePath(localPath: String): String {
        return if (localPath.startsWith("content://")) {
            localPath
        } else {
            runCatching { File(localPath).canonicalPath }.getOrDefault(localPath)
        }
    }

    @Synchronized
    fun load(): LocalLibraryIndex {
        val indexed = readRawIndex()

        // Keep valid indexed tracks and deduplicate by normalized path (preferring pc_sync over file_)
        val byPath = linkedMapOf<String, LocalTrack>()
        indexed.tracks
            .filter { trackExists(it.localPath) }
            .sortedBy { if (it.id.startsWith("pc_")) 0 else 1 }
            .forEach { rawTrack ->
                val norm = normalizePath(rawTrack.localPath)
                if (norm !in byPath) {
                    val t = if (rawTrack.coverPath.isBlank() || !File(rawTrack.coverPath).exists()) {
                        backfillCover(rawTrack)
                    } else {
                        rawTrack
                    }
                    byPath[norm] = t
                }
            }

        val validTracks = byPath.values.toMutableList()
        val knownPaths = byPath.keys.toHashSet()
        val knownFileNames = validTracks.map {
            if (it.localPath.startsWith("content://")) {
                DocumentFile.fromSingleUri(context, Uri.parse(it.localPath))?.name.orEmpty()
            } else {
                File(it.localPath).name
            }
        }.toHashSet()

        // 1. Scan default app music folder
        val musicDir = File(
            context.getExternalFilesDir(Environment.DIRECTORY_MUSIC) ?: context.filesDir,
            "Posluchac"
        )
        if (musicDir.exists()) {
            musicDir.walkTopDown()
                .filter { it.isFile && it.extension.lowercase() in audioExtensions }
                .forEach { f ->
                    val norm = normalizePath(f.absolutePath)
                    if (norm !in knownPaths) {
                        validTracks.add(extractFileTrack(f))
                        knownPaths.add(norm)
                        knownFileNames.add(f.name)
                    }
                }
        }

        // 2. Scan user-selected custom SAF folder if configured
        val treeUriStr = getCustomFolderUri()
        if (!treeUriStr.isNullOrBlank()) {
            runCatching {
                val treeUri = Uri.parse(treeUriStr)
                val rootDoc = DocumentFile.fromTreeUri(context, treeUri)
                if (rootDoc != null && rootDoc.exists()) {
                    scanDocumentTree(rootDoc, validTracks, knownPaths, knownFileNames)
                }
            }
        }

        // Prune synced playlists whose tracks were deleted from disk
        val validTrackIds = validTracks.map { it.id }.toHashSet()
        val validPlaylists = indexed.playlists
            .map { pl -> pl.copy(trackIds = pl.trackIds.filter { it in validTrackIds }) }
            .filter { it.trackIds.isNotEmpty() }

        val cleaned = indexed.copy(tracks = validTracks, playlists = validPlaylists)
        runCatching {
            indexFile.writeText(json.encodeToString(LocalLibraryIndex.serializer(), cleaned))
        }
        return cleaned
    }

    private fun scanDocumentTree(
        dir: DocumentFile,
        out: MutableList<LocalTrack>,
        knownPaths: MutableSet<String>,
        knownFileNames: MutableSet<String>
    ) {
        for (doc in dir.listFiles()) {
            if (doc.isDirectory) {
                scanDocumentTree(doc, out, knownPaths, knownFileNames)
            } else if (doc.isFile) {
                val name = doc.name ?: continue
                val ext = name.substringAfterLast('.', "").lowercase()
                if (ext !in audioExtensions) continue
                val uriStr = doc.uri.toString()
                if (uriStr in knownPaths || name in knownFileNames) continue

                out.add(extractDocumentTrack(doc.uri, name))
                knownPaths.add(uriStr)
                knownFileNames.add(name)
            }
        }
    }

    private fun backfillCover(track: LocalTrack): LocalTrack {
        var coverPath = ""
        runCatching {
            val mmr = MediaMetadataRetriever()
            if (track.localPath.startsWith("content://")) {
                mmr.setDataSource(context, Uri.parse(track.localPath))
            } else {
                mmr.setDataSource(track.localPath)
            }
            coverPath = saveEmbeddedCover(mmr, track.localPath)
            mmr.release()
        }
        return if (coverPath.isNotBlank()) track.copy(coverPath = coverPath) else track
    }

    private fun saveEmbeddedCover(mmr: MediaMetadataRetriever, key: String): String {
        val pic = runCatching { mmr.embeddedPicture }.getOrNull() ?: return ""
        if (pic.isEmpty()) return ""
        val coversDir = File(context.filesDir, "covers").apply { mkdirs() }
        val coverFile = File(coversDir, "local_${key.hashCode()}.jpg")
        if (!coverFile.exists() || coverFile.length() == 0L) {
            runCatching { coverFile.writeBytes(pic) }
        }
        return if (coverFile.exists() && coverFile.length() > 0L) coverFile.absolutePath else ""
    }

    private fun extractFileTrack(file: File): LocalTrack {
        var title = file.nameWithoutExtension
        var artist = file.parentFile?.name?.takeIf { it != "Posluchac" } ?: ""
        var album = ""
        var durationSec = 0.0
        var coverPath = ""

        runCatching {
            val mmr = MediaMetadataRetriever()
            mmr.setDataSource(file.absolutePath)
            mmr.extractMetadata(MediaMetadataRetriever.METADATA_KEY_TITLE)?.takeIf { it.isNotBlank() }?.let { title = it }
            mmr.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ARTIST)?.takeIf { it.isNotBlank() }?.let { artist = it }
            mmr.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ALBUM)?.takeIf { it.isNotBlank() }?.let { album = it }
            mmr.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)?.toLongOrNull()?.let { durationSec = it / 1000.0 }
            coverPath = saveEmbeddedCover(mmr, file.absolutePath)
            mmr.release()
        }

        return LocalTrack(
            id = "file_${file.absolutePath.hashCode()}",
            title = title,
            artist = artist,
            album = album,
            durationSec = durationSec,
            localPath = file.absolutePath,
            coverPath = coverPath,
            source = "local"
        )
    }

    fun buildTrackFromUri(uri: Uri): LocalTrack {
        val docName = DocumentFile.fromSingleUri(context, uri)?.name
            ?: uri.lastPathSegment
            ?: "Audio"
        return extractDocumentTrack(uri, docName)
    }

    /**
     * Moves completed audio files from Go's torrent export staging folder into the user's
     * selected SAF folder (or Music/Posluchac) organized by Artist subfolder, and indexes them.
     * Returns true if at least one new file was imported.
     */
    fun importTorrentStagingFiles(stagingDir: File): Boolean {
        if (!stagingDir.exists()) return false
        val files = stagingDir.walkTopDown()
            .filter { it.isFile && it.extension.lowercase() in audioExtensions && it.length() > 0L }
            .toList()
        if (files.isEmpty()) return false

        val customTreeUri = getCustomFolderUri()
        var importedAny = false

        for (srcFile in files) {
            val extracted = extractFileTrack(srcFile)
            val artistDirName = extracted.artist.ifBlank { "Unknown Artist" }
                .replace(Regex("[\\\\/:*?\"<>|]"), "_")
                .trim()
                .ifBlank { "Unknown Artist" }
            val safeFileName = srcFile.name.replace(Regex("[\\\\/:*?\"<>|]"), "_")

            var finalPath: String? = null
            if (!customTreeUri.isNullOrBlank()) {
                runCatching {
                    val treeUri = Uri.parse(customTreeUri)
                    val rootDoc = DocumentFile.fromTreeUri(context, treeUri) ?: return@runCatching
                    val artistDoc = rootDoc.listFiles().firstOrNull {
                        it.isDirectory && it.name.equals(artistDirName, ignoreCase = true)
                    } ?: rootDoc.createDirectory(artistDirName) ?: return@runCatching
                    val existing = artistDoc.findFile(safeFileName)
                    val destDoc = existing ?: artistDoc.createFile("audio/*", safeFileName) ?: return@runCatching
                    if (existing == null || existing.length() == 0L) {
                        context.contentResolver.openOutputStream(destDoc.uri)?.use { out ->
                            srcFile.inputStream().use { input -> input.copyTo(out) }
                        }
                    }
                    finalPath = destDoc.uri.toString()
                }
            } else {
                val musicRoot = File(
                    context.getExternalFilesDir(Environment.DIRECTORY_MUSIC) ?: context.filesDir,
                    "Posluchac"
                )
                val artistDir = File(musicRoot, artistDirName).apply { mkdirs() }
                val destFile = File(artistDir, safeFileName)
                if (!destFile.exists() || destFile.length() == 0L) {
                    runCatching { srcFile.copyTo(destFile, overwrite = true) }
                }
                if (destFile.exists() && destFile.length() > 0L) {
                    finalPath = destFile.absolutePath
                }
            }

            if (finalPath != null) {
                val savedTrack = extracted.copy(
                    id = "tor_${finalPath.hashCode()}",
                    localPath = finalPath!!,
                    source = "torrent"
                )
                saveSyncedTrack(savedTrack)
                runCatching { srcFile.delete() }
                importedAny = true
            }
        }
        return importedAny
    }

    private fun extractDocumentTrack(uri: Uri, fileName: String): LocalTrack {
        var title = fileName.substringBeforeLast('.')
        var artist = ""
        var album = ""
        var durationSec = 0.0
        var coverPath = ""

        runCatching {
            val mmr = MediaMetadataRetriever()
            mmr.setDataSource(context, uri)
            mmr.extractMetadata(MediaMetadataRetriever.METADATA_KEY_TITLE)?.takeIf { it.isNotBlank() }?.let { title = it }
            mmr.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ARTIST)?.takeIf { it.isNotBlank() }?.let { artist = it }
            mmr.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ALBUM)?.takeIf { it.isNotBlank() }?.let { album = it }
            mmr.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)?.toLongOrNull()?.let { durationSec = it / 1000.0 }
            coverPath = saveEmbeddedCover(mmr, uri.toString())
            mmr.release()
        }

        return LocalTrack(
            id = "doc_${uri.toString().hashCode()}",
            title = title,
            artist = artist,
            album = album,
            durationSec = durationSec,
            localPath = uri.toString(),
            coverPath = coverPath,
            source = "local"
        )
    }

    @Synchronized
    fun saveSyncedPlaylist(playlistName: String, tracks: List<LocalTrack>): LocalLibraryIndex {
        // Read raw index directly without scanning folder to avoid creating duplicate file_* entries
        val current = readRawIndex()
        val syncedPaths = tracks.map { normalizePath(it.localPath) }.toHashSet()

        val trackMap = current.tracks
            .filter { normalizePath(it.localPath) !in syncedPaths }
            .associateBy { it.id }
            .toMutableMap()
        tracks.forEach { trackMap[it.id] = it }

        val updatedPlaylists = current.playlists.filterNot { it.name == playlistName }.toMutableList()
        updatedPlaylists.add(LocalPlaylist(name = playlistName, trackIds = tracks.map { it.id }))

        val next = LocalLibraryIndex(
            tracks = trackMap.values.toList(),
            playlists = updatedPlaylists
        )
        runCatching {
            indexFile.writeText(json.encodeToString(LocalLibraryIndex.serializer(), next))
        }
        return next
    }

    @Synchronized
    fun saveSyncedTrack(track: LocalTrack): LocalLibraryIndex {
        val current = readRawIndex()
        val norm = normalizePath(track.localPath)
        val trackMap = current.tracks
            .filter { normalizePath(it.localPath) != norm }
            .associateBy { it.id }
            .toMutableMap()
        trackMap[track.id] = track

        val next = current.copy(tracks = trackMap.values.toList())
        runCatching {
            indexFile.writeText(json.encodeToString(LocalLibraryIndex.serializer(), next))
        }
        return next
    }

    @Synchronized
    fun toggleFavourite(trackId: String): LocalLibraryIndex {
        val current = readRawIndex()
        val updated = current.tracks.map { t ->
            if (t.id == trackId) t.copy(isFavourite = !t.isFavourite) else t
        }
        val next = current.copy(tracks = updated)
        runCatching {
            indexFile.writeText(json.encodeToString(LocalLibraryIndex.serializer(), next))
        }
        return next
    }

    @Synchronized
    fun updateTrackMetadata(trackId: String, title: String, artist: String, album: String): LocalLibraryIndex {
        val current = readRawIndex()
        val byPath = linkedMapOf<String, LocalTrack>()
        for (t in current.tracks) {
            val updated = if (t.id == trackId) {
                t.copy(
                    title = title.trim().ifBlank { t.title },
                    artist = artist.trim(),
                    album = album.trim()
                )
            } else t
            val norm = normalizePath(updated.localPath)
            if (norm !in byPath || updated.id == trackId) {
                byPath[norm] = updated
            }
        }
        val next = current.copy(tracks = byPath.values.toList())
        runCatching {
            indexFile.writeText(json.encodeToString(LocalLibraryIndex.serializer(), next))
        }
        return next
    }

    @Synchronized
    fun deleteTrack(trackId: String, deleteFile: Boolean): LocalLibraryIndex {
        val current = readRawIndex()
        val target = current.tracks.find { it.id == trackId }
        if (deleteFile && target != null) {
            runCatching {
                if (target.localPath.startsWith("content://")) {
                    DocumentFile.fromSingleUri(context, Uri.parse(target.localPath))?.delete()
                } else {
                    File(target.localPath).delete()
                }
            }
        }
        val remainingTracks = current.tracks.filterNot { it.id == trackId }
        val validIds = remainingTracks.map { it.id }.toHashSet()
        val remainingPlaylists = current.playlists
            .map { pl -> pl.copy(trackIds = pl.trackIds.filter { it in validIds }) }
            .filter { it.trackIds.isNotEmpty() }

        val next = current.copy(tracks = remainingTracks, playlists = remainingPlaylists)
        runCatching {
            indexFile.writeText(json.encodeToString(LocalLibraryIndex.serializer(), next))
        }
        return next
    }

    @Synchronized
    fun createPlaylist(name: String): LocalLibraryIndex {
        val trimmed = name.trim()
        if (trimmed.isBlank()) return readRawIndex()
        val current = readRawIndex()
        if (current.playlists.any { it.name.equals(trimmed, ignoreCase = true) }) return current
        val next = current.copy(playlists = current.playlists + LocalPlaylist(name = trimmed))
        runCatching {
            indexFile.writeText(json.encodeToString(LocalLibraryIndex.serializer(), next))
        }
        return next
    }

    @Synchronized
    fun addTrackToPlaylist(playlistName: String, trackId: String): LocalLibraryIndex {
        val current = readRawIndex()
        val updated = current.playlists.map { pl ->
            if (pl.name == playlistName && trackId !in pl.trackIds) {
                pl.copy(trackIds = pl.trackIds + trackId)
            } else pl
        }
        val next = current.copy(playlists = updated)
        runCatching {
            indexFile.writeText(json.encodeToString(LocalLibraryIndex.serializer(), next))
        }
        return next
    }
}
