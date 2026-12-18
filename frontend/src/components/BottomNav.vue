<script lang="ts" setup>
import { computed, type Component } from 'vue'
import {
  Search,
  Disc3,
  ArrowDownToLine,
  ListMusic,
  SlidersHorizontal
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
  <nav class="bottom-nav" aria-label="Primary navigation">
    <button
      v-for="item in items"
      :key="item.id"
      class="nav-item"
      :class="{ active: currentView === item.id }"
      @click="emit('navigate', item.id)"
      :aria-label="item.label"
    >
      <span class="nav-icon-wrap">
        <component :is="item.icon" :size="18" :stroke-width="1.9" class="nav-icon" />
        <span
          v-if="item.id === 'settings' && updater.updateInfo?.hasUpdate"
          class="update-dot"
          :title="t('nav.newVersion')"
        ></span>
      </span>
      <span class="nav-label-wrap">
        <span class="nav-label">{{ item.label }}</span>
      </span>
    </button>
  </nav>
</template>

<style scoped>
.bottom-nav {
  position: fixed;
  left: 50%;
  bottom: calc(var(--player-h) + 14px);
  transform: translateX(-50%);
  z-index: 100;
  width: fit-content;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 6px;
  background: rgba(25, 24, 21, 0.9);
  backdrop-filter: blur(14px);
  border: 1px solid var(--border-strong);
  border-radius: 999px;
  box-shadow: 0 10px 28px rgba(0, 0, 0, 0.48);
  user-select: none;
}

.nav-item {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 38px;
  padding: 0 11px;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 500;
  color: var(--text2);
  white-space: nowrap;
  transition:
    background 0.18s ease,
    color 0.18s ease,
    padding 0.24s cubic-bezier(0.22, 1, 0.36, 1);
}

.nav-item:hover,
.nav-item:focus-visible {
  background: var(--surface);
  color: var(--text);
  padding: 0 14px;
}

.nav-item.active {
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 600;
}

.nav-item.active:hover,
.nav-item.active:focus-visible {
  background: var(--accent-soft-hover);
  color: var(--accent-hover);
}

.nav-icon-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.nav-icon {
  flex-shrink: 0;
  transition: color 0.18s ease, transform 0.2s ease;
}

.nav-item:hover .nav-icon {
  transform: scale(1.06);
}

.nav-label-wrap {
  display: inline-grid;
  grid-template-columns: 0fr;
  opacity: 0;
  margin-left: 0;
  transition:
    grid-template-columns 0.24s cubic-bezier(0.22, 1, 0.36, 1),
    opacity 0.18s ease,
    margin-left 0.24s cubic-bezier(0.22, 1, 0.36, 1);
}

.nav-label {
  overflow: hidden;
  min-width: 0;
  white-space: nowrap;
}

.nav-item:hover .nav-label-wrap,
.nav-item:focus-visible .nav-label-wrap {
  grid-template-columns: 1fr;
  opacity: 1;
  margin-left: 8px;
}

.update-dot {
  position: absolute;
  top: -2px;
  right: -3px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
  box-shadow: 0 0 0 2px var(--bg2);
}
</style>
