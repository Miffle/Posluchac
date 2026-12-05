import AVFoundation
import Foundation

final class LibraryRepository {
    static let shared = LibraryRepository()

    private let fm = FileManager.default
    private let audioExtensions: Set<String> = ["mp3", "flac", "ogg", "wav", "m4a", "aac", "alac"]
    private let bookmarkKey = "custom_music_folder_bookmark"
    private let lock = NSLock()

    private var appSupportDir: URL {
        let dir = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("Posluchac", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    var defaultMusicDir: URL {
        let dir = fm.urls(for: .documentDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("Posluchac", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    var coversDir: URL {
        let dir = fm.urls(for: .cachesDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("covers", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    var torrentStagingDir: URL {
        let dir = fm.urls(for: .cachesDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("torrent_export", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    var goCoreDataDir: URL {
        let dir = appSupportDir.appendingPathComponent("go_core", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    private var indexURL: URL {
        appSupportDir.appendingPathComponent("local_library.json")
    }

    func saveCustomFolderBookmark(url: URL?) {
        guard let url = url else {
            UserDefaults.standard.removeObject(forKey: bookmarkKey)
            return
        }
        let accessing = url.startAccessingSecurityScopedResource()
        defer { if accessing { url.stopAccessingSecurityScopedResource() } }
        if let data = try? url.bookmarkData(options: .minimalBookmark, includingResourceValuesForKeys: nil, relativeTo: nil) {
            UserDefaults.standard.set(data, forKey: bookmarkKey)
        }
    }

    func resolveCustomFolderURL() -> URL? {
        guard let data = UserDefaults.standard.data(forKey: bookmarkKey) else { return nil }
        var stale = false
        guard let url = try? URL(resolvingBookmarkData: data, options: [], relativeTo: nil, bookmarkDataIsStale: &stale) else {
            return nil
        }
        if stale {
            saveCustomFolderBookmark(url: url)
        }
        return url
    }

    var customFolderDisplayName: String? {
        resolveCustomFolderURL()?.lastPathComponent
    }

    func loadCachedFast() -> LocalLibraryIndex {
        lock.lock()
        defer { lock.unlock() }
        return readRawIndex()
    }

    private func readRawIndex() -> LocalLibraryIndex {
        guard let data = try? Data(contentsOf: indexURL),
              let decoded = try? JSONDecoder().decode(LocalLibraryIndex.self, from: data) else {
            return LocalLibraryIndex()
        }
        return decoded
    }

    private func writeRawIndex(_ index: LocalLibraryIndex) {
        if let data = try? JSONEncoder().encode(index) {
            try? data.write(to: indexURL, options: .atomic)
        }
    }

    func scanAndRefresh() -> LocalLibraryIndex {
        lock.lock()
        defer { lock.unlock() }

        let current = readRawIndex()
        var byPath: [String: LocalTrack] = [:]
        var orderedTracks: [LocalTrack] = []

        let customURL = resolveCustomFolderURL()
        let customAccess = customURL?.startAccessingSecurityScopedResource() ?? false
        defer {
            if customAccess, let customURL = customURL {
                customURL.stopAccessingSecurityScopedResource()
            }
        }

        // 1. Keep existing tracks that still exist on disk (backfill missing covers)
        for raw in current.tracks {
            if fm.fileExists(atPath: raw.localPath) {
                var t = raw
                if t.coverPath.isEmpty || !fm.fileExists(atPath: t.coverPath) {
                    t.coverPath = extractCoverOnly(fileURL: URL(fileURLWithPath: t.localPath))
                }
                if byPath[t.localPath] == nil {
                    byPath[t.localPath] = t
                    orderedTracks.append(t)
                }
            }
        }

        // 2. Scan default Documents/Posluchac folder + custom selected folder
        var scanRoots: [URL] = [defaultMusicDir]
        if let customURL = customURL, customURL.path != defaultMusicDir.path {
            scanRoots.append(customURL)
        }

        for root in scanRoots {
            if let enumerator = fm.enumerator(at: root, includingPropertiesForKeys: [.isRegularFileKey], options: [.skipsHiddenFiles]) {
                for case let fileURL as URL in enumerator {
                    let ext = fileURL.pathExtension.lowercased()
                    guard audioExtensions.contains(ext) else { continue }
                    let path = fileURL.path
                    if byPath[path] == nil {
                        let track = extractTrack(fileURL: fileURL, root: root)
                        byPath[path] = track
                        orderedTracks.append(track)
                    }
                }
            }
        }

        // Prune deleted tracks from playlists
        let validIds = Set(orderedTracks.map { $0.id })
        let validPlaylists = current.playlists
            .map { LocalPlaylist(name: $0.name, trackIds: $0.trackIds.filter { validIds.contains($0) }) }
            .filter { !$0.trackIds.isEmpty }

        let next = LocalLibraryIndex(tracks: orderedTracks, playlists: validPlaylists)
        writeRawIndex(next)
        return next
    }

    func importTorrentStagingFiles() -> Bool {
        guard let enumerator = fm.enumerator(at: torrentStagingDir, includingPropertiesForKeys: [.isRegularFileKey, .fileSizeKey], options: [.skipsHiddenFiles]) else {
            return false
        }

        var movedAny = false
        let customURL = resolveCustomFolderURL()
        let targetBase = customURL ?? defaultMusicDir
        let accessing = customURL?.startAccessingSecurityScopedResource() ?? false
        defer {
            if accessing, let customURL = customURL {
                customURL.stopAccessingSecurityScopedResource()
            }
        }

        for case let srcURL as URL in enumerator {
            let ext = srcURL.pathExtension.lowercased()
            guard audioExtensions.contains(ext) else { continue }
            let attrs = try? fm.attributesOfItem(atPath: srcURL.path)
            let size = (attrs?[.size] as? NSNumber)?.int64Value ?? 0
            guard size > 0 else { continue }

            let extracted = extractTrack(fileURL: srcURL, root: torrentStagingDir)
            let artistName = sanitizeFileName(extracted.artist.isEmpty ? "Unknown Artist" : extracted.artist)
            let artistDir = targetBase.appendingPathComponent(artistName, isDirectory: true)
            try? fm.createDirectory(at: artistDir, withIntermediateDirectories: true)

            let destURL = artistDir.appendingPathComponent(sanitizeFileName(srcURL.lastPathComponent))
            if fm.fileExists(atPath: destURL.path) {
                try? fm.removeItem(at: destURL)
            }
            if (try? fm.moveItem(at: srcURL, to: destURL)) != nil {
                var saved = extracted
                saved.localPath = destURL.path
                saved.source = "torrent"
                saveSingleTrack(saved)
                movedAny = true
            }
        }
        return movedAny
    }

    private func saveSingleTrack(_ track: LocalTrack) {
        lock.lock()
        defer { lock.unlock() }
        var current = readRawIndex()
        current.tracks.removeAll { $0.localPath == track.localPath || $0.id == track.id }
        current.tracks.append(track)
        writeRawIndex(current)
    }

    func toggleFavourite(trackId: String) -> LocalLibraryIndex {
        lock.lock()
        defer { lock.unlock() }
        var current = readRawIndex()
        current.tracks = current.tracks.map { t in
            guard t.id == trackId else { return t }
            var copy = t
            copy.isFavourite.toggle()
            return copy
        }
        writeRawIndex(current)
        return current
    }

    func updateTrackMetadata(trackId: String, title: String, artist: String, album: String) -> LocalLibraryIndex {
        lock.lock()
        defer { lock.unlock() }
        var current = readRawIndex()
        current.tracks = current.tracks.map { t in
            guard t.id == trackId else { return t }
            var copy = t
            let trimmedTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmedTitle.isEmpty { copy.title = trimmedTitle }
            copy.artist = artist.trimmingCharacters(in: .whitespacesAndNewlines)
            copy.album = album.trimmingCharacters(in: .whitespacesAndNewlines)
            return copy
        }
        writeRawIndex(current)
        return current
    }

    func deleteTrack(trackId: String, deleteFile: Bool) -> LocalLibraryIndex {
        lock.lock()
        defer { lock.unlock() }
        var current = readRawIndex()
        if deleteFile, let target = current.tracks.first(where: { $0.id == trackId }) {
            let customURL = resolveCustomFolderURL()
            let access = customURL?.startAccessingSecurityScopedResource() ?? false
            defer {
                if access, let customURL = customURL {
                    customURL.stopAccessingSecurityScopedResource()
                }
            }
            try? fm.removeItem(atPath: target.localPath)
        }
        current.tracks.removeAll { $0.id == trackId }
        let validIds = Set(current.tracks.map { $0.id })
        current.playlists = current.playlists
            .map { LocalPlaylist(name: $0.name, trackIds: $0.trackIds.filter { validIds.contains($0) }) }
            .filter { !$0.trackIds.isEmpty }
        writeRawIndex(current)
        return current
    }

    func createPlaylist(name: String) -> LocalLibraryIndex {
        lock.lock()
        defer { lock.unlock() }
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        var current = readRawIndex()
        guard !trimmed.isEmpty, !current.playlists.contains(where: { $0.name.caseInsensitiveCompare(trimmed) == .orderedSame }) else {
            return current
        }
        current.playlists.append(LocalPlaylist(name: trimmed, trackIds: []))
        writeRawIndex(current)
        return current
    }

    func addTrackToPlaylist(playlistName: String, trackId: String) -> LocalLibraryIndex {
        lock.lock()
        defer { lock.unlock() }
        var current = readRawIndex()
        current.playlists = current.playlists.map { pl in
            guard pl.name == playlistName, !pl.trackIds.contains(trackId) else { return pl }
            return LocalPlaylist(name: pl.name, trackIds: pl.trackIds + [trackId])
        }
        writeRawIndex(current)
        return current
    }

    func extractTrack(fileURL: URL, root: URL) -> LocalTrack {
        let asset = AVURLAsset(url: fileURL)
        var title = fileURL.deletingPathExtension().lastPathComponent
        let parentName = fileURL.deletingLastPathComponent().lastPathComponent
        var artist = (parentName != root.lastPathComponent && parentName != "Posluchac") ? parentName : ""
        var album = ""
        let durationSec = CMTimeGetSeconds(asset.duration)
        var coverPath = ""

        for item in asset.commonMetadata {
            guard let key = item.commonKey else { continue }
            if key == .commonKeyTitle, let val = item.stringValue, !val.isEmpty {
                title = val
            } else if key == .commonKeyArtist, let val = item.stringValue, !val.isEmpty {
                artist = val
            } else if key == .commonKeyAlbumName, let val = item.stringValue, !val.isEmpty {
                album = val
            } else if key == .commonKeyArtwork, let data = item.dataValue, !data.isEmpty {
                coverPath = saveCover(data: data, key: fileURL.path)
            }
        }

        return LocalTrack(
            id: "ios_\(abs(fileURL.path.hashValue))",
            title: title,
            artist: artist,
            album: album,
            durationSec: durationSec.isFinite ? durationSec : 0,
            localPath: fileURL.path,
            coverPath: coverPath,
            source: "local"
        )
    }

    private func extractCoverOnly(fileURL: URL) -> String {
        let asset = AVURLAsset(url: fileURL)
        for item in asset.commonMetadata where item.commonKey == .commonKeyArtwork {
            if let data = item.dataValue, !data.isEmpty {
                return saveCover(data: data, key: fileURL.path)
            }
        }
        return ""
    }

    private func saveCover(data: Data, key: String) -> String {
        let coverFile = coversDir.appendingPathComponent("cover_\(abs(key.hashValue)).jpg")
        if !fm.fileExists(atPath: coverFile.path) {
            try? data.write(to: coverFile, options: .atomic)
        }
        return fm.fileExists(atPath: coverFile.path) ? coverFile.path : ""
    }

    private func sanitizeFileName(_ raw: String) -> String {
        let invalid = CharacterSet(charactersIn: "\\/:*?\"<>|")
        return raw.components(separatedBy: invalid).joined(separator: "_").trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
