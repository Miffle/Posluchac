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
    @Published var updateDownloadProgress: Double? = nil
    @Published var updateDownloadBytesWritten: Int64 = 0
    @Published var updateDownloadBytesTotal: Int64 = 0
    @Published var updateDownloadingVersion: String? = nil
    @Published var betaUpdatesEnabled: Bool = UserDefaults.standard.bool(forKey: "beta_updates_enabled")
    @Published var language: AppLanguage = AppLanguage.fromCode(UserDefaults.standard.string(forKey: "app_language"))

    // Sources & Cache
    @Published var isSyncingSources: Bool = false
    @Published var cacheSizeBytes: Int64 = 0
    @Published var cacheLimitMB: Int = 0
    @Published var isClearingCache: Bool = false

    private var ipaDownloadTask: URLSessionDownloadTask? = nil
    private var ipaDownloadSession: URLSession? = nil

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
            await refreshCacheStats()
            Task {
                try? await Task.sleep(nanoseconds: 4_000_000_000)
                await self.loadSources()
            }
        }
    }

    func loadSources() async {
        let loaded = await Task.detached { GoCoreBridge.shared.listSources() }.value
        sources = loaded
    }

    func addSource(url: String) async {
        let trimmed = url.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, !isSyncingSources else { return }
        isSyncingSources = true
        defer { isSyncingSources = false }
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
        guard !isSyncingSources else { return }
        isSyncingSources = true
        defer { isSyncingSources = false }
        let err = await Task.detached { GoCoreBridge.shared.syncSources() }.value
        if err.isEmpty {
            await loadSources()
            statusBanner = s.sourcesUpdated
        } else {
            statusBanner = err
        }
    }

    func refreshCacheStats() async {
        guard isCoreAvailable else { return }
        let stats = await Task.detached { GoCoreBridge.shared.getCacheStats() }.value
        cacheSizeBytes = stats.sizeBytes
        cacheLimitMB = stats.limitMB
    }

    func setCacheLimitMB(_ limitMB: Int) async {
        guard isCoreAvailable else { return }
        _ = await Task.detached { GoCoreBridge.shared.setCacheLimitMB(limitMB) }.value
        await refreshCacheStats()
    }

    func clearTorrentCache() async {
        guard isCoreAvailable, !isClearingCache else { return }
        isClearingCache = true
        defer { isClearingCache = false }
        _ = await Task.detached { GoCoreBridge.shared.clearCache() }.value
        await refreshCacheStats()
        statusBanner = s.cacheCleared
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

    static var currentAppVersion: String {
        if let v = Bundle.main.infoDictionary?["PosluchacAppVersion"] as? String,
           !v.isEmpty, !v.hasPrefix("$(") {
            return v
        }
        return Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "1.8.2"
    }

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
                        let currentVersion = Self.currentAppVersion
                        statusBanner = s.latestVersionMsg(currentVersion)
                    }
                    return
                }
                release = first
            } else {
                release = try JSONDecoder().decode(GitHubRelease.self, from: data)
            }
            let remoteVersion = release.tag_name.trimmingCharacters(in: CharacterSet(charactersIn: "vV"))
            let currentVersion = Self.currentAppVersion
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

    func downloadUpdateIpa(_ info: UpdateInfo) async {
        guard updateDownloadProgress == nil, let url = URL(string: info.downloadUrl) else { return }
        updateDownloadingVersion = info.version
        updateDownloadBytesWritten = 0
        updateDownloadBytesTotal = 0
        updateDownloadProgress = 0.0
        activeTab = .downloads
        statusBanner = s.downloadingVersion(info.version)

        await withCheckedContinuation { (continuation: CheckedContinuation<Void, Never>) in
            let delegate = IpaDownloadDelegate(
                onProgress: { [weak self] progress, written, total in
                    Task { @MainActor [weak self] in
                        self?.updateDownloadProgress = progress
                        self?.updateDownloadBytesWritten = written
                        self?.updateDownloadBytesTotal = total
                    }
                },
                onComplete: { [weak self] result in
                    Task { @MainActor [weak self] in
                        guard let self else {
                            continuation.resume()
                            return
                        }
                        self.ipaDownloadTask = nil
                        self.ipaDownloadSession?.finishTasksAndInvalidate()
                        self.ipaDownloadSession = nil
                        self.updateDownloadProgress = nil
                        self.updateDownloadingVersion = nil

                        switch result {
                        case .success(let (tempFile, resp)):
                            if let http = resp as? HTTPURLResponse, !(200..<300).contains(http.statusCode) {
                                try? FileManager.default.removeItem(at: tempFile)
                                self.statusBanner = self.s.downloadError("HTTP \(http.statusCode)")
                                continuation.resume()
                                return
                            }
                            do {
                                let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first!
                                let dest = docs.appendingPathComponent("Posluchac-v\(info.version).ipa")
                                try? FileManager.default.removeItem(at: dest)
                                try FileManager.default.moveItem(at: tempFile, to: dest)
                                self.statusBanner = self.s.savedToFiles(info.version)
                                self.downloadedUpdateIpa = IdentifiableURL(url: dest)
                            } catch {
                                try? FileManager.default.removeItem(at: tempFile)
                                self.statusBanner = self.s.downloadError(error.localizedDescription)
                            }
                        case .failure(let err):
                            let nsErr = err as NSError
                            if nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled {
                                // Cancelled by user
                            } else {
                                self.statusBanner = self.s.downloadError(err.localizedDescription)
                            }
                        }
                        continuation.resume()
                    }
                }
            )

            let session = URLSession(configuration: .default, delegate: delegate, delegateQueue: nil)
            let task = session.downloadTask(with: url)
            self.ipaDownloadSession = session
            self.ipaDownloadTask = task
            task.resume()
        }
    }

    func cancelUpdateDownload() {
        ipaDownloadTask?.cancel()
    }

    private func isVersionNewer(_ remote: String, than current: String) -> Bool {
        let rClean = remote.trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "vV"))
        let cClean = current.trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "vV"))

        let rSplit = rClean.split(separator: "-", maxSplits: 1, omittingEmptySubsequences: false)
        let cSplit = cClean.split(separator: "-", maxSplits: 1, omittingEmptySubsequences: false)

        let rParts = String(rSplit[0]).split(separator: ".").map { Int($0) ?? 0 }
        let cParts = String(cSplit[0]).split(separator: ".").map { Int($0) ?? 0 }
        let count = max(rParts.count, cParts.count)
        for i in 0..<count {
            let r = i < rParts.count ? rParts[i] : 0
            let c = i < cParts.count ? cParts[i] : 0
            if r != c { return r > c }
        }

        let rPre = rSplit.count > 1 ? String(rSplit[1]).trimmingCharacters(in: .whitespacesAndNewlines) : ""
        let cPre = cSplit.count > 1 ? String(cSplit[1]).trimmingCharacters(in: .whitespacesAndNewlines) : ""
        if rPre.isEmpty && !cPre.isEmpty { return true }
        if !rPre.isEmpty && cPre.isEmpty { return false }
        if !rPre.isEmpty && !cPre.isEmpty {
            return comparePrerelease(rPre, cPre) > 0
        }
        return false
    }

    private func comparePrerelease(_ a: String, _ b: String) -> Int {
        let aParts = a.lowercased().split(separator: ".")
        let bParts = b.lowercased().split(separator: ".")
        let count = max(aParts.count, bParts.count)
        for i in 0..<count {
            if i >= aParts.count { return -1 }
            if i >= bParts.count { return 1 }
            let ap = String(aParts[i])
            let bp = String(bParts[i])
            if let ai = Int(ap), let bi = Int(bp) {
                if ai != bi { return ai > bi ? 1 : -1 }
            } else if ap != bp {
                return ap > bp ? 1 : -1
            }
        }
        return 0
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

private final class IpaDownloadDelegate: NSObject, URLSessionDownloadDelegate {
    let onProgress: (Double, Int64, Int64) -> Void
    let onComplete: (Result<(URL, URLResponse?), Error>) -> Void
    private var finishedLocation: URL?

    init(
        onProgress: @escaping (Double, Int64, Int64) -> Void,
        onComplete: @escaping (Result<(URL, URLResponse?), Error>) -> Void
    ) {
        self.onProgress = onProgress
        self.onComplete = onComplete
    }

    func urlSession(
        _ session: URLSession,
        downloadTask: URLSessionDownloadTask,
        didWriteData bytesWritten: Int64,
        totalBytesWritten: Int64,
        totalBytesExpectedToWrite: Int64
    ) {
        let progress = totalBytesExpectedToWrite > 0
            ? min(1.0, max(0.0, Double(totalBytesWritten) / Double(totalBytesExpectedToWrite)))
            : 0.0
        onProgress(progress, totalBytesWritten, totalBytesExpectedToWrite)
    }

    func urlSession(
        _ session: URLSession,
        downloadTask: URLSessionDownloadTask,
        didFinishDownloadingTo location: URL
    ) {
        let tmpCopy = FileManager.default.temporaryDirectory
            .appendingPathComponent("posluchac_ipa_\(UUID().uuidString).ipa")
        do {
            try? FileManager.default.removeItem(at: tmpCopy)
            try FileManager.default.copyItem(at: location, to: tmpCopy)
            finishedLocation = tmpCopy
        } catch {
            finishedLocation = nil
        }
    }

    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        didCompleteWithError error: Error?
    ) {
        if let error {
            if let loc = finishedLocation { try? FileManager.default.removeItem(at: loc) }
            onComplete(.failure(error))
            return
        }
        guard let loc = finishedLocation else {
            onComplete(.failure(URLError(.cannotCreateFile)))
            return
        }
        onComplete(.success((loc, task.response)))
    }
}
