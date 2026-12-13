<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue'
import {
  Gauge,
  ArrowDown,
  ArrowUp,
  Trash2
} from 'lucide-vue-next'
import { useSettingsStore } from '../../store/settings'
import { useI18n } from '../../i18n'
import {
  GetCacheStats,
  SetCacheLimitMB,
  ClearTorrentCache
} from '../../../wailsjs/go/main/App'

const settings = useSettingsStore()
const { t } = useI18n()

const customDlInput = ref('')
const customUlInput = ref('')
const isCustomDl = ref(false)
const isCustomUl = ref(false)
const cacheSizeBytes = ref(0)
const cacheLimitMB = ref(0)
const isClearingCache = ref(false)
const cacheMessage = ref('')

const cachePresets = computed(() => [
  { value: 0, label: t('settings.unlimited') },
  { value: 512, label: '512 MB' },
  { value: 1024, label: '1 GB' },
  { value: 2048, label: '2 GB' },
  { value: 4096, label: '4 GB' },
])

function formatCacheSize(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 MB'
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

async function refreshCacheStats() {
  try {
    const st = await GetCacheStats()
    cacheSizeBytes.value = st.sizeBytes || 0
    cacheLimitMB.value = st.limitMB || 0
  } catch { /* ignore */ }
}

async function selectCachePreset(limitMB: number) {
  await SetCacheLimitMB(limitMB)
  await refreshCacheStats()
}

async function handleClearCache() {
  if (isClearingCache.value) return
  isClearingCache.value = true
  try {
    await ClearTorrentCache()
    await refreshCacheStats()
    cacheMessage.value = t('settings.cacheCleared')
    setTimeout(() => { cacheMessage.value = '' }, 2500)
  } finally {
    isClearingCache.value = false
  }
}

const dlPresets = computed(() => [
  { value: 0, label: t('settings.unlimited') },
  { value: 1024, label: '1 MB/s' },
  { value: 2048, label: '2 MB/s' },
  { value: 5120, label: '5 MB/s' },
  { value: 10240, label: '10 MB/s' },
])

const ulPresets = computed(() => [
  { value: 0, label: t('settings.unlimited') },
  { value: 256, label: '256 KB/s' },
  { value: 512, label: '512 KB/s' },
  { value: 1024, label: '1 MB/s' },
  { value: 2048, label: '2 MB/s' },
])

function syncCustomInputs() {
  const currentDl = settings.downloadLimitKBps
  const isPresetDl = dlPresets.value.some(p => p.value === currentDl)
  isCustomDl.value = !isPresetDl && currentDl > 0
  if (isCustomDl.value) {
    customDlInput.value = String(currentDl)
  }

  const currentUl = settings.uploadLimitKBps
  const isPresetUl = ulPresets.value.some(p => p.value === currentUl)
  isCustomUl.value = !isPresetUl && currentUl > 0
  if (isCustomUl.value) {
    customUlInput.value = String(currentUl)
  }
}

async function selectDlPreset(val: number) {
  isCustomDl.value = false
  await settings.setSpeedLimits(val, settings.uploadLimitKBps)
}

function enableCustomDl() {
  isCustomDl.value = true
  if (!customDlInput.value && settings.downloadLimitKBps > 0) {
    customDlInput.value = String(settings.downloadLimitKBps)
  }
}

async function applyCustomDl() {
  const val = parseInt(customDlInput.value, 10)
  if (!isNaN(val) && val >= 0) {
    await settings.setSpeedLimits(val, settings.uploadLimitKBps)
  }
}

async function selectUlPreset(val: number) {
  isCustomUl.value = false
  await settings.setSpeedLimits(settings.downloadLimitKBps, val)
}

function enableCustomUl() {
  isCustomUl.value = true
  if (!customUlInput.value && settings.uploadLimitKBps > 0) {
    customUlInput.value = String(settings.uploadLimitKBps)
  }
}

async function applyCustomUl() {
  const val = parseInt(customUlInput.value, 10)
  if (!isNaN(val) && val >= 0) {
    await settings.setSpeedLimits(settings.downloadLimitKBps, val)
  }
}

onMounted(async () => {
  await settings.loadSpeedLimits()
  syncCustomInputs()
  refreshCacheStats()
})
</script>

<template>
  <!-- 4. BitTorrent Bandwidth Limits -->
  <section class="settings-card">
    <div class="card-header">
      <div class="card-icon"><Gauge :size="18" :stroke-width="1.8" /></div>
      <div>
        <h2 class="card-title">{{ t('settings.bandwidthTitle') }}</h2>
        <p class="card-desc">{{ t('settings.bandwidthDesc') }}</p>
      </div>
    </div>

    <div class="limits-group">
      <!-- Download limit -->
      <div class="limit-row">
        <span class="limit-label">
          <ArrowDown :size="14" :stroke-width="2" />
          <span>{{ t('settings.downloadLimit') }}</span>
        </span>
        <div class="preset-pills">
          <button
            v-for="p in dlPresets"
            :key="p.value"
            class="pill-btn"
            :class="{ active: !isCustomDl && settings.downloadLimitKBps === p.value }"
            @click="selectDlPreset(p.value)"
          >
            {{ p.label }}
          </button>
          <button
            class="pill-btn"
            :class="{ active: isCustomDl }"
            @click="enableCustomDl"
          >
            {{ t('settings.customLimit') }}
          </button>
        </div>
        <div class="custom-input-row" v-if="isCustomDl">
          <input
            type="number"
            min="0"
            v-model="customDlInput"
            :placeholder="t('settings.customPlaceholder')"
            class="custom-input"
            @keyup.enter="applyCustomDl"
          />
          <span class="unit-label">KB/s</span>
          <button class="action-btn-sm" @click="applyCustomDl">{{ t('common.save') }}</button>
        </div>
      </div>

      <!-- Upload limit -->
      <div class="limit-row">
        <span class="limit-label">
          <ArrowUp :size="14" :stroke-width="2" />
          <span>{{ t('settings.uploadLimit') }}</span>
        </span>
        <div class="preset-pills">
          <button
            v-for="p in ulPresets"
            :key="p.value"
            class="pill-btn"
            :class="{ active: !isCustomUl && settings.uploadLimitKBps === p.value }"
            @click="selectUlPreset(p.value)"
          >
            {{ p.label }}
          </button>
          <button
            class="pill-btn"
            :class="{ active: isCustomUl }"
            @click="enableCustomUl"
          >
            {{ t('settings.customLimit') }}
          </button>
        </div>
        <div class="custom-input-row" v-if="isCustomUl">
          <input
            type="number"
            min="0"
            v-model="customUlInput"
            :placeholder="t('settings.customPlaceholder')"
            class="custom-input"
            @keyup.enter="applyCustomUl"
          />
          <span class="unit-label">KB/s</span>
          <button class="action-btn-sm" @click="applyCustomUl">{{ t('common.save') }}</button>
        </div>
      </div>
    </div>
  </section>

  <!-- 4.5 Torrent Cache Limit Section -->
  <section class="settings-card">
    <div class="card-header">
      <div class="card-icon"><Trash2 :size="18" :stroke-width="1.8" /></div>
      <div>
        <h2 class="card-title">{{ t('settings.cacheTitle') }}</h2>
        <p class="card-desc">{{ t('settings.cacheDesc') }}</p>
      </div>
    </div>

    <div class="limits-group">
      <div class="limit-row">
        <span class="limit-label">
          <span>{{ t('settings.cacheCurrent') }}: <strong>{{ formatCacheSize(cacheSizeBytes) }}</strong></span>
        </span>
        <div class="preset-pills">
          <button
            v-for="p in cachePresets"
            :key="p.value"
            class="pill-btn"
            :class="{ active: cacheLimitMB === p.value }"
            @click="selectCachePreset(p.value)"
          >
            {{ p.label }}
          </button>
          <button class="action-btn-sm" :disabled="isClearingCache" @click="handleClearCache">
            {{ t('settings.cacheClear') }}
          </button>
        </div>
        <p v-if="cacheMessage" class="card-desc" style="margin-top: 6px; color: var(--accent, #e08a44);">{{ cacheMessage }}</p>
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

.action-btn-sm:hover:not(:disabled) {
  opacity: 0.9;
}

.action-btn-sm:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
</style>
