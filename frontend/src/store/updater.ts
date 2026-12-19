import { defineStore } from 'pinia'
import { ref } from 'vue'
import { useI18n } from '../i18n'
import { CheckForUpdates, ApplyUpdate, OpenExternalURL, GetAppVersion } from '../../wailsjs/go/main/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { updater } from '../../wailsjs/go/models'

export interface UpdateProgress {
  stage: 'probing' | 'downloading' | 'extracting' | 'applying'
  source: string
  downloaded: number
  total: number
  percent: number
  speedBps: number
}

export const useUpdaterStore = defineStore('updater', () => {
  const { t } = useI18n()
  const currentVersion = ref('')
  const updateInfo = ref<updater.UpdateInfo | null>(null)
  const isChecking = ref(false)
  const isUpdating = ref(false)
  const progress = ref<UpdateProgress | null>(null)
  const showModal = ref(false)
  const error = ref<string | null>(null)
  const statusMessage = ref<string | null>(null)
  let progressSubscribed = false

  function subscribeProgress() {
    if (progressSubscribed) return
    progressSubscribed = true
    try {
      EventsOn('updater:progress', (data: UpdateProgress) => {
        progress.value = data
      })
    } catch { /* ignore outside Wails runtime */ }
  }

  async function init() {
    subscribeProgress()
    try {
      currentVersion.value = await GetAppVersion()
    } catch { /* ignore */ }
    // Auto check silently in background after 3 seconds
    setTimeout(() => {
      check(false)
    }, 3000)
  }

  async function check(manual = true) {
    if (isChecking.value) return
    isChecking.value = true
    error.value = null
    try {
      const res = await CheckForUpdates()
      updateInfo.value = res
      if (res && res.hasUpdate) {
        if (manual) {
          showModal.value = true
        }
      } else if (manual) {
        statusMessage.value = t('updater.latestVersion')
        setTimeout(() => { statusMessage.value = null }, 3500)
      }
    } catch (e: any) {
      if (manual) {
        error.value = t('updater.checkError', { err: e?.message || e })
        setTimeout(() => { error.value = null }, 4000)
      }
    } finally {
      isChecking.value = false
    }
  }

  async function apply() {
    if (!updateInfo.value?.downloadUrl) return
    subscribeProgress()
    isUpdating.value = true
    progress.value = {
      stage: 'probing',
      source: 'GitHub',
      downloaded: 0,
      total: updateInfo.value.assetSize || 0,
      percent: 0,
      speedBps: 0,
    }
    error.value = null
    try {
      await ApplyUpdate(updateInfo.value.downloadUrl)
    } catch (e: any) {
      isUpdating.value = false
      progress.value = null
      error.value = t('updater.applyError', { err: e?.message || e })
    }
  }

  async function openRelease() {
    if (updateInfo.value?.releaseUrl) {
      await OpenExternalURL(updateInfo.value.releaseUrl)
    }
  }

  return {
    currentVersion,
    updateInfo,
    isChecking,
    isUpdating,
    progress,
    showModal,
    error,
    statusMessage,
    init,
    check,
    apply,
    openRelease,
  }
})
