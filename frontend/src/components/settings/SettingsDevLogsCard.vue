<script lang="ts" setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  Terminal,
  Copy,
  RefreshCw,
  FolderOpen,
  Trash2
} from 'lucide-vue-next'
import { useDialogStore } from '../../store/dialog'
import { useI18n } from '../../i18n'
import { EventsOn } from '../../../wailsjs/runtime/runtime'
import {
  IsDevMode,
  GetLogs,
  ClearLogs,
  OpenLogsFolder,
  ExportDiagnosticReport
} from '../../../wailsjs/go/main/App'

const dialog = useDialogStore()
const { t } = useI18n()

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

onMounted(async () => {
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
</script>

<template>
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
</template>

<style scoped>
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

.lan-hint {
  margin-top: 2px;
  font-size: 12px;
  color: var(--text2);
  line-height: 1.45;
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
