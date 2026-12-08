<script lang="ts" setup>
import { onMounted, ref } from 'vue'
import {
  Database,
  Plus,
  RefreshCw,
  Trash2,
  Server
} from 'lucide-vue-next'
import { useDialogStore } from '../../store/dialog'
import { useI18n } from '../../i18n'
import {
  ListSources,
  AddSource,
  DeleteSource,
  SyncSources,
  ListJackettSources,
  AddJackettSource,
  DeleteJackettSource
} from '../../../wailsjs/go/main/App'

const dialog = useDialogStore()
const { t } = useI18n()

interface SourceItem {
  id: number
  name: string
  url: string
  itemCount: number
  updatedAt: string
}

const sourcesList = ref<SourceItem[]>([])
const newSourceUrl = ref('')
const addingSource = ref(false)
const sourceError = ref('')

interface JackettSourceItem {
  id: number
  name: string
  url: string
  createdAt: string
}

const jackettList = ref<JackettSourceItem[]>([])
const newJackettUrl = ref('')
const newJackettApiKey = ref('')
const newJackettName = ref('')
const addingJackett = ref(false)
const jackettError = ref('')

async function loadJackettSources() {
  try {
    const res = await ListJackettSources()
    jackettList.value = (res || []) as JackettSourceItem[]
  } catch { /* ignore */ }
}

async function addJackettHandler() {
  if (!newJackettUrl.value.trim() || addingJackett.value) return
  addingJackett.value = true
  jackettError.value = ''
  try {
    await AddJackettSource(
      newJackettUrl.value.trim(),
      newJackettApiKey.value.trim(),
      newJackettName.value.trim()
    )
    newJackettUrl.value = ''
    newJackettApiKey.value = ''
    newJackettName.value = ''
    await loadJackettSources()
  } catch (e: any) {
    jackettError.value = e?.message || String(e)
  } finally {
    addingJackett.value = false
  }
}

async function removeJackettHandler(id: number) {
  const ok = await dialog.confirm({
    title: t('search.deleteJackettConfirmTitle'),
    message: t('search.deleteJackettConfirmMsg'),
    confirmText: t('common.delete'),
    danger: true
  })
  if (!ok) return
  await DeleteJackettSource(id)
  await loadJackettSources()
}

async function loadSources(retries = 2) {
  for (let i = 0; i < retries; i++) {
    try {
      const res = await ListSources()
      sourcesList.value = (res || []) as SourceItem[]
      if (sourcesList.value.length > 0) return
    } catch { /* ignore */ }
    if (i < retries - 1) {
      await new Promise(r => setTimeout(r, 600))
    }
  }
}

async function addSourceHandler() {
  if (!newSourceUrl.value.trim() || addingSource.value) return
  addingSource.value = true
  sourceError.value = ''
  try {
    await AddSource(newSourceUrl.value.trim())
    newSourceUrl.value = ''
    await loadSources(1)
  } catch (e: any) {
    sourceError.value = e?.message || String(e)
  } finally {
    addingSource.value = false
  }
}

async function removeSourceHandler(id: number) {
  const ok = await dialog.confirm({
    title: t('search.deleteSourceConfirmTitle'),
    message: t('search.deleteSourceConfirmMsg'),
    confirmText: t('common.delete'),
    danger: true
  })
  if (!ok) return
  await DeleteSource(id)
  await loadSources(1)
}

async function syncSourcesHandler() {
  if (addingSource.value) return
  addingSource.value = true
  sourceError.value = ''
  try {
    await SyncSources()
    await loadSources(1)
  } catch (e: any) {
    sourceError.value = e?.message || String(e)
  } finally {
    addingSource.value = false
  }
}

onMounted(() => {
  loadSources()
  loadJackettSources()
})
</script>

<template>
  <!-- 3.5 JSON Search Sources Section -->
  <section class="settings-card">
    <div class="card-header">
      <div class="card-icon"><Database :size="18" :stroke-width="1.8" /></div>
      <div>
        <h2 class="card-title">{{ t('search.sourcesModalTitle') }}</h2>
        <p class="card-desc">{{ t('search.sourcesModalDesc') }}</p>
      </div>
    </div>

    <div class="sources-add-row">
      <input
        v-model="newSourceUrl"
        type="text"
        :placeholder="t('search.sourceUrlPlaceholder')"
        class="custom-input source-url-input"
        @keyup.enter="addSourceHandler"
      />
      <button class="action-btn" @click="addSourceHandler" :disabled="addingSource">
        <Plus v-if="!addingSource" :size="15" :stroke-width="2" />
        <span>{{ addingSource ? t('search.addingSource') : t('search.addSourceBtn') }}</span>
      </button>
      <button
        class="secondary-btn"
        @click="syncSourcesHandler"
        :disabled="addingSource || sourcesList.length === 0"
      >
        <RefreshCw :size="14" :stroke-width="1.8" :class="{ spinning: addingSource }" />
        <span>{{ t('search.syncAllBtn') }}</span>
      </button>
    </div>

    <p v-if="sourceError" class="source-error-msg">{{ sourceError }}</p>

    <div v-if="sourcesList.length === 0" class="sources-empty-box">
      <p>{{ t('search.noSources') }}</p>
      <p class="sub">{{ t('search.noSourcesSub') }}</p>
    </div>

    <div v-else class="folders-list" style="margin-top: 12px; margin-bottom: 0;">
      <div
        v-for="src in sourcesList"
        :key="src.id"
        class="folder-item"
      >
        <div class="source-item-info">
          <div class="source-item-head">
            <span class="source-item-name">{{ src.name }}</span>
            <span class="source-item-count">({{ src.itemCount }} {{ t('search.releases') }})</span>
          </div>
          <span class="source-item-url" :title="src.url">{{ src.url }}</span>
        </div>
        <button
          class="folder-delete-btn"
          :title="t('common.delete')"
          @click="removeSourceHandler(src.id)"
        >
          <Trash2 :size="15" :stroke-width="1.8" />
        </button>
      </div>
    </div>
  </section>

  <!-- 3.6 Jackett (Torznab) Section -->
  <section class="settings-card">
    <div class="card-header">
      <div class="card-icon"><Server :size="18" :stroke-width="1.8" /></div>
      <div>
        <h2 class="card-title">{{ t('search.jackettTitle') }}</h2>
        <p class="card-desc">{{ t('search.jackettDesc') }}</p>
      </div>
    </div>

    <div class="sources-add-row">
      <input
        v-model="newJackettUrl"
        type="text"
        :placeholder="t('search.jackettUrlPlaceholder')"
        class="custom-input source-url-input"
        @keyup.enter="addJackettHandler"
      />
      <button class="action-btn" @click="addJackettHandler" :disabled="addingJackett">
        <Plus v-if="!addingJackett" :size="15" :stroke-width="2" />
        <span>{{ addingJackett ? t('search.addingJackett') : t('search.addSourceBtn') }}</span>
      </button>
    </div>

    <div class="jackett-extra-row">
      <input
        v-model="newJackettApiKey"
        type="password"
        :placeholder="t('search.jackettApiKeyPlaceholder')"
        class="custom-input jackett-extra-input"
        @keyup.enter="addJackettHandler"
      />
      <input
        v-model="newJackettName"
        type="text"
        :placeholder="t('search.jackettNamePlaceholder')"
        class="custom-input jackett-extra-input"
        @keyup.enter="addJackettHandler"
      />
    </div>

    <p class="lan-hint" style="margin-top: 8px;">{{ t('search.jackettHint') }}</p>
    <p v-if="jackettError" class="source-error-msg">{{ jackettError }}</p>

    <div v-if="jackettList.length === 0" class="sources-empty-box">
      <p>{{ t('search.noJackettSources') }}</p>
      <p class="sub">{{ t('search.noJackettSourcesSub') }}</p>
    </div>

    <div v-else class="folders-list" style="margin-top: 12px; margin-bottom: 0;">
      <div
        v-for="jk in jackettList"
        :key="jk.id"
        class="folder-item"
      >
        <div class="source-item-info">
          <div class="source-item-head">
            <span class="source-item-name">{{ jk.name }}</span>
          </div>
          <span class="source-item-url" :title="jk.url">{{ jk.url }}</span>
        </div>
        <button
          class="folder-delete-btn"
          :title="t('common.delete')"
          @click="removeJackettHandler(jk.id)"
        >
          <Trash2 :size="15" :stroke-width="1.8" />
        </button>
      </div>
    </div>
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

.secondary-btn:hover:not(:disabled) {
  background: var(--surface2);
  border-color: rgba(255, 255, 255, 0.15);
}

.secondary-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.spinning {
  animation: spin 1s linear infinite;
}

@keyframes spin {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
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

.lan-hint {
  margin-top: 2px;
  font-size: 12px;
  color: var(--text2);
  line-height: 1.45;
}

.sources-add-row {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
}

.source-url-input {
  flex: 1;
  min-width: 240px;
  text-align: left;
  font-family: var(--font-mono);
}

.source-error-msg {
  margin-top: 8px;
  font-size: 12.5px;
  color: #e05a5a;
}

.sources-empty-box {
  margin-top: 12px;
  padding: 16px;
  border-radius: 8px;
  background: var(--bg);
  border: 1px solid var(--border);
  text-align: center;
  color: var(--text2);
  font-size: 13px;
}

.sources-empty-box .sub {
  margin-top: 4px;
  font-size: 11.5px;
  color: var(--text3);
}

.source-item-info {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}

.source-item-head {
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.source-item-name {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
}

.source-item-count {
  font-size: 12px;
  color: var(--accent);
}

.source-item-url {
  font-family: var(--font-mono);
  font-size: 11.5px;
  color: var(--text3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.jackett-extra-row {
  display: flex;
  gap: 10px;
  margin-top: 8px;
  flex-wrap: wrap;
}

.jackett-extra-input {
  flex: 1;
  min-width: 180px;
  text-align: left;
  font-family: var(--font-mono);
}
</style>
