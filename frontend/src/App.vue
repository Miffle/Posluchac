<script lang="ts" setup>
import { ref, onMounted, onUnmounted } from 'vue'
import Sidebar from './components/Sidebar.vue'
import SearchView from './components/SearchView.vue'
import LibraryView from './components/LibraryView.vue'
import PlayerBar from './components/PlayerBar.vue'
import DownloadsView from './components/DownloadsView.vue'
import PlaylistView from './components/PlaylistView.vue'
import SettingsView from './components/SettingsView.vue'
import FullscreenCover from './components/FullscreenCover.vue'
import UpdateModal from './components/UpdateModal.vue'
import GlobalModal from './components/GlobalModal.vue'
import ToastContainer from './components/ToastContainer.vue'
import { usePlayerStore } from './store/player'
import { useDownloadsStore } from './store/downloads'
import { useUpdaterStore } from './store/updater'
import { setupMediaIntegration } from './utils/mediaSession'

import { provide } from 'vue'

type View = 'search' | 'library' | 'downloads' | 'playlists' | 'settings'
const currentView = ref<View>('library')

function navigate(view: View) {
  currentView.value = view
}
provide('navigate', navigate)

const playerStore = usePlayerStore()
const downloadsStore = useDownloadsStore()
const updaterStore = useUpdaterStore()

onMounted(() => {
  playerStore.startPolling()
  downloadsStore.startPolling()
  updaterStore.init()
  setupMediaIntegration()
})

</script>

<template>
  <div class="app">
    <Sidebar :current-view="currentView" @navigate="currentView = $event" />

    <main class="main-content">
      <SearchView   v-show="currentView === 'search'"    :active="currentView === 'search'" />
      <LibraryView  v-show="currentView === 'library'"   :active="currentView === 'library'" />
      <DownloadsView v-show="currentView === 'downloads'" :active="currentView === 'downloads'" />
      <PlaylistView v-show="currentView === 'playlists'" />
      <SettingsView v-show="currentView === 'settings'" />
    </main>

    <PlayerBar />
    <FullscreenCover />
    <UpdateModal />
    <GlobalModal />
    <ToastContainer />
  </div>
</template>

<style>
*, *::before, *::after { box-sizing: border-box; margin: 0; padding: 0; }

:root {
  --bg:                #131210;
  --bg2:               #191815;
  --bg3:               #201e1b;
  --surface:           #262420;
  --surface2:          #312e29;
  --surface-hover:     #2c2924;

  --accent:            #e08a44;
  --accent-hover:      #ec9a57;
  --accent-dim:        #b5682a;
  --accent-soft:       rgba(224, 138, 68, 0.14);
  --accent-soft-hover: rgba(224, 138, 68, 0.22);
  --accent-border:     rgba(224, 138, 68, 0.35);
  --accent-text:       #14110e;

  --text:              #f0ece4;
  --text2:             #a39b8e;
  --text3:             #70695e;

  --danger:            #d9534f;
  --danger-soft:       rgba(217, 83, 79, 0.14);
  --success:           #74a870;
  --success-soft:      rgba(116, 168, 112, 0.14);
  --warning:           #d99b43;

  --border:            rgba(240, 236, 228, 0.08);
  --border-strong:     rgba(240, 236, 228, 0.15);

  --font-sans:         'Segoe UI Variable Text', 'Inter', 'Segoe UI', system-ui, -apple-system, sans-serif;
  --font-mono:         'Cascadia Mono', 'JetBrains Mono', 'Consolas', monospace;

  --player-h:          84px;
  --sidebar-w:         224px;
}

body {
  background: var(--bg);
  color: var(--text);
  font-family: var(--font-sans);
  font-size: 14px;
  line-height: 1.45;
  selection-background-color: var(--accent-soft);
}

::selection {
  background: var(--accent-soft-hover);
  color: var(--text);
}

.app {
  display: grid;
  grid-template-columns: var(--sidebar-w) 1fr;
  grid-template-rows: 1fr var(--player-h);
  height: 100vh;
  overflow: hidden;
  background: var(--bg);
}

.main-content {
  grid-column: 2;
  grid-row: 1;
  overflow-y: auto;
  padding: 28px 36px;
  background: var(--bg);
}

::-webkit-scrollbar { width: 6px; height: 6px; }
::-webkit-scrollbar-track { background: transparent; }
::-webkit-scrollbar-thumb { background: rgba(240, 236, 228, 0.12); border-radius: 3px; }
::-webkit-scrollbar-thumb:hover { background: rgba(240, 236, 228, 0.22); }

input, button, select, textarea { font-family: inherit; }

button {
  cursor: pointer;
  border: none;
  background: none;
  color: var(--text);
}

.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 8px 16px;
  border-radius: 6px;
  font-size: 13px;
  font-weight: 600;
  transition: background 0.15s ease, border-color 0.15s ease, transform 0.1s ease;
}
.btn:active:not(:disabled) { transform: scale(0.98); }
.btn:disabled { opacity: 0.45; cursor: not-allowed; }
.btn-accent { background: var(--accent); color: var(--accent-text); }
.btn-accent:hover:not(:disabled) { background: var(--accent-hover); }
.btn-ghost { background: var(--surface); color: var(--text); border: 1px solid var(--border); }
.btn-ghost:hover:not(:disabled) { background: var(--surface2); border-color: var(--border-strong); }
.btn-danger { background: var(--danger); color: #fff; }
.btn-danger:hover:not(:disabled) { background: #c64541; }

input[type="text"], input[type="password"], input[type="number"] {
  background: var(--bg2);
  border: 1px solid var(--border-strong);
  border-radius: 6px;
  color: var(--text);
  padding: 9px 13px;
  font-size: 13.5px;
  outline: none;
  transition: border-color 0.15s ease, background 0.15s ease;
}
input[type="text"]::placeholder,
input[type="password"]::placeholder,
input[type="number"]::placeholder {
  color: var(--text3);
}
input[type="text"]:focus,
input[type="password"]:focus,
input[type="number"]:focus {
  border-color: var(--accent);
  background: var(--bg3);
}
</style>
