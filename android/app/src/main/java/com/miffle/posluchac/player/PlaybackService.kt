package com.miffle.posluchac.player

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.media.AudioDeviceCallback
import android.media.AudioDeviceInfo
import android.media.AudioManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import androidx.annotation.OptIn
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSessionService
import com.miffle.posluchac.MainActivity

@OptIn(UnstableApi::class)
class PlaybackService : MediaSessionService() {
    private var mediaSession: MediaSession? = null
    private var exoPlayer: ExoPlayer? = null
    private var remotePcPlayer: RemotePcPlayer? = null
    private var audioManager: AudioManager? = null
    private val mainHandler = Handler(Looper.getMainLooper())

    private val audioDeviceCallback = object : AudioDeviceCallback() {
        override fun onAudioDevicesRemoved(removedDevices: Array<out AudioDeviceInfo>) {
            val player = exoPlayer ?: return
            if (!player.playWhenReady) return

            val removedHeadphones = removedDevices.any { it.isSink && isExternalMediaOutput(it.type) }
            if (!removedHeadphones) return

            val outputs = audioManager?.getDevices(AudioManager.GET_DEVICES_OUTPUTS).orEmpty()
            val hasRemainingExternal = outputs.any { it.isSink && isExternalMediaOutput(it.type) }
            if (!hasRemainingExternal) {
                player.pause()
            }
        }
    }

    override fun onCreate() {
        super.onCreate()
        val audioAttributes = AudioAttributes.Builder()
            .setUsage(C.USAGE_MEDIA)
            .setContentType(C.AUDIO_CONTENT_TYPE_MUSIC)
            .build()

        val local = ExoPlayer.Builder(this)
            .setAudioAttributes(audioAttributes, true)
            .setHandleAudioBecomingNoisy(true)
            .build()
        exoPlayer = local

        audioManager = (getSystemService(Context.AUDIO_SERVICE) as? AudioManager)?.also { am ->
            am.registerAudioDeviceCallback(audioDeviceCallback, mainHandler)
        }

        val remote = RemotePcPlayer(Looper.getMainLooper()) { action, seekSec ->
            when (action) {
                "seek" -> seekSec?.let { RemoteSessionBridge.sendSeek(it) }
                else -> RemoteSessionBridge.sendAction(action)
            }
        }
        remotePcPlayer = remote

        val launchIntent = Intent(this, MainActivity::class.java).apply {
            action = Intent.ACTION_MAIN
            addCategory(Intent.CATEGORY_LAUNCHER)
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val sessionActivity = PendingIntent.getActivity(
            this,
            0,
            launchIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        mediaSession = MediaSession.Builder(this, local)
            .setSessionActivity(sessionActivity)
            .build()

        RemoteSessionBridge.onStatusForService = { host, port, pin, status ->
            mainHandler.post {
                val rPlayer = remotePcPlayer ?: return@post
                rPlayer.updateRemoteState(host, port, pin, status)

                val session = mediaSession ?: return@post
                val localPlaying = exoPlayer?.isPlaying == true
                if (!localPlaying && (status.state == "playing" || status.state == "paused")) {
                    if (session.player !== rPlayer) {
                        session.player = rPlayer
                    }
                }
            }
        }

        RemoteSessionBridge.onLocalPlaybackRequested = {
            val switchToLocal = {
                val session = mediaSession
                val localPlayer = exoPlayer
                if (session != null && localPlayer != null && session.player !== localPlayer) {
                    session.player = localPlayer
                }
            }
            if (Looper.myLooper() == Looper.getMainLooper()) {
                switchToLocal()
            } else {
                mainHandler.post(switchToLocal)
            }
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        super.onStartCommand(intent, flags, startId)
        return START_STICKY
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaSession? {
        return mediaSession
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        // Stop playback and disconnect PC remote when user swipes the app away from Recents
        exoPlayer?.stop()
        exoPlayer?.clearMediaItems()
        RemoteSessionBridge.disconnect()
        stopSelf()
        super.onTaskRemoved(rootIntent)
    }

    override fun onDestroy() {
        audioManager?.unregisterAudioDeviceCallback(audioDeviceCallback)
        audioManager = null
        RemoteSessionBridge.onStatusForService = null
        RemoteSessionBridge.onLocalPlaybackRequested = null
        mediaSession?.run {
            release()
            mediaSession = null
        }
        exoPlayer?.release()
        exoPlayer = null
        remotePcPlayer?.release()
        remotePcPlayer = null
        super.onDestroy()
    }

    private fun isExternalMediaOutput(type: Int): Boolean {
        if (type == AudioDeviceInfo.TYPE_WIRED_HEADSET ||
            type == AudioDeviceInfo.TYPE_WIRED_HEADPHONES ||
            type == AudioDeviceInfo.TYPE_LINE_ANALOG ||
            type == AudioDeviceInfo.TYPE_LINE_DIGITAL ||
            type == AudioDeviceInfo.TYPE_BLUETOOTH_A2DP ||
            type == AudioDeviceInfo.TYPE_AUX_LINE ||
            type == AudioDeviceInfo.TYPE_USB_DEVICE ||
            type == AudioDeviceInfo.TYPE_USB_ACCESSORY
        ) {
            return true
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && type == AudioDeviceInfo.TYPE_USB_HEADSET) {
            return true
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P && type == AudioDeviceInfo.TYPE_HEARING_AID) {
            return true
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S &&
            (type == AudioDeviceInfo.TYPE_BLE_HEADSET || type == AudioDeviceInfo.TYPE_BLE_SPEAKER)
        ) {
            return true
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && type == AudioDeviceInfo.TYPE_BLE_BROADCAST) {
            return true
        }
        return false
    }
}
