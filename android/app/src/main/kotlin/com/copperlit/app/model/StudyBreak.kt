package com.copperlit.app.model

import java.time.Instant
import java.time.ZoneId

internal data class ActiveBreak(
    val id: Long,
    val startedAtMs: Long,
    val resumeRevision: Long?,
    val resumeDevice: String,
) {
    fun canResume(timer: TimerState): Boolean =
        resumeRevision != null && timer.key.isNotBlank() && timer.startedAt == null &&
            timer.rev == resumeRevision && timer.updatedBy == resumeDevice
}

data class BreakTotals(val count: Int = 0, val durationMs: Long = 0L)

internal data class BreakDay(val startMs: Long, val endMs: Long, val zone: ZoneId) {
    fun includeActive(totals: BreakTotals, startedAtMs: Long?, nowMs: Long): BreakTotals {
        if (startedAtMs == null) return totals
        val start = maxOf(startMs, startedAtMs)
        if (start >= endMs || start > nowMs) return totals
        return BreakTotals(totals.count + 1, totals.durationMs + minOf(nowMs, endMs) - start)
    }

    companion object {
        fun at(nowMs: Long, zone: ZoneId): BreakDay {
            val date = Instant.ofEpochMilli(nowMs).atZone(zone).toLocalDate()
            return BreakDay(
                date.atStartOfDay(zone).toInstant().toEpochMilli(),
                date.plusDays(1).atStartOfDay(zone).toInstant().toEpochMilli(),
                zone,
            )
        }
    }
}
