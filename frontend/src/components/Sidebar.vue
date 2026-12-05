<script lang="ts" setup>
import { computed, type Component } from 'vue'
import {
  Search,
  Disc3,
  ArrowDownToLine,
  ListMusic,
  SlidersHorizontal,
  RefreshCw,
  ArrowUpRight
} from 'lucide-vue-next'
import { useUpdaterStore } from '../store/updater'
import { useI18n } from '../i18n'

export type View = 'search' | 'library' | 'downloads' | 'playlists' | 'settings'

defineProps<{ currentView: View }>()
const emit = defineEmits<{ navigate: [view: View] }>()

const updater = useUpdaterStore()
const { t } = useI18n()

const items = computed<{ id: View; label: string; icon: Component }[]>(() => [
  { id: 'search',    label: t('nav.search'),    icon: Search },
  { id: 'library',   label: t('nav.library'),   icon: Disc3 },
  { id: 'downloads', label: t('nav.downloads'), icon: ArrowDownToLine },
  { id: 'playlists', label: t('nav.playlists'), icon: ListMusic },
  { id: 'settings',  label: t('nav.settings'),  icon: SlidersHorizontal },
])
</script>

<template>
  <aside class="sidebar">
    <div class="logo">
      <svg class="logo-mark" viewBox="0 0 28 28" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
        <circle cx="14" cy="14" r="12" stroke="currentColor" stroke-width="1.6" />
        <circle cx="14" cy="14" r="7.5" stroke="currentColor" stroke-width="1.1" stroke-opacity="0.45" />
        <circle cx="14" cy="14" r="3" fill="currentColor" />
      </svg>
      <div class="logo-meta">
        <span class="logo-text">Posluchac</span>
      </div>
    </div>

    <nav>
      <button
        v-for="item in items"
        :key="item.id"
        class="nav-item"
        :class="{ active: currentView === item.id }"
        @click="emit('navigate', item.id)"
      >
        <component :is="item.icon" :size="17" :stroke-width="1.8" class="nav-icon" />
        <span class="nav-label">{{ item.label }}</span>
      </button>
    </nav>

    <!-- Bottom section with update banner & version -->
    <div class="sidebar-bottom">
      <div
        class="update-banner"
        v-if="updater.updateInfo?.hasUpdate"
        @click="updater.showModal = true"
        :title="t('nav.checkUpdates')"
      >
        <span class="banner-dot"></span>
        <div class="banner-text">
          <div class="banner-title">{{ t('nav.newVersion') }}</div>
          <div class="banner-ver">v{{ updater.updateInfo.latestVersion }}</div>
        </div>
        <ArrowUpRight :size="15" :stroke-width="2" class="banner-arrow" />
      </div>

      <div class="version-row">
        <span class="version-tag" v-if="updater.currentVersion">v{{ updater.currentVersion }}</span>
        <button
          class="check-btn"
          @click="updater.check(true)"
          :disabled="updater.isChecking"
          :title="t('nav.checkUpdates')"
        >
          <RefreshCw :size="13" :stroke-width="1.8" :class="['check-icon', { spinning: updater.isChecking }]" />
        </button>
      </div>

      <div class="updater-status" v-if="updater.statusMessage">
        {{ updater.statusMessage }}
      </div>
      <div class="updater-error" v-if="updater.error">
        {{ updater.error }}
      </div>
    </div>
  </aside>
</template>

<style scoped>
.sidebar {
  grid-column: 1;
  grid-row: 1;
  background: var(--bg2);
  border-right: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  padding: 20px 12px 14px;
  gap: 6px;
  min-height: 0;
  overflow-y: auto;
  user-select: none;
}

.logo {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 2px 10px 18px;
  border-bottom: 1px solid var(--border);
  margin-bottom: 10px;
}

.logo-mark {
  width: 24px;
  height: 24px;
  color: var(--accent);
  flex-shrink: 0;
}

.logo-meta {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.logo-text {
  font-size: 16px;
  font-weight: 700;
  color: var(--text);
  letter-spacing: -0.01em;
}

nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.nav-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 11px;
  width: 100%;
  padding: 9px 12px;
  border-radius: 6px;
  font-size: 13.5px;
  font-weight: 500;
  color: var(--text2);
  transition: background 0.14s ease, color 0.14s ease;
  text-align: left;
}

.nav-item:hover {
  background: var(--surface);
  color: var(--text);
}

.nav-item.active {
  background: var(--surface);
  color: var(--text);
  font-weight: 600;
}

.nav-item.active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 7px;
  bottom: 7px;
  width: 3px;
  border-radius: 0 2px 2px 0;
  background: var(--accent);
}

.nav-item.active .nav-icon {
  color: var(--accent);
}

.nav-icon {
  flex-shrink: 0;
  transition: color 0.14s ease;
}

.nav-label {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* Sidebar bottom */
.sidebar-bottom {
  margin-top: auto;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 6px 0;
  border-top: 1px solid var(--border);
  flex-shrink: 0;
}

.update-banner {
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  border-radius: 6px;
  padding: 8px 10px;
  display: flex;
  align-items: center;
  gap: 9px;
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease;
}

.update-banner:hover {
  background: var(--accent-soft-hover);
  border-color: var(--accent);
}

.banner-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
  flex-shrink: 0;
}

.banner-text {
  flex: 1;
  min-width: 0;
}

.banner-title {
  font-size: 10.5px;
  font-weight: 700;
  color: var(--accent);
  text-transform: uppercase;
  letter-spacing: 0.06em;
}

.banner-ver {
  font-size: 12px;
  font-weight: 600;
  font-family: var(--font-mono);
  color: var(--text);
}

.banner-arrow {
  color: var(--accent);
  flex-shrink: 0;
}

.version-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 2px 4px;
}

.version-tag {
  font-size: 11.5px;
  color: var(--text3);
  font-family: var(--font-mono);
}

.check-btn {
  padding: 4px;
  border-radius: 5px;
  color: var(--text3);
  display: flex;
  align-items: center;
  justify-content: center;
  transition: color 0.14s ease, background 0.14s ease;
}

.check-btn:hover:not(:disabled) {
  background: var(--surface);
  color: var(--text);
}

.check-icon.spinning {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

.updater-status {
  font-size: 11px;
  color: var(--accent);
  background: var(--accent-soft);
  padding: 5px 8px;
  border-radius: 5px;
  line-height: 1.35;
}

.updater-error {
  font-size: 11px;
  color: #f08a86;
  background: var(--danger-soft);
  padding: 5px 8px;
  border-radius: 5px;
  line-height: 1.35;
}
</style>
