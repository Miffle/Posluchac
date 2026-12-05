import Foundation
import Darwin

struct DiscoveredHost: Codable, Identifiable {
    var id: String { ip ?? host ?? UUID().uuidString }
    var ip: String?
    let host: String?
    let port: Int?
    let version: String?
}

final class LanRemoteClient: NSObject, URLSessionWebSocketDelegate {
    private var session: URLSession!
    private var webSocketTask: URLSessionWebSocketTask?
    private var onStatus: ((RemoteStatus) -> Void)?
    private var onClosed: ((String?) -> Void)?
    private var isClosing = false

    override init() {
        super.init()
        let config = URLSessionConfiguration.default
        config.timeoutIntervalForRequest = 5
        self.session = URLSession(configuration: config, delegate: self, delegateQueue: .main)
    }

    func discoverHosts(timeoutSec: Double = 1.2) async -> [DiscoveredHost] {
        await withCheckedContinuation { continuation in
            DispatchQueue.global(qos: .userInitiated).async {
                var found: [String: DiscoveredHost] = [:]
                let sock = socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP)
                guard sock >= 0 else {
                    continuation.resume(returning: [])
                    return
                }
                defer { close(sock) }

                var broadcastEnable: Int32 = 1
                setsockopt(sock, SOL_SOCKET, SO_BROADCAST, &broadcastEnable, socklen_t(MemoryLayout<Int32>.size))

                var tv = timeval(tv_sec: Int(timeoutSec), tv_usec: Int32((timeoutSec.truncatingRemainder(dividingBy: 1)) * 1_000_000))
                setsockopt(sock, SOL_SOCKET, SO_RCVTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))

                var addr = sockaddr_in()
                addr.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
                addr.sin_family = sa_family_t(AF_INET)
                addr.sin_port = UInt16(8766).bigEndian
                addr.sin_addr.s_addr = INADDR_BROADCAST

                let probe = "POSLUCHAC_DISCOVER"
                probe.withCString { cstr in
                    withUnsafePointer(to: &addr) { ptr in
                        ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { sa in
                            _ = sendto(sock, cstr, strlen(cstr), 0, sa, socklen_t(MemoryLayout<sockaddr_in>.size))
                        }
                    }
                }

                var buf = [UInt8](repeating: 0, count: 1024)
                let deadline = Date().addingTimeInterval(timeoutSec)
                while Date() < deadline {
                    var senderAddr = sockaddr_in()
                    var senderLen = socklen_t(MemoryLayout<sockaddr_in>.size)
                    let bytesRead = withUnsafeMutablePointer(to: &senderAddr) { ptr in
                        ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { sa in
                            recvfrom(sock, &buf, buf.count, 0, sa, &senderLen)
                        }
                    }
                    if bytesRead <= 0 { break }
                    let data = Data(bytes: buf, count: bytesRead)
                    if var host = try? JSONDecoder().decode(DiscoveredHost.self, from: data) {
                        var ipBuf = [CChar](repeating: 0, count: Int(INET_ADDRSTRLEN))
                        var inAddr = senderAddr.sin_addr
                        inet_ntop(AF_INET, &inAddr, &ipBuf, socklen_t(INET_ADDRSTRLEN))
                        let ipStr = String(cString: ipBuf)
                        host.ip = ipStr
                        found[ipStr] = host
                    }
                }
                continuation.resume(returning: Array(found.values))
            }
        }
    }

    func ping(host: String, port: Int) async -> DiscoveredHost? {
        guard let url = URL(string: "http://\(host):\(port)/api/ping") else { return nil }
        var req = URLRequest(url: url, timeoutInterval: 3)
        req.httpMethod = "GET"
        do {
            let (data, resp) = try await session.data(for: req)
            guard let http = resp as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
                return nil
            }
            var decoded = try JSONDecoder().decode(DiscoveredHost.self, from: data)
            decoded.ip = host
            return decoded
        } catch {
            return nil
        }
    }

    func connectWebSocket(
        host: String,
        port: Int,
        pin: String,
        onStatus: @escaping (RemoteStatus) -> Void,
        onClosed: @escaping (String?) -> Void
    ) {
        disconnect()
        isClosing = false
        self.onStatus = onStatus
        self.onClosed = onClosed

        let encodedPin = pin.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? pin
        guard let url = URL(string: "ws://\(host):\(port)/api/remote/ws?pin=\(encodedPin)") else {
            onClosed("Некорректный адрес ПК")
            return
        }

        let task = session.webSocketTask(with: url)
        self.webSocketTask = task
        task.resume()
        receiveLoop(task: task)
    }

    func disconnect() {
        isClosing = true
        webSocketTask?.cancel(with: .goingAway, reason: nil)
        webSocketTask = nil
        onStatus = nil
        onClosed = nil
    }

    private func receiveLoop(task: URLSessionWebSocketTask) {
        task.receive { [weak self] result in
            guard let self else { return }
            switch result {
            case .success(let message):
                if case .string(let text) = message,
                   let data = text.data(using: .utf8),
                   let status = try? JSONDecoder().decode(RemoteStatus.self, from: data) {
                    DispatchQueue.main.async {
                        self.onStatus?(status)
                    }
                }
                if !self.isClosing && self.webSocketTask === task {
                    self.receiveLoop(task: task)
                }
            case .failure(let error):
                DispatchQueue.main.async {
                    if !self.isClosing && self.webSocketTask === task {
                        self.onClosed?(error.localizedDescription)
                    }
                }
            }
        }
    }

    func postAction(host: String, port: Int, pin: String, action: String) async -> Bool {
        await postJSON(host: host, port: port, pin: pin, path: "/api/remote/\(action)", body: [:])
    }

    func seek(host: String, port: Int, pin: String, seconds: Double) async -> Bool {
        await postJSON(host: host, port: port, pin: pin, path: "/api/remote/seek", body: ["seconds": seconds])
    }

    func setVolume(host: String, port: Int, pin: String, volume: Double) async -> Bool {
        await postJSON(host: host, port: port, pin: pin, path: "/api/remote/volume", body: ["volume": volume])
    }

    private func postJSON(host: String, port: Int, pin: String, path: String, body: [String: Any]) async -> Bool {
        guard let url = URL(string: "http://\(host):\(port)\(path)") else { return false }
        var req = URLRequest(url: url, timeoutInterval: 5)
        req.httpMethod = "POST"
        req.setValue("application/json; charset=utf-8", forHTTPHeaderField: "Content-Type")
        req.setValue(pin, forHTTPHeaderField: "X-Posluchac-Pin")
        req.httpBody = try? JSONSerialization.data(withJSONObject: body)
        do {
            let (_, resp) = try await session.data(for: req)
            guard let http = resp as? HTTPURLResponse else { return false }
            return (200..<300).contains(http.statusCode)
        } catch {
            return false
        }
    }

    func urlSession(
        _ session: URLSession,
        webSocketTask: URLSessionWebSocketTask,
        didCloseWith closeCode: URLSessionWebSocketTask.CloseCode,
        reason: Data?
    ) {
        let msg = reason.flatMap { String(data: $0, encoding: .utf8) }
        DispatchQueue.main.async {
            if !self.isClosing && self.webSocketTask === webSocketTask {
                self.onClosed?(msg?.isEmpty == false ? msg : nil)
            }
        }
    }
}
