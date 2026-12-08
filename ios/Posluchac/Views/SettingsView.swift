import SwiftUI
import UniformTypeIdentifiers

struct SettingsView: View {
    @ObservedObject var vm: MainViewModel
    @State private var showFolderPicker = false

    private var appVersion: String {
        Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "1.7.2"
    }

    var body: some View {
        NavigationView {
            ZStack {
                PosluchacColors.bgPrimary.ignoresSafeArea()

                ScrollView {
                    VStack(alignment: .leading, spacing: 16) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(vm.s.settingsTitle)
                                .font(.system(size: 24, weight: .bold))
                                .foregroundColor(PosluchacColors.textPrimary)
                            Text(vm.s.settingsSubtitle)
                                .font(.system(size: 13))
                                .foregroundColor(PosluchacColors.textSecondary)
                        }

                        languageCard
                        folderCard
                        updatesCard

                        Spacer().frame(height: 80)
                    }
                    .padding(16)
                }
            }
            .navigationBarHidden(true)
        }
        .navigationViewStyle(.stack)
        .fileImporter(
            isPresented: $showFolderPicker,
            allowedContentTypes: [.folder],
            allowsMultipleSelection: false
        ) { result in
            if case .success(let urls) = result, let url = urls.first {
                Task { await vm.setCustomMusicFolder(url: url) }
            }
        }
    }

    private var languageCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "globe")
                    .foregroundColor(PosluchacColors.accentAmber)
                Text(vm.s.languageSectionTitle)
                    .font(.system(size: 15, weight: .bold))
                    .foregroundColor(PosluchacColors.textPrimary)
            }

            Text(vm.s.languageSectionDesc)
                .font(.system(size: 12.5))
                .foregroundColor(PosluchacColors.textSecondary)

            HStack(spacing: 10) {
                languageOption(lang: .ru, label: vm.s.languageRu)
                languageOption(lang: .en, label: vm.s.languageEn)
            }
        }
        .padding(14)
        .background(PosluchacColors.surfaceCard)
        .cornerRadius(14)
    }

    private func languageOption(lang: AppLanguage, label: String) -> some View {
        let selected = vm.language == lang
        return Button {
            Haptics.click()
            vm.setLanguage(lang)
        } label: {
            HStack {
                Text(label)
                    .font(.system(size: 14, weight: selected ? .semibold : .medium))
                    .foregroundColor(selected ? PosluchacColors.accentAmber : PosluchacColors.textPrimary)
                Spacer()
                if selected {
                    Image(systemName: "checkmark")
                        .font(.system(size: 13, weight: .bold))
                        .foregroundColor(PosluchacColors.accentAmber)
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 11)
            .background(selected ? PosluchacColors.accentAmber.opacity(0.16) : PosluchacColors.bgTertiary)
            .overlay(
                RoundedRectangle(cornerRadius: 10)
                    .stroke(selected ? PosluchacColors.accentAmber : Color.clear, lineWidth: 1)
            )
            .cornerRadius(10)
        }
    }

    private var folderCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "folder.fill")
                    .foregroundColor(PosluchacColors.accentAmber)
                Text(vm.s.folderSectionTitle)
                    .font(.system(size: 15, weight: .bold))
                    .foregroundColor(PosluchacColors.textPrimary)
            }

            Text(vm.s.folderSectionDesc)
                .font(.system(size: 12.5))
                .foregroundColor(PosluchacColors.textSecondary)

            Text(vm.s.currentFolderLabel(vm.customFolderName ?? vm.s.defaultFolderName))
                .font(.system(size: 13, weight: .medium))
                .foregroundColor(PosluchacColors.textPrimary)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(10)
                .background(PosluchacColors.surfaceElevated)
                .cornerRadius(8)

            HStack(spacing: 10) {
                Button {
                    Haptics.click()
                    showFolderPicker = true
                } label: {
                    Label(vm.s.chooseFolderBtn, systemImage: "folder.badge.plus")
                        .font(.system(size: 13, weight: .bold))
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                        .foregroundColor(PosluchacColors.accentText)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                        .background(PosluchacColors.accentAmber)
                        .cornerRadius(10)
                }

                Button {
                    Haptics.click()
                    Task { await vm.refreshLibrary() }
                } label: {
                    if vm.isIndexingLibrary {
                        ProgressView()
                            .tint(PosluchacColors.accentAmber)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .background(PosluchacColors.surfaceElevated)
                            .cornerRadius(10)
                    } else {
                        Label(vm.s.rescanLibraryBtn, systemImage: "arrow.clockwise")
                            .font(.system(size: 13, weight: .semibold))
                            .lineLimit(1)
                            .minimumScaleFactor(0.8)
                            .foregroundColor(PosluchacColors.textPrimary)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .background(PosluchacColors.surfaceElevated)
                            .cornerRadius(10)
                    }
                }
                .disabled(vm.isIndexingLibrary)
            }

            if vm.customFolderName != nil {
                Button(role: .destructive) {
                    Task { await vm.setCustomMusicFolder(url: nil) }
                } label: {
                    Text(vm.s.resetFolderBtn)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(PosluchacColors.accentAmber)
                }
                .frame(maxWidth: .infinity, alignment: .trailing)
            }
        }
        .padding(14)
        .background(PosluchacColors.surfaceCard)
        .cornerRadius(14)
    }

    private var updatesCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "arrow.down.circle.fill")
                    .foregroundColor(PosluchacColors.accentAmber)
                Text(vm.s.updatesSectionTitle)
                    .font(.system(size: 15, weight: .bold))
                    .foregroundColor(PosluchacColors.textPrimary)
            }

            HStack {
                Text(vm.s.versionLabel)
                    .foregroundColor(PosluchacColors.textSecondary)
                Spacer()
                Text("v\(appVersion)")
                    .foregroundColor(PosluchacColors.textPrimary)
                    .fontWeight(.medium)
            }
            .font(.system(size: 13))

            HStack {
                Text(vm.s.developerLabel)
                    .foregroundColor(PosluchacColors.textSecondary)
                Spacer()
                Text("Miffle")
                    .foregroundColor(PosluchacColors.textPrimary)
                    .fontWeight(.medium)
            }
            .font(.system(size: 13))

            Toggle(isOn: Binding(
                get: { vm.betaUpdatesEnabled },
                set: { vm.setBetaUpdatesEnabled($0) }
            )) {
                Text(vm.s.betaUpdatesToggle)
                    .font(.system(size: 13.5, weight: .medium))
                    .foregroundColor(PosluchacColors.textPrimary)
            }
            .tint(PosluchacColors.accentAmber)
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(PosluchacColors.bgTertiary)
            .cornerRadius(10)

            Button {
                Haptics.click()
                Task { await vm.checkForUpdates(manual: true) }
            } label: {
                HStack(spacing: 6) {
                    if vm.isCheckingUpdates {
                        ProgressView()
                            .tint(PosluchacColors.accentText)
                            .scaleEffect(0.85)
                        Text(vm.s.checkingUpdatesBtn)
                    } else {
                        Image(systemName: "arrow.down.circle")
                        Text(vm.s.checkUpdatesBtn)
                    }
                }
                .font(.system(size: 14, weight: .bold))
                .foregroundColor(PosluchacColors.accentText)
                .frame(maxWidth: .infinity)
                .padding(.vertical, 10)
                .background(PosluchacColors.accentAmber)
                .cornerRadius(10)
            }
            .disabled(vm.isCheckingUpdates)

            if let repoUrl = URL(string: "https://github.com/Miffle/Posluchac") {
                Link(destination: repoUrl) {
                    Label(vm.s.githubRepoBtn, systemImage: "arrow.up.right.square")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(PosluchacColors.textPrimary)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                        .background(PosluchacColors.surfaceElevated)
                        .cornerRadius(10)
                }
            }
        }
        .padding(14)
        .background(PosluchacColors.surfaceCard)
        .cornerRadius(14)
    }
}
