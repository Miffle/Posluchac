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
export type AccentTheme = 'amber' | 'rose' | 'sage' | 'slate' | 'violet'

export interface AccentPreset {
  id: AccentTheme
  accent: string
  hover: string
  dim: string
  soft: string
  softHover: string
  border: string
}

const ACCENT_STORAGE_KEY = 'posluchac_accent'

export const ACCENT_PRESETS: AccentPreset[] = [
  {
    id: 'amber',
    accent: '#e08a44',
    hover: '#ec9a57',
    dim: '#b5682a',
    soft: 'rgba(224, 138, 68, 0.14)',
    softHover: 'rgba(224, 138, 68, 0.22)',
    border: 'rgba(224, 138, 68, 0.35)'
  },
  {
    id: 'rose',
    accent: '#d96b6b',
    hover: '#e68080',
    dim: '#b04c4c',
    soft: 'rgba(217, 107, 107, 0.14)',
    softHover: 'rgba(217, 107, 107, 0.22)',
    border: 'rgba(217, 107, 107, 0.35)'
  },
  {
    id: 'sage',
    accent: '#6fa678',
    hover: '#84b88c',
    dim: '#518259',
    soft: 'rgba(111, 166, 120, 0.14)',
    softHover: 'rgba(111, 166, 120, 0.22)',
    border: 'rgba(111, 166, 120, 0.35)'
  },
  {
    id: 'slate',
    accent: '#5f94c4',
    hover: '#76a7d3',
    dim: '#43719b',
    soft: 'rgba(95, 148, 196, 0.14)',
    softHover: 'rgba(95, 148, 196, 0.22)',
    border: 'rgba(95, 148, 196, 0.35)'
  },
  {
    id: 'violet',
    accent: '#9a7bd6',
    hover: '#ae93e2',
    dim: '#7556b0',
    soft: 'rgba(154, 123, 214, 0.14)',
    softHover: 'rgba(154, 123, 214, 0.22)',
    border: 'rgba(154, 123, 214, 0.35)'
  }
]

function isValidAccent(value: string | null): value is AccentTheme {
  return ACCENT_PRESETS.some(p => p.id === value)
}

export function applyAccentTheme(id: AccentTheme) {
  if (typeof document === 'undefined') return
  const preset = ACCENT_PRESETS.find(p => p.id === id) ?? ACCENT_PRESETS[0]
  const rootStyle = document.documentElement.style
  rootStyle.setProperty('--accent', preset.accent)
  rootStyle.setProperty('--accent-hover', preset.hover)
  rootStyle.setProperty('--accent-dim', preset.dim)
  rootStyle.setProperty('--accent-soft', preset.soft)
  rootStyle.setProperty('--accent-soft-hover', preset.softHover)
  rootStyle.setProperty('--accent-border', preset.border)
}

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
  const savedAccent = localStorage.getItem(ACCENT_STORAGE_KEY)
  const accent = ref<AccentTheme>(isValidAccent(savedAccent) ? savedAccent : 'amber')
  applyAccentTheme(accent.value)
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

  function setAccent(next: AccentTheme) {
    const valid = isValidAccent(next) ? next : 'amber'
    accent.value = valid
    localStorage.setItem(ACCENT_STORAGE_KEY, valid)
    applyAccentTheme(valid)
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
    accent,
    downloadDir,
    defaultDownloadDir,
    downloadLimitKBps,
    uploadLimitKBps,
    libraryFolders,
    isScanning,
    discordRPCEnabled,
    autoStartEnabled,
    setLanguage,
    setAccent,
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
