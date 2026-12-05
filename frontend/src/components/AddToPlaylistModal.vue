<script lang="ts" setup>
import { ref, watch } from 'vue'
import { ListPlus, X, CheckCircle2, Music, Check, Plus } from 'lucide-vue-next'
import { usePlaylistsStore, Playlist } from '../store/playlists'
import { useI18n } from '../i18n'

const props = defineProps<{
  track: any | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const playlistsStore = usePlaylistsStore()
const { t } = useI18n()
const newPlaylistName = ref('')
const addingToId = ref<number | null>(null)
const existingPlaylistIds = ref<Set<number>>(new Set())
const loadingIds = ref(false)

watch(() => props.track, async (t) => {
  if (t) {
    loadingIds.value = true
    try {
      const ids = await playlistsStore.getPlaylistsForTrack(t.id)
      existingPlaylistIds.value = new Set(ids)
    } finally {
      loadingIds.value = false
    }
  } else {
    existingPlaylistIds.value = new Set()
  }
}, { immediate: true })

async function handleCreateAndAdd() {
  const name = newPlaylistName.value.trim()
  if (!name || !props.track) return
  const newId = await playlistsStore.create(name)
  newPlaylistName.value = ''
  if (newId) {
    await playlistsStore.addTrack(newId, props.track.id, name)
    existingPlaylistIds.value.add(newId)
  }
}

async function handleToggle(p: Playlist) {
  if (!props.track || addingToId.value !== null) return
  addingToId.value = p.id
  try {
    if (existingPlaylistIds.value.has(p.id)) {
      await playlistsStore.removeTrack(p.id, props.track.id, p.name)
      existingPlaylistIds.value.delete(p.id)
    } else {
      await playlistsStore.addTrack(p.id, props.track.id, p.name)
      existingPlaylistIds.value.add(p.id)
    }
  } finally {
    addingToId.value = null
  }
}
</script>

<template>
  <Teleport to="body">
    <div class="modal-backdrop" v-if="track" @click.self="emit('close')">
      <div class="modal-card">
        <div class="modal-header">
          <div class="header-title">
            <ListPlus :size="17" :stroke-width="1.8" class="icon" />
            <h3>{{ t('playlists.addToPlaylistTitle') }}</h3>
          </div>
          <button class="close-btn" @click="emit('close')" :title="t('common.close')">
            <X :size="16" :stroke-width="2" />
          </button>
        </div>

        <div class="track-summary">
          <div class="summary-title">{{ track.title || track.fileName }}</div>
          <div class="summary-artist" v-if="track.artist">{{ track.artist }}</div>
        </div>

        <!-- Quick create new playlist -->
        <div class="create-row">
          <input
            v-model="newPlaylistName"
            type="text"
            :placeholder="t('playlists.quickCreatePlaceholder')"
            @keyup.enter="handleCreateAndAdd"
          />
          <button
            class="btn btn-accent btn-sm"
            @click="handleCreateAndAdd"
            :disabled="!newPlaylistName.trim()"
          >
            {{ t('playlists.quickCreateBtn') }}
          </button>
        </div>

        <!-- Playlists list -->
        <div class="playlists-list">
          <div v-if="loadingIds" class="empty-hint">
            {{ t('playlists.checkingPlaylists') }}
          </div>

          <div v-else-if="!playlistsStore.playlists.length" class="empty-hint">
            {{ t('playlists.noPlaylistsYet') }}
          </div>

          <div
            v-for="p in playlistsStore.playlists"
            :key="p.id"
            class="playlist-option"
            :class="{ 'in-playlist': existingPlaylistIds.has(p.id) }"
            @click="handleToggle(p)"
          >
            <div class="playlist-info">
              <CheckCircle2 v-if="existingPlaylistIds.has(p.id)" :size="16" :stroke-width="1.9" class="pl-icon is-checked" />
              <Music v-else :size="16" :stroke-width="1.7" class="pl-icon" />
              <span class="pl-name">{{ p.name }}</span>
            </div>
            <button
              class="btn btn-sm action-badge-btn"
              :class="existingPlaylistIds.has(p.id) ? 'btn-added' : 'btn-ghost add-btn'"
            >
              <span v-if="addingToId === p.id">...</span>
              <span v-else-if="existingPlaylistIds.has(p.id)" class="badge-inner">
                <Check :size="12" :stroke-width="2.4" /> {{ t('playlists.inPlaylist') }}
              </span>
              <span v-else class="badge-inner">
                <Plus :size="12" :stroke-width="2.2" /> {{ t('playlists.add') }}
              </span>
            </button>
          </div>
        </div>

        <div class="modal-footer">
          <button class="btn btn-accent btn-sm" @click="emit('close')">{{ t('playlists.done') }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.modal-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.7);
  backdrop-filter: blur(4px);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 10000;
  padding: 20px;
}

.modal-card {
  background: var(--bg2);
  border: 1px solid var(--border);
  border-radius: 12px;
  width: 100%;
  max-width: 440px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  box-shadow: 0 16px 36px rgba(0, 0, 0, 0.6);
  animation: modal-appear 0.15s ease-out;
}

@keyframes modal-appear {
  from { opacity: 0; transform: scale(0.96) translateY(6px); }
  to { opacity: 1; transform: scale(1) translateY(0); }
}

.modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px 12px;
  border-bottom: 1px solid var(--border);
}

.header-title {
  display: flex;
  align-items: center;
  gap: 8px;
}
.header-title .icon { color: var(--accent); }
.header-title h3 { font-size: 16px; font-weight: 700; }

.close-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text2);
  padding: 4px;
  border-radius: 6px;
  cursor: pointer;
  transition: all 0.1s;
}
.close-btn:hover { background: var(--surface); color: var(--text); }

.track-summary {
  padding: 12px 20px;
  background: var(--surface);
  border-bottom: 1px solid var(--border);
}
.summary-title {
  font-size: 14px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.summary-artist {
  font-size: 12px;
  color: var(--text2);
  margin-top: 2px;
}

.create-row {
  display: flex;
  gap: 8px;
  padding: 14px 20px;
  border-bottom: 1px solid var(--border);
}
.create-row input {
  flex: 1;
  background: var(--bg3);
  border: 1px solid var(--border);
  color: var(--text);
  padding: 7px 12px;
  border-radius: 6px;
  font-size: 13px;
}
.create-row input:focus {
  border-color: var(--accent);
  outline: none;
}

.playlists-list {
  padding: 8px 12px;
  max-height: 260px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.empty-hint {
  padding: 20px 10px;
  text-align: center;
  font-size: 13px;
  color: var(--text2);
}

.playlist-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 9px 12px;
  border-radius: 8px;
  cursor: pointer;
  transition: background 0.12s;
}
.playlist-option:hover {
  background: var(--surface);
}

.playlist-info {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.pl-icon { color: var(--text3); flex-shrink: 0; }
.pl-icon.is-checked { color: var(--accent); }
.pl-name {
  font-size: 14px;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.action-badge-btn {
  font-size: 12px;
  padding: 4px 10px;
  border-radius: 6px;
}
.badge-inner {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.add-btn {
  color: var(--accent);
  background: var(--accent-soft);
}
.playlist-option:hover .add-btn {
  background: var(--accent);
  color: var(--accent-text);
}

.btn-added {
  background: var(--accent-soft);
  color: var(--accent);
  border: 1px solid var(--accent-border);
  font-weight: 600;
  transition: all 0.15s;
}
.playlist-option:hover .btn-added {
  background: var(--danger-soft);
  color: #f4b6b4;
  border-color: rgba(217, 83, 79, 0.4);
}

.modal-footer {
  padding: 10px 16px;
  border-top: 1px solid var(--border);
  display: flex;
  justify-content: flex-end;
  background: var(--bg2);
}
</style>
