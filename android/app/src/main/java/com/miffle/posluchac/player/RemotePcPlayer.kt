package com.miffle.posluchac.player

import android.net.Uri
import android.os.Looper
import androidx.annotation.OptIn
import androidx.media3.common.DeviceInfo
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.Player
import androidx.media3.common.SimpleBasePlayer
import androidx.media3.common.util.UnstableApi
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import com.miffle.posluchac.data.LanClient
import com.miffle.posluchac.data.RemoteStatus

@OptIn(UnstableApi::class)
class RemotePcPlayer(
    looper: Looper,
    private val onCommand: (action: String, seekSec: Double?) -> Unit
) : SimpleBasePlayer(looper) {

    private var currentStatus: RemoteStatus = RemoteStatus()
    private var host: String = ""
    private var port: Int = 8765
    private var pin: String = ""
    private var lastUpdateAtMs: Long = 0L

    fun updateRemoteState(host: String, port: Int, pin: String, status: RemoteStatus) {
        this.host = host
        this.port = port
        this.pin = pin
        this.currentStatus = status
        this.lastUpdateAtMs = android.os.SystemClock.elapsedRealtime()
        invalidateState()
    }

    override fun getState(): State {
        val track = currentStatus.track
        val isPlaying = currentStatus.state == "playing"
        val isPaused = currentStatus.state == "paused"
        val hasTrack = track != null && (track.title.isNotBlank() || track.fileName.isNotBlank())

        val playbackState = when {
            isPlaying || isPaused -> Player.STATE_READY
            hasTrack -> Player.STATE_READY
            else -> Player.STATE_IDLE
        }

        val commands = Player.Commands.Builder()
            .addAll(
                Player.COMMAND_PLAY_PAUSE,
                Player.COMMAND_SEEK_TO_NEXT,
                Player.COMMAND_SEEK_TO_NEXT_MEDIA_ITEM,
                Player.COMMAND_SEEK_TO_PREVIOUS,
                Player.COMMAND_SEEK_TO_PREVIOUS_MEDIA_ITEM,
                Player.COMMAND_SEEK_IN_CURRENT_MEDIA_ITEM,
                Player.COMMAND_STOP,
                Player.COMMAND_GET_CURRENT_MEDIA_ITEM,
                Player.COMMAND_GET_METADATA
            )
            .build()

        val title = track?.title?.ifBlank { track.fileName } ?: "Posluchac PC"
        val artist = track?.artist?.ifBlank {
            "ПК: ${currentStatus.host.ifBlank { host }}"
        } ?: "ПК: ${currentStatus.host.ifBlank { host }}"

        val metadataBuilder = MediaMetadata.Builder()
            .setTitle(title)
            .setArtist(artist)
            .setAlbumTitle(track?.album.orEmpty())

        val coverPath = track?.coverPath.orEmpty()
        if (coverPath.isNotBlank() && host.isNotBlank()) {
            metadataBuilder.setArtworkUri(Uri.parse(LanClient.buildRemoteCoverUrl(host, port, pin, coverPath)))
        }

        val durationMs = (currentStatus.durationSec * 1000.0).toLong().coerceAtLeast(0L)
        val elapsedSinceUpdate = if (isPlaying && lastUpdateAtMs > 0L) {
            android.os.SystemClock.elapsedRealtime() - lastUpdateAtMs
        } else {
            0L
        }
        val positionMs = ((currentStatus.positionSec * 1000.0).toLong() + elapsedSinceUpdate)
            .coerceIn(0L, durationMs.coerceAtLeast(1L))

        val mediaItem = MediaItemData.Builder("pc_remote_${track?.filePath ?: "idle"}")
            .setMediaItem(MediaItem.Builder().setMediaId("pc_remote").setMediaMetadata(metadataBuilder.build()).build())
            .setMediaMetadata(metadataBuilder.build())
            .setDurationUs(if (durationMs > 0L) durationMs * 1000L else androidx.media3.common.C.TIME_UNSET)
            .setIsSeekable(durationMs > 0L)
            .build()

        val deviceInfo = DeviceInfo.Builder(DeviceInfo.PLAYBACK_TYPE_REMOTE)
            .setMaxVolume(100)
            .build()

        return State.Builder()
            .setAvailableCommands(commands)
            .setDeviceInfo(deviceInfo)
            .setDeviceVolume((currentStatus.volume * 100).toInt().coerceIn(0, 100))
            .setPlaybackState(playbackState)
            .setPlayWhenReady(isPlaying, Player.PLAY_WHEN_READY_CHANGE_REASON_REMOTE)
            .setPlaylist(listOf(mediaItem))
            .setCurrentMediaItemIndex(0)
            .setContentPositionMs(positionMs)
            .build()
    }

    override fun handleSetPlayWhenReady(playWhenReady: Boolean): ListenableFuture<*> {
        onCommand("playpause", null)
        return Futures.immediateVoidFuture()
    }

    override fun handleSeek(
        mediaItemIndex: Int,
        positionMs: Long,
        seekCommand: Int
    ): ListenableFuture<*> {
        when (seekCommand) {
            Player.COMMAND_SEEK_TO_NEXT,
            Player.COMMAND_SEEK_TO_NEXT_MEDIA_ITEM -> onCommand("next", null)
            Player.COMMAND_SEEK_TO_PREVIOUS,
            Player.COMMAND_SEEK_TO_PREVIOUS_MEDIA_ITEM -> onCommand("prev", null)
            else -> onCommand("seek", positionMs / 1000.0)
        }
        return Futures.immediateVoidFuture()
    }

    override fun handleStop(): ListenableFuture<*> {
        onCommand("stop", null)
        return Futures.immediateVoidFuture()
    }
}
