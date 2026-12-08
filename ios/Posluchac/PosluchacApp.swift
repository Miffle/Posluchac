import SwiftUI
import UIKit

@main
struct PosluchacApp: App {
    @StateObject private var vm = MainViewModel()

    init() {
        let tabAppearance = UITabBarAppearance()
        tabAppearance.configureWithOpaqueBackground()
        tabAppearance.backgroundColor = UIColor(PosluchacColors.bgSecondary)
        UITabBar.appearance().standardAppearance = tabAppearance
        if #available(iOS 15.0, *) {
            UITabBar.appearance().scrollEdgeAppearance = tabAppearance
        }
        UIScrollView.appearance().keyboardDismissMode = .interactive
    }

    var body: some Scene {
        WindowGroup {
            MainContentView(vm: vm, player: vm.player)
                .preferredColorScheme(.dark)
                .onOpenURL { url in
                    if url.scheme?.lowercased() == "posluchac" {
                        Task { await vm.handleShareDeepLink(url) }
                    } else {
                        Task { await vm.openExternalAudioFile(url) }
                    }
                }
        }
    }
}

private struct MainContentView: View {
    @ObservedObject var vm: MainViewModel
    @ObservedObject var player: AudioPlayerService

    var body: some View {
        ZStack(alignment: .bottom) {
            TabView(selection: $vm.activeTab) {
                LibraryView(vm: vm, player: player)
                    .tabItem {
                        Label(vm.s.tabLibrary, systemImage: "music.note.house")
                    }
                    .tag(MainTab.library)

                SearchView(vm: vm)
                    .tabItem {
                        Label(vm.s.tabSearch, systemImage: "magnifyingglass")
                    }
                    .tag(MainTab.search)

                DownloadsView(vm: vm)
                    .tabItem {
                        Label(vm.s.tabDownloads, systemImage: "arrow.down.circle")
                    }
                    .tag(MainTab.downloads)

                RemoteView(vm: vm)
                    .tabItem {
                        Label(vm.s.tabRemote, systemImage: "desktopcomputer")
                    }
                    .tag(MainTab.remote)

                SettingsView(vm: vm)
                    .tabItem {
                        Label(vm.s.tabSettings, systemImage: "gearshape")
                    }
                    .tag(MainTab.settings)
            }
            .accentColor(PosluchacColors.accentAmber)

            VStack(spacing: 8) {
                if let banner = vm.statusBanner {
                    Text(banner)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(PosluchacColors.textPrimary)
                        .padding(.horizontal, 14)
                        .padding(.vertical, 8)
                        .background(PosluchacColors.surfaceElevated)
                        .cornerRadius(20)
                        .shadow(radius: 6)
                        .onTapGesture {
                            vm.statusBanner = nil
                        }
                        .task(id: banner) {
                            try? await Task.sleep(nanoseconds: 2_800_000_000)
                            if vm.statusBanner == banner {
                                vm.statusBanner = nil
                            }
                        }
                }

                if let track = player.currentTrack {
                    MiniPlayerBar(track: track, unknownArtist: vm.s.unknownArtist, player: player) {
                        vm.isFullPlayerPresented = true
                    }
                    .padding(.horizontal, 10)
                    .padding(.bottom, 54)
                }
            }
        }
        .sheet(isPresented: $vm.isFullPlayerPresented) {
            FullPlayerView(vm: vm, player: player)
        }
        .sheet(item: $vm.downloadedUpdateIpa) { item in
            ShareSheet(activityItems: [item.url])
        }
        .alert(
            vm.s.updateAvailableTitle(vm.updateInfo?.version ?? ""),
            isPresented: Binding(
                get: { vm.updateInfo != nil },
                set: { if !$0 { vm.updateInfo = nil } }
            ),
            presenting: vm.updateInfo
        ) { info in
            if vm.isTrollStoreAvailable {
                Button(vm.s.installViaTrollStore) {
                    vm.openUpdateInTrollStore(info)
                }
            }
            Button(vm.s.downloadIpa) {
                Task { await vm.downloadUpdateIpa(info) }
            }
            Button(vm.s.laterBtn, role: .cancel) {}
        } message: { info in
            Text(info.notes.isEmpty ? vm.s.updateFallbackNotes : info.notes)
        }
    }
}

struct IdentifiableURL: Identifiable {
    let id = UUID()
    let url: URL
}

private struct ShareSheet: UIViewControllerRepresentable {
    let activityItems: [Any]

    func makeUIViewController(context: Context) -> UIActivityViewController {
        UIActivityViewController(activityItems: activityItems, applicationActivities: nil)
    }

    func updateUIViewController(_ uiViewController: UIActivityViewController, context: Context) {}
}

private struct MiniPlayerBar: View {
    let track: LocalTrack
    let unknownArtist: String
    @ObservedObject var player: AudioPlayerService
    let onTap: () -> Void

    var body: some View {
        Button(action: onTap) {
            VStack(spacing: 0) {
                GeometryReader { geo in
                    let progress = player.durationSec > 0
                        ? min(1, max(0, player.positionSec / player.durationSec))
                        : 0
                    Rectangle()
                        .fill(PosluchacColors.accentAmber)
                        .frame(width: geo.size.width * progress, height: 2)
                }
                .frame(height: 2)

                HStack(spacing: 12) {
                    CoverThumb(coverPath: track.coverPath, size: 40)

                    VStack(alignment: .leading, spacing: 2) {
                        Text(track.title)
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(PosluchacColors.textPrimary)
                            .lineLimit(1)
                        Text(track.artist.isEmpty ? unknownArtist : track.artist)
                            .font(.system(size: 12))
                            .foregroundColor(PosluchacColors.textSecondary)
                            .lineLimit(1)
                    }

                    Spacer()

                    Button {
                        Haptics.click()
                        player.togglePlayPause()
                    } label: {
                        Image(systemName: player.isPlaying ? "pause.fill" : "play.fill")
                            .font(.system(size: 20))
                            .foregroundColor(PosluchacColors.accentAmber)
                            .frame(width: 36, height: 36)
                    }

                    Button {
                        Haptics.click()
                        player.playNext()
                    } label: {
                        Image(systemName: "forward.fill")
                            .font(.system(size: 17))
                            .foregroundColor(PosluchacColors.textPrimary)
                            .frame(width: 32, height: 36)
                    }
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
            }
            .background(PosluchacColors.surfaceCard)
            .cornerRadius(14)
            .shadow(color: .black.opacity(0.35), radius: 10, y: 4)
        }
        .buttonStyle(.plain)
    }
}
