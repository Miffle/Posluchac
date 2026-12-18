package com.miffle.posluchac.data

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AppUpdaterTest {

    @Test
    fun isNewerVersion_betaNewerThanPreviousStable() {
        assertTrue(AppUpdater.isNewerVersion("1.8.2-beta.1", "1.8.1"))
    }

    @Test
    fun isNewerVersion_higherBetaNewerThanLowerBeta() {
        assertTrue(AppUpdater.isNewerVersion("1.8.2-beta.2", "1.8.2-beta.1"))
    }

    @Test
    fun isNewerVersion_stableNewerThanBeta() {
        assertTrue(AppUpdater.isNewerVersion("1.8.2", "1.8.2-beta.1"))
    }

    @Test
    fun isNewerVersion_betaNotNewerThanSameStable() {
        assertFalse(AppUpdater.isNewerVersion("1.8.2-beta.1", "1.8.2"))
    }

    @Test
    fun isNewerVersion_sameStableNotNewer() {
        assertFalse(AppUpdater.isNewerVersion("1.8.2", "1.8.2"))
    }

    @Test
    fun isNewerVersion_rcNewerThanBeta() {
        assertTrue(AppUpdater.isNewerVersion("1.9.0-rc.1", "1.9.0-beta.5"))
    }
}
