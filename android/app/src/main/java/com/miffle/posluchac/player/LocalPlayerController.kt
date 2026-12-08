package com.miffle.posluchac.player

import android.content.ComponentName
import android.content.Context
import android.net.Uri
import androidx.core.content.ContextCompat
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import com.miffle.posluchac.data.LocalTrack
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.io.File

data class QueueEntry(
    val track: LocalTrack,
    val state: String // "played" | "current" | "upcoming"
)

data class LocalPlayerState(
    val currentTrack: LocalTrack? = null,
    val isPlaying: Boolean = false,
    val positionMs: Long = 0L,
    val durationMs: Long = 0L,
    val shuffleEnabled: Boolean = false,
    val repeatMode: Int = Player.REPEAT_MODE_OFF,
    val upNextTracks: List<LocalTrack> = emptyList(),
    val queueDisplayItems: List<QueueEntry> = emptyList()
)

class LocalPlayerController(private val context: Context) {
    private var controller: MediaController? = null
    private var queue: List<LocalTrack> = emptyList()
    private var cachedQueueKey: Any? = null
    private var cachedUpNext: List<LocalTrack> = emptyList()
    private var cachedDisplayItems: List<QueueEntry> = emptyList()

    private val _state = MutableStateFlow(LocalPlayerState())
    val state: StateFlow<LocalPlayerState> = _state.asStateFlow()

    fun connect() {
        if (controller != null) return
        val token = SessionToken(context, ComponentName(context, PlaybackService::class.java))
        val future = MediaController.Builder(context, token).buildAsync()
        future.addListener({
            runCatching {
                val ctrl = future.get()
                controller = ctrl
                ctrl.addListener(object : Player.Listener {
                    override fun onIsPlayingChanged(isPlaying: Boolean) {
                        syncState()
                    }

                    override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
                        syncState()
                    }

                    override fun onPlaybackStateChanged(playbackState: Int) {
                        syncState()
                    }
                })
                syncState()
            }
        }, ContextCompat.getMainExecutor(context))
    }

    private fun buildMediaItem(track: LocalTrack): MediaItem {
        val metadata = MediaMetadata.Builder()
            .setTitle(track.title)
            .setArtist(track.artist)
            .setAlbumTitle(track.album)
            .apply {
                if (track.coverPath.isNotBlank()) {
                    setArtworkUri(Uri.fromFile(File(track.coverPath)))
                }
            }
            .build()
        val trackUri = if (track.localPath.startsWith("content://")) {
            Uri.parse(track.localPath)
        } else {
            Uri.fromFile(File(track.localPath))
        }
        return MediaItem.Builder()
            .setMediaId(track.id)
            .setUri(trackUri)
            .setMediaMetadata(metadata)
            .build()
    }

    fun playQueue(tracks: List<LocalTrack>, startIndex: Int = 0) {
        RemoteSessionBridge.onLocalPlaybackRequested?.invoke()
        val ctrl = controller ?: return
        if (tracks.isEmpty()) return
        queue = tracks
        val items = tracks.map { buildMediaItem(it) }
        ctrl.setMediaItems(items, startIndex.coerceIn(0, items.lastIndex), 0L)
        ctrl.prepare()
        ctrl.play()
        syncState()
    }

    fun addToQueue(track: LocalTrack): Boolean {
        val ctrl = controller
        if (ctrl == null || queue.isEmpty() || ctrl.mediaItemCount == 0) {
            playQueue(listOf(track), 0)
            return true
        }
        // Only allow each song in the queue once
        if (queue.any { it.id == track.id }) {
            return false
        }
        queue = queue + track
        ctrl.addMediaItem(buildMediaItem(track))
        syncState()
        return true
    }

    fun updateTrackInQueue(updated: LocalTrack) {
        if (queue.any { it.id == updated.id }) {
            queue = queue.map { if (it.id == updated.id) updated else it }
            syncState()
        }
    }

    fun removeTrackFromQueue(trackId: String) {
        val ctrl = controller ?: return
        val idx = queue.indexOfFirst { it.id == trackId }
        if (idx == -1) return
        queue = queue.filterNot { it.id == trackId }
        if (idx < ctrl.mediaItemCount) {
            ctrl.removeMediaItem(idx)
        }
        if (queue.isEmpty()) {
            stopAndClear()
        } else {
            syncState()
        }
    }

    fun jumpToQueueTrack(track: LocalTrack) {
        val ctrl = controller ?: return
        val idx = queue.indexOfFirst { it.id == track.id }
        if (idx in 0 until ctrl.mediaItemCount) {
            ctrl.seekTo(idx, 0L)
            ctrl.play()
            syncState()
        }
    }

    fun moveQueueItem(fromTrackId: String, toTrackId: String) {
        val ctrl = controller ?: return
        if (fromTrackId == toTrackId) return
        val fromIdx = queue.indexOfFirst { it.id == fromTrackId }
        val toIdx = queue.indexOfFirst { it.id == toTrackId }
        if (fromIdx == -1 || toIdx == -1 || fromIdx == toIdx) return
        if (fromIdx >= ctrl.mediaItemCount || toIdx >= ctrl.mediaItemCount) return

        val mutable = queue.toMutableList()
        val moved = mutable.removeAt(fromIdx)
        mutable.add(toIdx, moved)
        queue = mutable
        ctrl.moveMediaItem(fromIdx, toIdx)
        syncState()
    }

    fun togglePlayPause() {
        val ctrl = controller ?: return
        if (ctrl.isPlaying) ctrl.pause() else ctrl.play()
        syncState()
    }

    fun next() {
        controller?.seekToNextMediaItem()
        syncState()
    }

    fun previous() {
        controller?.seekToPreviousMediaItem()
        syncState()
    }

    fun seekTo(positionMs: Long) {
        controller?.seekTo(positionMs)
        syncState()
    }

    fun toggleShuffle() {
        val ctrl = controller ?: return
        ctrl.shuffleModeEnabled = !ctrl.shuffleModeEnabled
        syncState()
    }

    fun cycleRepeatMode() {
        val ctrl = controller ?: return
        ctrl.repeatMode = when (ctrl.repeatMode) {
            Player.REPEAT_MODE_OFF -> Player.REPEAT_MODE_ALL
            Player.REPEAT_MODE_ALL -> Player.REPEAT_MODE_ONE
            else -> Player.REPEAT_MODE_OFF
        }
        syncState()
    }

    fun stopAndClear() {
        val ctrl = controller
        if (ctrl != null) {
            ctrl.stop()
            ctrl.clearMediaItems()
        }
        queue = emptyList()
        cachedQueueKey = null
        cachedUpNext = emptyList()
        cachedDisplayItems = emptyList()
        _state.value = LocalPlayerState()
    }

    fun syncState() {
        val ctrl = controller ?: return
        val itemCount = ctrl.mediaItemCount
        val playing = ctrl.isPlaying
        if (queue.isEmpty() && itemCount == 0 && !playing) {
            if (_state.value != LocalPlayerState()) {
                cachedQueueKey = null
                cachedUpNext = emptyList()
                cachedDisplayItems = emptyList()
                _state.value = LocalPlayerState()
            }
            return
        }

        val idx = ctrl.currentMediaItemIndex
        val track = if (itemCount > 0) queue.getOrNull(idx) else null
        val shuffle = ctrl.shuffleModeEnabled
        val repeat = ctrl.repeatMode
        val effectiveRepeat = if (repeat == Player.REPEAT_MODE_ONE) Player.REPEAT_MODE_OFF else repeat
        val queueIds = queue.map { it.id }
        val key = listOf(queueIds, idx, shuffle, effectiveRepeat)

        if (key != cachedQueueKey) {
            val upNext = mutableListOf<LocalTrack>()
            val displayItems = mutableListOf<QueueEntry>()
            val timeline = ctrl.currentTimeline
            if (!timeline.isEmpty && idx in queue.indices) {
                // Collect played tracks backwards from current index
                val playedReversed = mutableListOf<LocalTrack>()
                val visitedBack = hashSetOf(idx)
                var backCursor = idx
                while (playedReversed.size < queue.size) {
                    val prevIdx = timeline.getPreviousWindowIndex(backCursor, Player.REPEAT_MODE_OFF, shuffle)
                    if (prevIdx == C.INDEX_UNSET || prevIdx !in queue.indices || !visitedBack.add(prevIdx)) {
                        break
                    }
                    playedReversed.add(queue[prevIdx])
                    backCursor = prevIdx
                }
                playedReversed.reversed().forEach { displayItems.add(QueueEntry(it, "played")) }

                // Current track
                displayItems.add(QueueEntry(queue[idx], "current"))

                // Collect upcoming tracks forwards from current index
                var fwdCursor = idx
                val visitedFwd = hashSetOf(idx)
                while (upNext.size < queue.size) {
                    val nextIdx = timeline.getNextWindowIndex(fwdCursor, effectiveRepeat, shuffle)
                    if (nextIdx == C.INDEX_UNSET || nextIdx !in queue.indices || !visitedFwd.add(nextIdx)) {
                        break
                    }
                    upNext.add(queue[nextIdx])
                    displayItems.add(QueueEntry(queue[nextIdx], "upcoming"))
                    fwdCursor = nextIdx
                }
            }
            cachedQueueKey = key
            cachedUpNext = upNext
            cachedDisplayItems = displayItems
        }

        val nextState = LocalPlayerState(
            currentTrack = track,
            isPlaying = playing,
            positionMs = ctrl.currentPosition.coerceAtLeast(0L),
            durationMs = ctrl.duration.coerceAtLeast(0L),
            shuffleEnabled = shuffle,
            repeatMode = repeat,
            upNextTracks = cachedUpNext,
            queueDisplayItems = cachedDisplayItems
        )
        if (_state.value != nextState) {
            _state.value = nextState
        }
    }

    fun release() {
        controller?.release()
        controller = null
    }
}
