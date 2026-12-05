import AVFoundation
import Foundation
import MediaPlayer
import UIKit

final class AudioPlayerService: ObservableObject {
    static let shared = AudioPlayerService()

    @Published private(set) var currentTrack: LocalTrack?
    @Published private(set) var isPlaying: Bool = false
    @Published private(set) var positionSec: Double = 0
    @Published private(set) var durationSec: Double = 0
    @Published private(set) var isShuffled: Bool = false
    @Published private(set) var repeatMode: RepeatMode = .off
    @Published private(set) var queueDisplayItems: [QueueDisplayItem] = []

    private var playlist: [LocalTrack] = []
    private var currentIndex: Int = -1
    private var unplayedIndices: [Int] = []
    private var shuffleHistory: [Int] = []

    private var player: AVPlayer?
    private var timeObserver: Any?
    private var endObserver: NSObjectProtocol?
    private var activeScopedURL: URL?

    private init() {
        setupAudioSession()
        setupRemoteCommands()
    }

    private func setupAudioSession() {
        let session = AVAudioSession.sharedInstance()
        try? session.setCategory(.playback, mode: .default)
        try? session.setActive(true)
    }

    private func setupRemoteCommands() {
        let cc = MPRemoteCommandCenter.shared()
        cc.playCommand.addTarget { [weak self] _ in
            self?.resume()
            return .success
        }
        cc.pauseCommand.addTarget { [weak self] _ in
            self?.pause()
            return .success
        }
        cc.togglePlayPauseCommand.addTarget { [weak self] _ in
            self?.togglePlayPause()
            return .success
        }
        cc.nextTrackCommand.addTarget { [weak self] _ in
            self?.playNext()
            return .success
        }
        cc.previousTrackCommand.addTarget { [weak self] _ in
            self?.playPrev()
            return .success
        }
        cc.changePlaybackPositionCommand.addTarget { [weak self] event in
            if let posEvent = event as? MPChangePlaybackPositionCommandEvent {
                self?.seek(to: posEvent.positionTime)
                return .success
            }
            return .commandFailed
        }
    }

    func playQueue(_ tracks: [LocalTrack], startIndex: Int = 0) {
        guard !tracks.isEmpty else { return }
        playlist = tracks
        currentIndex = max(0, min(startIndex, tracks.count - 1))
        shuffleHistory = []
        if isShuffled {
            initShufflePool(excluding: currentIndex)
        }
        playTrackAt(currentIndex)
    }

    @discardableResult
    func addToQueue(_ track: LocalTrack) -> Bool {
        if playlist.isEmpty || currentIndex < 0 {
            playQueue([track], startIndex: 0)
            return true
        }
        if playlist.contains(where: { $0.id == track.id }) {
            return false
        }
        playlist.append(track)
        if isShuffled {
            unplayedIndices.append(playlist.count - 1)
        }
        rebuildDisplayItems()
        return true
    }

    func jumpToQueueIndex(_ playlistIndex: Int) {
        guard playlistIndex >= 0 && playlistIndex < playlist.count else { return }
        if isShuffled && playlistIndex != currentIndex {
            if let histPos = shuffleHistory.lastIndex(of: playlistIndex) {
                var rewound = Array(shuffleHistory[(histPos + 1)...])
                if currentIndex >= 0 { rewound.append(currentIndex) }
                unplayedIndices = rewound + unplayedIndices.filter { $0 != playlistIndex && !rewound.contains($0) }
                shuffleHistory = Array(shuffleHistory[..<histPos])
            } else {
                if currentIndex >= 0 { shuffleHistory.append(currentIndex) }
                if let pos = unplayedIndices.firstIndex(of: playlistIndex) {
                    let skipped = Array(unplayedIndices[..<pos])
                    shuffleHistory.append(contentsOf: skipped)
                    unplayedIndices = Array(unplayedIndices[(pos + 1)...])
                } else {
                    unplayedIndices.removeAll { $0 == playlistIndex }
                }
            }
        }
        currentIndex = playlistIndex
        playTrackAt(currentIndex)
    }

    func moveQueueItem(fromDisplayIdx: Int, toDisplayIdx: Int) {
        guard fromDisplayIdx != toDisplayIdx,
              fromDisplayIdx >= 0, fromDisplayIdx < queueDisplayItems.count,
              toDisplayIdx >= 0, toDisplayIdx < queueDisplayItems.count else { return }

        let fromItem = queueDisplayItems[fromDisplayIdx]
        let toItem = queueDisplayItems[toDisplayIdx]
        if fromItem.state == .current || toItem.state == .current { return }

        if isShuffled {
            if fromItem.state == .upcoming && toItem.state == .upcoming,
               let f = unplayedIndices.firstIndex(of: fromItem.playlistIndex),
               let t = unplayedIndices.firstIndex(of: toItem.playlistIndex) {
                let moved = unplayedIndices.remove(at: f)
                unplayedIndices.insert(moved, at: t)
            } else if fromItem.state == .played && toItem.state == .played,
                      let f = shuffleHistory.firstIndex(of: fromItem.playlistIndex),
                      let t = shuffleHistory.firstIndex(of: toItem.playlistIndex) {
                let moved = shuffleHistory.remove(at: f)
                shuffleHistory.insert(moved, at: t)
            }
        } else {
            let curTrack = (currentIndex >= 0 && currentIndex < playlist.count) ? playlist[currentIndex] : nil
            let moved = playlist.remove(at: fromItem.playlistIndex)
            playlist.insert(moved, at: toItem.playlistIndex)
            if let cur = curTrack, let newCur = playlist.firstIndex(where: { $0.id == cur.id }) {
                currentIndex = newCur
            }
        }
        rebuildDisplayItems()
    }

    func togglePlayPause() {
        if isPlaying { pause() } else { resume() }
    }

    func pause() {
        player?.pause()
        isPlaying = false
        updateNowPlayingInfo()
    }

    func resume() {
        setupAudioSession()
        player?.play()
        isPlaying = true
        updateNowPlayingInfo()
    }

    func seek(to seconds: Double) {
        let cmTime = CMTime(seconds: max(0, seconds), preferredTimescale: 600)
        player?.seek(to: cmTime)
        positionSec = seconds
        updateNowPlayingInfo()
    }

    func toggleShuffle() {
        isShuffled.toggle()
        shuffleHistory = []
        if isShuffled {
            initShufflePool(excluding: currentIndex)
        } else {
            unplayedIndices = []
        }
        rebuildDisplayItems()
    }

    func cycleRepeatMode() {
        let nextRaw = (repeatMode.rawValue + 1) % RepeatMode.allCases.count
        repeatMode = RepeatMode(rawValue: nextRaw) ?? .off
    }

    func playNext() {
        guard !playlist.isEmpty else { return }
        if playlist.count == 1 {
            if repeatMode == .off {
                stopAndClear()
                return
            }
            seek(to: 0)
            resume()
            return
        }

        if isShuffled {
            if currentIndex >= 0 && currentIndex < playlist.count {
                shuffleHistory.append(currentIndex)
            }
            unplayedIndices.removeAll { $0 < 0 || $0 >= playlist.count || $0 == currentIndex }
            if unplayedIndices.isEmpty {
                if repeatMode == .all {
                    initShufflePool(excluding: currentIndex)
                } else {
                    stopAndClear()
                    return
                }
            }
            if let nextIdx = unplayedIndices.first {
                unplayedIndices.removeFirst()
                currentIndex = nextIdx
                playTrackAt(currentIndex)
            }
        } else {
            if currentIndex >= playlist.count - 1 {
                if repeatMode == .all {
                    currentIndex = 0
                    playTrackAt(currentIndex)
                } else {
                    stopAndClear()
                }
            } else {
                currentIndex += 1
                playTrackAt(currentIndex)
            }
        }
    }

    func playPrev() {
        guard !playlist.isEmpty else { return }
        if positionSec > 3 {
            seek(to: 0)
            return
        }
        if isShuffled {
            if let prevIdx = shuffleHistory.popLast() {
                if currentIndex >= 0 && currentIndex < playlist.count {
                    unplayedIndices.insert(currentIndex, at: 0)
                }
                currentIndex = prevIdx
                playTrackAt(currentIndex)
            } else {
                seek(to: 0)
            }
        } else {
            currentIndex = (currentIndex - 1 + playlist.count) % playlist.count
            playTrackAt(currentIndex)
        }
    }

    func updateTrackInQueue(_ updated: LocalTrack) {
        for i in playlist.indices where playlist[i].id == updated.id {
            playlist[i] = updated
        }
        if currentTrack?.id == updated.id {
            currentTrack = updated
            updateNowPlayingInfo()
        }
        rebuildDisplayItems()
    }

    func removeTrackFromQueue(trackId: String) {
        let wasCurrent = currentTrack?.id == trackId
        playlist.removeAll { $0.id == trackId }
        if playlist.isEmpty {
            stopAndClear()
            return
        }
        if currentIndex >= playlist.count {
            currentIndex = playlist.count - 1
        }
        if wasCurrent {
            playTrackAt(currentIndex)
        } else {
            rebuildDisplayItems()
        }
    }

    func stopAndClear() {
        cleanObservers()
        player?.pause()
        player = nil
        activeScopedURL?.stopAccessingSecurityScopedResource()
        activeScopedURL = nil
        currentTrack = nil
        isPlaying = false
        positionSec = 0
        durationSec = 0
        playlist = []
        currentIndex = -1
        unplayedIndices = []
        shuffleHistory = []
        queueDisplayItems = []
        MPNowPlayingInfoCenter.default().nowPlayingInfo = nil
    }

    private func playTrackAt(_ idx: Int) {
        guard idx >= 0 && idx < playlist.count else { return }
        let track = playlist[idx]
        cleanObservers()
        activeScopedURL?.stopAccessingSecurityScopedResource()

        let url = URL(fileURLWithPath: track.localPath)
        if let customRoot = LibraryRepository.shared.resolveCustomFolderURL(),
           customRoot.startAccessingSecurityScopedResource() {
            activeScopedURL = customRoot
        }

        setupAudioSession()
        let item = AVPlayerItem(url: url)
        let avPlayer = AVPlayer(playerItem: item)
        player = avPlayer
        currentTrack = track
        positionSec = 0
        durationSec = track.durationSec

        let interval = CMTime(seconds: 0.5, preferredTimescale: 600)
        timeObserver = avPlayer.addPeriodicTimeObserver(forInterval: interval, queue: .main) { [weak self] time in
            guard let self = self else { return }
            self.positionSec = CMTimeGetSeconds(time)
            if let itemDur = avPlayer.currentItem?.duration, itemDur.isNumeric {
                let d = CMTimeGetSeconds(itemDur)
                if d.isFinite && d > 0 { self.durationSec = d }
            }
            self.updateNowPlayingInfo()
        }

        endObserver = NotificationCenter.default.addObserver(
            forName: .AVPlayerItemDidPlayToEndTime,
            object: item,
            queue: .main
        ) { [weak self] _ in
            guard let self = self else { return }
            if self.repeatMode == .one {
                self.seek(to: 0)
                self.resume()
            } else {
                self.playNext()
            }
        }

        avPlayer.play()
        isPlaying = true
        rebuildDisplayItems()
        updateNowPlayingInfo()
    }

    private func cleanObservers() {
        if let obs = timeObserver, let p = player {
            p.removeTimeObserver(obs)
        }
        timeObserver = nil
        if let endObs = endObserver {
            NotificationCenter.default.removeObserver(endObs)
        }
        endObserver = nil
    }

    private func initShufflePool(excluding: Int) {
        var pool = (0..<playlist.count).filter { $0 != excluding }
        pool.shuffle()
        unplayedIndices = pool
    }

    private func rebuildDisplayItems() {
        guard !playlist.isEmpty, currentIndex >= 0 else {
            queueDisplayItems = []
            return
        }
        var items: [QueueDisplayItem] = []
        if isShuffled {
            for i in shuffleHistory where i >= 0 && i < playlist.count {
                items.append(QueueDisplayItem(track: playlist[i], playlistIndex: i, state: .played))
            }
            if currentIndex < playlist.count {
                items.append(QueueDisplayItem(track: playlist[currentIndex], playlistIndex: currentIndex, state: .current))
            }
            for i in unplayedIndices where i >= 0 && i < playlist.count {
                items.append(QueueDisplayItem(track: playlist[i], playlistIndex: i, state: .upcoming))
            }
        } else {
            for (i, t) in playlist.enumerated() {
                let st: QueueItemState = i < currentIndex ? .played : (i == currentIndex ? .current : .upcoming)
                items.append(QueueDisplayItem(track: t, playlistIndex: i, state: st))
            }
        }
        queueDisplayItems = items
    }

    private func updateNowPlayingInfo() {
        guard let track = currentTrack else { return }
        var info: [String: Any] = [
            MPMediaItemPropertyTitle: track.title,
            MPMediaItemPropertyArtist: track.artist.isEmpty ? "Posluchac" : track.artist,
            MPMediaItemPropertyAlbumTitle: track.album,
            MPMediaItemPropertyPlaybackDuration: durationSec,
            MPNowPlayingInfoPropertyElapsedPlaybackTime: positionSec,
            MPNowPlayingInfoPropertyPlaybackRate: isPlaying ? 1.0 : 0.0
        ]
        if !track.coverPath.isEmpty, let img = UIImage(contentsOfFile: track.coverPath) {
            info[MPMediaItemPropertyArtwork] = MPMediaItemArtwork(boundsSize: img.size) { _ in img }
        }
        MPNowPlayingInfoCenter.default().nowPlayingInfo = info
    }
}
