package com.miffle.posluchac.data

import kotlinx.serialization.Serializable

@Serializable
data class DiscoveredHost(
    val app: String = "Posluchac",
    val name: String = "",
    val version: String = "",
    val port: Int = 8765,
    val pinRequired: Boolean = true,
    val ip: String = ""
)

@Serializable
data class RemoteTrackInfo(
    val title: String = "",
    val artist: String = "",
    val album: String = "",
    val fileName: String = "",
    val filePath: String = "",
    val infoHash: String = "",
    val coverPath: String = ""
)

@Serializable
data class RemoteStatus(
    val state: String = "stopped",
    val track: RemoteTrackInfo? = null,
    val positionSec: Double = 0.0,
    val durationSec: Double = 0.0,
    val volume: Double = 0.8,
    val host: String = ""
)

@Serializable
data class PlaylistSummary(
    val id: Long = 0,
    val name: String = "",
    val createdAt: String = "",
    val trackCount: Int = 0
)

@Serializable
data class PcTrack(
    val id: Long = 0,
    val infoHash: String = "",
    val filePath: String = "",
    val fileName: String = "",
    val title: String = "",
    val artist: String = "",
    val album: String = "",
    val year: Int = 0,
    val genre: String = "",
    val durationSec: Double = 0.0,
    val sizeBytes: Long = 0,
    val coverPath: String = ""
)

@Serializable
data class LocalTrack(
    val id: String,
    val title: String,
    val artist: String,
    val album: String = "",
    val durationSec: Double = 0.0,
    val localPath: String,
    val coverPath: String = "",
    val source: String = "pc_sync", // pc_sync | torrent | local
    val isFavourite: Boolean = false
)

@Serializable
data class LocalPlaylist(
    val name: String,
    val trackIds: List<String> = emptyList()
)

@Serializable
data class LocalLibraryIndex(
    val tracks: List<LocalTrack> = emptyList(),
    val playlists: List<LocalPlaylist> = emptyList()
)

@Serializable
data class SearchResult(
    val title: String = "",
    val magnetUri: String = "",
    val source: String = "",
    val category: String = "",
    val seeders: Int = 0,
    val leechers: Int = 0,
    val size: String = "",
    val infoHash: String = ""
)

@Serializable
data class SourceItem(
    val id: Long = 0,
    val name: String = "",
    val url: String = "",
    val itemCount: Int = 0
)

@Serializable
data class CacheStats(
    val sizeBytes: Long = 0L,
    val limitMB: Int = 0
)

@Serializable
data class TorrentFile(
    val path: String = "",
    val length: Long = 0
)

@Serializable
data class PendingTorrent(
    val infoHash: String = "",
    val name: String = "",
    val files: List<TorrentFile> = emptyList(),
    val error: String = ""
)

@Serializable
data class DownloadProgress(
    val infoHash: String = "",
    val name: String = "",
    val downloaded: Long = 0,
    val total: Long = 0,
    val percentDone: Double = 0.0,
    val downloadSpeed: Double = 0.0,
    val seeders: Int = 0,
    val peers: Int = 0,
    val state: String = ""
)

@Serializable
data class LyricsResult(
    val found: Boolean = false,
    val artist: String = "",
    val title: String = "",
    val plainLyrics: String = "",
    val syncedLyrics: String = "",
    val instrumental: Boolean = false
)
