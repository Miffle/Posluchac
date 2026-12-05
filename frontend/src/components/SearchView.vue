<script lang="ts" setup>
import { ref, computed, watch, onMounted, inject } from 'vue'
import {
  Link2,
  Database,
  Search as SearchIcon,
  Disc3,
  ArrowUp,
  ArrowDown,
  FolderOpen,
  X,
  RefreshCw,
  Loader2,
  Folder,
  Image as ImageIcon,
  Check,
  ChevronRight,
  ChevronDown,
  Music,
  FileText,
  Play,
  Download,
  Plus
} from 'lucide-vue-next'
import {
  Search,
  AddSource,
  DeleteSource,
  ListSources,
  SyncSources,
  PlayTrack,
  ScrapeSeeders
} from '../../wailsjs/go/main/App'
import { useDownloadsStore, type TorrentFile } from '../store/downloads'
import { usePlayerStore } from '../store/player'
import { useDialogStore } from '../store/dialog'
import { useI18n } from '../i18n'

const navigate = inject<(view: string) => void>('navigate', () => {})
const { t } = useI18n()

interface SearchResult {
  title: string
  magnetUri: string
  torrentUrl: string
  seeders: number
  leechers: number
  size: string
  source: string
  category: string
  infoHash?: string
}

interface Source {
  id: number
  name: string
  url: string
  itemCount: number
  updatedAt: string
}

export interface FolderGroup {
  key: string
  displayName: string
  files: TorrentFile[]
  audioFiles: TorrentFile[]
  coverFiles: TorrentFile[]
  hasCover: boolean
  coverName: string
  totalSize: number
}

const query = ref('')
const results = ref<SearchResult[]>([])
const loading = ref(false)
const error = ref('')
const pendingScrapes = ref<Set<string>>(new Set())

// Format & Bitrate Filtering
export type FormatFilter = 'all' | 'lossless' | 'mp3_320'
const activeFilter = ref<FormatFilter>('all')

function detectReleaseFormat(title: string): 'lossless' | 'mp3_320' | null {
  const t = title.toLowerCase()
  const losslessKw = ['flac', 'lossless', 'ape', 'alac', 'wav', '24bit', '24-bit', 'hi-res', 'hires', 'dsd', 'sacd']
  for (const kw of losslessKw) {
    if (t.includes(kw)) return 'lossless'
  }
  if (t.includes('320')) return 'mp3_320'
  return null
}

function matchesActiveFilter(r: SearchResult): boolean {
  if (activeFilter.value === 'all') return true
  const fmt = detectReleaseFormat(r.title)
  return fmt === activeFilter.value
}

const filteredResults = computed(() => {
  return results.value.filter(matchesActiveFilter)
})

function setFilter(filter: FormatFilter) {
  if (activeFilter.value === filter && filter !== 'all') {
    activeFilter.value = 'all'
  } else {
    activeFilter.value = filter
  }
  // If user clicks a filter pill and we have a query with 0 visible results, re-fetch
  if (query.value.trim() && results.value.length > 0 && filteredResults.value.length === 0) {
    doSearch()
  }
}

// Sources Manager (Hydra Launcher style)
const showSourcesModal = ref(false)
const sourcesList = ref<Source[]>([])
const newSourceUrl = ref('')
const addingSource = ref(false)
const sourceError = ref('')

// Magnet input
const showMagnetInput = ref(false)
const magnetUri = ref('')

// File selection modal
const showFileModal = ref(false)
const loadingFiles = ref(false)
const pendingInfoHash = ref('')
const pendingTitle = ref('')
const torrentFiles = ref<TorrentFile[]>([])
const selectedFiles = ref<Record<string, boolean>>({})
const fileSearch = ref('')
const audioOnlyFilter = ref(true)
const collapsedFolders = ref<Record<string, boolean>>({})

const props = defineProps<{
  active?: boolean
}>()

const downloadsStore = useDownloadsStore()
const playerStore = usePlayerStore()
const dialog = useDialogStore()

onMounted(async () => {
  await loadSources()
})

watch(() => props.active, (isActive) => {
  if (isActive) {
    loadSources()
  }
})

watch(showSourcesModal, (open) => {
  if (open) {
    loadSources()
  }
})

function openSourcesModal() {
  showSourcesModal.value = true
  loadSources()
}

async function loadSources(retries = 3) {
  for (let i = 0; i < retries; i++) {
    try {
      const res = await ListSources()
      sourcesList.value = (res || []) as Source[]
      if (sourcesList.value.length > 0) {
        return
      }
    } catch {
      /* ignore */
    }
    if (i < retries - 1) {
      await new Promise(r => setTimeout(r, 600))
    }
  }
}

async function addSourceHandler() {
  if (!newSourceUrl.value.trim()) return
  addingSource.value = true
  sourceError.value = ''
  try {
    await AddSource(newSourceUrl.value.trim())
    newSourceUrl.value = ''
    await loadSources(1)
  } catch (e: any) {
    sourceError.value = e?.message || t('common.error')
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
  addingSource.value = true
  try {
    await SyncSources()
    await loadSources(1)
  } finally {
    addingSource.value = false
  }
}

function extractMagnetTitle(uri: string): string {
  try {
    const url = new URL(uri)
    const dn = url.searchParams.get('dn')
    if (dn) return dn
  } catch {
    // fallback regex
  }
  const match = uri.match(/[?&]dn=([^&]+)/i)
  if (match) {
    try {
      return decodeURIComponent(match[1].replace(/\+/g, ' '))
    } catch {
      return match[1]
    }
  }
  const hashMatch = uri.match(/urn:btih:([a-zA-Z0-9]+)/i)
  if (hashMatch) {
    return 'Magnet: ' + hashMatch[1].slice(0, 8)
  }
  return t('search.magnetTorrent')
}

async function doSearch() {
  const trimmed = query.value.trim()
  if (!trimmed) return
  if (sourcesList.value.length === 0) {
    loadSources(1)
  }

  // Detect any inline format directives in query
  const lower = trimmed.toLowerCase()
  if (lower.includes('format:flac') || lower.includes('format:lossless')) {
    activeFilter.value = 'lossless'
  } else if (lower.includes('format:320') || lower.includes('format:mp3')) {
    activeFilter.value = 'mp3_320'
  }

  loading.value = true
  error.value = ''
  results.value = []
  pendingScrapes.value.clear()
  try {
    const filterArg = activeFilter.value === 'all' ? '' : activeFilter.value
    const res = await Search(trimmed, filterArg)
    results.value = (res || []) as SearchResult[]

    // Kick off async seeder scrape for source results (those with seeders=0)
    scrapeResultSeeders()

    // If query is a magnet link or hash and we got a result, open file picker immediately
    const isMagnetOrHash = trimmed.toLowerCase().startsWith('magnet:') ||
      ((trimmed.length === 40 || trimmed.length === 32) && !trimmed.includes(' '))

    if (isMagnetOrHash && results.value.length > 0) {
      await openFileSelector(results.value[0])
    }
  } catch (e: any) {
    error.value = e?.message || t('common.error')
  } finally {
    loading.value = false
  }
}

// Scrape real seeder/leecher counts for source results progressively in chunks.
async function scrapeResultSeeders() {
  const snapshot = results.value
  if (!snapshot || snapshot.length === 0) return

  // Source-backed results that still show 0 seeders
  const targets = snapshot.filter(r => r.seeders === 0 && r.magnetUri && r.magnetUri.startsWith('magnet:'))
  if (targets.length === 0) return

  // Mark all target magnets as pending
  for (const r of targets) {
    if (r.magnetUri) {
      pendingScrapes.value.add(r.magnetUri)
    }
  }

  // Scrape in chunks of 6 so the user sees results progressively appear
  const chunkSize = 6
  const magnetList = targets.map(r => r.magnetUri).filter(Boolean) as string[]

  for (let i = 0; i < magnetList.length; i += chunkSize) {
    if (results.value !== snapshot) break

    const chunk = magnetList.slice(i, i + chunkSize)
    try {
      const scraped = await ScrapeSeeders(chunk)
      if (results.value !== snapshot) break

      if (scraped && scraped.length > 0) {
        const byMagnet: Record<string, { seeders: number; leechers: number }> = {}
        for (const s of scraped) {
          if (s.magnetUri) {
            byMagnet[s.magnetUri] = { seeders: s.seeders, leechers: s.leechers }
          }
        }

        // Reactively patch matching results
        for (let j = 0; j < results.value.length; j++) {
          const item = results.value[j]
          if (item.magnetUri && byMagnet[item.magnetUri] !== undefined) {
            const patch = byMagnet[item.magnetUri]
            results.value[j] = { ...item, seeders: patch.seeders, leechers: patch.leechers }
          }
        }
      }
    } catch {
      // Ignore network errors
    } finally {
      // Clear chunk from pending set so the pulsing spinner disappears immediately
      for (const m of chunk) {
        pendingScrapes.value.delete(m)
      }
    }
  }
}

// Click on search result -> fetch file list and open selection modal
async function openFileSelector(result: SearchResult) {
  loadingFiles.value = true
  pendingTitle.value = result.title
  showFileModal.value = true
  torrentFiles.value = []
  selectedFiles.value = {}
  fileSearch.value = ''

  try {
    const pending = await downloadsStore.addFromResultPending(result)
    pendingInfoHash.value = pending.infoHash
    torrentFiles.value = pending.files || []

    // Start with empty selection so user picks only what they want
    selectedFiles.value = {}

    // Keep all folders expanded by default so user immediately sees all songs
    collapsedFolders.value = {}
  } catch (e: any) {
    showFileModal.value = false
    const errMsg = e?.message || String(e)

    // If this was a magnet download and metadata retrieval timed out, offer background downloading
    if (result.magnetUri) {
      const ok = await dialog.confirm({
        title: t('search.magnetTimeoutTitle'),
        message: t('search.magnetTimeoutMsg'),
        confirmText: t('search.addMagnetBtn'),
        cancelText: t('search.cancelBtn')
      })
      if (ok) {
        try {
          await downloadsStore.addMagnet(result.magnetUri)
          dialog.toast(t('search.toastAdded'), 'success')
        } catch (addErr: any) {
          await dialog.alert({
            title: t('common.error'),
            message: addErr?.message || String(addErr),
            type: 'error'
          })
        }
      }
    } else {
      await dialog.alert({
        title: t('common.error'),
        message: errMsg,
        type: 'error'
      })
    }
  } finally {
    loadingFiles.value = false
  }
}

function closeFilePicker() {
  if (pendingInfoHash.value) {
    downloadsStore.cancelPendingTorrent(pendingInfoHash.value)
    pendingInfoHash.value = ''
  }
  showFileModal.value = false
}

async function addMagnetManual() {
  const trimmed = magnetUri.value.trim()
  if (!trimmed) return
  magnetUri.value = ''
  showMagnetInput.value = false

  const title = extractMagnetTitle(trimmed)
  const result: SearchResult = {
    title,
    magnetUri: trimmed,
    source: 'magnet',
    category: 'Music',
    seeders: 0,
    leechers: 0,
    size: '—',
    torrentUrl: ''
  }

  // Prepend to results so user sees it in the list
  results.value = [result, ...results.value]

  // Open file picker so user can pick files or click download all
  await openFileSelector(result)
}

// File modal helpers
function isAudio(name: string): boolean {
  const ext = name.slice(name.lastIndexOf('.')).toLowerCase()
  return ['.mp3', '.flac', '.ogg', '.wav', '.m4a', '.aac', '.opus', '.ape', '.wv'].includes(ext)
}

function isCover(name: string): boolean {
  const ext = name.slice(name.lastIndexOf('.')).toLowerCase()
  return ['.jpg', '.jpeg', '.png', '.webp'].includes(ext)
}

function normPath(p: string): string {
  return p.replace(/\\/g, '/')
}

const rootPrefix = computed(() => {
  if (torrentFiles.value.length === 0) return ''
  const first = normPath(torrentFiles.value[0].path)
  const slashIdx = first.indexOf('/')
  if (slashIdx === -1) return ''
  const top = first.substring(0, slashIdx + 1)
  const allMatch = torrentFiles.value.every(f => normPath(f.path).startsWith(top))
  return allMatch ? top : ''
})

const folderGroups = computed<FolderGroup[]>(() => {
  const map = new Map<string, {
    key: string
    displayName: string
    allFiles: TorrentFile[]
    coverFiles: TorrentFile[]
  }>()

  // First pass: collect files by folder
  for (const f of torrentFiles.value) {
    const p = normPath(f.path)
    const lastSlash = p.lastIndexOf('/')
    const folderKey = lastSlash !== -1 ? p.substring(0, lastSlash) : ''

    let displayName = folderKey
    if (folderKey === '') {
      displayName = t('search.folderFiles')
    } else if (rootPrefix.value && folderKey.startsWith(rootPrefix.value.slice(0, -1))) {
      const rel = folderKey.substring(rootPrefix.value.length)
      displayName = rel || rootPrefix.value.slice(0, -1)
    }

    if (!map.has(folderKey)) {
      map.set(folderKey, {
        key: folderKey,
        displayName: displayName || folderKey,
        allFiles: [],
        coverFiles: []
      })
    }

    const group = map.get(folderKey)!
    group.allFiles.push(f)
    if (isCover(f.name)) {
      group.coverFiles.push(f)
    }
  }

  // Fallback: if folder has no cover, check parent folder ONLY for sub-discs (e.g. CD1 inside album)
  for (const [key, group] of map.entries()) {
    if (group.coverFiles.length === 0 && key !== '') {
      const parentSlash = key.lastIndexOf('/')
      if (parentSlash !== -1) {
        const baseName = key.substring(parentSlash + 1).toLowerCase()
        if (baseName.startsWith('cd') || baseName.startsWith('disc')) {
          const parentKey = key.substring(0, parentSlash)
          const parentGroup = map.get(parentKey)
          if (parentGroup && parentGroup.coverFiles.length > 0) {
            group.coverFiles = [...parentGroup.coverFiles]
          }
        }
      }
    }
  }

  // Second pass: filter by search & audioOnly, compute totals
  const groups: FolderGroup[] = []
  const q = fileSearch.value.trim().toLowerCase()

  for (const item of map.values()) {
    let visibleFiles = item.allFiles

    if (audioOnlyFilter.value) {
      visibleFiles = visibleFiles.filter(f => isAudio(f.name))
    }

    if (q) {
      visibleFiles = visibleFiles.filter(
        f => f.name.toLowerCase().includes(q) || item.displayName.toLowerCase().includes(q)
      )
    }

    if (visibleFiles.length > 0) {
      const audioFiles = item.allFiles.filter(f => isAudio(f.name))
      const totalSize = visibleFiles.reduce((sum, f) => sum + f.size, 0)
      const hasCover = item.coverFiles.length > 0
      const coverName = hasCover ? item.coverFiles[0].name : ''

      groups.push({
        key: item.key,
        displayName: item.displayName,
        files: visibleFiles,
        audioFiles,
        coverFiles: item.coverFiles,
        hasCover,
        coverName,
        totalSize
      })
    }
  }

  return groups
})

watch(fileSearch, () => {
  // Whenever search query changes, expand folders so songs are immediately visible
  collapsedFolders.value = {}
})

function toggleCollapse(key: string) {
  collapsedFolders.value[key] = !collapsedFolders.value[key]
}

function expandAllFolders() {
  for (const g of folderGroups.value) {
    collapsedFolders.value[g.key] = false
  }
}

function collapseAllFolders() {
  for (const g of folderGroups.value) {
    collapsedFolders.value[g.key] = true
  }
}

function isFolderSelected(group: FolderGroup): boolean {
  if (group.files.length === 0) return false
  return group.files.every(f => !!selectedFiles.value[f.path])
}

function isFolderIndeterminate(group: FolderGroup): boolean {
  if (group.files.length === 0) return false
  const count = group.files.filter(f => !!selectedFiles.value[f.path]).length
  return count > 0 && count < group.files.length
}

function toggleFolderSelection(group: FolderGroup) {
  const allSelected = isFolderSelected(group)
  for (const f of group.files) {
    selectedFiles.value[f.path] = !allSelected
  }
}

function getFolderSelectedCount(group: FolderGroup): number {
  return group.files.filter(f => !!selectedFiles.value[f.path]).length
}

const selectedCount = computed(() => {
  return Object.values(selectedFiles.value).filter(Boolean).length
})

const totalAudioFilesCount = computed(() => {
  return torrentFiles.value.filter(f => isAudio(f.name)).length
})

const selectedSize = computed(() => {
  let total = 0
  for (const f of torrentFiles.value) {
    if (selectedFiles.value[f.path]) {
      total += f.size
    }
  }
  return formatBytes(total)
})

const totalFilesSize = computed(() => {
  const sum = torrentFiles.value.reduce((acc, f) => acc + f.size, 0)
  return formatBytes(sum)
})

function selectAllFiltered() {
  for (const group of folderGroups.value) {
    for (const f of group.files) {
      selectedFiles.value[f.path] = true
    }
  }
}

function deselectAll() {
  selectedFiles.value = {}
}

async function confirmDownloadSelected() {
  const chosenPaths = new Set(
    Object.entries(selectedFiles.value)
      .filter(([_, sel]) => sel)
      .map(([path]) => path)
  )

  if (chosenPaths.size === 0) {
    dialog.toast(t('search.toastSelectWarning'), 'warning')
    return
  }

  // Automatically include cover images for any folder where tracks were selected
  for (const group of folderGroups.value) {
    const hasSelectedTrack = group.files.some(t => chosenPaths.has(t.path))
    if (hasSelectedTrack && group.coverFiles.length > 0) {
      for (const cov of group.coverFiles) {
        chosenPaths.add(cov.path)
      }
    }
  }

  const paths = Array.from(chosenPaths)
  const hash = pendingInfoHash.value
  if (!hash) {
    dialog.toast(t('common.error'), 'error')
    return
  }

  try {
    pendingInfoHash.value = ''
    showFileModal.value = false
    await downloadsStore.downloadSelectedFiles(hash, paths)
    dialog.toast(`${t('search.toastStarted')} ${paths.length}`, 'success')
  } catch (e: any) {
    await dialog.alert({
      title: t('common.error'),
      message: e?.message || String(e),
      type: 'error'
    })
  }
}

async function confirmDownloadAll() {
  const hash = pendingInfoHash.value
  if (!hash) {
    dialog.toast(t('common.error'), 'error')
    return
  }

  try {
    pendingInfoHash.value = ''
    showFileModal.value = false
    await downloadsStore.downloadSelectedFiles(hash, [])
    dialog.toast(t('search.toastAllStarted'), 'success')
  } catch (e: any) {
    await dialog.alert({
      title: t('common.error'),
      message: e?.message || String(e),
      type: 'error'
    })
  }
}

const streamingPath = ref('')

async function streamTrack(file: TorrentFile) {
  if (streamingPath.value) return
  streamingPath.value = file.path
  dialog.toast(t('search.toastBufferingTrack'), 'info')
  try {
    await PlayTrack(pendingInfoHash.value, file.path)
    dialog.toast(`${t('search.toastNowPlaying')} ${file.name}`, 'success')
  } catch (e: any) {
    await dialog.alert({
      title: t('common.error'),
      message: e?.message || String(e),
      type: 'error'
    })
  } finally {
    streamingPath.value = ''
  }
}

function formatBytes(bytes: number) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 ** 2) return (bytes / 1024).toFixed(1) + ' KB'
  if (bytes < 1024 ** 3) return (bytes / 1024 ** 2).toFixed(1) + ' MB'
  return (bytes / 1024 ** 3).toFixed(2) + ' GB'
}

function sourceLabel(source: string) {
  if (source === 'piratebay') return 'PirateBay'
  if (source === '1337x') return '1337x'
  if (source === 'magnet') return 'Magnet'
  return source
}

function sourceBadgeClass(source: string) {
  if (source === 'piratebay') return 'badge-pb'
  if (source === '1337x') return 'badge-x'
  if (source === 'magnet') return 'badge-magnet'
  return 'badge-source'
}
</script>

<template>
  <div class="search-view">
    <div class="view-header">
      <h1>{{ t('search.title') }}</h1>
      <div class="header-actions">
        <button class="btn btn-ghost" @click="showMagnetInput = !showMagnetInput">
          <Link2 :size="15" :stroke-width="1.8" />
          <span>Magnet</span>
        </button>
        <button
          class="btn btn-accent"
          @click="openSourcesModal"
          :title="t('search.sourcesModalTitle')"
        >
          <Database :size="15" :stroke-width="1.8" />
          <span>{{ t('search.sourcesBtn') }} ({{ sourcesList.length }})</span>
        </button>
      </div>
    </div>

    <!-- Magnet input -->
    <div class="magnet-row" v-if="showMagnetInput">
      <input
        v-model="magnetUri"
        type="text"
        :placeholder="t('search.magnetPlaceholder')"
        class="magnet-input"
        @keyup.enter="addMagnetManual"
      />
      <button class="btn btn-accent" @click="addMagnetManual">{{ t('search.addMagnetBtn') }}</button>
    </div>

    <!-- Search bar -->
    <div class="search-bar">
      <div class="search-input-wrap">
        <SearchIcon :size="16" :stroke-width="1.8" class="search-input-icon" />
        <input
          v-model="query"
          type="text"
          :placeholder="t('search.placeholder')"
          class="search-input"
          @keyup.enter="doSearch"
        />
      </div>
      <button class="btn btn-accent search-btn" @click="doSearch" :disabled="loading">
        <Loader2 v-if="loading" :size="15" :stroke-width="2" class="spin-icon" />
        <SearchIcon v-else :size="15" :stroke-width="2" />
        <span>{{ loading ? t('search.searching') : t('search.searchBtn') }}</span>
      </button>
    </div>

    <!-- Quick Format & Bitrate Filter Badges -->
    <div class="filter-badges-bar">
      <button
        class="filter-pill"
        :class="{ active: activeFilter === 'all' }"
        @click="setFilter('all')"
      >
        {{ t('search.filterAll') }}
      </button>
      <button
        class="filter-pill pill-lossless"
        :class="{ active: activeFilter === 'lossless' }"
        @click="setFilter('lossless')"
      >
        <Disc3 :size="13" :stroke-width="1.8" />
        <span>{{ t('search.filterLossless') }}</span>
      </button>
      <button
        class="filter-pill pill-mp3"
        :class="{ active: activeFilter === 'mp3_320' }"
        @click="setFilter('mp3_320')"
      >
        <span>{{ t('search.filterMp3320') }}</span>
      </button>
    </div>

    <p class="error-msg" v-if="error">{{ error }}</p>

    <!-- Results -->
    <div class="results" v-if="filteredResults.length">
      <div class="results-header">
        <div class="results-count">{{ t('search.resultsCount') }}: {{ filteredResults.length }}</div>
        <div class="fts-indicator" title="SQLite FTS5 Full-Text Search">FTS5</div>
      </div>
      <div class="result-item" v-for="(r, i) in filteredResults" :key="i">
        <div class="result-main">
          <span :class="['badge', sourceBadgeClass(r.source)]">{{ sourceLabel(r.source) }}</span>
          <span
            v-if="detectReleaseFormat(r.title) === 'lossless'"
            class="badge badge-format-lossless"
            @click.stop="setFilter('lossless')"
            title="FLAC / Lossless"
          >FLAC</span>
          <span
            v-else-if="detectReleaseFormat(r.title) === 'mp3_320'"
            class="badge badge-format-mp3"
            @click.stop="setFilter('mp3_320')"
            title="MP3 320"
          >320k</span>
          <div class="result-title" :title="r.title">{{ r.title }}</div>
        </div>
        <div class="result-meta">
          <span class="meta-item seeders" :title="t('search.seeders')">
            <ArrowUp :size="12" :stroke-width="2.2" />
            <template v-if="r.seeders > 0">{{ r.seeders }}</template>
            <template v-else-if="r.magnetUri && pendingScrapes.has(r.magnetUri)"><span class="seeders-pending">…</span></template>
            <template v-else>0</template>
          </span>
          <span class="meta-item leechers" :title="t('search.leechers')" v-if="r.leechers > 0">
            <ArrowDown :size="12" :stroke-width="2.2" />
            {{ r.leechers }}
          </span>
          <span class="meta-item size" :title="t('search.size')">{{ r.size }}</span>
        </div>
        <button class="btn btn-ghost btn-sm" @click="openFileSelector(r)">
          <FolderOpen :size="14" :stroke-width="1.8" />
          <span>{{ t('search.chooseFilesBtn') }}</span>
        </button>
      </div>
    </div>

    <div class="empty-filtered-state" v-else-if="results.length && !filteredResults.length">
      <p>Ничего не найдено с активным фильтром "{{ activeFilter === 'lossless' ? t('search.filterLossless') : t('search.filterMp3320') }}".</p>
      <button class="btn btn-ghost btn-sm" @click="setFilter('all')">Показать все раздачи ({{ results.length }})</button>
    </div>

    <div class="empty-state" v-else-if="!loading">
      <div class="empty-icon"><SearchIcon :size="36" :stroke-width="1.4" /></div>
      <p>{{ t('search.emptyTitle') }}</p>
      <p class="empty-hint">{{ t('search.emptyHint') }}</p>
    </div>

    <!-- Sources Manager Modal (Hydra style) -->
    <Teleport to="body">
      <div class="modal-overlay" v-if="showSourcesModal" @click.self="showSourcesModal = false">
        <div class="modal sources-modal">
          <div class="modal-header">
            <div>
              <h2>{{ t('search.sourcesModalTitle') }}</h2>
              <p class="modal-hint">
                {{ t('search.sourcesModalDesc') }}
              </p>
            </div>
            <button class="close-btn" @click="showSourcesModal = false">
              <X :size="17" :stroke-width="1.8" />
            </button>
          </div>

          <!-- Add Source Input -->
          <div class="add-source-row">
            <input
              v-model="newSourceUrl"
              type="text"
              :placeholder="t('search.sourceUrlPlaceholder')"
              class="source-input"
              @keyup.enter="addSourceHandler"
            />
            <button class="btn btn-accent" @click="addSourceHandler" :disabled="addingSource">
              <Plus v-if="!addingSource" :size="15" :stroke-width="2" />
              <span>{{ addingSource ? t('search.addingSource') : t('search.addSourceBtn') }}</span>
            </button>
          </div>

          <p class="error-msg" v-if="sourceError">{{ sourceError }}</p>

          <!-- List of Sources -->
          <div class="sources-list-container">
            <div class="sources-header-bar">
              <span class="sources-title-label">{{ t('search.connectedSources') }} ({{ sourcesList.length }})</span>
              <button
                class="btn btn-ghost btn-xs"
                @click="syncSourcesHandler"
                :disabled="addingSource || sourcesList.length === 0"
              >
                <RefreshCw :size="12" :stroke-width="1.8" />
                <span>{{ t('search.syncAllBtn') }}</span>
              </button>
            </div>

            <div v-if="sourcesList.length === 0" class="empty-sources">
              <p>{{ t('search.noSources') }}</p>
              <p class="sub">{{ t('search.noSourcesSub') }}</p>
            </div>

            <div v-else class="sources-items">
              <div v-for="s in sourcesList" :key="s.id" class="source-item">
                <div class="source-info">
                  <div class="source-name">
                    <b>{{ s.name }}</b>
                    <span class="source-count">({{ s.itemCount }} {{ t('search.releases') }})</span>
                  </div>
                  <div class="source-url" :title="s.url">{{ s.url }}</div>
                </div>
                <div class="source-actions">
                  <button class="ctrl-btn-del" @click="removeSourceHandler(s.id)" :title="t('common.delete')">
                    <X :size="15" :stroke-width="1.8" />
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </Teleport>

    <!-- File Selection Modal -->
    <Teleport to="body">
      <div class="modal-overlay" v-if="showFileModal" @click.self="closeFilePicker">
        <div class="modal file-picker-modal">
          <div class="modal-header">
            <div class="file-modal-titles">
              <h2>{{ t('search.filePickerTitle') }}</h2>
              <div class="torrent-name-preview" :title="pendingTitle">{{ pendingTitle }}</div>
            </div>
            <button class="close-btn" @click="closeFilePicker">
              <X :size="17" :stroke-width="1.8" />
            </button>
          </div>

          <!-- Loading state -->
          <div class="file-modal-loading" v-if="loadingFiles">
            <Loader2 :size="34" :stroke-width="1.6" class="spin-icon accent-color" />
            <p>{{ t('search.filePickerLoading') }}</p>
            <p class="empty-hint">{{ t('search.filePickerLoadingHint') }}</p>
          </div>

          <!-- File list state -->
          <template v-else>
            <div class="file-filters-bar">
              <input
                v-model="fileSearch"
                type="text"
                :placeholder="t('search.fileSearchPlaceholder')"
                class="file-search-input"
              />
              <label class="filter-checkbox">
                <input type="checkbox" v-model="audioOnlyFilter" />
                <span>{{ t('search.audioOnly') }}</span>
              </label>
              <div class="quick-select-actions">
                <button class="btn btn-ghost btn-xs" @click="selectAllFiltered">{{ t('search.selectAll') }}</button>
                <button class="btn btn-ghost btn-xs" @click="deselectAll">{{ t('search.deselectAll') }}</button>
                <button class="btn btn-ghost btn-xs" @click="expandAllFolders" :title="t('search.expandAll')">{{ t('search.expandAll') }}</button>
                <button class="btn btn-ghost btn-xs" @click="collapseAllFolders" :title="t('search.collapseAll')">{{ t('search.collapseAll') }}</button>
              </div>
            </div>

            <!-- Scrollable Folder Groups Accordion -->
            <div class="files-container">
              <div
                v-for="group in folderGroups"
                :key="group.key"
                class="folder-group"
                :class="{ 'is-collapsed': !!collapsedFolders[group.key] }"
              >
                <!-- Folder Header -->
                <div
                  class="folder-header"
                  @click="toggleCollapse(group.key)"
                  :class="{ 'has-selected': getFolderSelectedCount(group) > 0 }"
                >
                  <label class="row-checkbox" @click.stop>
                    <input
                      type="checkbox"
                      :checked="isFolderSelected(group)"
                      :indeterminate.prop="isFolderIndeterminate(group)"
                      @change="toggleFolderSelection(group)"
                    />
                  </label>

                  <div class="folder-title-wrap">
                    <Folder :size="15" :stroke-width="1.8" class="folder-icon" />
                    <span class="folder-name" :title="group.displayName">{{ group.displayName }}</span>
                  </div>

                  <div class="folder-meta">
                    <!-- Cover auto-download badge -->
                    <span
                      v-if="group.hasCover"
                      class="cover-badge"
                      :title="t('search.coverAutoHint')"
                    >
                      <ImageIcon :size="11" :stroke-width="2" />
                      <span>{{ t('search.coverAutoLabel') }}</span>
                    </span>

                    <span class="folder-count">{{ group.files.length }} {{ t('search.tracksInFolder') }}</span>
                    <span class="folder-size">{{ formatBytes(group.totalSize) }}</span>

                    <span
                      v-if="getFolderSelectedCount(group) > 0"
                      class="folder-selected-pill"
                    >
                      <Check :size="11" :stroke-width="2.4" />
                      <span>{{ getFolderSelectedCount(group) }}/{{ group.files.length }}</span>
                    </span>

                    <span class="accordion-arrow">
                      <ChevronRight v-if="collapsedFolders[group.key]" :size="14" :stroke-width="2" />
                      <ChevronDown v-else :size="14" :stroke-width="2" />
                    </span>
                  </div>
                </div>

                <!-- Folder Track List (Collapsible) -->
                <div class="folder-tracks" v-show="!collapsedFolders[group.key]">
                  <div
                    v-for="f in group.files"
                    :key="f.path"
                    class="file-select-row"
                    :class="{ selected: selectedFiles[f.path] }"
                  >
                    <label class="row-checkbox">
                      <input type="checkbox" v-model="selectedFiles[f.path]" />
                    </label>
                    <div class="file-row-details">
                      <div class="file-row-name" :title="f.path">
                        <Music v-if="isAudio(f.name)" :size="13" :stroke-width="1.8" class="music-icon" />
                        <ImageIcon v-else-if="isCover(f.name)" :size="13" :stroke-width="1.8" class="music-icon" />
                        <FileText v-else :size="13" :stroke-width="1.8" class="music-icon" />
                        <span>{{ f.name }}</span>
                      </div>
                    </div>
                    <div class="file-row-size">{{ formatBytes(f.size) }}</div>
                    <button
                      v-if="isAudio(f.name)"
                      class="btn btn-ghost btn-xs stream-btn"
                      :class="{ 'stream-btn-loading': streamingPath === f.path }"
                      :disabled="streamingPath !== ''"
                      @click="streamTrack(f)"
                      :title="t('search.listenDirectly')"
                    >
                      <Loader2 v-if="streamingPath === f.path" :size="12" :stroke-width="2" class="spin-icon" />
                      <Play v-else :size="12" :stroke-width="2" fill="currentColor" />
                      <span>{{ streamingPath === f.path ? t('search.buffering') : t('search.listenBtn') }}</span>
                    </button>
                  </div>
                </div>
              </div>

              <div class="empty-file-filter" v-if="folderGroups.length === 0">
                {{ t('search.noAudioFound') }}
              </div>
            </div>

            <!-- Modal Footer -->
            <div class="file-modal-footer">
              <div class="footer-stats">
                <b>{{ t('search.selectedTracksCount') }}</b> {{ selectedCount }} {{ t('search.fromTotal') }} {{ totalAudioFilesCount }}
                <span class="footer-size">({{ selectedSize }} {{ t('search.fromTotal') }} {{ totalFilesSize }})</span>
                <span class="footer-cover-hint">
                  <ImageIcon :size="12" :stroke-width="1.8" />
                  <span>{{ t('search.coverAutoHint') }}</span>
                </span>
              </div>
              <div class="footer-actions">
                <button class="btn btn-ghost" @click="closeFilePicker">{{ t('search.cancelBtn') }}</button>
                <button class="btn btn-ghost" @click="confirmDownloadAll">{{ t('search.downloadAllBtn') }}</button>
                <button
                  class="btn btn-accent"
                  :disabled="selectedCount === 0"
                  @click="confirmDownloadSelected"
                >
                  <Download :size="14" :stroke-width="2" />
                  <span>{{ t('search.downloadSelectedBtn') }} ({{ selectedCount }})</span>
                </button>
              </div>
            </div>
          </template>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.search-view { display: flex; flex-direction: column; gap: 20px; }

.view-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--border);
}
.view-header h1 { font-size: 22px; font-weight: 700; letter-spacing: -0.02em; }
.header-actions { display: flex; gap: 8px; }

.magnet-row { display: flex; gap: 10px; }
.magnet-input { flex: 1; }

.search-bar { display: flex; gap: 10px; }
.search-input-wrap {
  position: relative;
  flex: 1;
  display: flex;
  align-items: center;
}
.search-input-icon {
  position: absolute;
  left: 13px;
  color: var(--text3);
  pointer-events: none;
}
.search-input { width: 100%; font-size: 14.5px; padding-left: 38px !important; }
.search-btn { padding: 9px 18px; font-size: 13.5px; }

.spin-icon { animation: spin 1s linear infinite; }
.accent-color { color: var(--accent); }
@keyframes spin { to { transform: rotate(360deg); } }

/* Quick Format & Bitrate Filter Badges */
.filter-badges-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.filter-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 12px;
  border-radius: 6px;
  font-size: 12.5px;
  font-weight: 500;
  background: var(--bg2);
  border: 1px solid var(--border);
  color: var(--text2);
  cursor: pointer;
  transition: all 0.14s ease;
  user-select: none;
}

.filter-pill:hover {
  background: var(--surface);
  color: var(--text);
  border-color: var(--border-strong);
}

.filter-pill.active {
  background: var(--accent-soft);
  border-color: var(--accent-border);
  color: var(--accent);
  font-weight: 600;
}

.error-msg { color: var(--danger); font-size: 13px; }

.results { display: flex; flex-direction: column; gap: 4px; }
.results-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 6px;
}
.results-count { font-size: 12.5px; color: var(--text2); }

.fts-indicator {
  font-size: 10.5px;
  font-family: var(--font-mono);
  font-weight: 600;
  padding: 2px 7px;
  border-radius: 4px;
  background: var(--bg2);
  color: var(--text3);
  border: 1px solid var(--border);
  letter-spacing: 0.5px;
}

.result-item {
  display: grid;
  grid-template-columns: 1fr auto auto;
  align-items: center;
  gap: 16px;
  padding: 11px 14px;
  background: var(--bg2);
  border-radius: 8px;
  border: 1px solid var(--border);
  transition: border-color 0.14s ease, background 0.14s ease;
}
.result-item:hover { border-color: var(--border-strong); background: var(--surface); }

.result-main { display: flex; align-items: center; gap: 9px; min-width: 0; }
.result-title { font-size: 13.5px; font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

.badge {
  font-size: 10.5px;
  font-family: var(--font-mono);
  padding: 2px 7px;
  border-radius: 4px;
  white-space: nowrap;
  flex-shrink: 0;
  font-weight: 600;
}
.badge-pb { background: rgba(217, 83, 79, 0.14); color: #e68a87; border: 1px solid rgba(217, 83, 79, 0.25); }
.badge-x  { background: rgba(110, 148, 196, 0.14); color: #90b4e0; border: 1px solid rgba(110, 148, 196, 0.25); }
.badge-magnet { background: var(--accent-soft); color: var(--accent); border: 1px solid var(--accent-border); }
.badge-source { background: var(--surface2); color: var(--text2); border: 1px solid var(--border); }

.badge-format-lossless {
  background: var(--accent-soft);
  color: var(--accent);
  border: 1px solid var(--accent-border);
  cursor: pointer;
  transition: background 0.12s;
}
.badge-format-lossless:hover {
  background: var(--accent-soft-hover);
}

.badge-format-mp3 {
  background: var(--surface);
  color: var(--text2);
  border: 1px solid var(--border-strong);
  cursor: pointer;
  transition: background 0.12s;
}
.badge-format-mp3:hover {
  background: var(--surface2);
}

.result-meta {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 12.5px;
  font-family: var(--font-mono);
  color: var(--text2);
  white-space: nowrap;
}
.meta-item { display: inline-flex; align-items: center; gap: 3px; }
.seeders { color: var(--success); font-weight: 600; }
.seeders-pending {
  color: var(--success);
  font-weight: 600;
  opacity: 0.5;
  animation: seeds-pulse 1.2s ease-in-out infinite;
}
@keyframes seeds-pulse { 0%, 100% { opacity: 0.3; } 50% { opacity: 0.8; } }

.btn-sm { padding: 6px 14px; font-size: 13px; white-space: nowrap; }
.btn-xs { padding: 4px 10px; font-size: 12px; }

.empty-state { text-align: center; padding: 64px 0; color: var(--text2); }
.empty-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 64px;
  height: 64px;
  border-radius: 14px;
  background: var(--bg2);
  border: 1px solid var(--border);
  color: var(--text3);
  margin-bottom: 16px;
}
.empty-hint { font-size: 13px; margin-top: 8px; color: var(--text3); }

.empty-filtered-state {
  text-align: center;
  padding: 40px 0;
  color: var(--text2);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
}

/* Modals */
.modal-overlay {
  position: fixed; inset: 0;
  background: rgba(0,0,0,0.75);
  display: flex; align-items: center; justify-content: center;
  z-index: 1000;
  backdrop-filter: blur(4px);
}
.modal {
  background: var(--bg2);
  border: 1px solid var(--border);
  border-radius: 14px;
  padding: 24px;
  display: flex; flex-direction: column; gap: 14px;
  box-shadow: 0 10px 40px rgba(0,0,0,0.6);
}
.modal-header {
  display: flex; justify-content: space-between; align-items: flex-start; gap: 12px;
}
.close-btn {
  font-size: 18px; opacity: 0.6; padding: 4px 8px; border-radius: 6px;
}
.close-btn:hover { opacity: 1; background: var(--surface); }

/* Sources Modal */
.sources-modal { width: 560px; max-width: 90vw; }
.add-source-row { display: flex; gap: 10px; }
.source-input { flex: 1; font-size: 13px; }
.sources-list-container {
  display: flex; flex-direction: column; gap: 8px; margin-top: 4px;
}
.sources-header-bar {
  display: flex; justify-content: space-between; align-items: center; font-size: 13px; color: var(--text2);
}
.empty-sources {
  text-align: center; padding: 30px; color: var(--text2); font-size: 13px; background: var(--bg3); border-radius: 8px;
}
.empty-sources .sub { font-size: 11px; opacity: 0.7; margin-top: 4px; }
.sources-items {
  max-height: 240px; overflow-y: auto; display: flex; flex-direction: column; gap: 6px;
}
.source-item {
  display: flex; justify-content: space-between; align-items: center;
  background: var(--bg3); padding: 10px 14px; border-radius: 8px; gap: 12px;
}
.source-info { min-width: 0; flex: 1; }
.source-name { font-size: 13px; display: flex; align-items: baseline; gap: 6px; }
.source-count { font-size: 11px; color: var(--accent); }
.source-url { font-size: 11px; color: var(--text2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-family: monospace; margin-top: 2px; }
.ctrl-btn-del {
  font-size: 14px; opacity: 0.5; padding: 4px 8px; border-radius: 6px;
}
.ctrl-btn-del:hover { opacity: 1; background: var(--danger); color: #fff; }

/* File Picker Modal */
.file-picker-modal {
  width: 980px;
  max-width: 96vw;
  height: 90vh;
  max-height: 850px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  padding: 18px 22px;
  gap: 12px;
}
.file-modal-titles { min-width: 0; }
.file-modal-titles h2 { font-size: 18px; font-weight: 700; }
.torrent-name-preview {
  font-size: 13px; color: var(--accent); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 800px;
  margin-top: 2px;
}
.file-modal-loading {
  flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px;
}
.spinner { font-size: 40px; animation: pulse 1s infinite alternate; }
@keyframes pulse { from { opacity: 0.5; } to { opacity: 1; } }

.file-filters-bar {
  display: flex; align-items: center; gap: 12px; background: var(--bg3); padding: 8px 12px; border-radius: 8px; flex-shrink: 0;
}
.file-search-input { flex: 1; font-size: 13px; padding: 6px 12px; }
.filter-checkbox { display: flex; align-items: center; gap: 6px; font-size: 13px; cursor: pointer; white-space: nowrap; }
.quick-select-actions { display: flex; gap: 6px; flex-shrink: 0; }

.files-container {
  flex: 1 1 0;
  min-height: 0; /* CRITICAL: Enables flex child shrinking and scrollbar */
  overflow-y: auto;
  overflow-x: hidden;
  display: flex;
  flex-direction: column;
  gap: 10px;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 10px;
}

/* Folder Groups */
.folder-group {
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.02);
  overflow: hidden;
  flex-shrink: 0;
}

.folder-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  background: rgba(255, 255, 255, 0.05);
  border-bottom: 1px solid rgba(255, 255, 255, 0.06);
  cursor: pointer;
  user-select: none;
  transition: background 0.15s;
}

.folder-group.is-collapsed .folder-header {
  border-bottom: none;
}

.folder-header:hover {
  background: rgba(255, 255, 255, 0.09);
}

.folder-header.has-selected {
  background: var(--accent-soft);
}

.folder-title-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
}

.folder-icon {
  color: var(--accent);
  flex-shrink: 0;
}

.folder-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.folder-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--text2);
  flex-shrink: 0;
}

.cover-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: var(--success-soft);
  color: var(--success);
  padding: 2px 7px;
  border-radius: 5px;
  font-size: 11px;
  font-weight: 600;
}

.folder-count, .folder-size {
  color: var(--text3);
  font-family: var(--font-mono);
  font-size: 11px;
}

.folder-selected-pill {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  background: var(--accent-soft);
  color: var(--accent);
  padding: 2px 7px;
  border-radius: 5px;
  font-size: 11px;
  font-weight: 600;
}

.accordion-arrow {
  display: inline-flex;
  align-items: center;
  color: var(--text3);
  padding: 2px;
}

.folder-tracks {
  padding: 4px 6px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.file-select-row {
  display: grid;
  grid-template-columns: 24px 1fr auto auto;
  align-items: center;
  gap: 12px;
  padding: 7px 10px;
  border-radius: 6px;
  transition: background 0.1s;
}
.file-select-row:hover { background: var(--surface); }
.file-select-row.selected { background: var(--accent-soft); }
.row-checkbox { display: flex; align-items: center; cursor: pointer; }
.row-checkbox input { width: 15px; height: 15px; accent-color: var(--accent); cursor: pointer; }
.file-row-details { min-width: 0; }
.file-row-name { font-size: 13px; font-weight: 400; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; display: flex; align-items: center; gap: 7px; }
.music-icon { color: var(--text3); flex-shrink: 0; }
.file-row-size { font-size: 11.5px; font-family: var(--font-mono); color: var(--text3); white-space: nowrap; }
.stream-btn { color: var(--accent); }
.stream-btn:hover { background: var(--surface2); }
.stream-btn-loading { opacity: 0.8; color: var(--warning) !important; cursor: wait; }
.empty-file-filter { text-align: center; padding: 40px; color: var(--text2); font-size: 13px; }

.file-modal-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  border-top: 1px solid var(--border);
  padding-top: 10px;
  flex-shrink: 0;
}
.footer-stats { font-size: 13px; color: var(--text); display: flex; align-items: center; gap: 6px; }
.footer-size { color: var(--text2); font-family: var(--font-mono); font-size: 12px; }
.footer-cover-hint {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: var(--success);
  background: var(--success-soft);
  padding: 2px 8px;
  border-radius: 5px;
  margin-left: 8px;
}
.footer-actions { display: flex; gap: 10px; }
</style>
