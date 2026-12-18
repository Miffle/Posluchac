<script lang="ts" setup>
import { ref, computed, watch } from 'vue'
import {
  X,
  Loader2,
  Folder,
  Image as ImageIcon,
  Check,
  ChevronRight,
  ChevronDown,
  Music,
  FileText,
  Play,
  ListEnd,
  Download
} from 'lucide-vue-next'
import { useDownloadsStore, type TorrentFile } from '../../store/downloads'
import { usePlayerStore, type QueueTrack } from '../../store/player'
import { useDialogStore } from '../../store/dialog'
import { useI18n } from '../../i18n'
import { enqueueTrackWithToast } from '../../utils/queue'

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

const props = defineProps<{
  show: boolean
  loading: boolean
  title: string
  infoHash: string
  files: TorrentFile[]
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'downloaded'): void
}>()

const downloadsStore = useDownloadsStore()
const playerStore = usePlayerStore()
const dialog = useDialogStore()
const { t } = useI18n()

const selectedFiles = ref<Record<string, boolean>>({})
const fileSearch = ref('')
const audioOnlyFilter = ref(true)
const collapsedFolders = ref<Record<string, boolean>>({})
const streamingPath = ref('')

watch(
  () => [props.show, props.infoHash] as const,
  ([isShow]) => {
    if (isShow) {
      selectedFiles.value = {}
      fileSearch.value = ''
      collapsedFolders.value = {}
      streamingPath.value = ''
    } else {
      streamingPath.value = ''
    }
  }
)

watch(fileSearch, () => {
  // Whenever search query changes, expand folders so songs are immediately visible
  collapsedFolders.value = {}
})

function closeFilePicker() {
  streamingPath.value = ''
  emit('close')
}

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
  if (props.files.length === 0) return ''
  const first = normPath(props.files[0].path)
  const slashIdx = first.indexOf('/')
  if (slashIdx === -1) return ''
  const top = first.substring(0, slashIdx + 1)
  const allMatch = props.files.every(f => normPath(f.path).startsWith(top))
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
  for (const f of props.files) {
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
  return props.files.filter(f => isAudio(f.name)).length
})

const selectedSize = computed(() => {
  let total = 0
  for (const f of props.files) {
    if (selectedFiles.value[f.path]) {
      total += f.size
    }
  }
  return formatBytes(total)
})

const totalFilesSize = computed(() => {
  const sum = props.files.reduce((acc, f) => acc + f.size, 0)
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
  const hash = props.infoHash
  if (!hash) {
    dialog.toast(t('common.error'), 'error')
    return
  }

  try {
    emit('downloaded')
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
  const hash = props.infoHash
  if (!hash) {
    dialog.toast(t('common.error'), 'error')
    return
  }

  try {
    emit('downloaded')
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

function enqueueFile(file: TorrentFile) {
  enqueueTrackWithToast(playerStore, dialog, t, {
    infoHash: props.infoHash,
    filePath: file.path,
    fileName: file.name,
  })
}

async function streamTrack(file: TorrentFile) {
  if (streamingPath.value === file.path) return
  const currentHash = props.infoHash
  const currentPath = file.path
  const audioQueue: QueueTrack[] = props.files
    .filter(f => isAudio(f.name))
    .map(f => ({
      infoHash: currentHash,
      filePath: f.path,
      fileName: f.name,
    }))
  streamingPath.value = currentPath
  dialog.toast(t('search.toastBufferingTrack'), 'info')
  try {
    await playerStore.play(currentHash, currentPath, audioQueue, { throwOnError: true })
    if (
      streamingPath.value === currentPath &&
      props.infoHash === currentHash &&
      playerStore.status.track?.filePath === currentPath
    ) {
      dialog.toast(`${t('search.toastNowPlaying')} ${file.name}`, 'success')
    }
  } catch (e: any) {
    if (props.show && props.infoHash === currentHash && streamingPath.value === currentPath) {
      await dialog.alert({
        title: t('common.error'),
        message: e?.message || String(e),
        type: 'error'
      })
    }
  } finally {
    if (streamingPath.value === currentPath) {
      streamingPath.value = ''
    }
  }
}

function formatBytes(bytes: number) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 ** 2) return (bytes / 1024).toFixed(1) + ' KB'
  if (bytes < 1024 ** 3) return (bytes / 1024 ** 2).toFixed(1) + ' MB'
  return (bytes / 1024 ** 3).toFixed(2) + ' GB'
}
</script>

<template>
  <!-- File Selection Modal -->
  <Teleport to="body">
    <div class="modal-overlay" v-if="show" @click.self="closeFilePicker">
      <div class="modal file-picker-modal">
        <div class="modal-header">
          <div class="file-modal-titles">
            <h2>{{ t('search.filePickerTitle') }}</h2>
            <div class="torrent-name-preview" :title="title">{{ title }}</div>
          </div>
          <button class="close-btn" @click="closeFilePicker">
            <X :size="17" :stroke-width="1.8" />
          </button>
        </div>

        <!-- Loading state -->
        <div class="file-modal-loading" v-if="loading">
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
                  <div v-if="isAudio(f.name)" class="file-row-actions">
                    <button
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
                    <button
                      class="btn btn-ghost btn-xs enqueue-btn"
                      :class="{ 'in-queue': playerStore.isInQueue(f.path) }"
                      @click="enqueueFile(f)"
                      :title="playerStore.isInQueue(f.path) ? t('player.inQueue') : t('player.addToQueue')"
                    >
                      <ListEnd :size="13" :stroke-width="1.9" />
                    </button>
                  </div>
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
</template>

<style scoped>
.spin-icon { animation: spin 1s linear infinite; }
.accent-color { color: var(--accent); }
@keyframes spin { to { transform: rotate(360deg); } }

.btn-xs { padding: 4px 10px; font-size: 12px; }
.empty-hint { font-size: 13px; margin-top: 8px; color: var(--text3); }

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
.file-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.enqueue-btn {
  padding: 4px 7px;
  color: var(--text2);
}

.enqueue-btn:hover {
  color: var(--accent);
  border-color: var(--accent-border);
}

.enqueue-btn.in-queue {
  color: var(--accent);
  border-color: var(--accent-border);
  background: var(--accent-soft);
}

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
