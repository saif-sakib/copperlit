package com.copperlit.app

import com.copperlit.app.model.ActiveBreak
import com.copperlit.app.model.BreakDay
import com.copperlit.app.model.BreakTotals
import com.copperlit.app.model.TimerSnapshot
import com.copperlit.app.model.TimerState
import java.time.Instant
import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class StudyBreakTest {
    @Test
    fun onlyTheStudyTimerPausedByTheBreakResumesAutomatically() {
        val paused = TimerState(key = "topic:backend", elapsedMs = 240_000L, rev = 5L, updatedBy = "phone")
        val active = ActiveBreak(id = 1L, startedAtMs = 50_000L, resumeRevision = 5L, resumeDevice = "phone")
        assertTrue(active.canResume(paused))
        assertFalse(active.canResume(paused.copy(rev = 6L, updatedBy = "desktop")))
        assertFalse(active.canResume(paused.copy(updatedBy = "desktop")))
        assertFalse(active.canResume(paused.copy(startedAt = 60_000L)))
        assertFalse(active.copy(resumeRevision = null).canResume(paused))
    }

    @Test
    fun breakTotalsOnlyIncludeThePartOfAnActiveBreakInTheCurrentDay() {
        val now = Instant.parse("2025-01-02T00:00:05Z").toEpochMilli()
        val day = BreakDay.at(now, ZoneId.of("UTC"))
        val prior = BreakTotals(count = 2, durationMs = 120_000L)
        assertEquals(BreakTotals(3, 125_000L), day.includeActive(prior, now - 35_000L, now))
        assertEquals(prior, day.includeActive(prior, null, now))
    }

    @Test
    fun displayedBreakClockDoesNotChangeTheRecordedStudyTime() {
        val snap = TimerSnapshot(clockText = "04:00", totalMs = 240_000L, breakElapsedMs = 21_000L)
        assertEquals("00:21", snap.visibleClockText)
        assertEquals(240_000L, snap.totalMs)
        assertEquals("04:00", snap.copy(breakElapsedMs = null).visibleClockText)
    }
}
