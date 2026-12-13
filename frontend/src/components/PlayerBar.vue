<script lang="ts" setup>
import { computed, ref, watch } from 'vue'
import {
  Music,
  Maximize2,
  Loader2,
  Check,
  BookmarkPlus,
  Shuffle,
  SkipBack,
  Play,
  Pause,
  SkipForward,
  Repeat,
  Repeat1,
  VolumeX,
  Volume1,
  Volume2,
  MicVocal,
  ListMusic,
  X,
  GripVertical,
  Share2
} from 'lucide-vue-next'
import { usePlayerStore } from '../store/player'
import { useDialogStore } from '../store/dialog'
import { useI18n } from '../i18n'

const player = usePlayerStore()
const dialog = useDialogStore()
const { t } = useI18n()
const s = computed(() => player.status)
const showQueue = ref(false)
const draggedQueueIdx = ref<number | null>(null)
const dragOverQueueIdx = ref<number | null>(null)

function onQueueDragStart(idx: number) {
  draggedQueueIdx.value = idx
}

function onQueueDragOver(idx: number) {
  if (draggedQueueIdx.value !== null && draggedQueueIdx.value !== idx) {
    dragOverQueueIdx.value = idx
  }
}

function onQueueDrop(targetIdx: number) {
  if (draggedQueueIdx.value !== null && draggedQueueIdx.value !== targetIdx) {
    player.moveQueueItem(draggedQueueIdx.value, targetIdx)
  }
  draggedQueueIdx.value = null
  dragOverQueueIdx.value = null
}

function onQueueDragEnd() {
  draggedQueueIdx.value = null
  dragOverQueueIdx.value = null
}

function formatTime(sec: number): string {
  if (!sec || isNaN(sec)) return '0:00'
  const m = Math.floor(sec / 60)
  const secRemaining = Math.floor(sec % 60)
  return `${m}:${secRemaining.toString().padStart(2, '0')}`
}

const progress = computed(() => {
  if (!s.value.durationSec) return 0
  return Math.min(100, Math.max(0, (s.value.positionSec / s.value.durationSec) * 100))
})

function onSeekClick(e: MouseEvent) {
  if (!s.value.durationSec) return
  const container = e.currentTarget as HTMLElement
  const bar = container.querySelector('.progress-bar') as HTMLElement
  if (!bar) return
  const rect = bar.getBoundingClientRect()
  let clickX = e.clientX - rect.left
  if (clickX < 0) clickX = 0
  if (clickX > rect.width) clickX = rect.width
  const ratio = clickX / rect.width
  player.seek(ratio * s.value.durationSec)
}

const repeatTooltip = computed(() => {
  if (player.repeatMode === 'one') return t('player.repeatOne')
  if (player.repeatMode === 'all') return t('player.repeatAll')
  return t('player.repeatOff')
})

const volumeLevel = computed(() => {
  if (s.value.volume === 0) return 'mute'
  if (s.value.volume < 0.5) return 'low'
  return 'high'
})

const displayTitle = computed(() => {
  if (s.value.track?.title) return s.value.track.title
  if (player.currentQueueTrack?.title) return player.currentQueueTrack.title
  const fn = s.value.track?.fileName || player.currentQueueTrack?.fileName || ''
  if (!fn) return t('player.noTrack')
  const nameWithoutExt = fn.replace(/\.[^/.]+$/, '')
  if (nameWithoutExt.includes(' - ')) {
    return nameWithoutExt.split(' - ').slice(1).join(' - ').trim()
  }
  return nameWithoutExt
})

const displayArtist = computed(() => {
  const a = s.value.track?.artist || player.currentQueueTrack?.artist
  if (a && a !== 'Неизвестный исполнитель') return a
  if (a === 'Неизвестный исполнитель') return t('library.unknownArtist')
  const fn = s.value.track?.fileName || player.currentQueueTrack?.fileName || ''
  if (!fn) return ''
  const nameWithoutExt = fn.replace(/\.[^/.]+$/, '')
  if (nameWithoutExt.includes(' - ')) {
    return nameWithoutExt.split(' - ')[0].trim()
  }
  return ''
})

const displayCover = computed(() => {
  return s.value.track?.coverPath || player.currentQueueTrack?.coverPath || ''
})
const coverError = ref(false)
watch(displayCover, () => {
  coverError.value = false
})

const volumePercent = computed(() => {
  const v = s.value.volume ?? 0.8
  return Math.min(100, Math.max(0, Math.round(v * 100)))
})

let prevVolume = 0.8
function toggleMute() {
  if (s.value.volume > 0) {
    prevVolume = s.value.volume
    player.setVolume(0)
  } else {
    player.setVolume(prevVolume || 0.8)
  }
}

async function handleSaveTrack() {
  if (player.isCurrentSaved || player.isSavingTrack) return
  try {
    const ok = await player.saveCurrentTrack()
    if (ok) {
      dialog.toast(t('player.toastTrackSaved'), 'success')
    }
  } catch (err: any) {
    dialog.toast(err?.message || String(err), 'error')
  }
}

async function handleShareTrack() {
  try {
    await player.shareCurrentTrack()
    dialog.toast(t('player.toastShareCopied'), 'success')
  } catch (err: any) {
    dialog.toast(err?.message || String(err), 'error')
  }
}
</script>

<template>
  <footer class="player-bar">
    <!-- Track info -->
    <div class="track-info">
      <div
        class="track-cover-box"
        @click="player.openCoverFullscreen()"
        :title="t('player.expandCover')"
        role="button"
        tabindex="0"
      >
        <img
          v-if="displayCover && !coverError"
          :key="displayCover"
          :src="'/api/cover?path=' + encodeURIComponent(displayCover)"
          class="track-cover-img"
          alt="Cover"
          @error="coverError = true"
        />
        <div v-else class="track-icon">
          <Music :size="19" :stroke-width="1.6" />
        </div>

        <div class="track-cover-overlay">
          <Maximize2 :size="15" :stroke-width="2" class="cover-expand-icon" />
        </div>
      </div>

      <div class="track-meta">
        <div class="track-name" :title="displayTitle">{{ displayTitle }}</div>
        <div class="track-artist" v-if="displayArtist" :title="displayArtist">{{ displayArtist }}</div>
        <div class="track-sub" v-else>
          <span v-if="s.state === 'playing'" class="state-indicator playing">{{ t('common.play') }}</span>
          <span v-else-if="s.state === 'paused'" class="state-indicator paused">{{ t('common.pause') }}</span>
          <span v-else class="state-indicator stopped">{{ t('player.noTrack') }}</span>
        </div>
      </div>

      <!-- Save Streamed Track Button -->
      <button
        v-if="s.track && s.state !== 'stopped'"
        class="save-stream-btn"
        :class="{
          'is-saved': player.isCurrentSaved,
          'is-saving': player.isSavingTrack,
          'can-save': !player.isCurrentSaved
        }"
        :disabled="player.isCurrentSaved || player.isSavingTrack"
        @click="handleSaveTrack"
        :title="player.isCurrentSaved ? t('player.savedInLibrary') : (player.isSavingTrack ? t('player.savingTrack') : t('player.saveTrackBtn'))"
      >
        <Loader2 v-if="player.isSavingTrack" :size="15" :stroke-width="2" class="btn-spinner" />
        <Check v-else-if="player.isCurrentSaved" :size="16" :stroke-width="2.2" />
        <BookmarkPlus v-else :size="16" :stroke-width="1.8" />
      </button>

      <button
        v-if="s.track && s.state !== 'stopped'"
        class="save-stream-btn can-save"
        @click="handleShareTrack"
        :title="t('player.shareTrackBtn')"
      >
        <Share2 :size="15" :stroke-width="1.8" />
      </button>
    </div>

    <!-- Controls + progress -->
    <div class="controls-wrap">
      <div class="controls">
        <button
          class="ctrl-btn mode-btn"
          :class="{ active: player.isShuffled }"
          @click="player.toggleShuffle()"
          :title="player.isShuffled ? t('player.shuffleOn') : t('player.shuffleOff')"
        >
          <Shuffle :size="15" :stroke-width="1.8" />
        </button>

        <button
          class="ctrl-btn"
          @click="player.playPrev()"
          :disabled="player.playlist.length === 0"
          :title="t('player.prevTrack')"
        >
          <SkipBack :size="17" :stroke-width="1.8" fill="currentColor" />
        </button>

        <button
          class="ctrl-btn play-btn"
          @click="player.togglePause()"
          :disabled="player.playlist.length === 0 && !s.track"
          :title="s.state === 'playing' ? t('common.pause') : t('common.play')"
        >
          <Pause v-if="s.state === 'playing'" :size="17" :stroke-width="2" fill="currentColor" />
          <Play v-else :size="17" :stroke-width="2" fill="currentColor" class="play-triangle" />
        </button>

        <button
          class="ctrl-btn"
          @click="player.playNext()"
          :disabled="player.playlist.length === 0"
          :title="t('player.nextTrack')"
        >
          <SkipForward :size="17" :stroke-width="1.8" fill="currentColor" />
        </button>

        <button
          class="ctrl-btn mode-btn"
          :class="{ active: player.repeatMode !== 'off', 'is-one': player.repeatMode === 'one' }"
          @click="player.toggleRepeat()"
          :title="repeatTooltip"
        >
          <Repeat1 v-if="player.repeatMode === 'one'" :size="15" :stroke-width="1.9" />
          <Repeat v-else :size="15" :stroke-width="1.8" />
        </button>
      </div>

      <div
        class="progress-container"
        @click="onSeekClick"
        :class="{ inactive: !s.durationSec }"
      >
        <span class="time-label">{{ formatTime(s.positionSec) }}</span>
        <div class="progress-bar">
          <div class="progress-fill" :style="{ width: progress + '%' }">
            <div class="progress-thumb"></div>
          </div>
        </div>
        <span class="time-label">{{ formatTime(s.durationSec) }}</span>
      </div>
    </div>

    <!-- Volume & Fullscreen Button -->
    <div class="right-actions-wrap">
      <div class="volume-wrap">
        <button
          class="volume-btn"
          @click="toggleMute"
          :title="s.volume === 0 ? t('player.unmute') : t('player.mute')"
        >
          <VolumeX v-if="volumeLevel === 'mute'" :size="16" :stroke-width="1.8" />
          <Volume1 v-else-if="volumeLevel === 'low'" :size="16" :stroke-width="1.8" />
          <Volume2 v-else :size="16" :stroke-width="1.8" />
        </button>
        <input
          type="range"
          min="0"
          max="1"
          step="0.01"
          :value="s.volume"
          @input="player.setVolume(+($event.target as HTMLInputElement).value)"
          class="volume-slider"
          :style="{
            background: `linear-gradient(to right, var(--accent) 0%, var(--accent) ${volumePercent}%, var(--surface2) ${volumePercent}%, var(--surface2) 100%)`
          }"
          :title="t('player.volume')"
        />
      </div>

      <button
        class="fs-toggle-btn"
        :class="{ active: showQueue }"
        @click="showQueue = !showQueue"
        :title="t('player.queueBtn')"
      >
        <ListMusic :size="16" :stroke-width="1.8" />
      </button>

      <button
        class="fs-toggle-btn"
        @click="player.openCoverFullscreen()"
        :title="t('player.lyrics')"
      >
        <MicVocal :size="16" :stroke-width="1.8" />
      </button>

      <button
        class="fs-toggle-btn"
        @click="player.openCoverFullscreen()"
        :title="t('player.expandCover')"
      >
        <Maximize2 :size="15" :stroke-width="1.8" />
      </button>
    </div>

    <Teleport to="body">
      <div v-if="showQueue" class="queue-popover">
        <div class="queue-header">
          <span>{{ t('player.queueTitle') }} ({{ player.upNextTracks.length }})</span>
          <button class="queue-close-btn" @click="showQueue = false">
            <X :size="15" />
          </button>
        </div>
        <div v-if="!player.queueDisplayItems.length" class="queue-empty">
          {{ t('player.queueEmpty') }}
        </div>
        <div v-else class="queue-list">
          <button
            v-for="(item, idx) in player.queueDisplayItems"
            :key="item.track.filePath + '_' + item.playlistIndex + '_' + idx"
            class="queue-item"
            :class="{
              'is-played': item.state === 'played',
              'is-current': item.state === 'current',
              'is-dragging': draggedQueueIdx === idx,
              'drop-gap-top': dragOverQueueIdx === idx && draggedQueueIdx !== null && draggedQueueIdx > idx && item.state !== 'current',
              'drop-gap-bottom': dragOverQueueIdx === idx && draggedQueueIdx !== null && draggedQueueIdx < idx && item.state !== 'current'
            }"
            :draggable="item.state !== 'current'"
            @dragstart="onQueueDragStart(idx)"
            @dragenter.prevent="onQueueDragOver(idx)"
            @dragover.prevent="onQueueDragOver(idx)"
            @drop="onQueueDrop(idx)"
            @dragend="onQueueDragEnd"
            @click="player.jumpToQueueIndex(item.playlistIndex)"
          >
            <span class="queue-drag-handle" v-if="item.state !== 'current'" @click.stop>
              <GripVertical :size="14" />
            </span>
            <span class="queue-idx">{{ item.state === 'current' ? '▶' : idx + 1 }}</span>
            <div class="queue-meta">
              <div class="queue-title">{{ item.track.title || item.track.fileName }}</div>
              <div class="queue-artist" v-if="item.track.artist">{{ item.track.artist }}</div>
            </div>
          </button>
        </div>
      </div>
    </Teleport>
  </footer>
</template>

<style scoped>
.player-bar {
  grid-column: 1 / 3;
  grid-row: 2;
  background: var(--bg2);
  border-top: 1px solid var(--border);
  display: grid;
  grid-template-columns: 1fr 2.2fr 1fr;
  align-items: center;
  padding: 0 22px;
  gap: 20px;
  height: var(--player-h);
}

/* Track info */
.track-info {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.track-cover-box {
  width: 48px;
  height: 48px;
  border-radius: 6px;
  overflow: hidden;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--surface);
  border: 1px solid var(--border);
  flex-shrink: 0;
  position: relative;
  cursor: pointer;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.35);
  transition: transform 0.16s ease, border-color 0.16s ease;
}

.track-cover-box:hover {
  transform: scale(1.03);
  border-color: var(--border-strong);
}

.track-cover-overlay {
  position: absolute;
  inset: 0;
  background: rgba(19, 18, 16, 0.6);
  display: flex;
  align-items: center;
  justify-content: center;
  opacity: 0;
  transition: opacity 0.15s ease;
}

.track-cover-box:hover .track-cover-overlay {
  opacity: 1;
}

.cover-expand-icon {
  color: var(--text);
}

.track-cover-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.track-icon {
  color: var(--text3);
  display: flex;
  align-items: center;
  justify-content: center;
}

.track-meta {
  min-width: 0;
}

.track-name {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.track-artist {
  font-size: 12px;
  color: var(--text2);
  margin-top: 2px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.track-sub {
  font-size: 12px;
  color: var(--text3);
  margin-top: 2px;
}

.state-indicator.playing { color: var(--accent); }
.state-indicator.paused { color: var(--warning); }
.state-indicator.stopped { color: var(--text3); }

/* Controls */
.controls-wrap {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  width: 100%;
  max-width: 560px;
  margin: 0 auto;
}

.controls {
  display: flex;
  align-items: center;
  gap: 8px;
}

.ctrl-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border-radius: 6px;
  color: var(--text2);
  transition: color 0.14s ease, background 0.14s ease, transform 0.1s ease;
}

.ctrl-btn:hover:not(:disabled) {
  color: var(--text);
  background: var(--surface);
}

.ctrl-btn:disabled {
  opacity: 0.3;
  cursor: default;
}

.play-btn {
  background: var(--text);
  color: var(--bg);
  border-radius: 50%;
  width: 36px;
  height: 36px;
  margin: 0 4px;
}

.play-btn:hover:not(:disabled) {
  background: var(--accent);
  color: var(--accent-text);
  transform: scale(1.04);
}

.play-btn:active:not(:disabled) {
  transform: scale(0.96);
}

.play-triangle {
  transform: translateX(1px);
}

.mode-btn {
  color: var(--text3);
}

.mode-btn:hover:not(:disabled) {
  color: var(--text2);
}

.mode-btn.active {
  color: var(--accent);
  background: var(--accent-soft);
}

/* Progress Container and Bar */
.progress-container {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 5px 0;
  cursor: pointer;
  user-select: none;
}

.progress-container.inactive {
  cursor: default;
  opacity: 0.4;
}

.time-label {
  font-size: 11px;
  font-family: var(--font-mono);
  color: var(--text3);
  min-width: 36px;
  text-align: center;
  font-variant-numeric: tabular-nums;
}

.progress-bar {
  flex: 1;
  height: 4px;
  background: var(--surface2);
  border-radius: 2px;
  position: relative;
  transition: height 0.14s ease;
}

.progress-container:hover:not(.inactive) .progress-bar {
  height: 6px;
}

.progress-fill {
  height: 100%;
  background: var(--accent);
  border-radius: 2px;
  position: relative;
  transition: background-color 0.14s ease;
}

.progress-container:hover:not(.inactive) .progress-fill {
  background: var(--accent-hover);
}

.progress-thumb {
  position: absolute;
  right: -5px;
  top: 50%;
  transform: translateY(-50%) scale(0);
  width: 11px;
  height: 11px;
  background: var(--text);
  border-radius: 50%;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.5);
  transition: transform 0.12s ease;
  pointer-events: none;
}

.progress-container:hover:not(.inactive) .progress-thumb {
  transform: translateY(-50%) scale(1);
}

/* Volume & Actions */
.right-actions-wrap {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

.fs-toggle-btn {
  color: var(--text2);
  width: 32px;
  height: 32px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: color 0.14s ease, background 0.14s ease;
}

.fs-toggle-btn:hover {
  color: var(--accent);
  background: var(--surface);
}

.volume-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-right: 4px;
}

.volume-btn {
  color: var(--text2);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 4px;
  border-radius: 5px;
  transition: color 0.14s ease;
}

.volume-btn:hover {
  color: var(--text);
}

.volume-slider {
  -webkit-appearance: none;
  appearance: none;
  width: 88px;
  height: 4px;
  border-radius: 2px;
  outline: none;
  cursor: pointer;
}

.volume-slider::-webkit-slider-thumb {
  -webkit-appearance: none;
  appearance: none;
  width: 11px;
  height: 11px;
  background: var(--text);
  border-radius: 50%;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.45);
  transition: transform 0.1s ease;
}

.volume-slider:hover::-webkit-slider-thumb {
  transform: scale(1.15);
}

.volume-slider::-moz-range-thumb {
  width: 11px;
  height: 11px;
  background: var(--text);
  border: none;
  border-radius: 50%;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.45);
}

/* Save Streamed Track */
.save-stream-btn {
  color: var(--text3);
  width: 30px;
  height: 30px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  margin-left: 4px;
  transition: color 0.15s ease, background 0.15s ease;
  flex-shrink: 0;
}

.save-stream-btn.can-save:hover {
  background: var(--surface);
  color: var(--accent);
}

.save-stream-btn.is-saved {
  color: var(--accent);
  cursor: default;
}

.save-stream-btn.is-saving {
  cursor: wait;
  color: var(--text2);
}

.btn-spinner {
  animation: spin 1s linear infinite;
}

@keyframes spin {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
}
</style>

<style>
.queue-popover {
  position: fixed;
  right: 20px;
  bottom: calc(var(--player-h) + 12px);
  width: 340px;
  max-height: 420px;
  background: var(--bg2);
  border: 1px solid var(--border-strong);
  border-radius: 10px;
  box-shadow: 0 14px 36px rgba(0, 0, 0, 0.55);
  z-index: 9000;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.queue-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border-bottom: 1px solid var(--border);
  font-size: 13px;
  font-weight: 700;
  color: var(--text);
}

.queue-close-btn {
  color: var(--text2);
  padding: 4px;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
}

.queue-close-btn:hover {
  background: var(--surface);
  color: var(--text);
}

.queue-empty {
  padding: 20px 14px;
  font-size: 13px;
  color: var(--text2);
  text-align: center;
}

.queue-list {
  overflow-y: auto;
  padding: 6px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.queue-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  text-align: left;
  padding: 8px 10px;
  border-radius: 6px;
  transition: background 0.12s ease;
}

.queue-item:hover {
  background: var(--surface);
}

.queue-item.is-played {
  opacity: 0.45;
}

.queue-item.is-current {
  background: var(--accent-soft);
}

.queue-item.is-current .queue-title,
.queue-item.is-current .queue-idx {
  color: var(--accent);
  font-weight: 700;
}

.queue-drag-handle {
  color: var(--text3);
  cursor: grab;
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  padding: 2px;
}

.queue-drag-handle:hover {
  color: var(--text2);
}

.queue-item.is-dragging {
  opacity: 0.4;
}

.queue-item.drop-gap-top {
  margin-top: 28px;
  border-top: 2px solid var(--accent);
}

.queue-item.drop-gap-bottom {
  margin-bottom: 28px;
  border-bottom: 2px solid var(--accent);
}

.queue-idx {
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--text3);
  width: 22px;
  text-align: right;
  flex-shrink: 0;
}

.queue-meta {
  min-width: 0;
  flex: 1;
}

.queue-title {
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.queue-artist {
  font-size: 11.5px;
  color: var(--text2);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
