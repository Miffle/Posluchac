<script lang="ts" setup>
import { onMounted, computed, ref } from 'vue'
import {
  SlidersHorizontal,
  Globe,
  Palette,
  Folder,
  FolderOpen,
  Library,
  RefreshCw,
  Gamepad2,
  Smartphone,
  Info,
  ExternalLink,
  Trash2,
  Check,
  ArrowUpRight
} from 'lucide-vue-next'
import { useSettingsStore, ACCENT_PRESETS, type AccentTheme, type Language, type LibraryFolder } from '../store/settings'
import { useUpdaterStore } from '../store/updater'
import { useDialogStore } from '../store/dialog'
import { useI18n } from '../i18n'
import { promptAndChangeDownloadDir } from '../utils/downloadDir'
import SettingsSourcesCard from './settings/SettingsSourcesCard.vue'
import SettingsBandwidthCard from './settings/SettingsBandwidthCard.vue'
import SettingsDevLogsCard from './settings/SettingsDevLogsCard.vue'
import {
  OpenExternalURL,
  GetBetaUpdatesEnabled,
  SetBetaUpdatesEnabled
} from '../../wailsjs/go/main/App'

const settings = useSettingsStore()
const updater = useUpdaterStore()
const dialog = useDialogStore()
const { t } = useI18n()

const rescanMessage = ref('')
const betaUpdatesEnabled = ref(false)

onMounted(async () => {
  settings.loadDownloadDir()
  await settings.loadSpeedLimits()
  await settings.loadLibraryFolders()
  await settings.loadDiscordRPC()
  await settings.loadAutoStart()
  await settings.loadLANInfo()
  try {
    betaUpdatesEnabled.value = await GetBetaUpdatesEnabled()
  } catch { /* ignore */ }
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
    await promptAndChangeDownloadDir(settings, dialog, t)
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
  const added = await settings.addFolderDialog(t('settings.chooseLibraryFolderTitle'))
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

const languages = computed<{ id: Language; code: string; name: string; nativeName: string }[]>(() => [
  { id: 'ru', code: 'RU', name: t('settings.ru'), nativeName: t('settings.ruNative') },
  { id: 'en', code: 'EN', name: t('settings.en'), nativeName: t('settings.enNative') },
])

const accentLabels: Record<AccentTheme, string> = {
  amber: 'settings.accentAmber',
  rose: 'settings.accentRose',
  sage: 'settings.accentSage',
  slate: 'settings.accentSlate',
  violet: 'settings.accentViolet',
}

const accents = computed(() =>
  ACCENT_PRESETS.map(preset => ({
    ...preset,
    label: t(accentLabels[preset.id]),
  }))
)

function openGithub() {
  OpenExternalURL('https://github.com/Miffle/Posluchac')
}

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

      <!-- 1.5 Accent Color Section -->
      <section class="settings-card">
        <div class="card-header">
          <div class="card-icon"><Palette :size="18" :stroke-width="1.8" /></div>
          <div>
            <h2 class="card-title">{{ t('settings.accentTitle') }}</h2>
            <p class="card-desc">{{ t('settings.accentDesc') }}</p>
          </div>
        </div>

        <div class="accent-row">
          <button
            v-for="item in accents"
            :key="item.id"
            type="button"
            class="accent-pill"
            :class="{ active: settings.accent === item.id }"
            :aria-pressed="settings.accent === item.id"
            @click="settings.setAccent(item.id)"
          >
            <span class="accent-swatch" :style="{ background: item.accent }">
              <Check v-if="settings.accent === item.id" :size="12" :stroke-width="3" />
            </span>
            <span class="accent-name">{{ item.label }}</span>
          </button>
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
              v-if="settings.defaultDownloadDir && settings.downloadDir && settings.downloadDir.toLowerCase() !== settings.defaultDownloadDir.toLowerCase()"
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

      <!-- 3.5 & 3.6 Search Sources & Jackett Torznab -->
      <SettingsSourcesCard />

      <!-- 4 & 4.5 Bandwidth & Cache Limits -->
      <SettingsBandwidthCard />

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
      <SettingsDevLogsCard />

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
        <button
          v-if="updater.updateInfo?.hasUpdate"
          class="update-available-banner"
          @click="updater.showModal = true"
        >
          <span class="update-banner-dot"></span>
          <span class="update-banner-text">{{ t('nav.newVersion') }} v{{ updater.updateInfo.latestVersion }}</span>
          <ArrowUpRight :size="15" :stroke-width="2" />
        </button>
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

/* Accent color selector */
.accent-row {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.accent-pill {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  padding: 8px 14px;
  border-radius: 10px;
  background: var(--bg3);
  border: 1.5px solid var(--border);
  color: var(--text2);
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  user-select: none;
}

.accent-pill:hover {
  background: var(--surface);
  border-color: var(--border-strong);
  color: var(--text);
}

.accent-pill.active {
  background: var(--accent-soft);
  border-color: var(--accent);
  color: var(--text);
  font-weight: 600;
}

.accent-swatch {
  width: 20px;
  height: 20px;
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--accent-text);
  flex-shrink: 0;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.18);
}

.accent-name {
  white-space: nowrap;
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

.update-available-banner {
  margin-top: 12px;
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  border-radius: 8px;
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  color: var(--accent);
  font-size: 13px;
  font-weight: 600;
  transition: background 0.15s ease, border-color 0.15s ease;
}

.update-available-banner:hover {
  background: var(--accent-soft-hover);
  border-color: var(--accent);
}

.update-banner-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--accent);
  flex-shrink: 0;
}

.update-banner-text {
  flex: 1;
  text-align: left;
}

</style>
