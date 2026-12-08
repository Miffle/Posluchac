import SwiftUI

enum LibraryFilter: String, CaseIterable, Identifiable {
    case all
    case artists
    case favourites
    case playlists

    var id: String { rawValue }

    func title(_ s: AppStrings) -> String {
        switch self {
        case .all: return s.filterAll
        case .artists: return s.filterArtists
        case .favourites: return s.filterFavourites
        case .playlists: return s.filterPlaylists
        }
    }
}

struct LibraryView: View {
    @ObservedObject var vm: MainViewModel
    @ObservedObject var player: AudioPlayerService

    @State private var filter: LibraryFilter = .all
    @State private var searchText: String = ""
    @State private var selectedArtist: String? = nil
    @State private var selectedPlaylist: LocalPlaylist? = nil

    @State private var showCreatePlaylist = false
    @State private var newPlaylistName = ""

    @State private var trackToEdit: LocalTrack? = nil
    @State private var trackForPlaylist: LocalTrack? = nil
    @State private var trackToDelete: LocalTrack? = nil

    private var filteredTracks: [LocalTrack] {
        let base: [LocalTrack]
        switch filter {
        case .all:
            base = vm.library.tracks
        case .favourites:
            base = vm.library.tracks.filter { $0.isFavourite }
        case .artists, .playlists:
            base = vm.library.tracks
        }

        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return base }
        return base.filter {
            $0.title.lowercased().contains(q) ||
            $0.artist.lowercased().contains(q) ||
            $0.album.lowercased().contains(q)
        }
    }

    var body: some View {
        NavigationView {
            ZStack {
                PosluchacColors.bgPrimary.ignoresSafeArea()

                VStack(spacing: 0) {
                    headerBar
                    searchBar
                    filterPills

                    if vm.isIndexingLibrary && vm.library.tracks.isEmpty {
                        Spacer()
                        ProgressView(vm.s.indexingLibrary)
                            .tint(PosluchacColors.accentAmber)
                            .foregroundColor(PosluchacColors.textSecondary)
                        Spacer()
                    } else {
                        contentArea
                    }
                }
            }
            .navigationBarHidden(true)
        }
        .navigationViewStyle(.stack)
        .alert(vm.s.newPlaylistTitle, isPresented: $showCreatePlaylist) {
            TextField(vm.s.playlistNamePlaceholder, text: $newPlaylistName)
            Button(vm.s.createBtn) {
                let name = newPlaylistName
                newPlaylistName = ""
                Task { await vm.createPlaylist(name: name) }
            }
            Button(vm.s.cancel, role: .cancel) { newPlaylistName = "" }
        }
        .sheet(item: $trackToEdit) { track in
            EditMetadataSheet(track: track, s: vm.s) { title, artist, album in
                Task {
                    await vm.updateTrackMetadata(trackId: track.id, title: title, artist: artist, album: album)
                }
            }
        }
        .sheet(item: $trackForPlaylist) { track in
            AddToPlaylistSheet(
                track: track,
                playlists: vm.library.playlists,
                s: vm.s,
                onSelect: { playlistName in
                    Task { await vm.addTrackToPlaylist(playlistName: playlistName, trackId: track.id) }
                },
                onCreateNew: { name in
                    Task {
                        await vm.createPlaylist(name: name)
                        await vm.addTrackToPlaylist(playlistName: name, trackId: track.id)
                    }
                }
            )
        }
        .confirmationDialog(
            vm.s.deleteTrackTitle(trackToDelete?.title ?? ""),
            isPresented: Binding(
                get: { trackToDelete != nil },
                set: { if !$0 { trackToDelete = nil } }
            ),
            titleVisibility: .visible
        ) {
            Button(vm.s.removeFromListOnly, role: .destructive) {
                if let t = trackToDelete {
                    Task { await vm.deleteTrack(track: t, deleteFile: false) }
                }
                trackToDelete = nil
            }
            Button(vm.s.deleteFileFromDevice, role: .destructive) {
                if let t = trackToDelete {
                    Task { await vm.deleteTrack(track: t, deleteFile: true) }
                }
                trackToDelete = nil
            }
            Button(vm.s.cancel, role: .cancel) { trackToDelete = nil }
        }
    }

    private var headerBar: some View {
        HStack(spacing: 10) {
            VStack(alignment: .leading, spacing: 2) {
                Text(vm.s.libraryTitle)
                    .font(.system(size: 24, weight: .bold))
                    .foregroundColor(PosluchacColors.textPrimary)

                HStack(spacing: 6) {
                    Image(systemName: "folder.fill")
                        .font(.system(size: 11))
                        .foregroundColor(PosluchacColors.accentAmber)
                    Text(vm.customFolderName ?? vm.s.defaultFolderName)
                        .font(.system(size: 12))
                        .foregroundColor(PosluchacColors.textSecondary)
                        .lineLimit(1)
                }
            }

            Spacer()

            if vm.isIndexingLibrary {
                ProgressView()
                    .tint(PosluchacColors.accentAmber)
                    .scaleEffect(0.85)
            } else {
                Button {
                    Haptics.click()
                    Task { await vm.refreshLibrary() }
                } label: {
                    Image(systemName: "arrow.clockwise")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundColor(PosluchacColors.textPrimary)
                        .padding(8)
                        .background(PosluchacColors.surfaceCard)
                        .clipShape(Circle())
                }
            }
        }
        .padding(.horizontal, 16)
        .padding(.top, 10)
        .padding(.bottom, 8)
    }

    private var searchBar: some View {
        HStack(spacing: 8) {
            Image(systemName: "magnifyingglass")
                .foregroundColor(PosluchacColors.textMuted)
            TextField(vm.s.searchLibraryPlaceholder, text: $searchText)
                .foregroundColor(PosluchacColors.textPrimary)
                .autocorrectionDisabled()
                .submitLabel(.done)
                .onSubmit {
                    hideKeyboard()
                }
            if !searchText.isEmpty {
                Button {
                    searchText = ""
                    hideKeyboard()
                } label: {
                    Image(systemName: "xmark.circle.fill")
                        .foregroundColor(PosluchacColors.textMuted)
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 9)
        .background(PosluchacColors.surfaceCard)
        .cornerRadius(12)
        .padding(.horizontal, 16)
        .padding(.bottom, 10)
    }

    private var filterPills: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(LibraryFilter.allCases) { item in
                    let isSelected = filter == item
                    Button {
                        Haptics.click()
                        filter = item
                        if item != .artists { selectedArtist = nil }
                        if item != .playlists { selectedPlaylist = nil }
                    } label: {
                        Text(item.title(vm.s))
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(isSelected ? PosluchacColors.accentText : PosluchacColors.textSecondary)
                            .padding(.horizontal, 14)
                            .padding(.vertical, 7)
                            .background(isSelected ? PosluchacColors.accentAmber : PosluchacColors.surfaceCard)
                            .cornerRadius(18)
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.bottom, 10)
        }
    }

    @ViewBuilder
    private var contentArea: some View {
        switch filter {
        case .all, .favourites:
            trackListView(tracks: filteredTracks)
        case .artists:
            if let artist = selectedArtist {
                artistDetailView(artist: artist)
            } else {
                artistsListView
            }
        case .playlists:
            if let playlist = selectedPlaylist {
                playlistDetailView(playlist: playlist)
            } else {
                playlistsListView
            }
        }
    }

    private func trackListView(tracks: [LocalTrack]) -> some View {
        Group {
            if tracks.isEmpty {
                emptyStateView(
                    icon: filter == .favourites ? "heart.slash" : "music.note.list",
                    title: filter == .favourites ? vm.s.noFavouritesTitle : vm.s.emptyLibraryTitle,
                    subtitle: filter == .favourites
                        ? vm.s.noFavouritesSubtitle
                        : vm.s.emptyLibrarySubtitle
                )
            } else {
                List {
                    ForEach(Array(tracks.enumerated()), id: \.element.id) { index, track in
                        SwipeableTrackRow(
                            track: track,
                            isCurrent: player.currentTrack?.id == track.id,
                            isPlaying: player.currentTrack?.id == track.id && player.isPlaying,
                            s: vm.s,
                            onTap: {
                                if player.currentTrack?.id == track.id {
                                    vm.isFullPlayerPresented = true
                                } else {
                                    player.playQueue(tracks, startIndex: index)
                                }
                            },
                            onSwipeQueue: {
                                let added = player.addToQueue(track)
                                Haptics.queue(added: added)
                                vm.statusBanner = added ? vm.s.addedToQueue : vm.s.alreadyInQueue
                            },
                            onSwipeFavourite: {
                                Haptics.favourite(added: !track.isFavourite)
                                Task { await vm.toggleFavourite(track: track) }
                            },
                            onAddToQueue: {
                                let added = player.addToQueue(track)
                                Haptics.queue(added: added)
                                vm.statusBanner = added ? vm.s.addedToQueue : vm.s.alreadyInQueue
                            },
                            onAddToPlaylist: { trackForPlaylist = track },
                            onEditMetadata: { trackToEdit = track },
                            onDelete: { trackToDelete = track }
                        )
                        .listRowBackground(PosluchacColors.bgPrimary)
                        .listRowSeparatorTint(PosluchacColors.surfaceElevated.opacity(0.4))
                        .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 4, trailing: 16))
                    }
                    Color.clear
                        .frame(height: player.currentTrack != nil ? 78 : 16)
                        .listRowBackground(PosluchacColors.bgPrimary)
                        .listRowSeparator(.hidden)
                }
                .listStyle(.plain)
            }
        }
    }

    private var artistsListView: some View {
        let grouped = Dictionary(grouping: filteredTracks) {
            $0.artist.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? vm.s.unknownArtist : $0.artist
        }
        let sortedArtists = grouped.keys.sorted { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }

        return Group {
            if sortedArtists.isEmpty {
                emptyStateView(icon: "person.2", title: vm.s.noArtistsTitle, subtitle: vm.s.noArtistsSubtitle)
            } else {
                List {
                    ForEach(sortedArtists, id: \.self) { artist in
                        let tracks = grouped[artist] ?? []
                        Button {
                            Haptics.click()
                            selectedArtist = artist
                        } label: {
                            HStack(spacing: 12) {
                                CoverThumb(coverPath: tracks.first(where: { !$0.coverPath.isEmpty })?.coverPath ?? "", size: 46)
                                VStack(alignment: .leading, spacing: 3) {
                                    Text(artist)
                                        .font(.system(size: 15, weight: .semibold))
                                        .foregroundColor(PosluchacColors.textPrimary)
                                    Text(vm.s.tracksCount(tracks.count))
                                        .font(.system(size: 12))
                                        .foregroundColor(PosluchacColors.textSecondary)
                                }
                                Spacer()
                                Image(systemName: "chevron.right")
                                    .font(.system(size: 13))
                                    .foregroundColor(PosluchacColors.textMuted)
                            }
                            .padding(.vertical, 4)
                        }
                        .listRowBackground(PosluchacColors.bgPrimary)
                    }
                }
                .listStyle(.plain)
            }
        }
    }

    private func artistDetailView(artist: String) -> some View {
        let artistTracks = filteredTracks.filter {
            let a = $0.artist.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? vm.s.unknownArtist : $0.artist
            return a == artist
        }
        let albums = Dictionary(grouping: artistTracks) {
            $0.album.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? vm.s.noAlbum : $0.album
        }
        let sortedAlbums = albums.keys.sorted { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }

        return VStack(spacing: 0) {
            HStack {
                Button {
                    selectedArtist = nil
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "chevron.left")
                        Text(vm.s.filterArtists)
                    }
                    .foregroundColor(PosluchacColors.accentAmber)
                }
                Spacer()
                Text(artist)
                    .font(.system(size: 16, weight: .bold))
                    .foregroundColor(PosluchacColors.textPrimary)
                    .lineLimit(1)
                Spacer()
                Button(vm.s.playAll) {
                    player.playQueue(artistTracks, startIndex: 0)
                }
                .font(.system(size: 13, weight: .semibold))
                .foregroundColor(PosluchacColors.accentAmber)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 8)

            List {
                ForEach(sortedAlbums, id: \.self) { album in
                    let albumTracks = albums[album] ?? []
                    Section {
                        ForEach(Array(albumTracks.enumerated()), id: \.element.id) { idx, track in
                            SwipeableTrackRow(
                                track: track,
                                isCurrent: player.currentTrack?.id == track.id,
                                isPlaying: player.currentTrack?.id == track.id && player.isPlaying,
                                s: vm.s,
                                onTap: { player.playQueue(albumTracks, startIndex: idx) },
                                onSwipeQueue: {
                                    let added = player.addToQueue(track)
                                    Haptics.queue(added: added)
                                },
                                onSwipeFavourite: {
                                    Haptics.favourite(added: !track.isFavourite)
                                    Task { await vm.toggleFavourite(track: track) }
                                },
                                onAddToQueue: { _ = player.addToQueue(track) },
                                onAddToPlaylist: { trackForPlaylist = track },
                                onEditMetadata: { trackToEdit = track },
                                onDelete: { trackToDelete = track }
                            )
                            .listRowBackground(PosluchacColors.bgPrimary)
                        }
                    } header: {
                        Text(album)
                            .font(.system(size: 13, weight: .bold))
                            .foregroundColor(PosluchacColors.accentAmber)
                    }
                }
            }
            .listStyle(.plain)
        }
    }

    private var playlistsListView: some View {
        VStack(spacing: 0) {
            HStack {
                Spacer()
                Button {
                    showCreatePlaylist = true
                } label: {
                    Label(vm.s.createPlaylist, systemImage: "plus.circle.fill")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(PosluchacColors.accentAmber)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 6)
            }

            if vm.library.playlists.isEmpty {
                emptyStateView(icon: "text.badge.plus", title: vm.s.noPlaylistsTitle, subtitle: vm.s.noPlaylistsSubtitle)
            } else {
                List {
                    ForEach(vm.library.playlists) { pl in
                        Button {
                            selectedPlaylist = pl
                        } label: {
                            HStack {
                                Image(systemName: "music.note.list")
                                    .foregroundColor(PosluchacColors.accentAmber)
                                    .frame(width: 36, height: 36)
                                    .background(PosluchacColors.surfaceCard)
                                    .cornerRadius(8)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(pl.name)
                                        .font(.system(size: 15, weight: .semibold))
                                        .foregroundColor(PosluchacColors.textPrimary)
                                    Text(vm.s.tracksCount(pl.trackIds.count))
                                        .font(.system(size: 12))
                                        .foregroundColor(PosluchacColors.textSecondary)
                                }
                                Spacer()
                                Image(systemName: "chevron.right")
                                    .foregroundColor(PosluchacColors.textMuted)
                            }
                        }
                        .listRowBackground(PosluchacColors.bgPrimary)
                    }
                }
                .listStyle(.plain)
            }
        }
    }

    private func playlistDetailView(playlist: LocalPlaylist) -> some View {
        let trackMap = Dictionary(uniqueKeysWithValues: vm.library.tracks.map { ($0.id, $0) })
        let plTracks = playlist.trackIds.compactMap { trackMap[$0] }

        return VStack(spacing: 0) {
            HStack {
                Button {
                    selectedPlaylist = nil
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "chevron.left")
                        Text(vm.s.filterPlaylists)
                    }
                    .foregroundColor(PosluchacColors.accentAmber)
                }
                Spacer()
                Text(playlist.name)
                    .font(.system(size: 16, weight: .bold))
                    .foregroundColor(PosluchacColors.textPrimary)
                Spacer()
                if !plTracks.isEmpty {
                    Button(vm.s.play) {
                        player.playQueue(plTracks, startIndex: 0)
                    }
                    .foregroundColor(PosluchacColors.accentAmber)
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 8)

            trackListView(tracks: plTracks)
        }
    }

    private func emptyStateView(icon: String, title: String, subtitle: String) -> some View {
        VStack(spacing: 12) {
            Spacer()
            Image(systemName: icon)
                .font(.system(size: 44))
                .foregroundColor(PosluchacColors.textMuted)
            Text(title)
                .font(.system(size: 17, weight: .semibold))
                .foregroundColor(PosluchacColors.textPrimary)
            Text(subtitle)
                .font(.system(size: 13))
                .foregroundColor(PosluchacColors.textSecondary)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 36)
            Spacer()
        }
    }
}

struct CoverThumb: View {
    let coverPath: String
    let size: CGFloat

    var body: some View {
        Group {
            if !coverPath.isEmpty, let img = UIImage(contentsOfFile: coverPath) {
                Image(uiImage: img)
                    .resizable()
                    .scaledToFill()
            } else {
                ZStack {
                    PosluchacColors.surfaceElevated
                    Image(systemName: "music.note")
                        .font(.system(size: size * 0.42))
                        .foregroundColor(PosluchacColors.accentAmber)
                }
            }
        }
        .frame(width: size, height: size)
        .cornerRadius(8)
        .clipped()
    }
}

struct SwipeableTrackRow: View {
    let track: LocalTrack
    let isCurrent: Bool
    let isPlaying: Bool
    let s: AppStrings
    let onTap: () -> Void
    let onSwipeQueue: () -> Void
    let onSwipeFavourite: () -> Void
    let onAddToQueue: () -> Void
    let onAddToPlaylist: () -> Void
    let onEditMetadata: () -> Void
    let onDelete: () -> Void

    @State private var offsetX: CGFloat = 0
    @State private var didTriggerHaptic = false
    private let threshold: CGFloat = 76

    var body: some View {
        ZStack {
            HStack {
                if offsetX > 8 {
                    Label(s.swipeQueue, systemImage: "text.append")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(PosluchacColors.accentAmber)
                        .padding(.leading, 12)
                }
                Spacer()
                if offsetX < -8 {
                    Label(
                        track.isFavourite ? s.swipeRemoveFav : s.swipeFav,
                        systemImage: track.isFavourite ? "heart.slash.fill" : "heart.fill"
                    )
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(PosluchacColors.dangerRed)
                    .padding(.trailing, 12)
                }
            }

            rowContent
                .background(PosluchacColors.bgPrimary)
                .offset(x: offsetX)
                .gesture(
                    DragGesture(minimumDistance: 20)
                        .onChanged { value in
                            let dx = value.translation.width
                            guard abs(dx) > abs(value.translation.height) else { return }
                            offsetX = max(-110, min(110, dx))
                            if abs(offsetX) >= threshold && !didTriggerHaptic {
                                didTriggerHaptic = true
                                Haptics.threshold()
                            } else if abs(offsetX) < threshold {
                                didTriggerHaptic = false
                            }
                        }
                        .onEnded { _ in
                            if offsetX >= threshold {
                                onSwipeQueue()
                            } else if offsetX <= -threshold {
                                onSwipeFavourite()
                            }
                            withAnimation(.spring(response: 0.25, dampingFraction: 0.8)) {
                                offsetX = 0
                            }
                            didTriggerHaptic = false
                        }
                )
        }
    }

    private var rowContent: some View {
        HStack(spacing: 12) {
            Button(action: onTap) {
                HStack(spacing: 12) {
                    CoverThumb(coverPath: track.coverPath, size: 46)

                    VStack(alignment: .leading, spacing: 3) {
                        Text(track.title)
                            .font(.system(size: 15, weight: isCurrent ? .bold : .medium))
                            .foregroundColor(isCurrent ? PosluchacColors.accentAmber : PosluchacColors.textPrimary)
                            .lineLimit(1)

                        let sub = [track.artist, track.album]
                            .filter { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
                            .joined(separator: " • ")
                        Text(sub.isEmpty ? s.unknownArtist : sub)
                            .font(.system(size: 12))
                            .foregroundColor(PosluchacColors.textSecondary)
                            .lineLimit(1)
                    }

                    Spacer()
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if track.isFavourite {
                Image(systemName: "heart.fill")
                    .font(.system(size: 13))
                    .foregroundColor(PosluchacColors.accentAmber)
            }

            Text(formatDuration(track.durationSec))
                .font(.system(size: 12, design: .monospaced))
                .foregroundColor(PosluchacColors.textMuted)

            Menu {
                Button(action: onAddToQueue) {
                    Label(s.addToQueueMenu, systemImage: "text.append")
                }
                Button(action: onSwipeFavourite) {
                    Label(track.isFavourite ? s.removeFromFavMenu : s.addToFavMenu, systemImage: "heart")
                }
                Button(action: onAddToPlaylist) {
                    Label(s.addToPlaylistMenu, systemImage: "music.note.list")
                }
                Button(action: onEditMetadata) {
                    Label(s.editTagsMenu, systemImage: "pencil")
                }
                Divider()
                Button(role: .destructive, action: onDelete) {
                    Label(s.delete, systemImage: "trash")
                }
            } label: {
                Image(systemName: "ellipsis")
                    .font(.system(size: 16))
                    .foregroundColor(PosluchacColors.textSecondary)
                    .frame(width: 28, height: 28)
            }
        }
        .padding(.vertical, 4)
    }

    private func formatDuration(_ sec: Double) -> String {
        guard sec > 0 else { return "--:--" }
        let total = Int(sec)
        return String(format: "%d:%02d", total / 60, total % 60)
    }
}

private struct EditMetadataSheet: View {
    let track: LocalTrack
    let s: AppStrings
    let onSave: (String, String, String) -> Void
    @Environment(\.dismiss) private var dismiss

    @State private var title: String
    @State private var artist: String
    @State private var album: String

    init(track: LocalTrack, s: AppStrings, onSave: @escaping (String, String, String) -> Void) {
        self.track = track
        self.s = s
        self.onSave = onSave
        _title = State(initialValue: track.title)
        _artist = State(initialValue: track.artist)
        _album = State(initialValue: track.album)
    }

    var body: some View {
        NavigationView {
            Form {
                Section(s.metadataSection) {
                    TextField(s.trackTitlePlaceholder, text: $title)
                    TextField(s.trackArtistPlaceholder, text: $artist)
                    TextField(s.trackAlbumPlaceholder, text: $album)
                }
            }
            .navigationTitle(s.editTrackTitle)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(s.cancel) { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(s.save) {
                        onSave(title, artist, album)
                        dismiss()
                    }
                }
            }
        }
    }
}

private struct AddToPlaylistSheet: View {
    let track: LocalTrack
    let playlists: [LocalPlaylist]
    let s: AppStrings
    let onSelect: (String) -> Void
    let onCreateNew: (String) -> Void
    @Environment(\.dismiss) private var dismiss

    @State private var newName = ""

    var body: some View {
        NavigationView {
            List {
                Section(s.createNewSection) {
                    HStack {
                        TextField(s.playlistNamePlaceholder, text: $newName)
                        Button(s.createBtn) {
                            let trimmed = newName.trimmingCharacters(in: .whitespacesAndNewlines)
                            guard !trimmed.isEmpty else { return }
                            onCreateNew(trimmed)
                            dismiss()
                        }
                        .disabled(newName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    }
                }

                if !playlists.isEmpty {
                    Section(s.playlistsSection) {
                        ForEach(playlists) { pl in
                            Button(pl.name) {
                                onSelect(pl.name)
                                dismiss()
                            }
                        }
                    }
                }
            }
            .navigationTitle(s.addToPlaylistTitle)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(s.close) { dismiss() }
                }
            }
        }
    }
}
