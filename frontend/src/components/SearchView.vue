<script lang="ts" setup>
import { ref, computed, inject } from 'vue'
import {
  Link2,
  Search as SearchIcon,
  Disc3,
  ArrowUp,
  ArrowDown,
  FolderOpen,
  Loader2
} from 'lucide-vue-next'
import {
  Search,
  ScrapeSeeders
} from '../../wailsjs/go/main/App'
import { useDownloadsStore, type TorrentFile } from '../store/downloads'
import { useDialogStore } from '../store/dialog'
import { useI18n } from '../i18n'
import SearchFileModal from './search/SearchFileModal.vue'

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

// Magnet input
const showMagnetInput = ref(false)
const magnetUri = ref('')

// File selection modal
const showFileModal = ref(false)
const loadingFiles = ref(false)
const pendingInfoHash = ref('')
const pendingTitle = ref('')
const torrentFiles = ref<TorrentFile[]>([])

defineProps<{
  active?: boolean
}>()

const downloadsStore = useDownloadsStore()
const dialog = useDialogStore()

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

  try {
    const pending = await downloadsStore.addFromResultPending(result)
    pendingInfoHash.value = pending.infoHash
    torrentFiles.value = pending.files || []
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

function onModalDownloaded() {
  pendingInfoHash.value = ''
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
  if (source === 'jackett' || source.startsWith('Jackett')) return 'badge-jackett'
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

    <SearchFileModal
      :show="showFileModal"
      :loading="loadingFiles"
      :title="pendingTitle"
      :info-hash="pendingInfoHash"
      :files="torrentFiles"
      @close="closeFilePicker"
      @downloaded="onModalDownloaded"
    />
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
.badge-jackett { background: rgba(74, 179, 134, 0.14); color: #67d4a5; border: 1px solid rgba(74, 179, 134, 0.28); }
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
</style>
