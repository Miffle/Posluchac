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
  let pollInterval: ReturnType<typeof setInterval> | null = null
  let isPolling = false

  async function refreshProgress() {
    try {
      const progress = await GetProgress()
      downloads.value = (progress || []) as DownloadProgress[]
    } catch { /* ignore */ }
  }

  function startPolling() {
    stopPolling()
    // Initial fetch immediately
    refreshProgress()

    pollInterval = setInterval(async () => {
      if (isPolling) return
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
      }
    }, 1000)
  }

  function stopPolling() {
    if (pollInterval) {
      clearInterval(pollInterval)
      pollInterval = null
    }
  }

  function setExpanded(infoHash: string, isExpanded: boolean) {
    if (isExpanded) {
      expanded.value[infoHash] = true
    } else {
      delete expanded.value[infoHash]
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
