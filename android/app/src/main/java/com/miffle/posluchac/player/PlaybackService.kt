package com.miffle.posluchac.player

import android.content.Intent
import android.os.Handler
import android.os.Looper
import androidx.annotation.OptIn
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSessionService

@OptIn(UnstableApi::class)
class PlaybackService : MediaSessionService() {
    private var mediaSession: MediaSession? = null
    private var exoPlayer: ExoPlayer? = null
    private var remotePcPlayer: RemotePcPlayer? = null
    private val mainHandler = Handler(Looper.getMainLooper())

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

        val remote = RemotePcPlayer(Looper.getMainLooper()) { action, seekSec ->
            when (action) {
                "seek" -> seekSec?.let { RemoteSessionBridge.sendSeek(it) }
                else -> RemoteSessionBridge.sendAction(action)
            }
        }
        remotePcPlayer = remote

        mediaSession = MediaSession.Builder(this, local).build()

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
}
