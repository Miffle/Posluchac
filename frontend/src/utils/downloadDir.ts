import type { useSettingsStore } from '../store/settings'
import type { useDialogStore } from '../store/dialog'

/**
 * Opens the native folder picker for the download directory, asks whether to move
 * already-downloaded music if a different folder was chosen, and updates settings.
 */
export async function promptAndChangeDownloadDir(
  settings: ReturnType<typeof useSettingsStore>,
  dialog: ReturnType<typeof useDialogStore>,
  t: (key: string, params?: Record<string, string | number>) => string
): Promise<boolean> {
  const picked = await settings.pickDownloadDir(t('settings.chooseDownloadDirTitle'))
  if (!picked) return false

  let moveExisting = false
  if (settings.downloadDir && picked.toLowerCase() !== settings.downloadDir.toLowerCase()) {
    const choice = await dialog.choice({
      title: t('settings.moveMusicTitle'),
      message: t('settings.moveMusicMsg', { path: picked }),
      options: [
        { label: t('settings.moveMusicNewOnly'), value: 'new_only', primary: true },
        { label: t('settings.moveMusicConfirm'), value: 'move_existing' }
      ]
    })
    if (!choice) return false
    moveExisting = choice === 'move_existing'
  }

  await settings.applyDownloadDir(picked, moveExisting)
  dialog.toast(t('settings.downloadDirUpdated'), 'success')
  return true
}
