import SwiftUI

struct FullPlayerView: View {
    @ObservedObject var vm: MainViewModel
    @ObservedObject var player: AudioPlayerService
    @Environment(\.dismiss) private var dismiss

    @State private var isSeeking = false
    @State private var seekValue: Double = 0
    @State private var showQueueSheet = false

    var body: some View {
        ZStack {
            PosluchacColors.bgPrimary.ignoresSafeArea()

            VStack(spacing: 20) {
                // Drag indicator + dismiss
                HStack {
                    Button {
                        dismiss()
                    } label: {
                        Image(systemName: "chevron.down")
                            .font(.system(size: 18, weight: .semibold))
                            .foregroundColor(PosluchacColors.textSecondary)
                            .padding(8)
                    }

                    Spacer()

                    Text(vm.s.nowPlaying)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(PosluchacColors.textSecondary)

                    Spacer()

                    Button {
                        Haptics.click()
                        showQueueSheet = true
                    } label: {
                        Image(systemName: "list.bullet")
                            .font(.system(size: 18, weight: .semibold))
                            .foregroundColor(PosluchacColors.accentAmber)
                            .padding(8)
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 8)

                Spacer()

                // Cover Art
                CoverThumb(coverPath: player.currentTrack?.coverPath ?? "", size: 280)
                    .shadow(color: .black.opacity(0.45), radius: 20, y: 10)

                Spacer()

                // Track Info + Favourite
                HStack(alignment: .center, spacing: 12) {
                    VStack(alignment: .leading, spacing: 4) {
                        Text(player.currentTrack?.title ?? vm.s.notSelected)
                            .font(.system(size: 21, weight: .bold))
                            .foregroundColor(PosluchacColors.textPrimary)
                            .lineLimit(1)

                        let artist = player.currentTrack?.artist ?? ""
                        let album = player.currentTrack?.album ?? ""
                        let subtitle = [artist, album].filter { !$0.isEmpty }.joined(separator: " • ")
                        Text(subtitle.isEmpty ? vm.s.unknownArtist : subtitle)
                            .font(.system(size: 14))
                            .foregroundColor(PosluchacColors.textSecondary)
                            .lineLimit(1)
                    }

                    Spacer()

                    if let track = player.currentTrack {
                        Button {
                            Haptics.favourite(added: !track.isFavourite)
                            Task { await vm.toggleFavourite(track: track) }
                        } label: {
                            Image(systemName: track.isFavourite ? "heart.fill" : "heart")
                                .font(.system(size: 22))
                                .foregroundColor(track.isFavourite ? PosluchacColors.accentAmber : PosluchacColors.textSecondary)
                                .padding(8)
                        }
                    }
                }
                .padding(.horizontal, 24)

                // Seek Slider
                VStack(spacing: 4) {
                    let duration = max(1, player.durationSec)
                    let displayedPos = isSeeking ? seekValue : player.positionSec

                    Slider(
                        value: Binding(
                            get: { min(duration, displayedPos) },
                            set: { val in
                                isSeeking = true
                                seekValue = val
                            }
                        ),
                        in: 0...duration,
                        onEditingChanged: { editing in
                            if !editing {
                                player.seek(to: seekValue)
                                isSeeking = false
                            }
                        }
                    )
                    .tint(PosluchacColors.accentAmber)

                    HStack {
                        Text(formatTime(displayedPos))
                        Spacer()
                        Text(formatTime(player.durationSec))
                    }
                    .font(.system(size: 12, design: .monospaced))
                    .foregroundColor(PosluchacColors.textMuted)
                }
                .padding(.horizontal, 24)

                // Playback Controls
                HStack(spacing: 28) {
                    Button {
                        Haptics.click()
                        player.toggleShuffle()
                    } label: {
                        Image(systemName: "shuffle")
                            .font(.system(size: 19, weight: .semibold))
                            .foregroundColor(player.isShuffled ? PosluchacColors.accentAmber : PosluchacColors.textSecondary)
                    }

                    Button {
                        Haptics.click()
                        player.playPrev()
                    } label: {
                        Image(systemName: "backward.fill")
                            .font(.system(size: 26))
                            .foregroundColor(PosluchacColors.textPrimary)
                    }

                    Button {
                        Haptics.click()
                        player.togglePlayPause()
                    } label: {
                        Image(systemName: player.isPlaying ? "pause.circle.fill" : "play.circle.fill")
                            .font(.system(size: 64))
                            .foregroundColor(PosluchacColors.accentAmber)
                    }

                    Button {
                        Haptics.click()
                        player.playNext()
                    } label: {
                        Image(systemName: "forward.fill")
                            .font(.system(size: 26))
                            .foregroundColor(PosluchacColors.textPrimary)
                    }

                    Button {
                        Haptics.click()
                        player.cycleRepeatMode()
                    } label: {
                        Image(systemName: repeatIcon(player.repeatMode))
                            .font(.system(size: 19, weight: .semibold))
                            .foregroundColor(player.repeatMode == .off ? PosluchacColors.textSecondary : PosluchacColors.accentAmber)
                    }
                }
                .padding(.bottom, 24)
            }
        }
        .sheet(isPresented: $showQueueSheet) {
            QueueSheetView(player: player, s: vm.s)
        }
    }

    private func repeatIcon(_ mode: RepeatMode) -> String {
        switch mode {
        case .off, .all: return "repeat"
        case .one: return "repeat.1"
        }
    }

    private func formatTime(_ sec: Double) -> String {
        guard sec.isFinite && sec >= 0 else { return "0:00" }
        let total = Int(sec)
        return String(format: "%d:%02d", total / 60, total % 60)
    }
}

struct QueueSheetView: View {
    @ObservedObject var player: AudioPlayerService
    let s: AppStrings
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationView {
            ZStack {
                PosluchacColors.bgPrimary.ignoresSafeArea()

                if player.queueDisplayItems.isEmpty {
                    Text(s.queueEmpty)
                        .foregroundColor(PosluchacColors.textSecondary)
                } else {
                    List {
                        ForEach(player.queueDisplayItems) { item in
                            Button {
                                Haptics.click()
                                player.jumpToQueueIndex(item.playlistIndex)
                            } label: {
                                HStack(spacing: 12) {
                                    CoverThumb(coverPath: item.track.coverPath, size: 40)
                                        .opacity(item.state == .played ? 0.5 : 1.0)

                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(item.track.title)
                                            .font(.system(size: 14, weight: item.state == .current ? .bold : .medium))
                                            .foregroundColor(
                                                item.state == .current
                                                    ? PosluchacColors.accentAmber
                                                    : (item.state == .played ? PosluchacColors.textMuted : PosluchacColors.textPrimary)
                                            )
                                            .lineLimit(1)
                                        Text(item.track.artist.isEmpty ? s.unknownArtist : item.track.artist)
                                            .font(.system(size: 12))
                                            .foregroundColor(
                                                item.state == .played ? PosluchacColors.textMuted : PosluchacColors.textSecondary
                                            )
                                            .lineLimit(1)
                                    }

                                    Spacer()

                                    if item.state == .current {
                                        Image(systemName: "waveform")
                                            .foregroundColor(PosluchacColors.accentAmber)
                                    }
                                }
                            }
                            .listRowBackground(
                                item.state == .current
                                    ? PosluchacColors.surfaceCard
                                    : PosluchacColors.bgPrimary
                            )
                        }
                        .onMove { source, destination in
                            if let from = source.first {
                                let target = destination > from ? destination - 1 : destination
                                player.moveQueueItem(fromDisplayIdx: from, toDisplayIdx: target)
                            }
                        }
                    }
                    .listStyle(.plain)
                    .environment(\.editMode, .constant(.active))
                }
            }
            .navigationTitle(s.queueTitleCount(player.queueDisplayItems.count))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button(s.done) { dismiss() }
                }
            }
        }
    }
}
