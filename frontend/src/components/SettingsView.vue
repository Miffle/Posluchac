<script lang="ts" setup>
import { onMounted, onUnmounted, computed, ref, watch } from 'vue'
import {
  SlidersHorizontal,
  Globe,
  Folder,
  FolderOpen,
  Library,
  RefreshCw,
  Gauge,
  ArrowDown,
  ArrowUp,
  Gamepad2,
  Smartphone,
  Info,
  ExternalLink,
  Trash2,
  Check,
  Database,
  Plus,
  Server,
  Terminal,
  Copy
} from 'lucide-vue-next'
import { useSettingsStore, type Language, type LibraryFolder } from '../store/settings'
import { useUpdaterStore } from '../store/updater'
import { useDialogStore } from '../store/dialog'
import { useI18n } from '../i18n'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import {
  OpenExternalURL,
  GetCacheStats,
  SetCacheLimitMB,
  ClearTorrentCache,
  GetBetaUpdatesEnabled,
  SetBetaUpdatesEnabled,
  ListSources,
  AddSource,
  DeleteSource,
  SyncSources,
  ListJackettSources,
  AddJackettSource,
  DeleteJackettSource,
  IsDevMode,
  GetLogs,
  ClearLogs,
  OpenLogsFolder,
  ExportDiagnosticReport
} from '../../wailsjs/go/main/App'

const settings = useSettingsStore()
const updater = useUpdaterStore()
const dialog = useDialogStore()
const { t } = useI18n()

const customDlInput = ref('')
const customUlInput = ref('')
const isCustomDl = ref(false)
const isCustomUl = ref(false)
const rescanMessage = ref('')
const cacheSizeBytes = ref(0)
const cacheLimitMB = ref(0)
const isClearingCache = ref(false)
const cacheMessage = ref('')
const betaUpdatesEnabled = ref(false)

interface LogEntryItem {
  timestamp: string
  level: string
  scope: string
  message: string
}

const devMode = ref(false)
const devLogs = ref<LogEntryItem[]>([])
const devLevelFilter = ref<'ALL' | 'DEBUG' | 'INFO' | 'WARN' | 'ERROR'>('ALL')
let stopDevListener: (() => void) | null = null

const filteredDevLogs = computed(() => {
  const list = devLevelFilter.value === 'ALL'
    ? devLogs.value
    : devLogs.value.filter(e => e.level === devLevelFilter.value)
  return [...list].reverse()
})

async function refreshDevLogs() {
  if (!devMode.value) return
  try {
    const res = await GetLogs(400)
    devLogs.value = (res || []) as LogEntryItem[]
  } catch { /* ignore */ }
}

async function copyDiagnosticReportHandler() {
  try {
    const report = await ExportDiagnosticReport()
    await navigator.clipboard.writeText(report)
    dialog.toast(t('settings.devCopiedToast'), 'success')
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

async function clearDevLogsHandler() {
  try {
    await ClearLogs()
    devLogs.value = []
  } catch { /* ignore */ }
}

async function openLogsFolderHandler() {
  try {
    await OpenLogsFolder()
  } catch { /* ignore */ }
}

interface SourceItem {
  id: number
  name: string
  url: string
  itemCount: number
  updatedAt: string
}

const sourcesList = ref<SourceItem[]>([])
const newSourceUrl = ref('')
const addingSource = ref(false)
const sourceError = ref('')

interface JackettSourceItem {
  id: number
  name: string
  url: string
  createdAt: string
}

const jackettList = ref<JackettSourceItem[]>([])
const newJackettUrl = ref('')
const newJackettApiKey = ref('')
const newJackettName = ref('')
const addingJackett = ref(false)
const jackettError = ref('')

async function loadJackettSources() {
  try {
    const res = await ListJackettSources()
    jackettList.value = (res || []) as JackettSourceItem[]
  } catch { /* ignore */ }
}

async function addJackettHandler() {
  if (!newJackettUrl.value.trim() || addingJackett.value) return
  addingJackett.value = true
  jackettError.value = ''
  try {
    await AddJackettSource(
      newJackettUrl.value.trim(),
      newJackettApiKey.value.trim(),
      newJackettName.value.trim()
    )
    newJackettUrl.value = ''
    newJackettApiKey.value = ''
    newJackettName.value = ''
    await loadJackettSources()
  } catch (e: any) {
    jackettError.value = e?.message || String(e)
  } finally {
    addingJackett.value = false
  }
}

async function removeJackettHandler(id: number) {
  const ok = await dialog.confirm({
    title: t('search.deleteJackettConfirmTitle'),
    message: t('search.deleteJackettConfirmMsg'),
    confirmText: t('common.delete'),
    danger: true
  })
  if (!ok) return
  await DeleteJackettSource(id)
  await loadJackettSources()
}

async function loadSources(retries = 2) {
  for (let i = 0; i < retries; i++) {
    try {
      const res = await ListSources()
      sourcesList.value = (res || []) as SourceItem[]
      if (sourcesList.value.length > 0) return
    } catch { /* ignore */ }
    if (i < retries - 1) {
      await new Promise(r => setTimeout(r, 600))
    }
  }
}

async function addSourceHandler() {
  if (!newSourceUrl.value.trim() || addingSource.value) return
  addingSource.value = true
  sourceError.value = ''
  try {
    await AddSource(newSourceUrl.value.trim())
    newSourceUrl.value = ''
    await loadSources(1)
  } catch (e: any) {
    sourceError.value = e?.message || String(e)
  } finally {
    addingSource.value = false
  }
}

async function removeSourceHandler(id: number) {
  const ok = await dialog.confirm({
    title: t('search.deleteSourceConfirmTitle'),
    message: t('search.deleteSourceConfirmMsg'),
    confirmText: t('common.delete'),
    danger: true
  })
  if (!ok) return
  await DeleteSource(id)
  await loadSources(1)
}

async function syncSourcesHandler() {
  if (addingSource.value) return
  addingSource.value = true
  sourceError.value = ''
  try {
    await SyncSources()
    await loadSources(1)
  } catch (e: any) {
    sourceError.value = e?.message || String(e)
  } finally {
    addingSource.value = false
  }
}

const cachePresets = computed(() => [
  { value: 0, label: t('settings.unlimited') },
  { value: 512, label: '512 MB' },
  { value: 1024, label: '1 GB' },
  { value: 2048, label: '2 GB' },
  { value: 4096, label: '4 GB' },
])

function formatCacheSize(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 MB'
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

async function refreshCacheStats() {
  try {
    const st = await GetCacheStats()
    cacheSizeBytes.value = st.sizeBytes || 0
    cacheLimitMB.value = st.limitMB || 0
  } catch { /* ignore */ }
}

async function selectCachePreset(limitMB: number) {
  await SetCacheLimitMB(limitMB)
  await refreshCacheStats()
}

async function handleClearCache() {
  if (isClearingCache.value) return
  isClearingCache.value = true
  try {
    await ClearTorrentCache()
    await refreshCacheStats()
    cacheMessage.value = t('settings.cacheCleared')
    setTimeout(() => { cacheMessage.value = '' }, 2500)
  } finally {
    isClearingCache.value = false
  }
}

const dlPresets = computed(() => [
  { value: 0, label: t('settings.unlimited') },
  { value: 1024, label: '1 MB/s' },
  { value: 2048, label: '2 MB/s' },
  { value: 5120, label: '5 MB/s' },
  { value: 10240, label: '10 MB/s' },
])

const ulPresets = computed(() => [
  { value: 0, label: t('settings.unlimited') },
  { value: 256, label: '256 KB/s' },
  { value: 512, label: '512 KB/s' },
  { value: 1024, label: '1 MB/s' },
  { value: 2048, label: '2 MB/s' },
])

onMounted(async () => {
  settings.loadDownloadDir()
  await settings.loadSpeedLimits()
  await settings.loadLibraryFolders()
  await settings.loadDiscordRPC()
  await settings.loadAutoStart()
  await settings.loadLANInfo()
  syncCustomInputs()
})

async function handleToggleAutoStart(enabled: boolean) {
  const err = await settings.setAutoStart(enabled)
  if (err) {
    dialog.toast(err, 'error')
  }
}

async function handleToggleLAN(enabled: boolean) {
  const err = await settings.setLANEnabled(enabled)
  if (err) {
    dialog.toast(err, 'error')
  }
}

async function handleChooseDownloadDir() {
  try {
    const updated = await settings.chooseDownloadDir()
    if (updated) {
      dialog.toast(t('settings.downloadDirUpdated'), 'success')
    }
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

async function handleResetDownloadDir() {
  try {
    await settings.resetDownloadDir()
    dialog.toast(t('settings.downloadDirUpdated'), 'success')
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

async function handleAddFolder() {
  const added = await settings.addFolderDialog()
  if (added) {
    await handleRescan()
  }
}

async function confirmRemoveFolder(folder: LibraryFolder) {
  const selected = await dialog.choice({
    title: t('settings.removeFolderTitle'),
    message: t('settings.removeFolderMsg', { path: folder.path }),
    options: [
      { label: t('settings.removeFolderDeleteTracks'), value: 'delete_tracks', danger: true },
      { label: t('settings.removeFolderKeepTracks'), value: 'keep_tracks', primary: true }
    ]
  })
  if (!selected) return
  await settings.removeFolder(folder.id, selected === 'delete_tracks')
}

async function handleRescan() {
  rescanMessage.value = ''
  try {
    const count = await settings.rescanLibrary()
    rescanMessage.value = t('settings.rescanDone', { count })
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

function syncCustomInputs() {
  const currentDl = settings.downloadLimitKBps
  const isPresetDl = dlPresets.value.some(p => p.value === currentDl)
  isCustomDl.value = !isPresetDl && currentDl > 0
  if (isCustomDl.value) {
    customDlInput.value = String(currentDl)
  }

  const currentUl = settings.uploadLimitKBps
  const isPresetUl = ulPresets.value.some(p => p.value === currentUl)
  isCustomUl.value = !isPresetUl && currentUl > 0
  if (isCustomUl.value) {
    customUlInput.value = String(currentUl)
  }
}

async function selectDlPreset(val: number) {
  isCustomDl.value = false
  await settings.setSpeedLimits(val, settings.uploadLimitKBps)
}

function enableCustomDl() {
  isCustomDl.value = true
  if (!customDlInput.value && settings.downloadLimitKBps > 0) {
    customDlInput.value = String(settings.downloadLimitKBps)
  }
}

async function applyCustomDl() {
  const val = parseInt(customDlInput.value, 10)
  if (!isNaN(val) && val >= 0) {
    await settings.setSpeedLimits(val, settings.uploadLimitKBps)
  }
}

async function selectUlPreset(val: number) {
  isCustomUl.value = false
  await settings.setSpeedLimits(settings.downloadLimitKBps, val)
}

function enableCustomUl() {
  isCustomUl.value = true
  if (!customUlInput.value && settings.uploadLimitKBps > 0) {
    customUlInput.value = String(settings.uploadLimitKBps)
  }
}

async function applyCustomUl() {
  const val = parseInt(customUlInput.value, 10)
  if (!isNaN(val) && val >= 0) {
    await settings.setSpeedLimits(settings.downloadLimitKBps, val)
  }
}

const languages = computed<{ id: Language; code: string; name: string; nativeName: string }[]>(() => [
  { id: 'ru', code: 'RU', name: t('settings.ru'), nativeName: t('settings.ruNative') },
  { id: 'en', code: 'EN', name: t('settings.en'), nativeName: t('settings.enNative') },
])

function openGithub() {
  OpenExternalURL('https://github.com/Miffle/Posluchac')
}

onMounted(async () => {
  refreshCacheStats()
  loadSources()
  loadJackettSources()
  try {
    betaUpdatesEnabled.value = await GetBetaUpdatesEnabled()
  } catch { /* ignore */ }
  try {
    devMode.value = await IsDevMode()
    if (devMode.value) {
      await refreshDevLogs()
    }
  } catch { /* ignore */ }
  stopDevListener = EventsOn('devmode:changed', async (enabled: boolean) => {
    devMode.value = !!enabled
    if (devMode.value) {
      await refreshDevLogs()
    }
  })
})

onUnmounted(() => {
  if (stopDevListener) {
    stopDevListener()
    stopDevListener = null
  }
})

async function handleToggleBetaUpdates(enabled: boolean) {
  betaUpdatesEnabled.value = enabled
  try {
    await SetBetaUpdatesEnabled(enabled)
  } catch { /* ignore */ }
}
</script>

<template>
  <div class="settings-view">
    <div class="settings-header">
      <div class="title-row">
        <div class="settings-icon-box">
          <SlidersHorizontal :size="20" :stroke-width="1.8" />
        </div>
        <div>
          <h1 class="settings-title">{{ t('settings.title') }}</h1>
          <p class="settings-subtitle">{{ t('settings.subtitle') }}</p>
        </div>
      </div>
    </div>

    <div class="settings-content">
      <!-- 1. Language Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Globe :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.languageTitle') }}</h2>
            <p class="card-desc">{{ t('settings.languageDesc') }}</p>
          </div>
        </div>

        <div class="lang-grid">
          <div
            v-for="item in languages"
            :key="item.id"
            class="lang-card"
            :class="{ active: settings.language === item.id }"
            @click="settings.setLanguage(item.id)"
          >
            <div class="lang-code-badge">{{ item.code }}</div>
            <div class="lang-info">
              <span class="lang-name">{{ item.name }}</span>
              <span class="lang-sub">{{ item.nativeName }}</span>
            </div>
            <div class="lang-check" v-if="settings.language === item.id">
              <Check :size="16" :stroke-width="2.4" />
            </div>
          </div>
        </div>
      </section>

      <!-- 2. Storage & Downloads Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Folder :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.storageTitle') }}</h2>
            <p class="card-desc">{{ t('settings.storageDesc') }}</p>
          </div>
        </div>

        <div class="storage-row">
          <div class="path-display" :title="settings.downloadDir || t('common.loading')">
            <FolderOpen :size="15" :stroke-width="1.8" class="path-icon" />
            <span class="path-text">{{ settings.downloadDir || t('common.loading') }}</span>
          </div>
          <div class="storage-actions">
            <button class="action-btn" @click="handleChooseDownloadDir">
              <span>{{ t('settings.chooseDownloadDir') }}</span>
            </button>
            <button class="secondary-btn" @click="settings.openFolder">
              <span>{{ t('settings.openFolder') }}</span>
            </button>
            <button
              v-if="settings.defaultDownloadDir && settings.downloadDir && settings.downloadDir !== settings.defaultDownloadDir"
              class="secondary-btn"
              @click="handleResetDownloadDir"
            >
              <span>{{ t('settings.resetDownloadDir') }}</span>
            </button>
          </div>
        </div>
      </section>

      <!-- 3. Library Folders Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Library :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.foldersTitle') }}</h2>
            <p class="card-desc">{{ t('settings.foldersDesc') }}</p>
          </div>
        </div>

        <div class="folders-list">
          <div
            v-for="folder in settings.libraryFolders"
            :key="folder.id"
            class="folder-item"
          >
            <div class="folder-path-wrap">
              <Folder :size="15" :stroke-width="1.8" class="folder-icon" />
              <span class="folder-path" :title="folder.path">{{ folder.path }}</span>
              <span v-if="folder.isDefault" class="folder-badge-default">{{ t('settings.defaultFolderBadge') }}</span>
            </div>
            <button
              v-if="!folder.isDefault"
              class="folder-delete-btn"
              :title="t('common.delete')"
              @click="confirmRemoveFolder(folder)"
            >
              <Trash2 :size="15" :stroke-width="1.8" />
            </button>
          </div>
        </div>

        <div class="folders-actions">
          <button class="action-btn" @click="handleAddFolder">
            <span>{{ t('settings.addFolderBtn') }}</span>
          </button>
          <button
            class="secondary-btn"
            @click="handleRescan"
            :disabled="settings.isScanning"
          >
            <RefreshCw :size="15" :stroke-width="1.8" :class="['btn-icon', { spinning: settings.isScanning }]" />
            <span>{{ settings.isScanning ? t('settings.rescanning') : t('settings.rescanBtn') }}</span>
          </button>
        </div>

        <div v-if="rescanMessage" class="rescan-status-box">
          {{ rescanMessage }}
        </div>
      </section>

      <!-- 3.5 JSON Search Sources Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Database :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('search.sourcesModalTitle') }}</h2>
            <p class="card-desc">{{ t('search.sourcesModalDesc') }}</p>
          </div>
        </div>

        <div class="sources-add-row">
          <input
            v-model="newSourceUrl"
            type="text"
            :placeholder="t('search.sourceUrlPlaceholder')"
            class="custom-input source-url-input"
            @keyup.enter="addSourceHandler"
          />
          <button class="action-btn" @click="addSourceHandler" :disabled="addingSource">
            <Plus v-if="!addingSource" :size="15" :stroke-width="2" />
            <span>{{ addingSource ? t('search.addingSource') : t('search.addSourceBtn') }}</span>
          </button>
          <button
            class="secondary-btn"
            @click="syncSourcesHandler"
            :disabled="addingSource || sourcesList.length === 0"
          >
            <RefreshCw :size="14" :stroke-width="1.8" :class="{ spinning: addingSource }" />
            <span>{{ t('search.syncAllBtn') }}</span>
          </button>
        </div>

        <p v-if="sourceError" class="source-error-msg">{{ sourceError }}</p>

        <div v-if="sourcesList.length === 0" class="sources-empty-box">
          <p>{{ t('search.noSources') }}</p>
          <p class="sub">{{ t('search.noSourcesSub') }}</p>
        </div>

        <div v-else class="folders-list" style="margin-top: 12px; margin-bottom: 0;">
          <div
            v-for="src in sourcesList"
            :key="src.id"
            class="folder-item"
          >
            <div class="source-item-info">
              <div class="source-item-head">
                <span class="source-item-name">{{ src.name }}</span>
                <span class="source-item-count">({{ src.itemCount }} {{ t('search.releases') }})</span>
              </div>
              <span class="source-item-url" :title="src.url">{{ src.url }}</span>
            </div>
            <button
              class="folder-delete-btn"
              :title="t('common.delete')"
              @click="removeSourceHandler(src.id)"
            >
              <Trash2 :size="15" :stroke-width="1.8" />
            </button>
          </div>
        </div>
      </section>

      <!-- 3.6 Jackett (Torznab) Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Server :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('search.jackettTitle') }}</h2>
            <p class="card-desc">{{ t('search.jackettDesc') }}</p>
          </div>
        </div>

        <div class="sources-add-row">
          <input
            v-model="newJackettUrl"
            type="text"
            :placeholder="t('search.jackettUrlPlaceholder')"
            class="custom-input source-url-input"
            @keyup.enter="addJackettHandler"
          />
          <button class="action-btn" @click="addJackettHandler" :disabled="addingJackett">
            <Plus v-if="!addingJackett" :size="15" :stroke-width="2" />
            <span>{{ addingJackett ? t('search.addingJackett') : t('search.addSourceBtn') }}</span>
          </button>
        </div>

        <div class="jackett-extra-row">
          <input
            v-model="newJackettApiKey"
            type="password"
            :placeholder="t('search.jackettApiKeyPlaceholder')"
            class="custom-input jackett-extra-input"
            @keyup.enter="addJackettHandler"
          />
          <input
            v-model="newJackettName"
            type="text"
            :placeholder="t('search.jackettNamePlaceholder')"
            class="custom-input jackett-extra-input"
            @keyup.enter="addJackettHandler"
          />
        </div>

        <p class="lan-hint" style="margin-top: 8px;">{{ t('search.jackettHint') }}</p>
        <p v-if="jackettError" class="source-error-msg">{{ jackettError }}</p>

        <div v-if="jackettList.length === 0" class="sources-empty-box">
          <p>{{ t('search.noJackettSources') }}</p>
          <p class="sub">{{ t('search.noJackettSourcesSub') }}</p>
        </div>

        <div v-else class="folders-list" style="margin-top: 12px; margin-bottom: 0;">
          <div
            v-for="jk in jackettList"
            :key="jk.id"
            class="folder-item"
          >
            <div class="source-item-info">
              <div class="source-item-head">
                <span class="source-item-name">{{ jk.name }}</span>
              </div>
              <span class="source-item-url" :title="jk.url">{{ jk.url }}</span>
            </div>
            <button
              class="folder-delete-btn"
              :title="t('common.delete')"
              @click="removeJackettHandler(jk.id)"
            >
              <Trash2 :size="15" :stroke-width="1.8" />
            </button>
          </div>
        </div>
      </section>

      <!-- 4. BitTorrent Bandwidth Limits -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Gauge :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.bandwidthTitle') }}</h2>
            <p class="card-desc">{{ t('settings.bandwidthDesc') }}</p>
          </div>
        </div>

        <div class="limits-group">
          <!-- Download limit -->
          <div class="limit-row">
            <span class="limit-label">
              <ArrowDown :size="14" :stroke-width="2" />
              <span>{{ t('settings.downloadLimit') }}</span>
            </span>
            <div class="preset-pills">
              <button
                v-for="p in dlPresets"
                :key="p.value"
                class="pill-btn"
                :class="{ active: !isCustomDl && settings.downloadLimitKBps === p.value }"
                @click="selectDlPreset(p.value)"
              >
                {{ p.label }}
              </button>
              <button
                class="pill-btn"
                :class="{ active: isCustomDl }"
                @click="enableCustomDl"
              >
                {{ t('settings.customLimit') }}
              </button>
            </div>
            <div class="custom-input-row" v-if="isCustomDl">
              <input
                type="number"
                min="0"
                v-model="customDlInput"
                :placeholder="t('settings.customPlaceholder')"
                class="custom-input"
                @keyup.enter="applyCustomDl"
              />
              <span class="unit-label">KB/s</span>
              <button class="action-btn-sm" @click="applyCustomDl">{{ t('common.save') }}</button>
            </div>
          </div>

          <!-- Upload limit -->
          <div class="limit-row">
            <span class="limit-label">
              <ArrowUp :size="14" :stroke-width="2" />
              <span>{{ t('settings.uploadLimit') }}</span>
            </span>
            <div class="preset-pills">
              <button
                v-for="p in ulPresets"
                :key="p.value"
                class="pill-btn"
                :class="{ active: !isCustomUl && settings.uploadLimitKBps === p.value }"
                @click="selectUlPreset(p.value)"
              >
                {{ p.label }}
              </button>
              <button
                class="pill-btn"
                :class="{ active: isCustomUl }"
                @click="enableCustomUl"
              >
                {{ t('settings.customLimit') }}
              </button>
            </div>
            <div class="custom-input-row" v-if="isCustomUl">
              <input
                type="number"
                min="0"
                v-model="customUlInput"
                :placeholder="t('settings.customPlaceholder')"
                class="custom-input"
                @keyup.enter="applyCustomUl"
              />
              <span class="unit-label">KB/s</span>
              <button class="action-btn-sm" @click="applyCustomUl">{{ t('common.save') }}</button>
            </div>
          </div>
        </div>
      </section>

      <!-- 4.5 Torrent Cache Limit Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Trash2 :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.cacheTitle') }}</h2>
            <p class="card-desc">{{ t('settings.cacheDesc') }}</p>
          </div>
        </div>

        <div class="limits-group">
          <div class="limit-row">
            <span class="limit-label">
              <span>{{ t('settings.cacheCurrent') }}: <strong>{{ formatCacheSize(cacheSizeBytes) }}</strong></span>
            </span>
            <div class="preset-pills">
              <button
                v-for="p in cachePresets"
                :key="p.value"
                class="pill-btn"
                :class="{ active: cacheLimitMB === p.value }"
                @click="selectCachePreset(p.value)"
              >
                {{ p.label }}
              </button>
              <button class="action-btn-sm" :disabled="isClearingCache" @click="handleClearCache">
                {{ t('settings.cacheClear') }}
              </button>
            </div>
            <p v-if="cacheMessage" class="card-desc" style="margin-top: 6px; color: var(--accent, #e08a44);">{{ cacheMessage }}</p>
          </div>
        </div>
      </section>

      <!-- 5. Discord Rich Presence Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Gamepad2 :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.discordTitle') }}</h2>
            <p class="card-desc">{{ t('settings.discordDesc') }}</p>
          </div>
        </div>

        <div class="toggle-row">
          <span class="toggle-label">{{ t('settings.discordToggle') }}</span>
          <label class="switch">
            <input
              type="checkbox"
              :checked="settings.discordRPCEnabled"
              @change="settings.setDiscordRPC(($event.target as HTMLInputElement).checked)"
            />
            <span class="slider round"></span>
          </label>
        </div>
      </section>

      <!-- 5.5 Windows Autostart Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><SlidersHorizontal :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.autostartTitle') }}</h2>
            <p class="card-desc">{{ t('settings.autostartDesc') }}</p>
          </div>
        </div>

        <div class="toggle-row">
          <span class="toggle-label">{{ t('settings.autostartToggle') }}</span>
          <label class="switch">
            <input
              type="checkbox"
              :checked="settings.autoStartEnabled"
              @change="handleToggleAutoStart(($event.target as HTMLInputElement).checked)"
            />
            <span class="slider round"></span>
          </label>
        </div>
      </section>

      <!-- 6. LAN Remote & Sync Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Smartphone :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.lanTitle') }}</h2>
            <p class="card-desc">{{ t('settings.lanDesc') }}</p>
          </div>
        </div>

        <div class="toggle-row">
          <span class="toggle-label">{{ t('settings.lanToggle') }}</span>
          <label class="switch">
            <input
              type="checkbox"
              :checked="settings.lanInfo.enabled"
              @change="handleToggleLAN(($event.target as HTMLInputElement).checked)"
            />
            <span class="slider round"></span>
          </label>
        </div>

        <div v-if="settings.lanInfo.enabled" class="lan-details">
          <div class="lan-row">
            <span class="lan-label">{{ t('settings.lanAddress') }}:</span>
            <div class="lan-badges" v-if="settings.lanInfo.ips.length">
              <span
                v-for="ip in settings.lanInfo.ips"
                :key="ip"
                class="lan-badge"
              >{{ ip }}:{{ settings.lanInfo.port }}</span>
            </div>
            <span v-else class="lan-muted">{{ t('settings.lanNoIp') }}</span>
          </div>

          <div class="lan-row">
            <span class="lan-label">{{ t('settings.lanPin') }}:</span>
            <div class="lan-pin-group">
              <span class="pin-badge">{{ settings.lanInfo.pin }}</span>
              <button class="action-btn-sm" @click="settings.regenerateLANPin()">
                <RefreshCw :size="13" :stroke-width="2" />
                <span>{{ t('settings.lanRegenPin') }}</span>
              </button>
            </div>
          </div>

          <p class="lan-hint">{{ t('settings.lanHint') }}</p>
        </div>
      </section>

      <!-- 6.5 Developer Mode & Logs Section (only visible when launched with --dev) -->
      <section v-if="devMode" class="settings-card dev-mode-card">
        <div class="card-header">
          <div class="card-icon"><Terminal :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.devModeTitle') }}</h2>
            <p class="card-desc">{{ t('settings.devModeDesc') }}</p>
          </div>
        </div>

        <div class="dev-actions-bar">
          <button class="action-btn" @click="copyDiagnosticReportHandler">
            <Copy :size="14" :stroke-width="2" />
            <span>{{ t('settings.devCopyReport') }}</span>
          </button>
          <button class="secondary-btn" @click="refreshDevLogs">
            <RefreshCw :size="14" :stroke-width="1.8" />
            <span>{{ t('settings.devRefreshLogs') }}</span>
          </button>
          <button class="secondary-btn" @click="openLogsFolderHandler">
            <FolderOpen :size="14" :stroke-width="1.8" />
            <span>{{ t('settings.devOpenFolder') }}</span>
          </button>
          <button class="secondary-btn" @click="clearDevLogsHandler">
            <Trash2 :size="14" :stroke-width="1.8" />
            <span>{{ t('settings.devClearLogs') }}</span>
          </button>
        </div>

        <div class="dev-filter-pills">
          <button
            v-for="lvl in (['ALL', 'DEBUG', 'INFO', 'WARN', 'ERROR'] as const)"
            :key="lvl"
            class="pill-btn"
            :class="{ active: devLevelFilter === lvl }"
            @click="devLevelFilter = lvl"
          >
            {{ lvl === 'ALL' ? t('settings.devFilterAll') : lvl }}
          </button>
        </div>

        <div class="dev-log-console">
          <div v-if="filteredDevLogs.length === 0" class="dev-log-empty">{{ t('settings.devNoLogs') }}</div>
          <div
            v-for="(entry, idx) in filteredDevLogs"
            :key="idx"
            class="dev-log-line"
            :class="'lvl-' + entry.level.toLowerCase()"
          >
            <span class="log-ts">{{ entry.timestamp }}</span>
            <span class="log-lvl">[{{ entry.level }}]</span>
            <span class="log-scope">[{{ entry.scope }}]</span>
            <span class="log-msg">{{ entry.message }}</span>
          </div>
        </div>

        <p class="lan-hint" style="margin-top: 8px;">{{ t('settings.devHint') }}</p>
      </section>

      <!-- 7. About Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Info :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.aboutTitle') }}</h2>
            <p class="card-desc">{{ t('settings.aboutDesc') }}</p>
          </div>
        </div>

        <div class="about-grid">
          <div class="about-item">
            <span class="about-label">{{ t('settings.version') }}:</span>
            <span class="about-value version-badge">v{{ updater.currentVersion || '1.1.0' }}</span>
          </div>
          <div class="about-item">
            <span class="about-label">{{ t('settings.developer') }}:</span>
            <span class="about-value">Roman (Miffle)</span>
          </div>
        </div>

        <div class="toggle-row" style="margin-bottom: 14px;">
          <span class="toggle-label">{{ t('settings.betaUpdatesToggle') }}</span>
          <label class="switch">
            <input
              type="checkbox"
              :checked="betaUpdatesEnabled"
              @change="handleToggleBetaUpdates(($event.target as HTMLInputElement).checked)"
            />
            <span class="slider round"></span>
          </label>
        </div>

        <div class="about-actions">
          <button
            class="action-btn check-updates-btn"
            @click="updater.check(true)"
            :disabled="updater.isChecking"
          >
            <RefreshCw :size="15" :stroke-width="1.8" :class="['btn-icon', { spinning: updater.isChecking }]" />
            <span>{{ updater.isChecking ? t('settings.checkingUpdate') : t('settings.checkUpdateBtn') }}</span>
          </button>

          <button class="secondary-btn" @click="openGithub">
            <ExternalLink :size="15" :stroke-width="1.8" />
            <span>{{ t('settings.githubRepo') }}</span>
          </button>
        </div>

        <div class="updater-status-box" v-if="updater.statusMessage">
          {{ updater.statusMessage }}
        </div>
        <div class="updater-error-box" v-if="updater.error">
          {{ updater.error }}
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.settings-view {
  max-width: 860px;
  margin: 0 auto;
  padding-bottom: 40px;
}

.settings-header {
  margin-bottom: 28px;
  border-bottom: 1px solid var(--border);
  padding-bottom: 20px;
}

.title-row {
  display: flex;
  align-items: center;
  gap: 16px;
}

.settings-icon-box {
  width: 40px;
  height: 40px;
  border-radius: 10px;
  background: var(--bg2);
  border: 1px solid var(--border);
  color: var(--accent);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.settings-title {
  font-size: 22px;
  font-weight: 700;
  color: var(--text);
  letter-spacing: -0.02em;
}

.settings-subtitle {
  font-size: 13px;
  color: var(--text2);
  margin-top: 2px;
}

.settings-content {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.settings-card {
  background: var(--bg2);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 20px;
}

.card-header {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin-bottom: 16px;
}

.card-icon {
  color: var(--accent);
  display: flex;
  align-items: center;
  padding-top: 2px;
}

.card-title {
  font-size: 17px;
  font-weight: 600;
  color: var(--text);
}

.card-desc {
  font-size: 13px;
  color: var(--text2);
  margin-top: 3px;
  line-height: 1.4;
}

/* Language selector */
.lang-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: 14px;
}

.lang-card {
  background: var(--bg3);
  border: 2px solid transparent;
  border-radius: 10px;
  padding: 14px 16px;
  display: flex;
  align-items: center;
  gap: 14px;
  cursor: pointer;
  transition: all 0.15s ease;
  user-select: none;
}

.lang-card:hover {
  background: var(--surface);
  border-color: rgba(255, 255, 255, 0.12);
}

.lang-card.active {
  background: var(--accent-soft);
  border-color: var(--accent);
}

.lang-code-badge {
  width: 34px;
  height: 34px;
  border-radius: 6px;
  background: var(--surface);
  border: 1px solid var(--border);
  color: var(--text2);
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 700;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.lang-card.active .lang-code-badge {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--accent-text);
}

.lang-info {
  display: flex;
  flex-direction: column;
  flex: 1;
}

.lang-name {
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
}

.lang-sub {
  font-size: 12px;
  color: var(--text2);
}

.lang-check {
  width: 22px;
  height: 22px;
  color: var(--accent);
  display: flex;
  align-items: center;
  justify-content: center;
}

.check-svg {
  width: 20px;
  height: 20px;
}

/* Storage row */
.storage-row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.storage-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.path-display {
  flex: 1;
  min-width: 240px;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 10px 14px;
  display: flex;
  align-items: center;
  gap: 10px;
  font-family: monospace;
  font-size: 13px;
  color: var(--text);
  overflow: hidden;
}

.path-icon {
  font-size: 15px;
  flex-shrink: 0;
}

.path-text {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* Buttons */
.action-btn {
  background: var(--accent);
  color: var(--accent-text);
  border: none;
  border-radius: 6px;
  padding: 8px 16px;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  transition: background 0.15s ease;
  flex-shrink: 0;
}

.action-btn:hover:not(:disabled) {
  background: var(--accent-hover);
}

.action-btn:active:not(:disabled) {
  transform: translateY(0);
}

.action-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.secondary-btn {
  background: var(--surface);
  color: var(--text);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 10px 18px;
  font-size: 14px;
  font-weight: 600;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  transition: all 0.15s ease;
}

.secondary-btn:hover {
  background: var(--surface2);
  border-color: rgba(255, 255, 255, 0.15);
}

/* About items */
.about-grid {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-bottom: 20px;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 14px 16px;
}

.about-item {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 14px;
}

.about-label {
  color: var(--text2);
  min-width: 110px;
}

.about-value {
  color: var(--text);
  font-weight: 500;
}

.version-badge {
  background: var(--accent-soft);
  color: var(--accent);
  padding: 2px 8px;
  border-radius: 4px;
  font-family: var(--font-mono);
  font-weight: 600;
}

.about-actions {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}

.btn-icon {
  font-size: 15px;
  display: inline-block;
}

.btn-icon.spinning {
  animation: spin 1s linear infinite;
}

@keyframes spin {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
}

.updater-status-box {
  margin-top: 14px;
  padding: 8px 12px;
  background: var(--accent-soft);
  color: var(--accent);
  border-radius: 6px;
  font-size: 13px;
}

.updater-error-box {
  margin-top: 14px;
  padding: 8px 12px;
  background: rgba(231, 76, 60, 0.15);
  color: #ff6b6b;
  border-radius: 6px;
  font-size: 13px;
}

.limits-group {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.limit-row {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.limit-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
}

.preset-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.pill-btn {
  background: var(--bg);
  border: 1px solid var(--border);
  color: var(--text2);
  padding: 6px 14px;
  border-radius: 20px;
  font-size: 13px;
  cursor: pointer;
  transition: all 0.15s ease;
}

.pill-btn:hover {
  border-color: var(--accent);
  color: var(--text);
}

.pill-btn.active {
  background: var(--accent);
  border-color: var(--accent);
  color: #000;
  font-weight: 600;
}

.custom-input-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
}

.custom-input {
  width: 130px;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 6px;
  padding: 6px 10px;
  color: var(--text);
  font-size: 13px;
}

.custom-input:focus {
  outline: none;
  border-color: var(--accent);
}

.unit-label {
  font-size: 13px;
  color: var(--text2);
}

.action-btn-sm {
  background: var(--accent);
  color: #000;
  border: none;
  border-radius: 6px;
  padding: 6px 14px;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: opacity 0.15s;
}

.action-btn-sm:hover {
  opacity: 0.9;
}

/* Library Folders */
.folders-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 16px;
}

.folder-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 8px 12px;
}

.folder-path-wrap {
  display: flex;
  align-items: center;
  gap: 10px;
  overflow: hidden;
  flex: 1;
}

.folder-icon {
  font-size: 16px;
  flex-shrink: 0;
}

.folder-path {
  font-size: 13px;
  color: var(--text);
  font-family: monospace;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.folder-badge-default {
  background: var(--accent-soft);
  color: var(--accent);
  border: 1px solid var(--accent-border);
  font-size: 10.5px;
  font-weight: 600;
  padding: 2px 6px;
  border-radius: 4px;
  flex-shrink: 0;
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.folder-delete-btn {
  background: transparent;
  border: none;
  color: var(--text2);
  cursor: pointer;
  padding: 4px;
  border-radius: 4px;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.15s ease;
  flex-shrink: 0;
}

.folder-delete-btn:hover {
  color: #ff6b6b;
  background: rgba(231, 76, 60, 0.1);
}

.folders-actions {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}

.rescan-status-box {
  margin-top: 14px;
  padding: 8px 12px;
  background: var(--accent-soft);
  color: var(--accent);
  border-radius: 6px;
  font-size: 13px;
}

/* Toggle Switch for Discord RPC */
.toggle-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 12px 16px;
}

.toggle-label {
  font-size: 14px;
  font-weight: 500;
  color: var(--text);
}

.switch {
  position: relative;
  display: inline-block;
  width: 48px;
  height: 26px;
  flex-shrink: 0;
}

.switch input {
  opacity: 0;
  width: 0;
  height: 0;
}

.slider {
  position: absolute;
  cursor: pointer;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background-color: var(--surface2);
  transition: 0.25s ease;
  border-radius: 26px;
  border: 1px solid var(--border);
}

.slider:before {
  position: absolute;
  content: "";
  height: 18px;
  width: 18px;
  left: 3px;
  bottom: 3px;
  background-color: #ffffff;
  transition: 0.25s ease;
  border-radius: 50%;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.3);
}

input:checked + .slider {
  background-color: var(--accent);
  border-color: var(--accent);
}

input:checked + .slider:before {
  transform: translateX(22px);
  background-color: #000000;
}

/* LAN Remote & Sync details */
.lan-details {
  margin-top: 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 14px 16px;
}

.lan-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.lan-label {
  font-size: 13px;
  color: var(--text2);
  font-weight: 500;
}

.lan-badges {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.lan-badge {
  font-family: var(--font-mono);
  font-size: 12.5px;
  padding: 4px 10px;
  border-radius: 6px;
  background: var(--surface);
  border: 1px solid var(--border-strong);
  color: var(--text);
  user-select: all;
}

.lan-pin-group {
  display: flex;
  align-items: center;
  gap: 8px;
}

.pin-badge {
  font-family: var(--font-mono);
  font-size: 15px;
  font-weight: 700;
  letter-spacing: 0.14em;
  padding: 4px 12px;
  border-radius: 6px;
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  color: var(--accent);
  user-select: all;
}

.lan-muted {
  font-size: 12.5px;
  color: var(--text3);
}

.lan-hint {
  margin-top: 2px;
  font-size: 12px;
  color: var(--text2);
  line-height: 1.45;
}

.sources-add-row {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
}

.source-url-input {
  flex: 1;
  min-width: 240px;
  text-align: left;
  font-family: var(--font-mono);
}

.source-error-msg {
  margin-top: 8px;
  font-size: 12.5px;
  color: #e05a5a;
}

.sources-empty-box {
  margin-top: 12px;
  padding: 16px;
  border-radius: 8px;
  background: var(--bg);
  border: 1px solid var(--border);
  text-align: center;
  color: var(--text2);
  font-size: 13px;
}

.sources-empty-box .sub {
  margin-top: 4px;
  font-size: 11.5px;
  color: var(--text3);
}

.source-item-info {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}

.source-item-head {
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.source-item-name {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
}

.source-item-count {
  font-size: 12px;
  color: var(--accent);
}

.source-item-url {
  font-family: var(--font-mono);
  font-size: 11.5px;
  color: var(--text3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.jackett-extra-row {
  display: flex;
  gap: 10px;
  margin-top: 8px;
  flex-wrap: wrap;
}

.jackett-extra-input {
  flex: 1;
  min-width: 180px;
  text-align: left;
  font-family: var(--font-mono);
}

.dev-mode-card {
  border-color: var(--accent-border);
}

.dev-actions-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 10px;
}

.dev-filter-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 10px;
}

.dev-log-console {
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 10px 12px;
  max-height: 280px;
  overflow-y: auto;
  font-family: var(--font-mono);
  font-size: 11.5px;
  line-height: 1.5;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.dev-log-empty {
  color: var(--text3);
  text-align: center;
  padding: 18px 0;
}

.dev-log-line {
  display: flex;
  gap: 6px;
  align-items: baseline;
  word-break: break-word;
}

.log-ts { color: var(--text3); flex-shrink: 0; }
.log-lvl { font-weight: 700; flex-shrink: 0; }
.log-scope { color: var(--accent); flex-shrink: 0; }
.log-msg { color: var(--text2); white-space: pre-wrap; }

.dev-log-line.lvl-error .log-lvl,
.dev-log-line.lvl-error .log-msg { color: #e06c75; }
.dev-log-line.lvl-warn .log-lvl,
.dev-log-line.lvl-warn .log-msg { color: #e5c07b; }
.dev-log-line.lvl-debug .log-lvl,
.dev-log-line.lvl-debug .log-msg { color: var(--text3); }

</style>
