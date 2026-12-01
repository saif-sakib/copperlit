package com.copperlit.app

import com.copperlit.app.model.TimerSnapshot
import com.copperlit.app.timer.GlassPillLayout
import com.copperlit.app.timer.GlassPillOverlay
import com.copperlit.app.timer.PillBounds
import com.copperlit.app.timer.PillDisplay
import com.copperlit.app.timer.PillPoint
import com.copperlit.app.timer.TimerService
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class GlassPillMathTest {
    private val display = PillDisplay(PillBounds(0, 100, 1080, 2330), cameraCenterX = 567)

    @Test
    fun defaultPositionIsBelowTheCameraOrCenteredOnACutoutFreeDisplay() {
        assertEquals(PillPoint(457, 116), position(display))
        assertEquals(PillPoint(430, 116), position(display.copy(cameraCenterX = null)))
        assertEquals(PillPoint(20, 116), position(display.copy(cameraCenterX = 60)))
    }

    @Test
    fun dragPositionIsPreservedAndClampedToSafeScreenBounds() {
        assertEquals(PillPoint(35, 1200), position(display, PillPoint(35, 1200)))
        val landscape = PillDisplay(PillBounds(100, 52, 2320, 1040), cameraCenterX = null)
        assertEquals(PillPoint(120, 948), position(landscape, PillPoint(35, 1200)))
        assertEquals(PillPoint(2080, 948), position(landscape, PillPoint(2500, 1800)))
    }

    @Test
    fun breakClockIsVisibleEvenWithoutAStudyTargetAndPausedVisibilityIsOptional() {
        assertTrue(GlassPillOverlay.shouldShowPill(true, false, "", false, 0L, true, true))
        assertFalse(GlassPillOverlay.shouldShowPill(true, false, "", false, 0L, true, false))
        assertTrue(GlassPillOverlay.shouldShowPill(true, true, "t", false, 12_000L, false, true))
        assertFalse(GlassPillOverlay.shouldShowPill(true, true, "t", false, 0L, false, true))
        assertFalse(GlassPillOverlay.shouldShowPill(true, false, "t", false, 12_000L, false, true))
        assertTrue(GlassPillOverlay.shouldShowPill(true, false, "t", true, 0L, false, true))
    }

    @Test
    fun chronometerCountsUpForBreakEvenIfStudyWasInCountdownMode() {
        val now = 1_700_000_000_000L
        val down = TimerSnapshot(mode = "down", displayMs = 300_000L)
        assertEquals(now + 300_000L, TimerService.computeChronometerBase(down, now))
        assertEquals(now - 300_000L, TimerService.computeChronometerBase(down.copy(overtime = true), now))
        assertEquals(now - 300_000L, TimerService.computeChronometerBase(down.copy(mode = "up"), now))
        assertEquals(now - 21_000L, TimerService.computeChronometerBase(down.copy(breakElapsedMs = 21_000L), now))
    }

    private fun position(screen: PillDisplay, custom: PillPoint? = null): PillPoint =
        GlassPillLayout.position(screen, width = 220, height = 72, edge = 20, gap = 16, draggedPosition = custom)
}
