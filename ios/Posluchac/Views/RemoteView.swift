import SwiftUI

struct RemoteView: View {
    @ObservedObject var vm: MainViewModel
    @State private var portText: String = ""
    @State private var isSeeking = false
    @State private var seekValue: Double = 0
    @State private var isDraggingVolume = false
    @State private var volumeValue: Double = 0.8

    var body: some View {
        NavigationView {
            ZStack {
                PosluchacColors.bgPrimary.ignoresSafeArea()

                ScrollView {
                    VStack(spacing: 16) {
                        HStack {
                            Text(vm.s.remoteTitle)
                                .font(.system(size: 24, weight: .bold))
                                .foregroundColor(PosluchacColors.textPrimary)
                            Spacer()
                            if vm.isRemoteConnected {
                                Label(vm.s.connectedLabel, systemImage: "circle.fill")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundColor(PosluchacColors.successGreen)
                            }
                        }

                        connectionCard

                        if vm.isRemoteConnected, let status = vm.remoteStatus {
                            remotePlayerCard(status: status)
                        }
                    }
                    .padding(16)
                }
            }
            .navigationBarHidden(true)
            .onAppear {
                portText = String(vm.remotePort)
                if let vol = vm.remoteStatus?.volume {
                    volumeValue = vol
                }
            }
        }
        .navigationViewStyle(.stack)
        .onTapGesture {
            hideKeyboard()
        }
        .toolbar {
            ToolbarItemGroup(placement: .keyboard) {
                Spacer()
                Button(vm.s.done) {
                    hideKeyboard()
                }
            }
        }
    }

    private var connectionCard: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text(vm.s.lanConnectionTitle)
                    .font(.system(size: 15, weight: .bold))
                    .foregroundColor(PosluchacColors.textPrimary)
                Spacer()
                Button {
                    Haptics.click()
                    hideKeyboard()
                    Task { await vm.scanLanHosts() }
                } label: {
                    if vm.isScanningLan {
                        ProgressView()
                            .tint(PosluchacColors.accentAmber)
                            .scaleEffect(0.8)
                    } else {
                        Label(vm.s.findPcBtn, systemImage: "antenna.radiowaves.left.and.right")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundColor(PosluchacColors.accentAmber)
                    }
                }
            }

            if !vm.discoveredHosts.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(vm.discoveredHosts) { host in
                            Button {
                                vm.remoteHost = host.ip ?? ""
                                if let p = host.port {
                                    vm.remotePort = p
                                    portText = String(p)
                                }
                            } label: {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(host.host ?? "Posluchac PC")
                                        .font(.system(size: 12, weight: .semibold))
                                    Text(host.ip ?? "")
                                        .font(.system(size: 11, design: .monospaced))
                                }
                                .foregroundColor(PosluchacColors.textPrimary)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 6)
                                .background(PosluchacColors.surfaceElevated)
                                .cornerRadius(8)
                            }
                        }
                    }
                }
            }

            HStack(spacing: 8) {
                TextField(vm.s.ipPlaceholder, text: $vm.remoteHost)
                    .keyboardType(.decimalPad)
                    .padding(10)
                    .background(PosluchacColors.bgTertiary)
                    .cornerRadius(8)
                    .foregroundColor(PosluchacColors.textPrimary)

                TextField(vm.s.portPlaceholder, text: $portText)
                    .keyboardType(.numberPad)
                    .frame(width: 72)
                    .padding(10)
                    .background(PosluchacColors.bgTertiary)
                    .cornerRadius(8)
                    .foregroundColor(PosluchacColors.textPrimary)
            }

            SecureField(vm.s.pinPlaceholder, text: $vm.remotePin)
                .keyboardType(.numberPad)
                .padding(10)
                .background(PosluchacColors.bgTertiary)
                .cornerRadius(8)
                .foregroundColor(PosluchacColors.textPrimary)

            if let err = vm.remoteError {
                Text(err)
                    .font(.system(size: 12))
                    .foregroundColor(PosluchacColors.dangerRed)
            }

            Button {
                Haptics.click()
                hideKeyboard()
                if vm.isRemoteConnected {
                    vm.disconnectRemote()
                } else {
                    let parsedPort = Int(portText) ?? 8765
                    vm.connectRemote(host: vm.remoteHost, port: parsedPort, pin: vm.remotePin)
                }
            } label: {
                Text(vm.isRemoteConnected ? vm.s.disconnectBtn : vm.s.connectBtn)
                    .font(.system(size: 14, weight: .bold))
                    .foregroundColor(vm.isRemoteConnected ? PosluchacColors.textPrimary : PosluchacColors.accentText)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 11)
                    .background(vm.isRemoteConnected ? PosluchacColors.surfaceElevated : PosluchacColors.accentAmber)
                    .cornerRadius(10)
            }
        }
        .padding(14)
        .background(PosluchacColors.surfaceCard)
        .cornerRadius(14)
    }

    private func remotePlayerCard(status: RemoteStatus) -> some View {
        VStack(spacing: 16) {
            VStack(spacing: 4) {
                Text(status.track?.title ?? vm.s.nothingPlaying)
                    .font(.system(size: 18, weight: .bold))
                    .foregroundColor(PosluchacColors.textPrimary)
                    .lineLimit(1)
                let sub = [status.track?.artist, status.track?.album]
                    .compactMap { $0 }
                    .filter { !$0.isEmpty }
                    .joined(separator: " • ")
                Text(sub.isEmpty ? (status.host ?? "ПК") : sub)
                    .font(.system(size: 13))
                    .foregroundColor(PosluchacColors.textSecondary)
                    .lineLimit(1)
            }

            let duration = max(1, status.durationSec)
            let displayedPos = isSeeking ? seekValue : status.positionSec

            VStack(spacing: 4) {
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
                            vm.sendRemoteSeek(seconds: seekValue)
                            isSeeking = false
                        }
                    }
                )
                .tint(PosluchacColors.accentAmber)

                HStack {
                    Text(formatTime(displayedPos))
                    Spacer()
                    Text(formatTime(status.durationSec))
                }
                .font(.system(size: 11, design: .monospaced))
                .foregroundColor(PosluchacColors.textMuted)
            }

            HStack(spacing: 36) {
                Button {
                    Haptics.click()
                    vm.sendRemoteAction("prev")
                } label: {
                    Image(systemName: "backward.fill")
                        .font(.system(size: 26))
                        .foregroundColor(PosluchacColors.textPrimary)
                }

                Button {
                    Haptics.click()
                    vm.sendRemoteAction("playpause")
                } label: {
                    Image(systemName: status.state == "playing" ? "pause.circle.fill" : "play.circle.fill")
                        .font(.system(size: 56))
                        .foregroundColor(PosluchacColors.accentAmber)
                }

                Button {
                    Haptics.click()
                    vm.sendRemoteAction("next")
                } label: {
                    Image(systemName: "forward.fill")
                        .font(.system(size: 26))
                        .foregroundColor(PosluchacColors.textPrimary)
                }
            }

            HStack(spacing: 10) {
                Image(systemName: "speaker.fill")
                    .foregroundColor(PosluchacColors.textSecondary)
                Slider(
                    value: Binding(
                        get: { isDraggingVolume ? volumeValue : status.volume },
                        set: { val in
                            isDraggingVolume = true
                            volumeValue = val
                        }
                    ),
                    in: 0...1,
                    onEditingChanged: { editing in
                        if !editing {
                            vm.sendRemoteVolume(volumeValue)
                            isDraggingVolume = false
                        }
                    }
                )
                .tint(PosluchacColors.accentAmber)
                Image(systemName: "speaker.wave.3.fill")
                    .foregroundColor(PosluchacColors.textSecondary)
            }
        }
        .padding(16)
        .background(PosluchacColors.surfaceCard)
        .cornerRadius(14)
    }

    private func formatTime(_ sec: Double) -> String {
        guard sec.isFinite && sec >= 0 else { return "0:00" }
        let total = Int(sec)
        return String(format: "%d:%02d", total / 60, total % 60)
    }
}
