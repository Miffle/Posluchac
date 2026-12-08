package com.miffle.posluchac.player

import android.content.Context
import android.content.Intent
import com.miffle.posluchac.data.LanClient
import com.miffle.posluchac.data.RemoteStatus
import com.miffle.posluchac.ui.AppStrings
import com.miffle.posluchac.ui.RuStrings
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import okhttp3.WebSocket

/**
 * Shared state & WebSocket manager for PC Remote Control so PlaybackService
 * can keep the connection alive in the background and mirror it in MediaSession.
 */
object RemoteSessionBridge {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val _isConnected = MutableStateFlow(false)
    val isConnected: StateFlow<Boolean> = _isConnected.asStateFlow()

    private val _connectionError = MutableStateFlow<String?>(null)
    val connectionError: StateFlow<String?> = _connectionError.asStateFlow()

    private val _remoteStatus = MutableStateFlow(RemoteStatus())
    val remoteStatus: StateFlow<RemoteStatus> = _remoteStatus.asStateFlow()

    var currentHost: String = ""
        private set
    var currentPort: Int = 8765
        private set
    var currentPin: String = ""
        private set

    private var shouldStayConnected: Boolean = false
    private var webSocket: WebSocket? = null
    private var reconnectJob: Job? = null
    private var suppressSeekUntilMs: Long = 0L
    private var suppressVolumeUntilMs: Long = 0L

    var onStatusForService: ((String, Int, String, RemoteStatus) -> Unit)? = null
    var onLocalPlaybackRequested: (() -> Unit)? = null

    @Volatile
    var strings: AppStrings = RuStrings

    fun connect(context: Context, host: String, port: Int, pin: String) {
        currentHost = host.trim()
        currentPort = port
        currentPin = pin.trim()
        shouldStayConnected = true
        _connectionError.value = null

        // Keep PlaybackService started while in foreground without forcing an immediate
        // startForeground() deadline; MediaSessionService promotes itself automatically
        // once active playback begins.
        runCatching {
            context.startService(
                Intent(context, PlaybackService::class.java)
            )
        }

        openSocket()
    }

    private fun openSocket() {
        reconnectJob?.cancel()
        webSocket?.close(1000, "Reconnecting")
        webSocket = null

        val h = currentHost
        val p = currentPort
        val code = currentPin
        if (h.isBlank()) {
            _connectionError.value = strings.errSpecifyIp
            shouldStayConnected = false
            return
        }

        webSocket = LanClient.connectWebSocket(
            host = h,
            port = p,
            pin = code,
            onStatus = { incoming ->
                _isConnected.value = true
                _connectionError.value = null

                val now = System.currentTimeMillis()
                val current = _remoteStatus.value
                val merged = incoming.copy(
                    positionSec = if (now < suppressSeekUntilMs) current.positionSec else incoming.positionSec,
                    volume = if (now < suppressVolumeUntilMs) current.volume else incoming.volume
                )
                _remoteStatus.value = merged
                onStatusForService?.invoke(h, p, code, merged)
            },
            onClosed = { err ->
                _isConnected.value = false
                if (err == "INVALID_PIN" || err == "Неверный PIN-код") {
                    shouldStayConnected = false
                    _connectionError.value = strings.errInvalidPin
                    onLocalPlaybackRequested?.invoke()
                } else if (shouldStayConnected) {
                    if (!err.isNullOrBlank()) {
                        _connectionError.value = strings.errReconnecting
                    }
                    scheduleReconnect()
                } else if (!err.isNullOrBlank()) {
                    _connectionError.value = if (err == "INVALID_HOST") strings.errInvalidHost else err
                }
            }
        )
    }

    private fun scheduleReconnect() {
        reconnectJob?.cancel()
        reconnectJob = scope.launch {
            delay(2000)
            if (isActive && shouldStayConnected && !_isConnected.value) {
                openSocket()
            }
        }
    }

    fun disconnect() {
        shouldStayConnected = false
        reconnectJob?.cancel()
        webSocket?.close(1000, "Client disconnected")
        webSocket = null
        _isConnected.value = false
        _connectionError.value = null
        onLocalPlaybackRequested?.invoke()
    }

    fun sendAction(action: String) {
        if (currentHost.isBlank()) return
        // Optimistic state update for snappy UI
        if (action == "playpause") {
            val st = _remoteStatus.value
            val nextState = if (st.state == "playing") "paused" else "playing"
            val updated = st.copy(state = nextState)
            _remoteStatus.value = updated
            onStatusForService?.invoke(currentHost, currentPort, currentPin, updated)
        }
        scope.launch {
            LanClient.postRemoteAction(currentHost, currentPort, currentPin, action)
        }
    }

    fun sendSeek(seconds: Double) {
        if (currentHost.isBlank()) return
        suppressSeekUntilMs = System.currentTimeMillis() + 700L
        val updated = _remoteStatus.value.copy(positionSec = seconds)
        _remoteStatus.value = updated
        onStatusForService?.invoke(currentHost, currentPort, currentPin, updated)
        scope.launch {
            LanClient.seekRemote(currentHost, currentPort, currentPin, seconds)
        }
    }

    fun sendVolume(volume: Double) {
        if (currentHost.isBlank()) return
        suppressVolumeUntilMs = System.currentTimeMillis() + 700L
        val updated = _remoteStatus.value.copy(volume = volume)
        _remoteStatus.value = updated
        scope.launch {
            LanClient.setVolumeRemote(currentHost, currentPort, currentPin, volume)
        }
    }
}
