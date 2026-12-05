package com.miffle.posluchac.ui

import android.content.Context
import android.os.Build
import android.os.VibrationEffect
import android.os.Vibrator
import android.os.VibratorManager

/**
 * Provides distinct tactile vibration patterns for different player actions.
 */
object Haptics {
    @Suppress("DEPRECATION")
    private fun vibrator(context: Context): Vibrator? {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            val vm = context.getSystemService(Context.VIBRATOR_MANAGER_SERVICE) as? VibratorManager
            vm?.defaultVibrator
        } else {
            context.getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator
        }
    }

    private fun vibratePattern(context: Context, timings: LongArray, amplitudes: IntArray) {
        val v = vibrator(context) ?: return
        if (!v.hasVibrator()) return
        runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                v.vibrate(VibrationEffect.createWaveform(timings, amplitudes, -1))
            } else {
                v.vibrate(timings, -1)
            }
        }
    }

    private fun vibrateOnce(context: Context, durationMs: Long, amplitude: Int = 120) {
        val v = vibrator(context) ?: return
        if (!v.hasVibrator()) return
        runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                v.vibrate(VibrationEffect.createOneShot(durationMs, amplitude))
            } else {
                @Suppress("DEPRECATION")
                v.vibrate(durationMs)
            }
        }
    }

    /** Crisp heartbeat double-pulse when adding to favourites; soft tap when removing. */
    fun favourite(context: Context, added: Boolean) {
        if (added) {
            vibratePattern(context, longArrayOf(0, 18, 45, 28), intArrayOf(0, 130, 0, 210))
        } else {
            vibrateOnce(context, 14L, 90)
        }
    }

    /** Light rising double-tap when queuing a track; brief warning buzz if already queued. */
    fun queue(context: Context, added: Boolean) {
        if (added) {
            vibratePattern(context, longArrayOf(0, 14, 30, 18), intArrayOf(0, 110, 0, 170))
        } else {
            vibratePattern(context, longArrayOf(0, 25, 35, 25), intArrayOf(0, 150, 0, 150))
        }
    }

    /** Subtle crisp click for transport controls (play/pause/next/prev). */
    fun click(context: Context) {
        vibrateOnce(context, 12L, 100)
    }

    /** Light 10% threshold tick indicating swipe/drag is armed. */
    fun threshold(context: Context) {
        vibrateOnce(context, 8L, 85)
    }
}
