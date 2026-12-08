import Foundation

struct LocalTrack: Codable, Identifiable, Equatable, Hashable {
    let id: String
    var title: String
    var artist: String
    var album: String
    var durationSec: Double
    var localPath: String
    var coverPath: String
    var source: String
    var isFavourite: Bool

    init(
        id: String,
        title: String,
        artist: String = "",
        album: String = "",
        durationSec: Double = 0,
        localPath: String,
        coverPath: String = "",
        source: String = "local",
        isFavourite: Bool = false
    ) {
        self.id = id
        self.title = title
        self.artist = artist
        self.album = album
        self.durationSec = durationSec
        self.localPath = localPath
        self.coverPath = coverPath
        self.source = source
        self.isFavourite = isFavourite
    }
}

struct LocalPlaylist: Codable, Identifiable, Equatable {
    var id: String { name }
    let name: String
    var trackIds: [String]
}

struct LocalLibraryIndex: Codable {
    var tracks: [LocalTrack] = []
    var playlists: [LocalPlaylist] = []
}

enum QueueItemState: Equatable {
    case played
    case current
    case upcoming
}

struct QueueDisplayItem: Identifiable, Equatable {
    var id: String { "\(track.id)_\(playlistIndex)" }
    let track: LocalTrack
    let playlistIndex: Int
    let state: QueueItemState
}

enum RepeatMode: Int, CaseIterable {
    case off = 0
    case all = 1
    case one = 2
}

struct SearchResult: Codable, Identifiable {
    var id: String { magnetUri + title }
    let title: String
    let magnetUri: String
    let source: String
    let category: String?
    let seeders: Int
    let leechers: Int
    let size: String
    let infoHash: String?
}

struct SourceItem: Codable, Identifiable {
    let id: Int64
    let name: String
    let url: String
    let itemCount: Int
}

struct CacheStats: Codable {
    let sizeBytes: Int64
    let limitMB: Int
}

struct TorrentFile: Codable, Identifiable {
    var id: String { path }
    let path: String
    let length: Int64

    private enum CodingKeys: String, CodingKey {
        case path
        case length
        case size
    }

    init(path: String, length: Int64) {
        self.path = path
        self.length = length
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.path = (try container.decodeIfPresent(String.self, forKey: .path)) ?? ""
        if let s = try container.decodeIfPresent(Int64.self, forKey: .size) {
            self.length = s
        } else {
            self.length = (try container.decodeIfPresent(Int64.self, forKey: .length)) ?? 0
        }
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(path, forKey: .path)
        try container.encode(length, forKey: .size)
    }
}

struct PendingTorrent: Codable {
    let infoHash: String?
    let name: String?
    let files: [TorrentFile]?
    let error: String?
}

struct DownloadProgress: Codable, Identifiable {
    var id: String { infoHash }
    let infoHash: String
    let name: String
    let downloaded: Int64
    let total: Int64
    let percentDone: Double
    let downloadSpeed: Double
    let seeders: Int
    let peers: Int
    let state: String
}

struct RemoteTrackInfo: Codable {
    let title: String?
    let artist: String?
    let album: String?
    let fileName: String?
    let coverPath: String?
}

struct RemoteStatus: Codable {
    let state: String
    let track: RemoteTrackInfo?
    let positionSec: Double
    let durationSec: Double
    let volume: Double
    let host: String?
}

struct GitHubAsset: Codable {
    let name: String
    let browser_download_url: String
    let size: Int64
}

struct GitHubRelease: Codable {
    let tag_name: String
    let body: String?
    let html_url: String?
    let draft: Bool?
    let prerelease: Bool?
    let assets: [GitHubAsset]
}
