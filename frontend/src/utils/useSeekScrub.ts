import { computed, onUnmounted, ref } from 'vue'

interface SeekScrubOptions {
  barSelector: string
  getDuration: () => number
  getPosition: () => number
  onCommitSeek: (seconds: number) => void
}

/**
 * Provides click-and-drag scrubbing for a timeline progress bar without
 * spamming backend seek calls during pointer movement.
 */
export function useSeekScrub(options: SeekScrubOptions) {
  const isScrubbing = ref(false)
  const scrubTime = ref<number | null>(null)

  let activeBarEl: HTMLElement | null = null
  let activePointerId: number | null = null
  let cleanupFns: (() => void) | null = null

  function cleanupListeners() {
    if (cleanupFns) {
      cleanupFns()
      cleanupFns = null
    }
  }

  function calcTimeFromClientX(clientX: number): number | null {
    const duration = options.getDuration()
    if (!duration || !activeBarEl) return null
    const rect = activeBarEl.getBoundingClientRect()
    if (rect.width <= 0) return null
    const clampedX = Math.min(rect.width, Math.max(0, clientX - rect.left))
    return (clampedX / rect.width) * duration
  }

  function onSeekPointerDown(e: PointerEvent) {
    if (e.button !== 0) return
    const duration = options.getDuration()
    if (!duration) return

    const container = e.currentTarget as HTMLElement | null
    const bar = container?.querySelector(options.barSelector) as HTMLElement | null
    if (!bar) return

    e.preventDefault()
    cleanupListeners()

    activeBarEl = bar
    activePointerId = e.pointerId
    isScrubbing.value = true

    const initialTime = calcTimeFromClientX(e.clientX)
    if (initialTime !== null) {
      scrubTime.value = initialTime
    }

    const onMove = (ev: PointerEvent) => {
      if (activePointerId !== null && ev.pointerId !== activePointerId) return
      const nextTime = calcTimeFromClientX(ev.clientX)
      if (nextTime !== null) {
        scrubTime.value = nextTime
      }
    }

    const finish = (ev: PointerEvent, commit: boolean) => {
      if (activePointerId !== null && ev.pointerId !== activePointerId) return
      const finalTime = commit ? (calcTimeFromClientX(ev.clientX) ?? scrubTime.value) : null
      cleanupListeners()
      activeBarEl = null
      activePointerId = null
      isScrubbing.value = false
      scrubTime.value = null
      if (commit && finalTime !== null) {
        options.onCommitSeek(finalTime)
      }
    }

    const onUp = (ev: PointerEvent) => finish(ev, true)
    const onCancel = (ev: PointerEvent) => finish(ev, false)

    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onCancel)
    cleanupFns = () => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onCancel)
    }
  }

  const displayPositionSec = computed(() => {
    if (isScrubbing.value && scrubTime.value !== null) {
      return scrubTime.value
    }
    return options.getPosition() || 0
  })

  const progressPercent = computed(() => {
    const duration = options.getDuration()
    if (!duration) return 0
    return Math.min(100, Math.max(0, (displayPositionSec.value / duration) * 100))
  })

  onUnmounted(() => {
    cleanupListeners()
  })

  return {
    isScrubbing,
    displayPositionSec,
    progressPercent,
    onSeekPointerDown,
  }
}
