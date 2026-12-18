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
  <nav class="nav-rail" aria-label="Primary navigation">
    <div class="rail-brand" aria-hidden="true">
      <svg width="26" height="26" viewBox="0 0 28 28" fill="none">
        <circle cx="14" cy="14" r="12" fill="var(--surface)" stroke="var(--border)" stroke-width="1.2" />
        <circle cx="14" cy="14" r="7.5" stroke="var(--text3)" stroke-width="0.9" stroke-opacity="0.55" />
        <circle cx="14" cy="14" r="3" fill="var(--accent)" />
      </svg>
    </div>

    <div class="rail-items">
      <button
        v-for="item in items"
        :key="item.id"
        class="rail-item"
        :class="{ active: currentView === item.id }"
        @click="emit('navigate', item.id)"
        :aria-label="item.label"
        :aria-current="currentView === item.id ? 'page' : undefined"
      >
        <span class="active-bar" aria-hidden="true"></span>
        <span class="rail-icon-wrap">
          <component :is="item.icon" :size="19" :stroke-width="1.85" class="rail-icon" />
          <span
            v-if="item.id === 'settings' && updater.updateInfo?.hasUpdate"
            class="update-dot"
            :title="t('nav.newVersion')"
          ></span>
        </span>
        <span class="rail-tooltip" role="tooltip">{{ item.label }}</span>
      </button>
    </div>
  </nav>
</template>

<style scoped>
.nav-rail {
  grid-column: 1;
  grid-row: 1;
  width: var(--rail-w);
  background: var(--bg2);
  border-right: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 18px 0;
  gap: 20px;
  user-select: none;
  position: relative;
  z-index: 40;
}

.rail-brand {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  flex-shrink: 0;
}

.rail-items {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  width: 100%;
}

.rail-item {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 42px;
  height: 42px;
  border-radius: 10px;
  color: var(--text2);
  transition: background 0.16s ease, color 0.16s ease;
}

.rail-item:hover,
.rail-item:focus-visible {
  background: var(--surface);
  color: var(--text);
  outline: none;
}

.rail-item:focus-visible {
  box-shadow: 0 0 0 2px var(--accent-soft);
}

.rail-item.active {
  background: var(--accent-soft);
  color: var(--accent);
}

.rail-item.active:hover,
.rail-item.active:focus-visible {
  background: var(--accent-soft);
  color: var(--accent);
}

.active-bar {
  position: absolute;
  left: -11px;
  top: 50%;
  transform: translateY(-50%) scaleY(0.4);
  width: 3px;
  height: 20px;
  border-radius: 0 3px 3px 0;
  background: var(--accent);
  opacity: 0;
  transition: opacity 0.16s ease, transform 0.18s cubic-bezier(0.22, 1, 0.36, 1);
  pointer-events: none;
}

.rail-item.active .active-bar {
  opacity: 1;
  transform: translateY(-50%) scaleY(1);
}

.rail-icon-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.rail-icon {
  transition: transform 0.18s ease;
}

.rail-item:hover .rail-icon {
  transform: scale(1.06);
}

.rail-tooltip {
  position: absolute;
  left: calc(100% + 10px);
  top: 50%;
  transform: translateY(-50%) translateX(-4px);
  z-index: 200;
  padding: 5px 11px;
  border-radius: 999px;
  background: var(--surface);
  border: 1px solid var(--border);
  color: var(--text);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.2;
  white-space: nowrap;
  box-shadow: 0 6px 18px rgba(0, 0, 0, 0.42);
  opacity: 0;
  pointer-events: none;
  transition: opacity 0.15s ease, transform 0.15s ease;
}

.rail-item:hover .rail-tooltip,
.rail-item:focus-visible .rail-tooltip {
  opacity: 1;
  transform: translateY(-50%) translateX(0);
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
