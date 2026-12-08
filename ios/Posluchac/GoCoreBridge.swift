import Foundation
import Network
#if canImport(PosluchacCore)
import PosluchacCore
#endif

final class GoCoreBridge: ObservableObject {
    static let shared = GoCoreBridge()

    @Published private(set) var isWifiConnected: Bool = true
    private let monitor = NWPathMonitor()
    private let queue = DispatchQueue(label: "posluchac.net.monitor")

    var isAvailable: Bool {
        #if canImport(PosluchacCore)
        return true
        #else
        return false
        #endif
    }

    private init() {
        monitor.pathUpdateHandler = { [weak self] path in
            DispatchQueue.main.async {
                self?.isWifiConnected = path.usesInterfaceType(.wifi) || path.usesInterfaceType(.wiredEthernet)
            }
        }
        monitor.start(queue: queue)
    }

    func initialize(dataDir: String, downloadDir: String) -> String {
        #if canImport(PosluchacCore)
        return MobileInit(dataDir, downloadDir)
        #else
        return "PosluchacCore.xcframework not bundled"
        #endif
    }

    func search(query: String, formatFilter: String = "all") -> [SearchResult] {
        #if canImport(PosluchacCore)
        let raw = MobileSearch(query, formatFilter)
        guard let data = raw.data(using: .utf8) else { return [] }
        return (try? JSONDecoder().decode([SearchResult].self, from: data)) ?? []
        #else
        return []
        #endif
    }

    func listSources() -> [SourceItem] {
        #if canImport(PosluchacCore)
        let raw = MobileListSources()
        guard let data = raw.data(using: .utf8) else { return [] }
        return (try? JSONDecoder().decode([SourceItem].self, from: data)) ?? []
        #else
        return []
        #endif
    }

    func addSource(url: String) -> String {
        #if canImport(PosluchacCore)
        let raw = MobileAddSource(url)
        guard let data = raw.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return ""
        }
        return (obj["error"] as? String) ?? ""
        #else
        return "PosluchacCore not bundled"
        #endif
    }

    func syncSources() -> String {
        #if canImport(PosluchacCore)
        return MobileSyncSources()
        #else
        return "PosluchacCore not bundled"
        #endif
    }

    func deleteSource(id: Int64) -> String {
        #if canImport(PosluchacCore)
        return MobileDeleteSource(id)
        #else
        return "PosluchacCore not bundled"
        #endif
    }

    func addFromResultPending(magnetUri: String, title: String) -> PendingTorrent {
        #if canImport(PosluchacCore)
        let raw = MobileAddFromResultPending(magnetUri, title)
        guard let data = raw.data(using: .utf8) else {
            return PendingTorrent(infoHash: nil, name: nil, files: nil, error: "Invalid response")
        }
        do {
            return try JSONDecoder().decode(PendingTorrent.self, from: data)
        } catch {
            return PendingTorrent(infoHash: nil, name: nil, files: nil, error: "Invalid response: \(error.localizedDescription)")
        }
        #else
        return PendingTorrent(infoHash: nil, name: nil, files: nil, error: "PosluchacCore not bundled")
        #endif
    }

    func downloadSelectedFiles(infoHash: String, selectedPaths: [String]) -> String {
        #if canImport(PosluchacCore)
        guard let jsonData = try? JSONEncoder().encode(selectedPaths),
              let jsonStr = String(data: jsonData, encoding: .utf8) else {
            return "Encoding error"
        }
        return MobileDownloadSelectedFiles(infoHash, jsonStr)
        #else
        return "PosluchacCore not bundled"
        #endif
    }

    func getProgress() -> [DownloadProgress] {
        #if canImport(PosluchacCore)
        let raw = MobileGetProgress()
        guard let data = raw.data(using: .utf8) else { return [] }
        return (try? JSONDecoder().decode([DownloadProgress].self, from: data)) ?? []
        #else
        return []
        #endif
    }

    func pauseTorrent(infoHash: String) {
        #if canImport(PosluchacCore)
        _ = MobilePauseTorrent(infoHash)
        #endif
    }

    func resumeTorrent(infoHash: String) {
        #if canImport(PosluchacCore)
        _ = MobileResumeTorrent(infoHash)
        #endif
    }

    func removeTorrent(infoHash: String, deleteFiles: Bool = true) {
        #if canImport(PosluchacCore)
        _ = MobileRemoveTorrent(infoHash, deleteFiles)
        #endif
    }

    func cancelPendingTorrent(infoHash: String) {
        #if canImport(PosluchacCore)
        MobileCancelPendingTorrent(infoHash)
        #endif
    }

    func getCacheStats() -> CacheStats {
        #if canImport(PosluchacCore)
        let raw = MobileGetCacheStats()
        guard let data = raw.data(using: .utf8),
              let parsed = try? JSONDecoder().decode(CacheStats.self, from: data) else {
            return CacheStats(sizeBytes: 0, limitMB: 0)
        }
        return parsed
        #else
        return CacheStats(sizeBytes: 0, limitMB: 0)
        #endif
    }

    func setCacheLimitMB(_ limitMB: Int) -> String {
        #if canImport(PosluchacCore)
        return MobileSetCacheLimitMB(limitMB)
        #else
        return "PosluchacCore not bundled"
        #endif
    }

    func clearCache() -> Int64 {
        #if canImport(PosluchacCore)
        let raw = MobileClearCache()
        guard let data = raw.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let freed = obj["freedBytes"] as? NSNumber else {
            return 0
        }
        return freed.int64Value
        #else
        return 0
        #endif
    }

    func downloadSharedTrack(rawURL: String) -> String? {
        #if canImport(PosluchacCore)
        let jsonStr = MobileDownloadSharedTrack(rawURL)
        guard let data = jsonStr.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return "Не удалось разобрать ответ Go-моста"
        }
        if let err = obj["error"] as? String, !err.isEmpty {
            return err
        }
        return nil
        #else
        return "Go core framework not bundled"
        #endif
    }
}
