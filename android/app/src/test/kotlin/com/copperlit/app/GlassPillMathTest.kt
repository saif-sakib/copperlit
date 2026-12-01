package com.copperlit.app

import com.copperlit.app.model.KIND_TOPIC
import com.copperlit.app.model.TimerSnapshot
import com.copperlit.app.timer.GlassPillOverlay
import com.copperlit.app.timer.TimerService
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class GlassPillMathTest {

    @Test
    fun punchHoleCameraPositionsWorkAndAutoFlip() {
        val w = 1080
        val h = 2400
        val pillW = 220
        val pillH = 72
        val gap = 16
        val margin = 20

        // Centered punch-hole camera (x: 500..580, y: 12..84)
        val rightCentered = GlassPillOverlay.computePillPosition(
            preset = GlassPillOverlay.POS_RIGHT_CAMERA,
            screenW = w, screenH = h, pillW = pillW, pillH = pillH,
            cutoutLeft = 500, cutoutTop = 12, cutoutRight = 580, cutoutBottom = 84,
            hasCutout = true, safeInsetTop = 96, gapPx = gap, edgeMarginPx = margin,
            customX = -1, customY = -1,
        )
        assertEquals(580 + gap, rightCentered.first)
        assertEquals(48 - pillH / 2, rightCentered.second)

        val leftCentered = GlassPillOverlay.computePillPosition(
            preset = GlassPillOverlay.POS_LEFT_CAMERA,
            screenW = w, screenH = h, pillW = pillW, pillH = pillH,
            cutoutLeft = 500, cutoutTop = 12, cutoutRight = 580, cutoutBottom = 84,
            hasCutout = true, safeInsetTop = 96, gapPx = gap, edgeMarginPx = margin,
            customX = -1, customY = -1,
        )
        assertEquals(500 - gap - pillW, leftCentered.first)
        assertEquals(48 - pillH / 2, leftCentered.second)

        // Right-edge camera forces right_camera preset to flip safely left
        val flipLeft = GlassPillOverlay.computePillPosition(
            preset = GlassPillOverlay.POS_RIGHT_CAMERA,
            screenW = w, screenH = h, pillW = pillW, pillH = pillH,
            cutoutLeft = 940, cutoutTop = 12, cutoutRight = 1040, cutoutBottom = 84,
            hasCutout = true, safeInsetTop = 96, gapPx = gap, edgeMarginPx = margin,
            customX = -1, customY = -1,
        )
        assertEquals(940 - gap - pillW, flipLeft.first)

        // Left-edge camera forces left_camera preset to flip safely right
        val flipRight = GlassPillOverlay.computePillPosition(
            preset = GlassPillOverlay.POS_LEFT_CAMERA,
            screenW = w, screenH = h, pillW = pillW, pillH = pillH,
            cutoutLeft = 24, cutoutTop = 12, cutoutRight = 104, cutoutBottom = 84,
            hasCutout = true, safeInsetTop = 96, gapPx = gap, edgeMarginPx = margin,
            customX = -1, customY = -1,
        )
        assertEquals(104 + gap, flipRight.first)

        // Below camera centers horizontally below safeInsetTop
        val below = GlassPillOverlay.computePillPosition(
            preset = GlassPillOverlay.POS_BELOW_CAMERA,
            screenW = w, screenH = h, pillW = pillW, pillH = pillH,
            cutoutLeft = 500, cutoutTop = 12, cutoutRight = 580, cutoutBottom = 84,
            hasCutout = true, safeInsetTop = 96, gapPx = gap, edgeMarginPx = margin,
            customX = -1, customY = -1,
        )
        assertEquals((w - pillW) / 2, below.first)
        assertEquals(96 + gap, below.second)

        // No cutout fallback stays within screen bounds
        val noCutout = GlassPillOverlay.computePillPosition(
            preset = GlassPillOverlay.POS_RIGHT_CAMERA,
            screenW = w, screenH = h, pillW = pillW, pillH = pillH,
            cutoutLeft = 0, cutoutTop = 0, cutoutRight = 0, cutoutBottom = 0,
            hasCutout = false, safeInsetTop = 80, gapPx = gap, edgeMarginPx = margin,
            customX = -1, customY = -1,
        )
        assertTrue(noCutout.first >= margin && noCutout.first + pillW <= w - margin)
    }

    @Test
    fun chronometerBaseHandlesStopwatchCountdownAndOvertime() {
        val now = 1_700_000_000_000L

        // Stopwatch: counts UP -> base is now - elapsed
        val upSnap = TimerSnapshot(
            kind = KIND_TOPIC, key = "t", mode = "up", running = true,
            displayMs = 125_000L, overtime = false,
        )
        assertEquals(now - 125_000L, TimerService.computeChronometerBase(upSnap, now))

        // Countdown active: counts DOWN -> base is now + remaining
        val downSnap = TimerSnapshot(
            kind = KIND_TOPIC, key = "t", mode = "down", running = true,
            displayMs = 300_000L, overtime = false,
        )
        assertEquals(now + 300_000L, TimerService.computeChronometerBase(downSnap, now))

        // Countdown overtime: counts UP past zero -> base is now - overtimeElapsed
        val overSnap = TimerSnapshot(
            kind = KIND_TOPIC, key = "t", mode = "down", running = true,
            displayMs = 45_000L, overtime = true,
        )
        assertEquals(now - 45_000L, TimerService.computeChronometerBase(overSnap, now))
    }
}
