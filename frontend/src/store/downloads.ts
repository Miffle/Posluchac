import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  GetProgress,
  AddMagnet,
  PauseTorrent,
  ResumeTorrent,
  RemoveTorrent,
  ListTorrentFiles,
  AddFromResult,
  AddFromResultPending,
  DownloadSelectedFiles,
  CancelPendingTorrent,
  AddTorrentFileToDownload,
  RemoveTorrentFileFromDownload
} from '../../wailsjs/go/main/App'

export interface DownloadProgress {
  infoHash: string
  name: string
  downloaded: number
  total: number
  percentDone: number
  downloadSpeed: number
  uploadSpeed: number
  seeders: number
  peers?: number
  leechers?: number
  state: string
  addedAt?: number
  selectedCount?: number
  selectedTrack?: string
  downloadLimitKBps?: number
  uploadLimitKBps?: number
}

export interface TorrentFile {
  path: string
  name: string
  size: number
  infoHash: string
  bytesCompleted?: number
  percentDone?: number
  isSelected?: boolean
  isComplete?: boolean
}

export interface PendingTorrent {
  infoHash: string
  name: string
  files: TorrentFile[]
}

export const useDownloadsStore = defineStore('downloads', () => {
  const downloads = ref<DownloadProgress[]>([])
  const files = ref<Record<string, TorrentFile[]>>({}) // infoHash → files
  const expanded = ref<Record<string, boolean>>({}) // infoHash → expanded in UI
  const fileFetchGen = new Map<string, number>()
  let pollTimer: ReturnType<typeof setTimeout> | null = null
  let pollingActive = false
  let isPolling = false

  function getPollIntervalMs(): number {
    const hasActive = downloads.value.some(d => d.state === 'downloading' || d.state === 'metadata')
    if (hasActive) return 1000
    const hasExpanded = Object.values(expanded.value).some(Boolean)
    if (hasExpanded) return 1000
    return 4000
  }

  function scheduleNextPoll() {
    if (!pollingActive) return
    if (pollTimer) {
      clearTimeout(pollTimer)
      pollTimer = null
    }
    pollTimer = setTimeout(() => {
      pollTimer = null
      void pollOnce()
    }, getPollIntervalMs())
  }

  async function refreshProgress() {
    try {
      const progress = await GetProgress()
      downloads.value = (progress || []) as DownloadProgress[]
      if (pollingActive && !isPolling) {
        scheduleNextPoll()
      }
    } catch { /* ignore */ }
  }

  async function pollOnce() {
    if (!pollingActive || isPolling) return
    isPolling = true
    try {
      const progress = await GetProgress()
      downloads.value = (progress || []) as DownloadProgress[]
      const activeHashes = new Set(downloads.value.map(d => d.infoHash))

      // Refresh files only for currently expanded, active torrents
      for (const hash of Object.keys(expanded.value)) {
        if (!expanded.value[hash] || !activeHashes.has(hash)) continue
        try {
          await fetchFiles(hash)
        } catch { /* keep polling remaining expanded torrents */ }
      }
    } catch { /* ignore */ }
    finally {
      isPolling = false
      scheduleNextPoll()
    }
  }

  function startPolling() {
    stopPolling()
    pollingActive = true
    void pollOnce()
  }

  function stopPolling() {
    pollingActive = false
    if (pollTimer) {
      clearTimeout(pollTimer)
      pollTimer = null
    }
  }

  function setExpanded(infoHash: string, isExpanded: boolean) {
    if (isExpanded) {
      expanded.value[infoHash] = true
    } else {
      delete expanded.value[infoHash]
    }
    if (pollingActive && !isPolling) {
      scheduleNextPoll()
    }
  }

  async function addMagnet(uri: string) {
    const res = await AddMagnet(uri)
    await refreshProgress()
    return res
  }

  async function addFromResult(result: any) {
    const res = await AddFromResult(result)
    await refreshProgress()
    return res
  }

  async function addFromResultPending(result: any): Promise<PendingTorrent> {
    const res = await AddFromResultPending(result)
    return res as PendingTorrent
  }

  async function downloadSelectedFiles(infoHash: string, selectedPaths: string[]) {
    const res = await DownloadSelectedFiles(infoHash, selectedPaths)
    await refreshProgress()
    if (expanded.value[infoHash] || files.value[infoHash]) {
      await fetchFiles(infoHash)
    }
    return res
  }

  async function pause(infoHash: string) {
    await PauseTorrent(infoHash)
    await refreshProgress()
  }

  async function resume(infoHash: string) {
    await ResumeTorrent(infoHash)
    await refreshProgress()
  }

  async function remove(infoHash: string, deleteFiles: boolean) {
    fileFetchGen.set(infoHash, (fileFetchGen.get(infoHash) ?? 0) + 1)
    await RemoveTorrent(infoHash, deleteFiles)
    delete files.value[infoHash]
    delete expanded.value[infoHash]
    await refreshProgress()
  }

  async function fetchFiles(infoHash: string) {
    const gen = fileFetchGen.get(infoHash) ?? 0
    const list = await ListTorrentFiles(infoHash)
    if ((fileFetchGen.get(infoHash) ?? 0) !== gen) {
      return files.value[infoHash] ?? []
    }
    files.value[infoHash] = (list || []) as TorrentFile[]
    return files.value[infoHash]
  }

  async function addFile(infoHash: string, filePath: string) {
    await AddTorrentFileToDownload(infoHash, filePath)
    await Promise.all([fetchFiles(infoHash), refreshProgress()])
  }

  async function cancelPendingTorrent(infoHash: string) {
    try {
      await CancelPendingTorrent(infoHash)
    } catch { /* ignore */ }
  }

  async function removeFile(infoHash: string, filePath: string) {
    await RemoveTorrentFileFromDownload(infoHash, filePath)
    await Promise.all([fetchFiles(infoHash), refreshProgress()])
  }

  return {
    downloads,
    files,
    expanded,
    setExpanded,
    refreshProgress,
    startPolling,
    stopPolling,
    addMagnet,
    addFromResult,
    addFromResultPending,
    downloadSelectedFiles,
    cancelPendingTorrent,
    pause,
    resume,
    remove,
    fetchFiles,
    addFile,
    removeFile
  }
})
