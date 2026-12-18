import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { GetStatus, Pause, Stop, SeekTo, SetVolume, GetSavedVolume, PlayTrack, RestoreTrack, PrebufferTrack, IsCurrentTrackSaved, SaveCurrentStreamedTrack, IsCurrentTrackFavourite, ToggleCurrentTrackFavourite, ConsumePendingDeepLink, BuildShareLink } from '../../wailsjs/go/main/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { useDialogStore } from './dialog'

export interface PlayerStatus {
  state: 'playing' | 'paused' | 'stopped'
  track?: {
    infoHash: string
    filePath: string
    fileName: string
    title?: string
    artist?: string
    album?: string
    coverPath?: string
  }
  positionSec: number
  durationSec: number
  volume: number
  loading?: boolean
}

export type RepeatMode = 'off' | 'all' | 'one'

export interface QueueTrack {
  infoHash: string
  filePath: string
  fileName: string
  title?: string
  artist?: string
  album?: string
  coverPath?: string
}

export const usePlayerStore = defineStore('player', () => {
  const savedVol = localStorage.getItem('torrent_player_volume')
  const initialVol = savedVol !== null ? parseFloat(savedVol) : 0.8
  const validVol = isNaN(initialVol) ? 0.8 : Math.max(0, Math.min(1, initialVol))

  const status = ref<PlayerStatus>({
    state: 'stopped',
    positionSec: 0,
    durationSec: 0,
    volume: validVol,
  })

  const savedShuffle = localStorage.getItem('torrent_player_shuffle') === 'true'
  const isShuffled = ref<boolean>(savedShuffle)
  const repeatMode = ref<RepeatMode>('off')
  const playlist = ref<QueueTrack[]>([])
  const currentIndex = ref<number>(-1)
  const isCoverFullscreen = ref<boolean>(false)
  const isCurrentSaved = ref<boolean>(false)
  const isSavingTrack = ref<boolean>(false)
  const isCurrentFavourite = ref<boolean>(false)
  const isTogglingFavourite = ref<boolean>(false)
  const favouriteRevision = ref<number>(0)

  // Shuffle queue & history for non-repeating shuffle cycle with backward navigation
  const unplayedIndices = ref<number[]>([])
  const shuffleHistory = ref<number[]>([])

  function initShufflePool(excludeIndex: number = -1) {
    const total = playlist.value.length
    if (total <= 1) {
      unplayedIndices.value = []
      return
    }
    const pool: number[] = []
    for (let i = 0; i < total; i++) {
      if (i !== excludeIndex) {
        pool.push(i)
      }
    }
    // Fisher-Yates shuffle
    for (let i = pool.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [pool[i], pool[j]] = [pool[j], pool[i]]
    }
    unplayedIndices.value = pool
  }

  function openCoverFullscreen() {
    isCoverFullscreen.value = true
  }

  function closeCoverFullscreen() {
    isCoverFullscreen.value = false
  }

  function toggleCoverFullscreen() {
    isCoverFullscreen.value = !isCoverFullscreen.value
  }

  let pollTimer: ReturnType<typeof setTimeout> | null = null
  let pollingActive = false
  let isPollInFlight = false
  let pendingImmediatePoll = false
  let lastState = 'stopped'
  let statusEpoch = 0
  let activeTransitionCount = 0
  let volumeInitialized = false
  let lastUserVolumeAt = 0
  let sessionRestored = false
  let sessionSaveTick = 0

  async function withPlaybackTransition<T>(fn: () => Promise<T>): Promise<T> {
    statusEpoch++
    activeTransitionCount++
    lastState = 'stopped'
    try {
      return await fn()
    } finally {
      activeTransitionCount = Math.max(0, activeTransitionCount - 1)
    }
  }

  const SESSION_STORAGE_KEY = 'posluchac_playback_session'

  function savePlaybackSession() {
    try {
      if (playlist.value.length === 0 || currentIndex.value < 0) {
        return
      }
      const payload = {
        playlist: playlist.value,
        currentIndex: currentIndex.value,
        positionSec: status.value.positionSec || 0,
        repeatMode: repeatMode.value,
      }
      localStorage.setItem(SESSION_STORAGE_KEY, JSON.stringify(payload))
    } catch { /* ignore quota/serialization errors */ }
  }

  async function restorePlaybackSession() {
    if (sessionRestored) return
    sessionRestored = true
    try {
      const raw = localStorage.getItem(SESSION_STORAGE_KEY)
      if (!raw) return
      const parsed = JSON.parse(raw)
      if (!Array.isArray(parsed?.playlist) || parsed.playlist.length === 0) return
      const idx = typeof parsed.currentIndex === 'number' ? parsed.currentIndex : 0
      if (idx < 0 || idx >= parsed.playlist.length) return

      playlist.value = parsed.playlist
      currentIndex.value = idx
      if (parsed.repeatMode === 'off' || parsed.repeatMode === 'all' || parsed.repeatMode === 'one') {
        repeatMode.value = parsed.repeatMode
      }
      if (isShuffled.value) {
        initShufflePool(idx)
      }

      const target = parsed.playlist[idx] as QueueTrack
      const pos = typeof parsed.positionSec === 'number' && parsed.positionSec > 0 ? parsed.positionSec : 0
      if (target && target.filePath) {
        await RestoreTrack(target.infoHash || '', target.filePath, pos)
      }
    } catch { /* ignore restore failures if file no longer exists */ }
  }

  async function checkIfCurrentSaved() {
    const tr = status.value.track
    if (!tr) {
      isCurrentSaved.value = false
      return
    }
    if (!tr.infoHash || tr.infoHash === 'local') {
      isCurrentSaved.value = true
      return
    }
    try {
      isCurrentSaved.value = await IsCurrentTrackSaved()
    } catch {
      isCurrentSaved.value = false
    }
  }

  async function checkIfCurrentFavourite() {
    const tr = status.value.track
    if (!tr) {
      isCurrentFavourite.value = false
      return
    }
    try {
      isCurrentFavourite.value = await IsCurrentTrackFavourite()
    } catch {
      isCurrentFavourite.value = false
    }
  }

  async function toggleCurrentFavourite(): Promise<boolean> {
    if (isTogglingFavourite.value || !status.value.track) return isCurrentFavourite.value
    isTogglingFavourite.value = true
    try {
      const nextFav = await ToggleCurrentTrackFavourite()
      isCurrentFavourite.value = !!nextFav
      isCurrentSaved.value = true
      favouriteRevision.value++
      return isCurrentFavourite.value
    } finally {
      isTogglingFavourite.value = false
    }
  }

  function syncFavouriteForTrack(filePath: string, favourite: boolean) {
    if (status.value.track?.filePath === filePath) {
      isCurrentFavourite.value = favourite
    }
  }

  async function saveCurrentTrack(): Promise<boolean> {
    if (isSavingTrack.value) return false
    isSavingTrack.value = true
    try {
      const res = await SaveCurrentStreamedTrack()
      if (res && res.id) {
        isCurrentSaved.value = true
        return true
      }
      return false
    } finally {
      isSavingTrack.value = false
    }
  }

  function getPollIntervalMs(): number {
    if (status.value.state === 'playing' || status.value.loading) return 250
    if (status.value.state === 'paused') return 1000
    return 2500
  }

  function scheduleNextPoll(delayMs?: number) {
    if (!pollingActive) return
    if (pollTimer) {
      clearTimeout(pollTimer)
      pollTimer = null
    }
    const delay = delayMs ?? getPollIntervalMs()
    pollTimer = setTimeout(() => {
      pollTimer = null
      void pollOnce()
    }, delay)
  }

  async function pollOnce() {
    if (isPollInFlight) {
      pendingImmediatePoll = true
      return
    }
    isPollInFlight = true
    try {
      if (!volumeInitialized) {
        try {
          const dbVol = await GetSavedVolume()
          if (typeof dbVol === 'number' && dbVol >= 0 && dbVol <= 1) {
            status.value.volume = dbVol
            try {
              localStorage.setItem('torrent_player_volume', dbVol.toString())
            } catch { /* ignore */ }
          } else if (savedVol !== null) {
            await SetVolume(status.value.volume)
          }
        } catch {
          if (savedVol !== null) {
            await SetVolume(status.value.volume)
          }
        }
        volumeInitialized = true
      }

      const epoch = statusEpoch
      const s = (await GetStatus()) as PlayerStatus
      if (epoch !== statusEpoch) {
        return
      }
      if (!sessionRestored && s.state === 'stopped' && playlist.value.length === 0) {
        await restorePlaybackSession()
      }
      if (epoch !== statusEpoch) {
        return
      }
      const prev = lastState
      lastState = s.state
      const trackChanged = (s.track?.filePath !== status.value.track?.filePath) || (s.track?.infoHash !== status.value.track?.infoHash)
      const isRecentUserVolume = Date.now() - lastUserVolumeAt < 600
      const resolvedVolume = isRecentUserVolume
        ? status.value.volume
        : (typeof s.volume === 'number' ? s.volume : status.value.volume)

      if (!isRecentUserVolume && typeof s.volume === 'number' && Math.abs(s.volume - status.value.volume) > 0.001) {
        try {
          localStorage.setItem('torrent_player_volume', s.volume.toString())
        } catch { /* ignore */ }
      }

      status.value = {
        ...s,
        track: s.track || status.value.track,
        volume: resolvedVolume
      }

      if (trackChanged) {
        checkIfCurrentSaved()
        checkIfCurrentFavourite()
        savePlaybackSession()
        const nextUp = upNextTracks.value[0]
        if (nextUp && nextUp.infoHash && nextUp.infoHash !== 'local' && nextUp.filePath) {
          void PrebufferTrack(nextUp.infoHash, nextUp.filePath).catch(() => {})
        }
      } else if (s.state === 'playing' || s.state === 'paused') {
        sessionSaveTick++
        if (sessionSaveTick >= 4) {
          sessionSaveTick = 0
          savePlaybackSession()
        }
      }

      // Track finished naturally (was playing, now stopped, and not transitioning/loading)
      if (!s.loading && activeTransitionCount === 0 && !trackChanged && prev === 'playing' && s.state === 'stopped') {
        handleTrackEnded()
      }
    } catch { /* ignore */ }
    finally {
      isPollInFlight = false
      if (pollingActive) {
        if (pendingImmediatePoll) {
          pendingImmediatePoll = false
          scheduleNextPoll(0)
        } else {
          scheduleNextPoll()
        }
      } else {
        pendingImmediatePoll = false
      }
    }
  }

  function triggerPoll() {
    if (!pollingActive) return
    if (isPollInFlight) {
      pendingImmediatePoll = true
      return
    }
    if (pollTimer) {
      clearTimeout(pollTimer)
      pollTimer = null
    }
    void pollOnce()
  }

  let eventsRegistered = false
  function startPolling() {
    if (!eventsRegistered) {
      eventsRegistered = true
      EventsOn('deeplink:opened', (data: any) => {
        if (data && data.filePath) {
          const item: QueueTrack = {
            infoHash: data.infoHash || '',
            filePath: data.filePath,
            fileName: data.fileName || data.filePath,
            title: data.title || data.fileName,
            artist: data.artist || '',
          }
          playlist.value = [item]
          currentIndex.value = 0
          sessionRestored = true
          checkIfCurrentSaved()
          checkIfCurrentFavourite()
        }
      })
      EventsOn('deeplink:error', (msg: string) => {
        useDialogStore().toast(msg || 'Failed to open shared track', 'error')
      })
      ConsumePendingDeepLink().then((hasDeepLink) => {
        if (hasDeepLink) {
          sessionRestored = true
        }
      }).catch(() => {})
      EventsOn('player:ended', () => {
        handleTrackEnded()
      })
    }

    stopPolling()
    pollingActive = true
    void pollOnce()
  }

  let isHandlingEnd = false
  async function handleTrackEnded() {
    if (isHandlingEnd || activeTransitionCount > 0 || status.value.loading) return
    isHandlingEnd = true
    try {
      if (repeatMode.value === 'one' && status.value.track) {
        // Repeat same song
        const target = status.value.track
        await withPlaybackTransition(() => PlayTrack(target.infoHash, target.filePath))
        triggerPoll()
      } else if (repeatMode.value === 'all') {
        // Repeat entire playlist (shuffled or sequential)
        await playNext()
      } else if (isShuffled.value) {
        // Shuffle mode with repeat OFF: only continue if there are unplayed tracks left
        if (unplayedIndices.value.length > 0) {
          await playNext()
        } else {
          await stop()
        }
      } else if (currentIndex.value >= 0 && currentIndex.value < playlist.value.length - 1) {
        // Sequential, repeat OFF: play next song until end of list
        await playNext()
      } else {
        // Reached end of playback queue: cleanly stop and reset
        await stop()
      }
    } finally {
      setTimeout(() => {
        isHandlingEnd = false
      }, 300)
    }
  }

  function stopPolling() {
    pollingActive = false
    pendingImmediatePoll = false
    if (pollTimer) {
      clearTimeout(pollTimer)
      pollTimer = null
    }
  }

  async function play(
    infoHash: string,
    filePath: string,
    queue?: QueueTrack[],
    options?: { throwOnError?: boolean }
  ) {
    if (queue && queue.length > 0) {
      playlist.value = queue
      const idx = queue.findIndex(t => t.filePath === filePath || (t.infoHash === infoHash && t.fileName === filePath))
      currentIndex.value = idx !== -1 ? idx : 0
      shuffleHistory.value = []
      if (isShuffled.value) {
        initShufflePool(currentIndex.value)
      }
    } else {
      const idx = playlist.value.findIndex(t => t.filePath === filePath || (t.infoHash === infoHash && t.fileName === filePath))
      if (idx !== -1) {
        currentIndex.value = idx
      } else {
        playlist.value.push({ infoHash, filePath, fileName: filePath })
        currentIndex.value = playlist.value.length - 1
      }
      shuffleHistory.value = []
      if (isShuffled.value) {
        initShufflePool(currentIndex.value)
      }
    }
    try {
      await withPlaybackTransition(() => PlayTrack(infoHash, filePath))
      triggerPoll()
    } catch (err: any) {
      const msg = err?.message || String(err)
      console.warn('PlayTrack error:', msg)
      status.value.state = 'stopped'
      triggerPoll()
      if (options?.throwOnError) {
        throw err
      }
      try {
        const dialog = useDialogStore()
        dialog.toast(msg, 'warning')
      } catch { /* ignore */ }
    }
  }

  async function playNext() {
    if (playlist.value.length === 0) return
    if (playlist.value.length === 1) {
      if (repeatMode.value === 'off') {
        await stop()
        return
      }
      currentIndex.value = 0
      const track = playlist.value[0]
      await withPlaybackTransition(() => PlayTrack(track.infoHash, track.filePath))
      triggerPoll()
      return
    }

    let nextIdx: number
    if (isShuffled.value) {
      // Save current track to history so user can go back via playPrev
      if (currentIndex.value >= 0 && currentIndex.value < playlist.value.length) {
        shuffleHistory.value.push(currentIndex.value)
      }

      // Filter unplayed pool to valid bounds
      unplayedIndices.value = unplayedIndices.value.filter(i => i >= 0 && i < playlist.value.length && i !== currentIndex.value)

      // When pool is exhausted:
      if (unplayedIndices.value.length === 0) {
        if (repeatMode.value === 'all') {
          initShufflePool(currentIndex.value)
        } else {
          await stop()
          return
        }
      }

      if (unplayedIndices.value.length > 0) {
        nextIdx = unplayedIndices.value.shift()!
      } else {
        nextIdx = (currentIndex.value + 1) % playlist.value.length
      }
    } else {
      if (currentIndex.value >= playlist.value.length - 1) {
        if (repeatMode.value === 'off') {
          await stop()
          return
        }
      }
      nextIdx = (currentIndex.value + 1) % playlist.value.length
    }

    currentIndex.value = nextIdx
    const nextTrack = playlist.value[nextIdx]
    await withPlaybackTransition(() => PlayTrack(nextTrack.infoHash, nextTrack.filePath))
    triggerPoll()
  }

  async function playPrev() {
    if (playlist.value.length === 0) return
    if (playlist.value.length === 1) {
      currentIndex.value = 0
      const track = playlist.value[0]
      await withPlaybackTransition(() => PlayTrack(track.infoHash, track.filePath))
      triggerPoll()
      return
    }

    let prevIdx: number
    if (isShuffled.value) {
      if (shuffleHistory.value.length > 0) {
        prevIdx = shuffleHistory.value.pop()!
        // Return current track back to pool so next forward navigation doesn't skip it
        if (currentIndex.value >= 0 && currentIndex.value < playlist.value.length) {
          unplayedIndices.value.unshift(currentIndex.value)
        }
      } else {
        // No prior tracks in history: step back in playlist order
        prevIdx = (currentIndex.value - 1 + playlist.value.length) % playlist.value.length
      }
    } else {
      prevIdx = (currentIndex.value - 1 + playlist.value.length) % playlist.value.length
    }

    currentIndex.value = prevIdx
    const prevTrack = playlist.value[prevIdx]
    await withPlaybackTransition(() => PlayTrack(prevTrack.infoHash, prevTrack.filePath))
    triggerPoll()
  }

  async function togglePause() {
    if (status.value.state === 'stopped') {
      const track = currentQueueTrack.value || status.value.track
      if (track) {
        await play(track.infoHash, track.filePath)
        return
      }
      if (playlist.value.length > 0) {
        currentIndex.value = 0
        const first = playlist.value[0]
        await play(first.infoHash, first.filePath)
        return
      }
      return
    }
    await Pause()
    triggerPoll()
  }

  async function stop() {
    await withPlaybackTransition(() => Stop())
    status.value.state = 'stopped'
    status.value.positionSec = 0
    triggerPoll()
  }

  async function seek(seconds: number) {
    status.value.positionSec = seconds
    if (status.value.state === 'stopped') {
      const track = currentQueueTrack.value || status.value.track
      if (track) {
        await play(track.infoHash, track.filePath)
        await SeekTo(seconds)
        triggerPoll()
        return
      }
    }
    await SeekTo(seconds)
    triggerPoll()
  }

  async function setVolume(v: number) {
    lastUserVolumeAt = Date.now()
    status.value.volume = v
    try {
      localStorage.setItem('torrent_player_volume', v.toString())
    } catch { /* ignore */ }
    await SetVolume(v)
  }

  function toggleRepeat() {
    if (repeatMode.value === 'off') {
      repeatMode.value = 'all'
    } else if (repeatMode.value === 'all') {
      repeatMode.value = 'one'
    } else {
      repeatMode.value = 'off'
    }
  }

  function toggleShuffle() {
    isShuffled.value = !isShuffled.value
    shuffleHistory.value = []
    if (isShuffled.value) {
      initShufflePool(currentIndex.value)
    } else {
      unplayedIndices.value = []
    }
    try {
      localStorage.setItem('torrent_player_shuffle', isShuffled.value.toString())
    } catch { /* ignore */ }
  }

  const isPlaying = computed(() => status.value.state === 'playing')
  const isPaused  = computed(() => status.value.state === 'paused')
  const currentQueueTrack = computed(() => {
    if (currentIndex.value >= 0 && currentIndex.value < playlist.value.length) {
      return playlist.value[currentIndex.value]
    }
    return null
  })

  interface QueueDisplayItem {
    track: QueueTrack
    playlistIndex: number
    state: 'played' | 'current' | 'upcoming'
  }

  const queueDisplayItems = computed<QueueDisplayItem[]>(() => {
    if (!playlist.value.length || currentIndex.value < 0) return []
    const items: QueueDisplayItem[] = []
    if (isShuffled.value) {
      for (const idx of shuffleHistory.value) {
        const t = playlist.value[idx]
        if (t) items.push({ track: t, playlistIndex: idx, state: 'played' })
      }
      const cur = playlist.value[currentIndex.value]
      if (cur) items.push({ track: cur, playlistIndex: currentIndex.value, state: 'current' })
      for (const idx of unplayedIndices.value) {
        const t = playlist.value[idx]
        if (t) items.push({ track: t, playlistIndex: idx, state: 'upcoming' })
      }
    } else {
      playlist.value.forEach((t, idx) => {
        const state = idx < currentIndex.value ? 'played' : idx === currentIndex.value ? 'current' : 'upcoming'
        items.push({ track: t, playlistIndex: idx, state })
      })
    }
    return items
  })

  const upNextTracks = computed(() => {
    return queueDisplayItems.value.filter(i => i.state === 'upcoming').map(i => i.track)
  })

  function isInQueue(filePath: string): boolean {
    return playlist.value.some(t => t.filePath === filePath)
  }

  function addToQueue(track: QueueTrack): boolean {
    if (playlist.value.length === 0 || currentIndex.value < 0) {
      void play(track.infoHash, track.filePath, [track])
      return true
    }
    if (playlist.value.some(t => t.filePath === track.filePath)) return false
    playlist.value.push(track)
    if (isShuffled.value) {
      unplayedIndices.value.push(playlist.value.length - 1)
    }
    savePlaybackSession()
    return true
  }

  function playNextInQueue(track: QueueTrack): boolean {
    if (playlist.value.length === 0 || currentIndex.value < 0) {
      void play(track.infoHash, track.filePath, [track])
      return true
    }
    const cur = playlist.value[currentIndex.value]
    if (cur && cur.filePath === track.filePath) {
      return false
    }
    const existingIdx = playlist.value.findIndex(t => t.filePath === track.filePath)
    if (existingIdx !== -1) {
      if (isShuffled.value) {
        shuffleHistory.value = shuffleHistory.value.filter(i => i !== existingIdx)
        unplayedIndices.value = unplayedIndices.value.filter(i => i !== existingIdx)
        unplayedIndices.value.unshift(existingIdx)
      } else {
        const targetIdx = existingIdx < currentIndex.value ? currentIndex.value : currentIndex.value + 1
        const [moved] = playlist.value.splice(existingIdx, 1)
        const insertAt = Math.min(playlist.value.length, targetIdx)
        playlist.value.splice(insertAt, 0, moved)
        if (existingIdx < currentIndex.value) {
          currentIndex.value--
        }
      }
      savePlaybackSession()
      return true
    }
    const insertIdx = Math.min(playlist.value.length, currentIndex.value + 1)
    playlist.value.splice(insertIdx, 0, track)
    if (isShuffled.value) {
      shuffleHistory.value = shuffleHistory.value.map(i => (i >= insertIdx ? i + 1 : i))
      unplayedIndices.value = unplayedIndices.value.map(i => (i >= insertIdx ? i + 1 : i))
      unplayedIndices.value.unshift(insertIdx)
    }
    savePlaybackSession()
    return true
  }

  function removeFromQueue(playlistIndex: number) {
    if (playlistIndex < 0 || playlistIndex >= playlist.value.length) return
    if (playlistIndex === currentIndex.value) return
    playlist.value.splice(playlistIndex, 1)
    if (playlistIndex < currentIndex.value) {
      currentIndex.value--
    }
    if (isShuffled.value) {
      shuffleHistory.value = shuffleHistory.value
        .filter(i => i !== playlistIndex)
        .map(i => (i > playlistIndex ? i - 1 : i))
      unplayedIndices.value = unplayedIndices.value
        .filter(i => i !== playlistIndex)
        .map(i => (i > playlistIndex ? i - 1 : i))
    }
    savePlaybackSession()
  }

  function clearQueue() {
    if (currentIndex.value >= 0 && currentIndex.value < playlist.value.length) {
      const cur = playlist.value[currentIndex.value]
      playlist.value = [cur]
      currentIndex.value = 0
      unplayedIndices.value = []
      shuffleHistory.value = []
      savePlaybackSession()
    } else {
      playlist.value = []
      currentIndex.value = -1
      unplayedIndices.value = []
      shuffleHistory.value = []
      try {
        localStorage.removeItem(SESSION_STORAGE_KEY)
      } catch { /* ignore */ }
    }
  }

  async function jumpToQueueIndex(playlistIndex: number) {
    if (playlistIndex < 0 || playlistIndex >= playlist.value.length) return
    const target = playlist.value[playlistIndex]
    if (!target) return
    if (isShuffled.value && playlistIndex !== currentIndex.value) {
      const histPos = shuffleHistory.value.lastIndexOf(playlistIndex)
      if (histPos !== -1) {
        // Rewind shuffle queue back to the selected played track
        const rewound = shuffleHistory.value.slice(histPos + 1)
        if (currentIndex.value >= 0) {
          rewound.push(currentIndex.value)
        }
        unplayedIndices.value = [...rewound, ...unplayedIndices.value.filter(i => i !== playlistIndex && !rewound.includes(i))]
        shuffleHistory.value = shuffleHistory.value.slice(0, histPos)
      } else {
        // Skip forward: mark current and all intermediate upcoming tracks as played
        const pos = unplayedIndices.value.indexOf(playlistIndex)
        if (currentIndex.value >= 0) {
          shuffleHistory.value.push(currentIndex.value)
        }
        if (pos !== -1) {
          const skipped = unplayedIndices.value.slice(0, pos)
          shuffleHistory.value.push(...skipped)
          unplayedIndices.value = unplayedIndices.value.slice(pos + 1)
        } else {
          unplayedIndices.value = unplayedIndices.value.filter(i => i !== playlistIndex)
        }
      }
    }
    currentIndex.value = playlistIndex
    try {
      await withPlaybackTransition(() => PlayTrack(target.infoHash, target.filePath))
      triggerPoll()
    } catch (err: any) {
      console.warn('jumpToQueueIndex error:', err)
    }
  }

  function moveQueueItem(fromDisplayIdx: number, toDisplayIdx: number) {
    if (fromDisplayIdx === toDisplayIdx) return
    const items = queueDisplayItems.value
    if (fromDisplayIdx < 0 || fromDisplayIdx >= items.length || toDisplayIdx < 0 || toDisplayIdx >= items.length) return
    const fromItem = items[fromDisplayIdx]
    const toItem = items[toDisplayIdx]
    if (fromItem.state === 'current') return
    if (isShuffled.value) {
      if (toItem.state === 'current') return
      if (fromItem.state === 'upcoming' && toItem.state === 'upcoming') {
        const f = unplayedIndices.value.indexOf(fromItem.playlistIndex)
        const t = unplayedIndices.value.indexOf(toItem.playlistIndex)
        if (f !== -1 && t !== -1) {
          const [moved] = unplayedIndices.value.splice(f, 1)
          unplayedIndices.value.splice(t, 0, moved)
        }
      } else if (fromItem.state === 'played' && toItem.state === 'played') {
        const f = shuffleHistory.value.indexOf(fromItem.playlistIndex)
        const t = shuffleHistory.value.indexOf(toItem.playlistIndex)
        if (f !== -1 && t !== -1) {
          const [moved] = shuffleHistory.value.splice(f, 1)
          shuffleHistory.value.splice(t, 0, moved)
        }
      }
    } else {
      const fromPlIdx = fromItem.playlistIndex
      const toPlIdx = toItem.playlistIndex
      if (fromPlIdx === toPlIdx) return
      const curIdx = currentIndex.value
      const [moved] = playlist.value.splice(fromPlIdx, 1)
      playlist.value.splice(toPlIdx, 0, moved)
      if (fromPlIdx < curIdx && toPlIdx >= curIdx) {
        currentIndex.value = curIdx - 1
      } else if (fromPlIdx > curIdx && toPlIdx <= curIdx) {
        currentIndex.value = curIdx + 1
      }
    }
  }

  async function shareCurrentTrack(): Promise<string> {
    const tr = status.value.track
    if (!tr || !tr.filePath) {
      throw new Error('No active track')
    }
    const url = await BuildShareLink(tr.infoHash || '', tr.filePath, tr.artist || '', tr.title || tr.fileName || '')
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(url)
    }
    return url
  }

  return {
    status,
    isPlaying,
    isPaused,
    currentQueueTrack,
    upNextTracks,
    queueDisplayItems,
    isInQueue,
    addToQueue,
    playNextInQueue,
    removeFromQueue,
    clearQueue,
    jumpToQueueIndex,
    moveQueueItem,
    repeatMode,
    isShuffled,
    playlist,
    currentIndex,
    isCoverFullscreen,
    openCoverFullscreen,
    closeCoverFullscreen,
    toggleCoverFullscreen,
    startPolling,
    stopPolling,
    play,
    playNext,
    playPrev,
    togglePause,
    stop,
    seek,
    setVolume,
    toggleRepeat,
    toggleShuffle,
    isCurrentSaved,
    isSavingTrack,
    checkIfCurrentSaved,
    saveCurrentTrack,
    isCurrentFavourite,
    isTogglingFavourite,
    favouriteRevision,
    checkIfCurrentFavourite,
    toggleCurrentFavourite,
    syncFavouriteForTrack,
    shareCurrentTrack
  }
})
