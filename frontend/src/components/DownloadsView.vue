<script lang="ts" setup>
import { ref, computed, onMounted, watch } from 'vue'
import {
  FolderOpen,
  ArrowDownToLine,
  Music,
  Pause,
  Play,
  ChevronUp,
  ChevronDown,
  Folder,
  X,
  ArrowUp,
  ArrowDown,
  Users,
  Check,
  ListEnd,
  Trash2
} from 'lucide-vue-next'
import { useDownloadsStore } from '../store/downloads'
import { usePlayerStore } from '../store/player'
import { useDialogStore } from '../store/dialog'
import { useSettingsStore } from '../store/settings'
import { useI18n } from '../i18n'
import { enqueueTrackWithToast } from '../utils/queue'
import { OpenDownloadFolder, OpenTorrentFolder, OpenFileInFolder } from '../../wailsjs/go/main/App'
import { promptAndChangeDownloadDir } from '../utils/downloadDir'

const props = defineProps<{
  active?: boolean
}>()

const downloads = useDownloadsStore()
const player = usePlayerStore()
const dialog = useDialogStore()
const settings = useSettingsStore()
const { t } = useI18n()

watch(() => props.active, (isActive) => {
  if (isActive) {
    settings.loadDownloadDir()
    downloads.refreshProgress()
  }
})

// Stable sorted downloads list (newest first, tie-breaker by infoHash)
const sortedDownloads = computed(() => {
  return [...downloads.downloads].sort((a, b) => {
    const aTime = a.addedAt || 0
    const bTime = b.addedAt || 0
    if (aTime !== bTime) {
      return bTime - aTime
    }
    return a.infoHash.localeCompare(b.infoHash)
  })
})

onMounted(async () => {
  await settings.loadDownloadDir()
  await downloads.refreshProgress()
})

async function chooseDownloadFolder() {
  try {
    await promptAndChangeDownloadDir(settings, dialog, t)
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

async function openFolder() {
  try {
    await OpenDownloadFolder()
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

async function openTorrentFolder(infoHash: string) {
  try {
    await OpenTorrentFolder(infoHash)
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

function isPlayableAudio(name: string): boolean {
  const idx = name.lastIndexOf('.')
  if (idx === -1) return false
  return ['.mp3', '.flac', '.ogg', '.wav'].includes(name.slice(idx).toLowerCase())
}

function enqueueTorrentFile(infoHash: string, file: { path: string; name: string }) {
  enqueueTrackWithToast(player, dialog, t, {
    infoHash,
    filePath: file.path,
    fileName: file.name
  })
}

async function playTorrentFile(infoHash: string, filePath: string) {
  const files = downloads.files[infoHash] || []
  const queue = files.map(f => ({
    infoHash,
    filePath: f.path,
    fileName: f.name
  }))
  await player.play(infoHash, filePath, queue.length > 0 ? queue : undefined)
}

async function openFile(infoHash: string, path: string) {
  try {
    await OpenFileInFolder(infoHash, path)
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

async function toggleExpand(infoHash: string) {
  const next = !downloads.expanded[infoHash]
  downloads.setExpanded(infoHash, next)
  if (next && !downloads.files[infoHash]) {
    try {
      await downloads.fetchFiles(infoHash)
    } catch (e: any) {
      downloads.setExpanded(infoHash, false)
      dialog.toast(e?.message || String(e), 'error')
    }
  }
}

function formatBytes(bytes: number) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 ** 2) return (bytes / 1024).toFixed(1) + ' KB'
  if (bytes < 1024 ** 3) return (bytes / 1024 ** 2).toFixed(1) + ' MB'
  return (bytes / 1024 ** 3).toFixed(2) + ' GB'
}

function formatLimit(kbps: number) {
  if (!kbps || kbps <= 0) return ''
  if (kbps >= 1024) {
    const mb = kbps / 1024
    return (Number.isInteger(mb) ? mb : mb.toFixed(1)) + ' MB/s'
  }
  return kbps + ' KB/s'
}

function stateColor(state: string) {
  return {
    downloading: 'var(--accent)',
    seeding: 'var(--success)',
    paused: 'var(--warning)',
    queued: 'var(--text3)',
    metadata: 'var(--text2)'
  }[state] ?? 'var(--text3)'
}

function stateLabel(state: string) {
  return {
    downloading: t('downloads.statusDownloading'),
    seeding: t('downloads.statusSeeding'),
    paused: t('downloads.statusPaused'),
    queued: t('downloads.statusQueued'),
    metadata: t('downloads.statusMetadata')
  }[state] ?? state
}
async function onPause(infoHash: string) {
  try {
    await downloads.pause(infoHash)
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

async function onResume(infoHash: string) {
  try {
    await downloads.resume(infoHash)
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

async function onAddFile(infoHash: string, file: any) {
  try {
    await downloads.addFile(infoHash, file.path)
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}

async function onDeleteFile(infoHash: string, file: any) {
  const ok = await dialog.confirm({
    title: t('downloads.deleteFileTitle'),
    message: t('downloads.deleteFileMsg', { name: file.name }),
    details: t('downloads.deleteFileDetails'),
    confirmText: t('common.delete'),
    danger: true
  })
  if (ok) {
    try {
      await downloads.removeFile(infoHash, file.path)
    } catch (e: any) {
      dialog.toast(e?.message || String(e), 'error')
    }
  }
}

async function onDeleteTorrent(d: any) {
  const choice = await dialog.choice({
    title: t('downloads.deleteTorrentTitle'),
    message: t('downloads.deleteTorrentMsg', { name: d.name }),
    options: [
      { label: t('downloads.deleteWithFiles'), value: 'with_files', danger: true },
      { label: t('downloads.deleteKeepFiles'), value: 'keep_files' }
    ],
    cancelText: t('common.cancel')
  })
  if (!choice) return
  try {
    await downloads.remove(d.infoHash, choice === 'with_files')
  } catch (e: any) {
    dialog.toast(e?.message || String(e), 'error')
  }
}
</script>

<template>
  <div class="downloads-view">
    <div class="view-header">
      <div>
        <h1>{{ t('downloads.title') }}</h1>
        <div class="dl-path-hint" v-if="settings.downloadDir" :title="settings.downloadDir">
          <Folder :size="12" :stroke-width="1.8" />
          <span>{{ t('downloads.saveFolder') }}</span>
          <code>{{ settings.downloadDir }}</code>
          <button class="btn-inline-change" @click="chooseDownloadFolder">{{ t('downloads.changeFolder') }}</button>
        </div>
      </div>
      <button class="btn btn-ghost" @click="openFolder">
        <FolderOpen :size="15" :stroke-width="1.8" />
        <span>{{ t('downloads.openFolder') }}</span>
      </button>
    </div>

    <div class="empty-state" v-if="!downloads.downloads.length">
      <div class="empty-icon"><ArrowDownToLine :size="36" :stroke-width="1.4" /></div>
      <p>{{ t('downloads.emptyTitle') }}</p>
      <p class="empty-hint">{{ t('downloads.emptyHint') }}</p>
    </div>

    <div class="download-list" v-else>
      <div class="download-card" v-for="d in sortedDownloads" :key="d.infoHash">
        <div class="download-header">
          <div class="download-title-group">
            <div class="download-name" :title="d.name">{{ d.name }}</div>
            <div class="download-selected-track" v-if="d.selectedTrack" :title="d.selectedTrack">
              <Music :size="12" :stroke-width="1.8" />
              <span>{{ t('downloads.selectedTrack') }}</span>
              <span class="track-highlight">{{ d.selectedTrack }}</span>
            </div>
            <div class="download-selected-track" v-else-if="d.selectedCount && d.selectedCount > 1">
              <Music :size="12" :stroke-width="1.8" />
              <span>{{ t('downloads.selectedTracks') }}</span>
              <span class="track-highlight">{{ d.selectedCount }}</span>
            </div>
          </div>
          <div class="download-actions">
            <button
              class="ctrl"
              @click="onPause(d.infoHash)"
              v-if="d.state === 'downloading' || d.state === 'seeding'"
              :title="d.state === 'seeding' ? t('downloads.stopSeeding') : t('downloads.pauseTorrent')"
            >
              <Pause :size="14" :stroke-width="2" />
            </button>
            <button
              class="ctrl"
              @click="onResume(d.infoHash)"
              v-if="d.state === 'paused'"
              :title="d.percentDone >= 100 ? t('downloads.resumeSeeding') : t('downloads.resumeTorrent')"
            >
              <Play :size="14" :stroke-width="2" fill="currentColor" />
            </button>
            <button class="ctrl ctrl-files" @click="toggleExpand(d.infoHash)" :title="downloads.expanded[d.infoHash] ? t('downloads.collapseFiles') : t('downloads.showFiles')">
              <FolderOpen :size="14" :stroke-width="1.8" />
              <ChevronUp v-if="downloads.expanded[d.infoHash]" :size="12" :stroke-width="2" />
              <ChevronDown v-else :size="12" :stroke-width="2" />
            </button>
            <button class="ctrl" @click="openTorrentFolder(d.infoHash)" :title="t('downloads.showInFolder')">
              <Folder :size="14" :stroke-width="1.8" />
            </button>
            <button class="ctrl danger" @click="onDeleteTorrent(d)" :title="t('downloads.deleteBtn')">
              <X :size="14" :stroke-width="2" />
            </button>
          </div>
        </div>

        <div class="progress-row">
          <div class="progress-bar" :class="{ 'is-metadata': d.state === 'metadata' }">
            <div
              class="progress-fill"
              :style="{
                width: d.state === 'metadata' ? '100%' : Math.min(100, Math.max(0, d.percentDone || 0)) + '%',
                background: d.state === 'metadata' ? undefined : stateColor(d.state)
              }"
            ></div>
          </div>
          <span class="pct">{{ d.state === 'metadata' ? '...' : (d.percentDone ?? 0).toFixed(1) + '%' }}</span>
        </div>

        <div class="download-meta">
          <span :style="{ color: stateColor(d.state) }" class="state-badge">{{ stateLabel(d.state) }}</span>
          <span v-if="d.state === 'metadata'" class="meta-hint">{{ t('downloads.metadataHint') }}</span>
          <span v-else class="mono-meta">{{ formatBytes(d.downloaded) }} / {{ formatBytes(d.total) }}</span>

          <span
            v-if="d.state !== 'metadata'"
            class="swarm-meta"
            :title="d.state === 'seeding' && (d.leechers ?? 0) === 0 ? t('downloads.seedingIdleTooltip') : undefined"
          >
            <ArrowUp :size="12" :stroke-width="2" /> {{ d.seeders }} {{ t('downloads.seedersCount') }}
            <span class="meta-sep">·</span>
            <Users :size="12" :stroke-width="1.8" /> {{ d.leechers ?? 0 }} {{ t('downloads.leechersCount') }}
          </span>

          <span v-if="d.downloadSpeed > 0 || (d.state === 'downloading' && (d.downloadLimitKBps ?? 0) > 0)" class="speed-dl">
            <ArrowDown :size="12" :stroke-width="2" /> {{ formatBytes(d.downloadSpeed) }}/s
            <span v-if="(d.downloadLimitKBps ?? 0) > 0" class="speed-limit-badge">
              [{{ t('downloads.maxLimit') }} {{ formatLimit(d.downloadLimitKBps ?? 0) }}]
            </span>
          </span>
          <span
            v-if="d.uploadSpeed > 0 || d.state === 'seeding'"
            class="speed-ul"
            :class="{ 'speed-idle': d.uploadSpeed === 0 && d.state === 'seeding' }"
            :title="d.state === 'seeding' && d.uploadSpeed === 0 ? t('downloads.seedingIdleTooltip') : undefined"
          >
            <ArrowUp :size="12" :stroke-width="2" /> {{ formatBytes(d.uploadSpeed) }}/s<span v-if="d.state === 'seeding' && d.uploadSpeed === 0" class="idle-tag"> ({{ t('downloads.idle') }})</span>
            <span v-if="(d.uploadLimitKBps ?? 0) > 0" class="speed-limit-badge">
              [{{ t('downloads.maxLimit') }} {{ formatLimit(d.uploadLimitKBps ?? 0) }}]
            </span>
          </span>
        </div>

        <!-- File list (expanded) with individual download/delete actions -->
        <div class="file-list" v-if="downloads.expanded[d.infoHash]">
          <div v-if="!downloads.files[d.infoHash]" class="loading">{{ t('downloads.loadingFiles') }}</div>
          <div
            v-for="f in downloads.files[d.infoHash]"
            :key="f.path"
            class="file-item"
          >
            <Music :size="14" :stroke-width="1.7" class="file-icon" />
            <span class="file-name" :title="f.path">{{ f.name }}</span>
            <span class="file-size">{{ formatBytes(f.size) }}</span>

            <!-- Status Pill -->
            <div class="file-status-wrap">
              <span v-if="f.isComplete" class="file-status complete">
                <Check :size="11" :stroke-width="2.4" /> {{ t('downloads.fileDownloaded') }}
              </span>
              <span v-else-if="f.isSelected" class="file-status downloading">
                <ArrowDown :size="11" :stroke-width="2.2" /> {{ (f.percentDone ?? 0).toFixed(0) }}%
              </span>
              <span v-else class="file-status not-downloaded">{{ t('downloads.fileNotDownloaded') }}</span>
            </div>

            <!-- Actions -->
            <div class="file-actions">
              <!-- Listen (streams or plays local file) -->
              <button class="ctrl-mini" @click="playTorrentFile(d.infoHash, f.path)" :title="t('common.play')">
                <Play :size="12" :stroke-width="2" fill="currentColor" />
              </button>

              <!-- Add to queue -->
              <button
                v-if="isPlayableAudio(f.name)"
                class="ctrl-mini"
                :class="{ 'in-queue': player.isInQueue(f.path) }"
                @click="enqueueTorrentFile(d.infoHash, f)"
                :title="player.isInQueue(f.path) ? t('player.inQueue') : t('player.addToQueue')"
              >
                <ListEnd :size="12" :stroke-width="2" />
              </button>
              
              <!-- Download if not yet complete/selected -->
              <button
                v-if="!f.isComplete && !f.isSelected"
                class="ctrl-mini btn-add"
                @click="onAddFile(d.infoHash, f)"
                :title="t('downloads.downloadThisTrack')"
              >
                <ArrowDownToLine :size="12" :stroke-width="2" />
                <span>{{ t('downloads.download') }}</span>
              </button>

              <!-- In explorer -->
              <button
                v-if="f.isComplete"
                class="ctrl-mini"
                @click="openFile(d.infoHash, f.path)"
                :title="t('downloads.showInFolder')"
              >
                <Folder :size="12" :stroke-width="1.8" />
              </button>

              <!-- Delete / Cancel -->
              <button
                v-if="f.isComplete || f.isSelected"
                class="ctrl-mini btn-del"
                @click="onDeleteFile(d.infoHash, f)"
                :title="t('common.delete')"
              >
                <Trash2 :size="12" :stroke-width="1.8" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.downloads-view { display: flex; flex-direction: column; gap: 20px; }

.view-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--border);
}
.view-header h1 { font-size: 22px; font-weight: 700; letter-spacing: -0.02em; }
.dl-path-hint {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 12px;
  color: var(--text2);
  margin-top: 6px;
}
.dl-path-hint code {
  color: var(--accent);
  font-family: var(--font-mono);
  font-size: 11.5px;
  background: var(--bg2);
  border: 1px solid var(--border);
  padding: 2px 6px;
  border-radius: 4px;
}
.btn-inline-change {
  background: var(--bg2);
  border: 1px solid var(--border);
  color: var(--text1);
  border-radius: 4px;
  padding: 2px 8px;
  font-size: 11.5px;
  cursor: pointer;
  transition: border-color 0.15s, color 0.15s;
}
.btn-inline-change:hover {
  border-color: var(--accent);
  color: var(--accent);
}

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
.empty-hint { font-size: 13px; margin-top: 6px; color: var(--text3); }

.download-list { display: flex; flex-direction: column; gap: 10px; }

.download-card {
  background: var(--bg2);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 16px;
  display: flex; flex-direction: column; gap: 10px;
}

.download-header { display: flex; justify-content: space-between; align-items: flex-start; gap: 12px; }
.download-title-group { display: flex; flex-direction: column; gap: 4px; flex: 1; min-width: 0; }
.download-name { font-size: 14px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.download-selected-track {
  font-size: 12px; color: var(--text2); display: flex; align-items: center; gap: 5px;
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
}
.track-highlight { color: var(--accent); font-weight: 500; }
.download-actions { display: flex; gap: 4px; flex-shrink: 0; }

.ctrl {
  display: inline-flex; align-items: center; justify-content: center; gap: 3px;
  padding: 5px 7px; border-radius: 6px; color: var(--text2);
  transition: color 0.12s, background 0.12s;
}
.ctrl:hover { color: var(--text); background: var(--surface); }
.ctrl.danger:hover { background: var(--danger-soft); color: var(--danger); }

.progress-row { display: flex; align-items: center; gap: 10px; }
.progress-bar { flex: 1; height: 5px; background: var(--surface2); border-radius: 3px; overflow: hidden; }
.progress-fill { height: 100%; border-radius: 3px; transition: width 0.3s; }
.pct { font-size: 12px; font-family: var(--font-mono); color: var(--text2); width: 48px; text-align: right; font-variant-numeric: tabular-nums; }

.download-meta { display: flex; align-items: center; gap: 16px; font-size: 12.5px; color: var(--text2); flex-wrap: wrap; }
.mono-meta { font-family: var(--font-mono); font-size: 12px; }
.state-badge { font-weight: 600; }
.speed-dl { display: inline-flex; align-items: center; gap: 3px; color: var(--accent); font-family: var(--font-mono); font-size: 12px; font-weight: 500; font-variant-numeric: tabular-nums; }
.speed-ul { display: inline-flex; align-items: center; gap: 3px; color: var(--success); font-family: var(--font-mono); font-size: 12px; font-weight: 500; font-variant-numeric: tabular-nums; }
.speed-ul.speed-idle { color: var(--text3); }
.idle-tag { font-size: 11px; opacity: 0.75; margin-left: 2px; }
.speed-limit-badge { font-size: 11px; opacity: 0.75; margin-left: 3px; color: var(--text2); }
.swarm-meta { display: inline-flex; align-items: center; gap: 5px; font-family: var(--font-mono); font-size: 12px; }
.meta-sep { opacity: 0.4; margin: 0 1px; }

/* File list */
.file-list { border-top: 1px solid var(--border); padding-top: 10px; display: flex; flex-direction: column; gap: 4px; }
.loading { font-size: 13px; color: var(--text2); padding: 8px 0; }

.file-item {
  display: grid;
  grid-template-columns: auto 1fr auto auto auto;
  align-items: center;
  gap: 10px;
  padding: 7px 10px;
  border-radius: 6px;
  background: var(--bg3);
  border: 1px solid var(--border);
  transition: background 0.1s, border-color 0.1s;
}
.file-item:hover {
  background: var(--surface);
  border-color: var(--border-strong);
}

.file-icon { color: var(--text3); }
.file-name { font-size: 13px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.file-size { font-size: 11.5px; font-family: var(--font-mono); color: var(--text3); white-space: nowrap; }

.file-status-wrap { display: flex; align-items: center; }
.file-status {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  font-weight: 600;
  padding: 2px 8px;
  border-radius: 5px;
  white-space: nowrap;
}
.file-status.complete {
  color: var(--success);
  background: var(--success-soft);
}
.file-status.downloading {
  color: var(--accent);
  background: var(--accent-soft);
}
.file-status.not-downloaded {
  color: var(--text3);
  background: var(--surface);
}

.file-actions { display: flex; gap: 4px; align-items: center; }
.ctrl-mini {
  display: inline-flex; align-items: center; justify-content: center; gap: 4px;
  font-size: 12px; padding: 5px 8px; background: var(--surface); border-radius: 5px;
  cursor: pointer; border: 1px solid var(--border); color: var(--text2);
  transition: all 0.12s ease;
}
.ctrl-mini:hover { background: var(--accent); color: var(--accent-text); border-color: var(--accent); }
.ctrl-mini.in-queue { color: var(--accent); border-color: var(--accent-border); background: var(--accent-soft); }

.ctrl-mini.btn-add {
  background: var(--accent-soft);
  color: var(--accent);
  border-color: var(--accent-border);
  font-weight: 600;
}
.ctrl-mini.btn-add:hover {
  background: var(--accent);
  color: var(--accent-text);
}

.ctrl-mini.btn-del:hover {
  background: var(--danger);
  border-color: var(--danger);
  color: #fff;
}

.progress-bar.is-metadata .progress-fill {
  background: linear-gradient(90deg, var(--accent-dim) 0%, var(--accent) 50%, var(--accent-dim) 100%) !important;
  background-size: 200% 100% !important;
  animation: metadata-pulse 1.8s infinite linear;
}

@keyframes metadata-pulse {
  0% { background-position: 200% 0; }
  100% { background-position: -200% 0; }
}

.meta-hint {
  color: var(--accent);
  font-style: italic;
}
</style>
