import Foundation
import Combine
import UIKit

enum MainTab: Hashable {
    case library
    case search
    case downloads
    case remote
    case settings
}

struct UpdateInfo: Identifiable {
    var id: String { version }
    let version: String
    let downloadUrl: String
    let notes: String
}

@MainActor
final class MainViewModel: ObservableObject {
    @Published var activeTab: MainTab = .library
    @Published var isFullPlayerPresented: Bool = false

    // Library
    @Published var library: LocalLibraryIndex = LocalLibraryIndex()
    @Published var isIndexingLibrary: Bool = false
    @Published var customFolderName: String? = nil

    // Search & Torrents
    @Published var searchQuery: String = ""
    @Published var formatFilter: String = "all"
    @Published var searchResults: [SearchResult] = []
    @Published var isSearching: Bool = false
    @Published var sources: [SourceItem] = []
    @Published var downloads: [DownloadProgress] = []
    @Published var pendingTorrent: PendingTorrent? = nil
    @Published var wifiWarningPending: (infoHash: String, paths: [String])? = nil
    @Published var isCoreAvailable: Bool = false
    @Published var statusBanner: String? = nil

    // LAN Remote
    @Published var remoteHost: String = UserDefaults.standard.string(forKey: "remote_host") ?? ""
    @Published var remotePort: Int = {
        let p = UserDefaults.standard.integer(forKey: "remote_port")
        return p > 0 ? p : 8765
    }()
    @Published var remotePin: String = UserDefaults.standard.string(forKey: "remote_pin") ?? ""
    @Published var discoveredHosts: [DiscoveredHost] = []
    @Published var isScanningLan: Bool = false
    @Published var isRemoteConnected: Bool = false
    @Published var remoteError: String? = nil
    @Published var remoteStatus: RemoteStatus? = nil

    // Updater & Localization
    @Published var updateInfo: UpdateInfo? = nil
    @Published var downloadedUpdateIpa: IdentifiableURL? = nil
    @Published var isCheckingUpdates: Bool = false
    @Published var betaUpdatesEnabled: Bool = UserDefaults.standard.bool(forKey: "beta_updates_enabled")
    @Published var language: AppLanguage = AppLanguage.fromCode(UserDefaults.standard.string(forKey: "app_language"))

    var s: AppStrings {
        language == .en ? .en : .ru
    }

    func setLanguage(_ lang: AppLanguage) {
        language = lang
        UserDefaults.standard.set(lang.rawValue, forKey: "app_language")
    }

    func setBetaUpdatesEnabled(_ enabled: Bool) {
        betaUpdatesEnabled = enabled
        UserDefaults.standard.set(enabled, forKey: "beta_updates_enabled")
    }

    let player = AudioPlayerService.shared
    private let lanClient = LanRemoteClient()
    private var progressTimer: Timer?
    private var completingInfoHashes: Set<String> = []

    init() {
        self.customFolderName = LibraryRepository.shared.customFolderDisplayName
        self.library = LibraryRepository.shared.loadCachedFast()

        Task {
            await initCore()
            await refreshLibrary()
            await checkForUpdates()
        }
        startProgressPolling()
    }

    deinit {
        progressTimer?.invalidate()
        lanClient.disconnect()
    }

    // MARK: - Go Core Init & Torrents

    private func initCore() async {
        let dataDir = LibraryRepository.shared.goCoreDataDir.path
        let stagingDir = LibraryRepository.shared.torrentStagingDir.path
        let err = await Task.detached(priority: .userInitiated) {
            GoCoreBridge.shared.initialize(dataDir: dataDir, downloadDir: stagingDir)
        }.value

        isCoreAvailable = GoCoreBridge.shared.isAvailable
        if !err.isEmpty && isCoreAvailable {
            statusBanner = s.coreError(err)
        }
        if isCoreAvailable {
            await loadSources()
        }
    }

    func loadSources() async {
        let loaded = await Task.detached { GoCoreBridge.shared.listSources() }.value
        sources = loaded
    }

    func addSource(url: String) async {
        let trimmed = url.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        let err = await Task.detached { GoCoreBridge.shared.addSource(url: trimmed) }.value
        if err.isEmpty {
            await loadSources()
            statusBanner = s.sourceAdded
        } else {
            statusBanner = err
        }
    }

    func deleteSource(id: Int64) async {
        let err = await Task.detached { GoCoreBridge.shared.deleteSource(id: id) }.value
        if err.isEmpty {
            await loadSources()
        } else {
            statusBanner = err
        }
    }

    func syncSources() async {
        let err = await Task.detached { GoCoreBridge.shared.syncSources() }.value
        if err.isEmpty {
            await loadSources()
            statusBanner = s.sourcesUpdated
        } else {
            statusBanner = err
        }
    }

    func performSearch() async {
        let q = searchQuery.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !q.isEmpty else { return }
        isSearching = true
        let filter = formatFilter
        let results = await Task.detached {
            GoCoreBridge.shared.search(query: q, formatFilter: filter)
        }.value
        searchResults = results
        isSearching = false
    }

    func prepareTorrent(magnetUri: String, title: String) async {
        statusBanner = s.fetchingMetadata
        let pending = await Task.detached {
            GoCoreBridge.shared.addFromResultPending(magnetUri: magnetUri, title: title)
        }.value
        if let err = pending.error, !err.isEmpty {
            statusBanner = err
            return
        }
        pendingTorrent = pending
        statusBanner = nil
    }

    func confirmDownload(infoHash: String, selectedPaths: [String], bypassWifiCheck: Bool = false) async {
        if !bypassWifiCheck && !GoCoreBridge.shared.isWifiConnected {
            wifiWarningPending = (infoHash, selectedPaths)
            return
        }
        wifiWarningPending = nil
        pendingTorrent = nil
        let err = await Task.detached {
            GoCoreBridge.shared.downloadSelectedFiles(infoHash: infoHash, selectedPaths: selectedPaths)
        }.value
        if !err.isEmpty {
            statusBanner = err
        } else {
            activeTab = .downloads
            await pollDownloadsOnce()
        }
    }

    func cancelPendingTorrent() async {
        guard let ih = pendingTorrent?.infoHash else {
            pendingTorrent = nil
            return
        }
        pendingTorrent = nil
        _ = await Task.detached { GoCoreBridge.shared.cancelPendingTorrent(infoHash: ih) }.value
    }

    func pauseTorrent(infoHash: String) async {
        await Task.detached { GoCoreBridge.shared.pauseTorrent(infoHash: infoHash) }.value
        await pollDownloadsOnce()
    }

    func resumeTorrent(infoHash: String) async {
        await Task.detached { GoCoreBridge.shared.resumeTorrent(infoHash: infoHash) }.value
        await pollDownloadsOnce()
    }

    func removeTorrent(infoHash: String) async {
        await Task.detached { GoCoreBridge.shared.removeTorrent(infoHash: infoHash, deleteFiles: true) }.value
        await pollDownloadsOnce()
    }

    private func startProgressPolling() {
        progressTimer?.invalidate()
        progressTimer = Timer.scheduledTimer(withTimeInterval: 1.0, repeats: true) { [weak self] _ in
            guard let self else { return }
            Task { @MainActor in
                await self.pollDownloadsOnce()
            }
        }
    }

    private func pollDownloadsOnce() async {
        guard isCoreAvailable else { return }
        let items = await Task.detached { GoCoreBridge.shared.getProgress() }.value
        downloads = items

        // Immediately import completed torrents and close/remove them so they don't stay in background or verify files.
        for item in items {
            let isDone = item.percentDone >= 99.9 || item.state == "seeding"
            if isDone && !completingInfoHashes.contains(item.infoHash) {
                completingInfoHashes.insert(item.infoHash)
                Task {
                    _ = await Task.detached(priority: .userInitiated) {
                        LibraryRepository.shared.importTorrentStagingFiles()
                    }.value
                    await Task.detached {
                        GoCoreBridge.shared.removeTorrent(infoHash: item.infoHash, deleteFiles: true)
                    }.value
                    await self.refreshLibrary()
                    await MainActor.run {
                        self.completingInfoHashes.remove(item.infoHash)
                        self.statusBanner = self.s.downloadCompleted(item.name)
                    }
                    await self.pollDownloadsOnce()
                }
            }
        }
    }

    // MARK: - Library

    func refreshLibrary() async {
        isIndexingLibrary = true
        let updated = await Task.detached(priority: .userInitiated) {
            LibraryRepository.shared.scanAndRefresh()
        }.value
        library = updated
        customFolderName = LibraryRepository.shared.customFolderDisplayName
        isIndexingLibrary = false
    }

    func setCustomMusicFolder(url: URL?) async {
        LibraryRepository.shared.saveCustomFolderBookmark(url: url)
        customFolderName = LibraryRepository.shared.customFolderDisplayName
        await refreshLibrary()
    }

    func toggleFavourite(track: LocalTrack) async {
        let updated = LibraryRepository.shared.toggleFavourite(trackId: track.id)
        library = updated
        if let refreshed = updated.tracks.first(where: { $0.id == track.id }) {
            player.updateTrackInQueue(refreshed)
        }
    }

    func updateTrackMetadata(trackId: String, title: String, artist: String, album: String) async {
        let updated = LibraryRepository.shared.updateTrackMetadata(
            trackId: trackId,
            title: title,
            artist: artist,
            album: album
        )
        library = updated
        if let refreshed = updated.tracks.first(where: { $0.id == trackId }) {
            player.updateTrackInQueue(refreshed)
        }
    }

    func deleteTrack(track: LocalTrack, deleteFile: Bool) async {
        player.removeTrackFromQueue(trackId: track.id)
        let updated = LibraryRepository.shared.deleteTrack(trackId: track.id, deleteFile: deleteFile)
        library = updated
    }

    func createPlaylist(name: String) async {
        let updated = LibraryRepository.shared.createPlaylist(name: name)
        library = updated
    }

    func addTrackToPlaylist(playlistName: String, trackId: String) async {
        let updated = LibraryRepository.shared.addTrackToPlaylist(playlistName: playlistName, trackId: trackId)
        library = updated
        statusBanner = s.addedToPlaylist(playlistName)
    }

    // MARK: - LAN Remote

    func scanLanHosts() async {
        isScanningLan = true
        let hosts = await lanClient.discoverHosts()
        discoveredHosts = hosts
        isScanningLan = false
    }

    func connectRemote(host: String, port: Int, pin: String) {
        let cleanHost = host.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanHost.isEmpty else {
            remoteError = s.enterPcIpError
            return
        }
        remoteHost = cleanHost
        remotePort = port
        remotePin = pin
        UserDefaults.standard.set(cleanHost, forKey: "remote_host")
        UserDefaults.standard.set(port, forKey: "remote_port")
        UserDefaults.standard.set(pin, forKey: "remote_pin")

        remoteError = nil
        lanClient.connectWebSocket(
            host: cleanHost,
            port: port,
            pin: pin,
            onStatus: { [weak self] status in
                self?.isRemoteConnected = true
                self?.remoteError = nil
                self?.remoteStatus = status
            },
            onClosed: { [weak self] err in
                self?.isRemoteConnected = false
                if let err, !err.isEmpty {
                    if err == "INVALID_HOST" {
                        self?.remoteError = self?.s.invalidPcHostError
                    } else {
                        self?.remoteError = err
                    }
                }
            }
        )
    }

    func disconnectRemote() {
        lanClient.disconnect()
        isRemoteConnected = false
        remoteStatus = nil
    }

    func sendRemoteAction(_ action: String) {
        Task {
            _ = await lanClient.postAction(host: remoteHost, port: remotePort, pin: remotePin, action: action)
        }
    }

    func sendRemoteSeek(seconds: Double) {
        Task {
            _ = await lanClient.seek(host: remoteHost, port: remotePort, pin: remotePin, seconds: seconds)
        }
    }

    func sendRemoteVolume(_ volume: Double) {
        Task {
            _ = await lanClient.setVolume(host: remoteHost, port: remotePort, pin: remotePin, volume: volume)
        }
    }

    // MARK: - Auto-Updater (GitHub Releases .ipa)

    func checkForUpdates(manual: Bool = false) async {
        if isCheckingUpdates { return }
        isCheckingUpdates = true
        defer { isCheckingUpdates = false }
        let urlString = betaUpdatesEnabled
            ? "https://api.github.com/repos/Miffle/Posluchac/releases?per_page=10"
            : "https://api.github.com/repos/Miffle/Posluchac/releases/latest"
        guard let url = URL(string: urlString) else { return }
        var req = URLRequest(url: url, timeoutInterval: 8)
        req.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        do {
            let (data, resp) = try await URLSession.shared.data(for: req)
            guard let http = resp as? HTTPURLResponse, http.statusCode == 200 else {
                if manual {
                    statusBanner = s.checkUpdateError("HTTP \((resp as? HTTPURLResponse)?.statusCode ?? 0)")
                }
                return
            }
            let release: GitHubRelease
            if betaUpdatesEnabled {
                let list = try JSONDecoder().decode([GitHubRelease].self, from: data)
                guard let first = list.first(where: { !($0.draft ?? false) }) else {
                    if manual {
                        let currentVersion = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "1.7.2"
                        statusBanner = s.latestVersionMsg(currentVersion)
                    }
                    return
                }
                release = first
            } else {
                release = try JSONDecoder().decode(GitHubRelease.self, from: data)
            }
            let remoteVersion = release.tag_name.trimmingCharacters(in: CharacterSet(charactersIn: "vV"))
            let currentVersion = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "1.7.2"
            guard isVersionNewer(remoteVersion, than: currentVersion) else {
                if manual {
                    statusBanner = s.latestVersionMsg(currentVersion)
                }
                return
            }
            if let ipaAsset = release.assets.first(where: { $0.name.lowercased().hasSuffix(".ipa") }) {
                updateInfo = UpdateInfo(
                    version: remoteVersion,
                    downloadUrl: ipaAsset.browser_download_url,
                    notes: release.body ?? ""
                )
            } else if manual {
                statusBanner = s.latestVersionMsg(currentVersion)
            }
        } catch {
            if manual {
                statusBanner = s.checkUpdateError(error.localizedDescription)
            }
        }
    }

    var isTrollStoreAvailable: Bool {
        guard let url = URL(string: "apple-magnifier://") else { return false }
        return UIApplication.shared.canOpenURL(url)
    }

    func openUpdateInTrollStore(_ info: UpdateInfo) {
        var comps = URLComponents()
        comps.scheme = "apple-magnifier"
        comps.host = "install"
        comps.queryItems = [URLQueryItem(name: "url", value: info.downloadUrl)]
        guard let trollUrl = comps.url else { return }
        UIApplication.shared.open(trollUrl)
    }

    func downloadUpdateIpa(_ info: UpdateInfo) async {
        guard let url = URL(string: info.downloadUrl) else { return }
        statusBanner = s.downloadingVersion(info.version)
        do {
            let (tempURL, resp) = try await URLSession.shared.download(from: url)
            if let http = resp as? HTTPURLResponse, !(200..<300).contains(http.statusCode) {
                statusBanner = s.downloadError("HTTP \(http.statusCode)")
                return
            }
            let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first!
            let dest = docs.appendingPathComponent("Posluchac-v\(info.version).ipa")
            try? FileManager.default.removeItem(at: dest)
            try FileManager.default.moveItem(at: tempURL, to: dest)
            statusBanner = s.savedToFiles(info.version)
            downloadedUpdateIpa = IdentifiableURL(url: dest)
        } catch {
            statusBanner = s.downloadError(error.localizedDescription)
        }
    }

    private func isVersionNewer(_ remote: String, than current: String) -> Bool {
        let rParts = remote.split(separator: ".").compactMap { Int($0) }
        let cParts = current.split(separator: ".").compactMap { Int($0) }
        let count = max(rParts.count, cParts.count)
        for i in 0..<count {
            let r = i < rParts.count ? rParts[i] : 0
            let c = i < cParts.count ? cParts[i] : 0
            if r != c { return r > c }
        }
        return false
    }

    func handleShareDeepLink(_ url: URL) async {
        activeTab = .downloads
        let raw = url.absoluteString
        let err: String? = await Task.detached(priority: .userInitiated) {
            GoCoreBridge.shared.downloadSharedTrack(rawURL: raw)
        }.value
        if let err {
            statusBanner = s.shareLinkError(err)
        } else {
            await pollDownloadsOnce()
        }
    }

    func openExternalAudioFile(_ url: URL) async {
        let _ = url.startAccessingSecurityScopedResource()
        defer { url.stopAccessingSecurityScopedResource() }
        // Refresh library or copy to default folder if needed
        let destDir = LibraryRepository.shared.defaultMusicDir
        let dest = destDir.appendingPathComponent(url.lastPathComponent)
        if !FileManager.default.fileExists(atPath: dest.path) {
            try? FileManager.default.copyItem(at: url, to: dest)
        }
        await refreshLibrary()
        if let track = library.tracks.first(where: { $0.localPath == dest.path || $0.localPath == url.path }) {
            player.playQueue([track], startIndex: 0)
            isFullPlayerPresented = true
        }
    }
}
