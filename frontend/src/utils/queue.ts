import type { QueueTrack } from '../store/player'

interface QueuePlayer {
  addToQueue: (track: QueueTrack) => boolean
  playNextInQueue: (track: QueueTrack) => boolean
}

interface QueueDialog {
  toast: (message: string, type?: 'info' | 'success' | 'warning' | 'error') => void
}

/**
 * Adds a track to the end of the desktop playback queue and shows localized feedback.
 */
export function enqueueTrackWithToast(
  player: QueuePlayer,
  dialog: QueueDialog,
  t: (key: string) => string,
  track: QueueTrack
): boolean {
  const added = player.addToQueue(track)
  dialog.toast(
    added ? t('player.toastAddedToQueue') : t('player.toastAlreadyInQueue'),
    added ? 'success' : 'info'
  )
  return added
}

/**
 * Inserts a track immediately after the currently playing track and shows localized feedback.
 */
export function playNextWithToast(
  player: QueuePlayer,
  dialog: QueueDialog,
  t: (key: string) => string,
  track: QueueTrack
): boolean {
  const added = player.playNextInQueue(track)
  dialog.toast(
    added ? t('player.toastPlayNext') : t('player.toastAlreadyInQueue'),
    added ? 'success' : 'info'
  )
  return added
}
