import SwiftUI

struct SearchView: View {
    @ObservedObject var vm: MainViewModel
    @State private var showSourcesSheet = false
    @State private var newSourceUrl = ""
    @State private var selectedFiles: Set<String> = []

    var body: some View {
        NavigationView {
            ZStack {
                PosluchacColors.bgPrimary.ignoresSafeArea()

                VStack(spacing: 0) {
                    headerBar
                    searchBar
                    formatPills

                    if !vm.isCoreAvailable {
                        Spacer()
                        VStack(spacing: 10) {
                            Image(systemName: "exclamationmark.triangle")
                                .font(.system(size: 38))
                                .foregroundColor(PosluchacColors.accentAmber)
                            Text(vm.s.coreNotLoadedTitle)
                                .font(.system(size: 16, weight: .semibold))
                                .foregroundColor(PosluchacColors.textPrimary)
                            Text(vm.s.coreNotLoadedSubtitle)
                                .font(.system(size: 13))
                                .foregroundColor(PosluchacColors.textSecondary)
                                .multilineTextAlignment(.center)
                                .padding(.horizontal, 32)
                        }
                        Spacer()
                    } else if vm.isSearching {
                        Spacer()
                        ProgressView(vm.s.searchingProgress)
                            .tint(PosluchacColors.accentAmber)
                            .foregroundColor(PosluchacColors.textSecondary)
                        Spacer()
                    } else if vm.searchResults.isEmpty {
                        Spacer()
                        VStack(spacing: 10) {
                            Image(systemName: "magnifyingglass")
                                .font(.system(size: 38))
                                .foregroundColor(PosluchacColors.textMuted)
                            Text(vm.s.searchEmptyTitle)
                                .font(.system(size: 16, weight: .semibold))
                                .foregroundColor(PosluchacColors.textPrimary)
                            Text(vm.s.searchEmptySubtitle)
                                .font(.system(size: 13))
                                .foregroundColor(PosluchacColors.textSecondary)
                        }
                        Spacer()
                    } else {
                        List(vm.searchResults) { item in
                            Button {
                                Haptics.click()
                                Task { await vm.prepareTorrent(magnetUri: item.magnetUri, title: item.title) }
                            } label: {
                                VStack(alignment: .leading, spacing: 6) {
                                    Text(item.title)
                                        .font(.system(size: 14, weight: .semibold))
                                        .foregroundColor(PosluchacColors.textPrimary)
                                        .lineLimit(2)

                                    HStack(spacing: 12) {
                                        Text(item.source)
                                            .font(.system(size: 11, weight: .semibold))
                                            .foregroundColor(PosluchacColors.accentAmber)
                                        if !item.size.isEmpty {
                                            Text(item.size)
                                                .font(.system(size: 11))
                                                .foregroundColor(PosluchacColors.textSecondary)
                                        }
                                        Spacer()
                                        Text("▲ \(item.seeders)  ▼ \(item.leechers)")
                                            .font(.system(size: 11, design: .monospaced))
                                            .foregroundColor(PosluchacColors.successGreen)
                                    }
                                }
                                .padding(.vertical, 4)
                            }
                            .listRowBackground(PosluchacColors.bgPrimary)
                        }
                        .listStyle(.plain)
                    }
                }
            }
            .navigationBarHidden(true)
        }
        .navigationViewStyle(.stack)
        .sheet(isPresented: $showSourcesSheet) {
            sourcesSheet
        }
        .sheet(
            isPresented: Binding(
                get: { vm.pendingTorrent != nil },
                set: { if !$0 { Task { await vm.cancelPendingTorrent() } } }
            )
        ) {
            if let pending = vm.pendingTorrent {
                torrentFilePickerSheet(pending: pending)
            }
        }
        .alert(
            vm.s.noWifiTitle,
            isPresented: Binding(
                get: { vm.wifiWarningPending != nil },
                set: { if !$0 { vm.wifiWarningPending = nil } }
            )
        ) {
            Button(vm.s.noWifiDownloadCellular, role: .destructive) {
                if let w = vm.wifiWarningPending {
                    Task { await vm.confirmDownload(infoHash: w.infoHash, selectedPaths: w.paths, bypassWifiCheck: true) }
                }
            }
            Button(vm.s.cancel, role: .cancel) {
                vm.wifiWarningPending = nil
            }
        } message: {
            Text(vm.s.noWifiMessage)
        }
    }

    private var headerBar: some View {
        HStack {
            Text(vm.s.searchTitle)
                .font(.system(size: 24, weight: .bold))
                .foregroundColor(PosluchacColors.textPrimary)
            Spacer()
            Button {
                Haptics.click()
                showSourcesSheet = true
            } label: {
                Label(vm.s.sourcesBtnCount(vm.sources.count), systemImage: "tray.full")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(PosluchacColors.accentAmber)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 7)
                    .background(PosluchacColors.surfaceCard)
                    .cornerRadius(16)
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
            TextField(vm.s.searchPlaceholder, text: $vm.searchQuery)
                .foregroundColor(PosluchacColors.textPrimary)
                .submitLabel(.search)
                .onSubmit {
                    hideKeyboard()
                    Task { await vm.performSearch() }
                }
            Button {
                Haptics.click()
                hideKeyboard()
                Task { await vm.performSearch() }
            } label: {
                Text(vm.s.findBtn)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(PosluchacColors.accentText)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 6)
                    .background(PosluchacColors.accentAmber)
                    .cornerRadius(10)
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(PosluchacColors.surfaceCard)
        .cornerRadius(12)
        .padding(.horizontal, 16)
        .padding(.bottom, 10)
    }

    private var formatPills: some View {
        HStack(spacing: 8) {
            ForEach(["all", "flac", "mp3"], id: \.self) { fmt in
                let isSelected = vm.formatFilter == fmt
                Button {
                    vm.formatFilter = fmt
                    if !vm.searchQuery.isEmpty {
                        Task { await vm.performSearch() }
                    }
                } label: {
                    Text(fmt == "all" ? vm.s.filterAllFormats : fmt.uppercased())
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(isSelected ? PosluchacColors.accentText : PosluchacColors.textSecondary)
                        .padding(.horizontal, 14)
                        .padding(.vertical, 6)
                        .background(isSelected ? PosluchacColors.accentAmber : PosluchacColors.surfaceCard)
                        .cornerRadius(16)
                }
            }
            Spacer()
        }
        .padding(.horizontal, 16)
        .padding(.bottom, 10)
    }

    private var sourcesSheet: some View {
        NavigationView {
            List {
                Section(vm.s.addJsonSourceSection) {
                    HStack {
                        TextField("https://...", text: $newSourceUrl)
                            .keyboardType(.URL)
                            .autocapitalization(.none)
                        Button(vm.s.add) {
                            let url = newSourceUrl
                            newSourceUrl = ""
                            Task { await vm.addSource(url: url) }
                        }
                        .disabled(newSourceUrl.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    }
                }

                Section(vm.s.activeSourcesSection) {
                    if vm.sources.isEmpty {
                        Text(vm.s.noSourcesText)
                            .foregroundColor(.secondary)
                    } else {
                        ForEach(vm.sources) { src in
                            VStack(alignment: .leading, spacing: 2) {
                                Text(src.name)
                                    .font(.headline)
                                Text(vm.s.sourceItemsLine(src.itemCount, src.url))
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                            }
                            .swipeActions {
                                Button(role: .destructive) {
                                    Task { await vm.deleteSource(id: src.id) }
                                } label: {
                                    Label(vm.s.delete, systemImage: "trash")
                                }
                            }
                        }
                    }
                }
            }
            .navigationTitle(vm.s.sourcesSheetTitle)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(vm.s.refreshBtn) {
                        Task { await vm.syncSources() }
                    }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(vm.s.done) { showSourcesSheet = false }
                }
            }
        }
    }

    private func torrentFilePickerSheet(pending: PendingTorrent) -> some View {
        let files = pending.files ?? []
        return NavigationView {
            List {
                Section(pending.name ?? vm.s.torrentFilesSection) {
                    ForEach(files) { file in
                        let isSelected = selectedFiles.contains(file.path) || selectedFiles.isEmpty
                        Button {
                            if selectedFiles.isEmpty {
                                selectedFiles = Set(files.map { $0.path })
                            }
                            if selectedFiles.contains(file.path) {
                                selectedFiles.remove(file.path)
                            } else {
                                selectedFiles.insert(file.path)
                            }
                        } label: {
                            HStack {
                                Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                                    .foregroundColor(PosluchacColors.accentAmber)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(URL(fileURLWithPath: file.path).lastPathComponent)
                                        .font(.system(size: 14))
                                        .foregroundColor(.primary)
                                        .lineLimit(2)
                                    Text(ByteCountFormatter.string(fromByteCount: file.length, countStyle: .file))
                                        .font(.caption)
                                        .foregroundColor(.secondary)
                                }
                            }
                        }
                    }
                }
            }
            .navigationTitle(vm.s.selectFilesTitle)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(vm.s.cancel) {
                        selectedFiles.removeAll()
                        Task { await vm.cancelPendingTorrent() }
                    }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(vm.s.download) {
                        let paths = selectedFiles.isEmpty ? files.map { $0.path } : Array(selectedFiles)
                        selectedFiles.removeAll()
                        if let ih = pending.infoHash {
                            Task { await vm.confirmDownload(infoHash: ih, selectedPaths: paths) }
                        }
                    }
                    .disabled(pending.infoHash == nil)
                }
            }
        }
    }
}

struct DownloadsView: View {
    @ObservedObject var vm: MainViewModel

    var body: some View {
        NavigationView {
            ZStack {
                PosluchacColors.bgPrimary.ignoresSafeArea()

                VStack(spacing: 0) {
                    HStack {
                        Text(vm.s.downloadsTitle)
                            .font(.system(size: 24, weight: .bold))
                            .foregroundColor(PosluchacColors.textPrimary)
                        Spacer()
                    }
                    .padding(.horizontal, 16)
                    .padding(.top, 10)
                    .padding(.bottom, 8)

                    if vm.downloads.isEmpty {
                        Spacer()
                        VStack(spacing: 10) {
                            Image(systemName: "arrow.down.circle")
                                .font(.system(size: 40))
                                .foregroundColor(PosluchacColors.textMuted)
                            Text(vm.s.noActiveDownloads)
                                .font(.system(size: 16, weight: .semibold))
                                .foregroundColor(PosluchacColors.textPrimary)
                            Text(vm.s.downloadsEmptyHint)
                                .font(.system(size: 13))
                                .foregroundColor(PosluchacColors.textSecondary)
                                .multilineTextAlignment(.center)
                                .padding(.horizontal, 36)
                        }
                        Spacer()
                    } else {
                        List(vm.downloads) { item in
                            VStack(alignment: .leading, spacing: 8) {
                                HStack {
                                    Text(item.name)
                                        .font(.system(size: 15, weight: .semibold))
                                        .foregroundColor(PosluchacColors.textPrimary)
                                        .lineLimit(1)
                                    Spacer()
                                    Text(String(format: "%.1f%%", item.percentDone))
                                        .font(.system(size: 13, weight: .bold, design: .monospaced))
                                        .foregroundColor(PosluchacColors.accentAmber)
                                }

                                ProgressView(value: min(100, max(0, item.percentDone)), total: 100)
                                    .tint(PosluchacColors.accentAmber)

                                HStack(spacing: 12) {
                                    Text("\(ByteCountFormatter.string(fromByteCount: item.downloaded, countStyle: .file)) / \(ByteCountFormatter.string(fromByteCount: item.total, countStyle: .file))")
                                    Spacer()
                                    Text("\(ByteCountFormatter.string(fromByteCount: Int64(item.downloadSpeed), countStyle: .file))/с")
                                    Text("P: \(item.peers)")
                                }
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(PosluchacColors.textSecondary)

                                HStack(spacing: 12) {
                                    if item.state == "paused" {
                                        Button(vm.s.resumeBtn) {
                                            Task { await vm.resumeTorrent(infoHash: item.infoHash) }
                                        }
                                        .font(.system(size: 12, weight: .semibold))
                                        .foregroundColor(PosluchacColors.accentAmber)
                                    } else {
                                        Button(vm.s.pauseBtn) {
                                            Task { await vm.pauseTorrent(infoHash: item.infoHash) }
                                        }
                                        .font(.system(size: 12, weight: .semibold))
                                        .foregroundColor(PosluchacColors.textSecondary)
                                    }

                                    Spacer()

                                    Button(vm.s.delete, role: .destructive) {
                                        Task { await vm.removeTorrent(infoHash: item.infoHash) }
                                    }
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundColor(PosluchacColors.dangerRed)
                                }
                            }
                            .padding(.vertical, 6)
                            .listRowBackground(PosluchacColors.bgPrimary)
                        }
                        .listStyle(.plain)
                    }
                }
            }
            .navigationBarHidden(true)
        }
        .navigationViewStyle(.stack)
    }
}
