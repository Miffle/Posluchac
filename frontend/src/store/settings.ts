import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  GetDownloadDir,
  GetDefaultDownloadDir,
  ChooseDownloadDirDialog,
  SetDownloadDirWithMigration,
  ResetDownloadDir,
  OpenDownloadFolder,
  GetTorrentSpeedLimits,
  SetTorrentSpeedLimits,
  GetLibraryFolders,
  AddLibraryFolder,
  RemoveLibraryFolder,
  ChooseLibraryFolderDialog,
  ScanLibrary,
  GetDiscordRPCEnabled,
  SetDiscordRPCEnabled,
  GetAutoStart,
  SetAutoStart,
  GetLANServerInfo,
  SetLANServerEnabled,
  RegenerateLANPin
} from '../../wailsjs/go/main/App'

export type Language = 'ru' | 'en'

export interface LANServerInfo {
  enabled: boolean
  port: number
  pin: string
  ips: string[]
  host: string
}

export interface LibraryFolder {
  id: number
  path: string
  isDefault: boolean
  addedAt?: string
}

export const useSettingsStore = defineStore('settings', () => {
  const savedLang = (localStorage.getItem('posluchac_lang') as Language) || 'ru'
  const language = ref<Language>(savedLang === 'en' ? 'en' : 'ru')
  const downloadDir = ref<string>('')
  const defaultDownloadDir = ref<string>('')
  const downloadLimitKBps = ref<number>(0)
  const uploadLimitKBps = ref<number>(0)
  const libraryFolders = ref<LibraryFolder[]>([])
  const isScanning = ref<boolean>(false)
  const discordRPCEnabled = ref<boolean>(true)
  const autoStartEnabled = ref<boolean>(false)
  const lanInfo = ref<LANServerInfo>({
    enabled: false,
    port: 8765,
    pin: '',
    ips: [],
    host: ''
  })

  function setLanguage(lang: Language) {
    language.value = lang
    localStorage.setItem('posluchac_lang', lang)
  }

  async function loadDiscordRPC() {
    try {
      discordRPCEnabled.value = await GetDiscordRPCEnabled()
    } catch {
      // ignore
    }
  }

  async function setDiscordRPC(enabled: boolean) {
    discordRPCEnabled.value = enabled
    try {
      await SetDiscordRPCEnabled(enabled)
    } catch {
      // ignore
    }
  }

  async function loadAutoStart() {
    try {
      autoStartEnabled.value = await GetAutoStart()
    } catch {
      // ignore
    }
  }

  async function setAutoStart(enabled: boolean): Promise<string> {
    const prev = autoStartEnabled.value
    autoStartEnabled.value = enabled
    try {
      await SetAutoStart(enabled)
      return ''
    } catch (e: any) {
      autoStartEnabled.value = prev
      return e?.message || String(e)
    }
  }

  async function loadLANInfo() {
    try {
      const info = await GetLANServerInfo()
      if (info) {
        lanInfo.value = {
          enabled: !!info.enabled,
          port: info.port || 8765,
          pin: info.pin || '',
          ips: info.ips || [],
          host: info.host || ''
        }
      }
    } catch {
      // ignore
    }
  }

  async function setLANEnabled(enabled: boolean): Promise<string | null> {
    try {
      const info = await SetLANServerEnabled(enabled)
      if (info) {
        lanInfo.value = {
          enabled: !!info.enabled,
          port: info.port || 8765,
          pin: info.pin || '',
          ips: info.ips || [],
          host: info.host || ''
        }
      }
      return null
    } catch (e: any) {
      await loadLANInfo()
      return e?.message || String(e)
    }
  }

  async function regenerateLANPin() {
    try {
      const info = await RegenerateLANPin()
      if (info) {
        lanInfo.value = {
          enabled: !!info.enabled,
          port: info.port || 8765,
          pin: info.pin || '',
          ips: info.ips || [],
          host: info.host || ''
        }
      }
    } catch {
      // ignore
    }
  }

  async function loadDownloadDir() {
    try {
      const [cur, def] = await Promise.all([GetDownloadDir(), GetDefaultDownloadDir()])
      downloadDir.value = cur
      defaultDownloadDir.value = def
    } catch {
      // ignore
    }
  }

  async function pickDownloadDir(title: string = ''): Promise<string> {
    return await ChooseDownloadDirDialog(title)
  }

  async function applyDownloadDir(dir: string, moveExisting: boolean): Promise<string> {
    const updated = await SetDownloadDirWithMigration(dir, moveExisting)
    downloadDir.value = updated
    await loadLibraryFolders()
    return updated
  }

  async function chooseDownloadDir(title: string = ''): Promise<string> {
    const picked = await pickDownloadDir(title)
    if (!picked) return ''
    return await applyDownloadDir(picked, false)
  }

  async function resetDownloadDir(): Promise<string> {
    const updated = await ResetDownloadDir()
    downloadDir.value = updated
    await loadLibraryFolders()
    return updated
  }

  async function openFolder() {
    try {
      await OpenDownloadFolder()
    } catch {
      // ignore
    }
  }

  async function loadSpeedLimits() {
    try {
      const limits = await GetTorrentSpeedLimits()
      if (limits) {
        downloadLimitKBps.value = limits.downloadKBps ?? 0
        uploadLimitKBps.value = limits.uploadKBps ?? 0
      }
    } catch {
      // ignore
    }
  }

  async function setSpeedLimits(dl: number, ul: number) {
    downloadLimitKBps.value = dl
    uploadLimitKBps.value = ul
    try {
      await SetTorrentSpeedLimits(dl, ul)
    } catch {
      // ignore
    }
  }

  async function loadLibraryFolders() {
    try {
      const res = await GetLibraryFolders()
      libraryFolders.value = (res || []) as LibraryFolder[]
    } catch {
      // ignore
    }
  }

  async function addFolderDialog(title: string = ''): Promise<boolean> {
    try {
      const path = await ChooseLibraryFolderDialog(title)
      if (!path) return false
      await AddLibraryFolder(path)
      await loadLibraryFolders()
      return true
    } catch {
      return false
    }
  }

  async function removeFolder(id: number, removeTracks: boolean) {
    try {
      await RemoveLibraryFolder(id, removeTracks)
      await loadLibraryFolders()
    } catch {
      // ignore
    }
  }

  async function rescanLibrary(): Promise<number> {
    isScanning.value = true
    try {
      const count = await ScanLibrary()
      return count
    } finally {
      isScanning.value = false
    }
  }

  return {
    language,
    downloadDir,
    defaultDownloadDir,
    downloadLimitKBps,
    uploadLimitKBps,
    libraryFolders,
    isScanning,
    discordRPCEnabled,
    autoStartEnabled,
    setLanguage,
    loadDownloadDir,
    pickDownloadDir,
    applyDownloadDir,
    chooseDownloadDir,
    resetDownloadDir,
    openFolder,
    loadSpeedLimits,
    setSpeedLimits,
    loadLibraryFolders,
    addFolderDialog,
    removeFolder,
    rescanLibrary,
    loadDiscordRPC,
    setDiscordRPC,
    loadAutoStart,
    setAutoStart,
    lanInfo,
    loadLANInfo,
    setLANEnabled,
    regenerateLANPin,
  }
})
