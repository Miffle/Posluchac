package com.miffle.posluchac.ui

import android.app.Application
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Environment
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.miffle.posluchac.data.AppUpdateInfo
import com.miffle.posluchac.data.AppUpdater
import com.miffle.posluchac.data.DiscoveredHost
import com.miffle.posluchac.data.DownloadProgress
import com.miffle.posluchac.data.GoCoreBridge
import com.miffle.posluchac.data.LanClient
import com.miffle.posluchac.data.LocalLibraryIndex
import com.miffle.posluchac.data.LocalLibraryRepository
import com.miffle.posluchac.data.LocalPlaylist
import com.miffle.posluchac.data.LocalTrack
import com.miffle.posluchac.data.LyricsResult
import com.miffle.posluchac.data.PcTrack
import com.miffle.posluchac.data.PendingTorrent
import com.miffle.posluchac.data.PlaylistSummary
import com.miffle.posluchac.data.RemoteStatus
import com.miffle.posluchac.data.SearchResult
import com.miffle.posluchac.data.SourceItem
import com.miffle.posluchac.player.LocalPlayerController
import com.miffle.posluchac.player.LocalPlayerState
import com.miffle.posluchac.player.RemoteSessionBridge
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

class MainViewModel(application: Application) : AndroidViewModel(application) {
    private val prefs = application.getSharedPreferences("posluchac_prefs", Context.MODE_PRIVATE)
    private val libraryRepo = LocalLibraryRepository(application)
    val localPlayer = LocalPlayerController(application)

    // LAN connection state
    private val _host = MutableStateFlow(prefs.getString("lan_host", "") ?: "")
    val host: StateFlow<String> = _host.asStateFlow()

    private val _port = MutableStateFlow(prefs.getInt("lan_port", 8765))
    val port: StateFlow<Int> = _port.asStateFlow()

    private val _pin = MutableStateFlow(prefs.getString("lan_pin", "") ?: "")
    val pin: StateFlow<String> = _pin.asStateFlow()

    private val _discoveredHosts = MutableStateFlow<List<DiscoveredHost>>(emptyList())
    val discoveredHosts: StateFlow<List<DiscoveredHost>> = _discoveredHosts.asStateFlow()

    private val _isDiscovering = MutableStateFlow(false)
    val isDiscovering: StateFlow<Boolean> = _isDiscovering.asStateFlow()

    val isConnected: StateFlow<Boolean> = RemoteSessionBridge.isConnected
    val connectionError: StateFlow<String?> = RemoteSessionBridge.connectionError
    val remoteStatus: StateFlow<RemoteStatus> = RemoteSessionBridge.remoteStatus

    private val _remoteLyrics = MutableStateFlow<LyricsResult?>(null)
    val remoteLyrics: StateFlow<LyricsResult?> = _remoteLyrics.asStateFlow()

    // PC Sync state
    private val _pcPlaylists = MutableStateFlow<List<PlaylistSummary>>(emptyList())
    val pcPlaylists: StateFlow<List<PlaylistSummary>> = _pcPlaylists.asStateFlow()

    private val _pcLibrary = MutableStateFlow<List<PcTrack>>(emptyList())
    val pcLibrary: StateFlow<List<PcTrack>> = _pcLibrary.asStateFlow()

    private val _syncMessage = MutableStateFlow<String?>(null)
    val syncMessage: StateFlow<String?> = _syncMessage.asStateFlow()

    private val _syncProgress = MutableStateFlow<Float?>(null)
    val syncProgress: StateFlow<Float?> = _syncProgress.asStateFlow()

    private val _queuedTrackIds = MutableStateFlow<Set<String>>(emptySet())
    val queuedTrackIds: StateFlow<Set<String>> = _queuedTrackIds.asStateFlow()

    private val downloadChannel = Channel<PcTrack>(Channel.UNLIMITED)

    // Local Library & Custom Folder state
    private val _localLibrary = MutableStateFlow(LocalLibraryIndex())
    val localLibrary: StateFlow<LocalLibraryIndex> = _localLibrary.asStateFlow()

    private val _customFolderUri = MutableStateFlow(libraryRepo.getCustomFolderUri())
    val customFolderUri: StateFlow<String?> = _customFolderUri.asStateFlow()

    private val _isIndexingLibrary = MutableStateFlow(false)
    val isIndexingLibrary: StateFlow<Boolean> = _isIndexingLibrary.asStateFlow()

    private val _showFullPlayer = MutableStateFlow(false)
    val showFullPlayer: StateFlow<Boolean> = _showFullPlayer.asStateFlow()

    private val _localLyrics = MutableStateFlow<LyricsResult?>(null)
    val localLyrics: StateFlow<LyricsResult?> = _localLyrics.asStateFlow()

    private val _isLoadingLyrics = MutableStateFlow(false)
    val isLoadingLyrics: StateFlow<Boolean> = _isLoadingLyrics.asStateFlow()

    val localPlayerState: StateFlow<LocalPlayerState> = localPlayer.state

    // Go Core (Search & Torrents)
    val goCoreAvailable: Boolean = GoCoreBridge.isAvailable
    private val _searchResults = MutableStateFlow<List<SearchResult>>(emptyList())
    val searchResults: StateFlow<List<SearchResult>> = _searchResults.asStateFlow()

    private val _isSearching = MutableStateFlow(false)
    val isSearching: StateFlow<Boolean> = _isSearching.asStateFlow()

    private val _isInspectingTorrent = MutableStateFlow(false)
    val isInspectingTorrent: StateFlow<Boolean> = _isInspectingTorrent.asStateFlow()

    private val _sources = MutableStateFlow<List<SourceItem>>(emptyList())
    val sources: StateFlow<List<SourceItem>> = _sources.asStateFlow()

    private val _pendingTorrent = MutableStateFlow<PendingTorrent?>(null)
    val pendingTorrent: StateFlow<PendingTorrent?> = _pendingTorrent.asStateFlow()

    private val _downloads = MutableStateFlow<List<DownloadProgress>>(emptyList())
    val downloads: StateFlow<List<DownloadProgress>> = _downloads.asStateFlow()

    private val _wifiWarningPending = MutableStateFlow<Pair<String, List<String>>?>(null)
    val wifiWarningPending: StateFlow<Pair<String, List<String>>?> = _wifiWarningPending.asStateFlow()

    // App Auto-Updater state
    private val _updateInfo = MutableStateFlow<AppUpdateInfo?>(null)
    val updateInfo: StateFlow<AppUpdateInfo?> = _updateInfo.asStateFlow()

    private val _isCheckingUpdate = MutableStateFlow(false)
    val isCheckingUpdate: StateFlow<Boolean> = _isCheckingUpdate.asStateFlow()

    private val prefs = app.getSharedPreferences("posluchac_prefs", android.content.Context.MODE_PRIVATE)
    private val _betaUpdatesEnabled = MutableStateFlow(prefs.getBoolean("beta_updates_enabled", false))
    val betaUpdatesEnabled: StateFlow<Boolean> = _betaUpdatesEnabled.asStateFlow()

    fun setBetaUpdatesEnabled(enabled: Boolean) {
        _betaUpdatesEnabled.value = enabled
        prefs.edit().putBoolean("beta_updates_enabled", enabled).apply()
    }

    private val _updateDownloadProgress = MutableStateFlow<Float?>(null)
    val updateDownloadProgress: StateFlow<Float?> = _updateDownloadProgress.asStateFlow()

    private val _updateStatusMessage = MutableStateFlow<String?>(null)
    val updateStatusMessage: StateFlow<String?> = _updateStatusMessage.asStateFlow()

    init {
        localPlayer.connect()
        viewModelScope.launch(Dispatchers.IO) {
            val cached = libraryRepo.loadCachedFast()
            if (cached.tracks.isNotEmpty()) {
                _localLibrary.value = cached
                // Refresh silently in background without blocking or showing spinner
                _localLibrary.value = libraryRepo.load()
            } else {
                refreshLocalLibrary()
            }
        }

        val torrentStagingDir = File(application.filesDir, "torrent_export")
        if (GoCoreBridge.isAvailable) {
            viewModelScope.launch(Dispatchers.IO) {
                val dataDir = File(application.filesDir, "go_core").absolutePath
                torrentStagingDir.mkdirs()
                GoCoreBridge.init(dataDir, torrentStagingDir.absolutePath)
                _sources.value = GoCoreBridge.listSources()
            }
        }

        // Background worker for queued PC track downloads (zero UI thread blocking)
        viewModelScope.launch(Dispatchers.IO) {
            for (track in downloadChannel) {
                val trackKey = "pc_${track.id}"
                val label = track.title.ifBlank { track.fileName }
                _syncMessage.value = "Скачивание: $label..."
                val res = LanClient.downloadTrackFromPc(
                    getApplication(),
                    _host.value,
                    _port.value,
                    _pin.value,
                    track,
                    _customFolderUri.value
                )
                res.onSuccess { local ->
                    _localLibrary.value = libraryRepo.saveSyncedTrack(local)
                    _syncMessage.value = "Скачано: $label"
                }.onFailure { err ->
                    _syncMessage.value = "Ошибка ($label): ${err.message}"
                }
                _queuedTrackIds.value = _queuedTrackIds.value - trackKey
            }
        }

        // Check GitHub Releases silently on startup
        checkForUpdates(manual = false)

        // Poll local ExoPlayer position, Go torrent progress, and export completed torrents
        viewModelScope.launch {
            while (isActive) {
                localPlayer.syncState()
                if (GoCoreBridge.isAvailable) {
                    val prog = withContext(Dispatchers.IO) { GoCoreBridge.getProgress() }
                    _downloads.value = prog
                    val imported = withContext(Dispatchers.IO) {
                        libraryRepo.importTorrentStagingFiles(torrentStagingDir)
                    }
                    if (imported) {
                        _localLibrary.value = withContext(Dispatchers.IO) { libraryRepo.loadCachedFast() }
                    }
                }
                delay(1000)
            }
        }
    }

    fun updateConnectionFields(newHost: String, newPort: Int, newPin: String) {
        _host.value = newHost
        _port.value = newPort
        _pin.value = newPin
    }

    fun discoverPc() {
        viewModelScope.launch {
            _isDiscovering.value = true
            _discoveredHosts.value = LanClient.discoverHosts()
            _isDiscovering.value = false
        }
    }

    fun selectDiscoveredHost(discovered: DiscoveredHost) {
        _host.value = discovered.ip
        _port.value = discovered.port
    }

    fun connectPc() {
        // Parse ip:port gracefully if user typed or pasted "192.168.1.42:8765"
        var rawHost = _host.value.trim().removePrefix("http://").removePrefix("https://").substringBefore("/")
        var parsedPort = _port.value
        if (rawHost.contains(":")) {
            val parts = rawHost.split(":", limit = 2)
            rawHost = parts[0].trim()
            parts.getOrNull(1)?.trim()?.toIntOrNull()?.let { parsedPort = it }
        }
        _host.value = rawHost
        _port.value = parsedPort
        val code = _pin.value.trim()
        _pin.value = code

        prefs.edit()
            .putString("lan_host", rawHost)
            .putInt("lan_port", parsedPort)
            .putString("lan_pin", code)
            .apply()

        // Stop & clear local ExoPlayer when connecting to PC so the bottom mini-player disappears
        _showFullPlayer.value = false
        localPlayer.stopAndClear()

        RemoteSessionBridge.connect(getApplication(), rawHost, parsedPort, code)
        loadPcPlaylists()
        loadPcLibrary()
    }

    fun disconnectPc() {
        RemoteSessionBridge.disconnect()
    }

    fun remoteAction(action: String) {
        RemoteSessionBridge.sendAction(action)
    }

    fun remoteSeek(seconds: Double) {
        RemoteSessionBridge.sendSeek(seconds)
    }

    fun remoteVolume(volume: Double) {
        RemoteSessionBridge.sendVolume(volume)
    }

    fun loadRemoteLyrics() {
        viewModelScope.launch {
            _remoteLyrics.value = LanClient.fetchRemoteLyrics(_host.value, _port.value, _pin.value)
        }
    }

    fun loadPcPlaylists() {
        viewModelScope.launch {
            LanClient.fetchPlaylists(_host.value, _port.value, _pin.value)
                .onSuccess { _pcPlaylists.value = it }
                .onFailure { _syncMessage.value = it.message }
        }
    }

    fun loadPcLibrary() {
        viewModelScope.launch {
            LanClient.fetchPcLibrary(_host.value, _port.value, _pin.value)
                .onSuccess { _pcLibrary.value = it }
                .onFailure { _syncMessage.value = it.message }
        }
    }

    fun syncTrackFromPc(track: PcTrack) {
        val trackKey = "pc_${track.id}"
        if (trackKey in _queuedTrackIds.value) return
        _queuedTrackIds.value = _queuedTrackIds.value + trackKey
        downloadChannel.trySend(track)
        _syncMessage.value = "В очереди загрузки: ${_queuedTrackIds.value.size} трек(ов)"
    }

    fun syncPlaylistFromPc(playlist: PlaylistSummary) {
        viewModelScope.launch(Dispatchers.IO) {
            _syncMessage.value = "Загрузка списка «${playlist.name}»..."
            _syncProgress.value = 0f

            val tracksResult = LanClient.fetchPlaylistTracks(_host.value, _port.value, _pin.value, playlist.id)
            val pcTracks = tracksResult.getOrElse {
                _syncMessage.value = "Ошибка: ${it.message}"
                _syncProgress.value = null
                return@launch
            }

            if (pcTracks.isEmpty()) {
                _syncMessage.value = "Плейлист «${playlist.name}» пуст"
                _syncProgress.value = null
                return@launch
            }

            val customUri = _customFolderUri.value
            val downloaded = mutableListOf<LocalTrack>()
            pcTracks.forEachIndexed { idx, track ->
                _syncMessage.value = "Скачивание ${idx + 1}/${pcTracks.size}: ${track.title.ifBlank { track.fileName }}"
                val res = LanClient.downloadTrackFromPc(
                    getApplication(),
                    _host.value,
                    _port.value,
                    _pin.value,
                    track,
                    customUri
                )
                res.onSuccess { downloaded.add(it) }
                _syncProgress.value = (idx + 1).toFloat() / pcTracks.size.toFloat()
            }

            _localLibrary.value = libraryRepo.saveSyncedPlaylist(playlist.name, downloaded)
            _syncMessage.value = "Готово: «${playlist.name}» (${downloaded.size} треков)"
            _syncProgress.value = null
        }
    }

    fun setCustomMusicFolder(uri: Uri?) {
        val app = getApplication<Application>()
        if (uri != null) {
            runCatching {
                val flags = Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION
                app.contentResolver.takePersistableUriPermission(uri, flags)
            }
        }
        libraryRepo.setCustomFolderUri(uri)
        _customFolderUri.value = uri?.toString()
        refreshLocalLibrary()
    }

    fun refreshLocalLibrary() {
        viewModelScope.launch(Dispatchers.IO) {
            _isIndexingLibrary.value = true
            try {
                _localLibrary.value = libraryRepo.load()
            } finally {
                _isIndexingLibrary.value = false
            }
        }
    }

    fun handleShareDeepLink(rawUrl: String) {
        viewModelScope.launch(Dispatchers.IO) {
            _updateStatusMessage.value = "Загрузка трека по ссылке..."
            val res = GoCoreBridge.downloadSharedTrack(rawUrl)
            val err = res.optString("error", "")
            if (err.isNotBlank()) {
                _updateStatusMessage.value = "Ошибка ссылки: $err"
            } else {
                val title = res.optString("title", "").ifBlank { res.optString("filePath", "Трек") }
                _updateStatusMessage.value = "Скачивание начато: $title"
                _downloads.value = GoCoreBridge.getProgress()
            }
        }
    }

    fun playExternalUri(uri: Uri) {
        viewModelScope.launch(Dispatchers.IO) {
            val track = libraryRepo.buildTrackFromUri(uri)
            withContext(Dispatchers.Main) {
                if (isConnected.value) {
                    disconnectPc()
                }
                localPlayer.playQueue(listOf(track), 0)
                _showFullPlayer.value = true
            }
        }
    }

    fun playLocalTracks(tracks: List<LocalTrack>, startIndex: Int = 0) {
        if (isConnected.value) {
            disconnectPc()
        }
        localPlayer.playQueue(tracks, startIndex)
    }

    fun playLocalPlaylist(playlist: LocalPlaylist) {
        val byId = _localLibrary.value.tracks.associateBy { it.id }
        val tracks = playlist.trackIds.mapNotNull { byId[it] }
        if (tracks.isNotEmpty()) {
            if (isConnected.value) {
                disconnectPc()
            }
            localPlayer.playQueue(tracks, 0)
        }
    }

    fun addToLocalQueue(track: LocalTrack): Boolean {
        if (isConnected.value) {
            disconnectPc()
        }
        return localPlayer.addToQueue(track)
    }

    fun updateTrackMetadata(trackId: String, title: String, artist: String, album: String) {
        viewModelScope.launch(Dispatchers.IO) {
            val updatedIdx = libraryRepo.updateTrackMetadata(trackId, title, artist, album)
            _localLibrary.value = updatedIdx
            val updatedTrack = updatedIdx.tracks.find { it.id == trackId }
            if (updatedTrack != null) {
                withContext(Dispatchers.Main) {
                    localPlayer.updateTrackInQueue(updatedTrack)
                }
            }
        }
    }

    fun deleteLocalTrack(trackId: String, deleteFile: Boolean) {
        viewModelScope.launch(Dispatchers.IO) {
            val updatedIdx = libraryRepo.deleteTrack(trackId, deleteFile)
            _localLibrary.value = updatedIdx
            withContext(Dispatchers.Main) {
                localPlayer.removeTrackFromQueue(trackId)
            }
        }
    }

    fun jumpToQueueTrack(track: LocalTrack) {
        localPlayer.jumpToQueueTrack(track)
    }

    fun moveQueueTrack(fromTrackId: String, toTrackId: String) {
        localPlayer.moveQueueItem(fromTrackId, toTrackId)
    }

    fun openFullPlayer() {
        _showFullPlayer.value = true
    }

    fun closeFullPlayer() {
        _showFullPlayer.value = false
    }

    fun toggleFavourite(trackId: String) {
        viewModelScope.launch(Dispatchers.IO) {
            _localLibrary.value = libraryRepo.toggleFavourite(trackId)
        }
    }

    fun createLocalPlaylist(name: String) {
        viewModelScope.launch(Dispatchers.IO) {
            _localLibrary.value = libraryRepo.createPlaylist(name)
        }
    }

    fun addTrackToLocalPlaylist(playlistName: String, trackId: String) {
        viewModelScope.launch(Dispatchers.IO) {
            _localLibrary.value = libraryRepo.addTrackToPlaylist(playlistName, trackId)
        }
    }

    fun loadLocalLyrics(track: LocalTrack) {
        viewModelScope.launch {
            _isLoadingLyrics.value = true
            try {
                _localLyrics.value = LanClient.fetchLrclibLyrics(
                    track.artist,
                    track.title,
                    track.album,
                    track.durationSec
                )
            } finally {
                _isLoadingLyrics.value = false
            }
        }
    }

    fun searchTorrents(query: String) {
        if (!GoCoreBridge.isAvailable || query.isBlank()) return
        viewModelScope.launch(Dispatchers.IO) {
            _isSearching.value = true
            _searchResults.value = GoCoreBridge.search(query, "all")
            _isSearching.value = false
        }
    }

    fun addSource(url: String) {
        if (!GoCoreBridge.isAvailable || url.isBlank()) return
        viewModelScope.launch(Dispatchers.IO) {
            GoCoreBridge.addSource(url)
            _sources.value = GoCoreBridge.listSources()
        }
    }

    fun syncSources() {
        if (!GoCoreBridge.isAvailable) return
        viewModelScope.launch(Dispatchers.IO) {
            GoCoreBridge.syncSources()
            _sources.value = GoCoreBridge.listSources()
        }
    }

    fun inspectTorrent(result: SearchResult) {
        if (!GoCoreBridge.isAvailable || _isInspectingTorrent.value) return
        viewModelScope.launch(Dispatchers.IO) {
            _isInspectingTorrent.value = true
            try {
                _pendingTorrent.value = GoCoreBridge.addFromResultPending(result.magnetUri, result.title)
            } finally {
                _isInspectingTorrent.value = false
            }
        }
    }

    fun cancelInspectTorrent(infoHash: String = "") {
        _isInspectingTorrent.value = false
        if (infoHash.isNotBlank()) {
            viewModelScope.launch(Dispatchers.IO) {
                GoCoreBridge.cancelPendingTorrent(infoHash)
            }
        }
    }

    fun pauseTorrent(infoHash: String) {
        viewModelScope.launch(Dispatchers.IO) {
            GoCoreBridge.pauseTorrent(infoHash)
            _downloads.value = GoCoreBridge.getProgress()
        }
    }

    fun resumeTorrent(infoHash: String) {
        viewModelScope.launch(Dispatchers.IO) {
            GoCoreBridge.resumeTorrent(infoHash)
            _downloads.value = GoCoreBridge.getProgress()
        }
    }

    fun removeTorrent(infoHash: String) {
        viewModelScope.launch(Dispatchers.IO) {
            GoCoreBridge.removeTorrent(infoHash, true)
            _downloads.value = GoCoreBridge.getProgress()
        }
    }

    fun dismissPendingTorrent() {
        _pendingTorrent.value = null
    }

    fun requestDownloadTorrent(infoHash: String, selectedPaths: List<String>) {
        if (!LanClient.isWifiConnected(getApplication())) {
            _wifiWarningPending.value = infoHash to selectedPaths
            return
        }
        confirmDownloadTorrent(infoHash, selectedPaths)
    }

    fun confirmDownloadTorrent(infoHash: String, selectedPaths: List<String>) {
        _wifiWarningPending.value = null
        _pendingTorrent.value = null
        if (!GoCoreBridge.isAvailable) return
        viewModelScope.launch(Dispatchers.IO) {
            GoCoreBridge.downloadSelectedFiles(infoHash, selectedPaths)
            _downloads.value = GoCoreBridge.getProgress()
        }
    }

    fun cancelWifiWarning() {
        _wifiWarningPending.value = null
    }

    fun checkForUpdates(manual: Boolean = true) {
        if (_isCheckingUpdate.value) return
        viewModelScope.launch {
            _isCheckingUpdate.value = true
            if (manual) _updateStatusMessage.value = null
            val res = AppUpdater.checkForUpdates(getApplication(), _betaUpdatesEnabled.value)
            res.onSuccess { info ->
                if (info.hasUpdate) {
                    _updateInfo.value = info
                } else if (manual) {
                    _updateStatusMessage.value = "У вас последняя версия (v${info.currentVersion})"
                }
            }.onFailure { err ->
                if (manual) {
                    _updateStatusMessage.value = "Ошибка проверки: ${err.message}"
                }
            }
            _isCheckingUpdate.value = false
        }
    }

    fun downloadAndInstallUpdate() {
        val info = _updateInfo.value ?: return
        if (info.downloadUrl.isBlank() || _updateDownloadProgress.value != null) return
        viewModelScope.launch {
            _updateDownloadProgress.value = 0f
            _updateStatusMessage.value = "Скачивание ${info.assetName}..."
            val res = AppUpdater.downloadApk(
                getApplication(),
                info.downloadUrl,
                info.assetName,
                info.assetSize
            ) { progress ->
                _updateDownloadProgress.value = progress
            }
            _updateDownloadProgress.value = null
            res.onSuccess { apkFile ->
                val launched = AppUpdater.installApk(getApplication(), apkFile)
                if (!launched) {
                    _updateStatusMessage.value = "Разрешите установку из этого источника и нажмите снова"
                } else {
                    _updateInfo.value = null
                }
            }.onFailure { err ->
                _updateStatusMessage.value = "Ошибка скачивания: ${err.message}"
            }
        }
    }

    fun dismissUpdate() {
        _updateInfo.value = null
        _updateStatusMessage.value = null
    }

    fun clearUpdateStatusMessage() {
        _updateStatusMessage.value = null
    }

    override fun onCleared() {
        localPlayer.release()
        super.onCleared()
    }
}
