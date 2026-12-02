package com.copperlit.app

import com.copperlit.app.model.TimeFmt
import java.time.LocalDate
import org.junit.Assert.assertEquals
import org.junit.Test

class TimeFmtAndUiTest {

    @Test
    fun formatRelativeDateFormatsTodayYesterdayTomorrowAndOlderDates() {
        val today = LocalDate.of(2026, 12, 2)
        assertEquals("Today", TimeFmt.formatRelativeDate("2026-12-02", today))
        assertEquals("Yesterday", TimeFmt.formatRelativeDate("2026-12-01", today))
        assertEquals("Tomorrow", TimeFmt.formatRelativeDate("2026-12-03", today))
        assertEquals(TimeFmt.formatDueShort("2026-11-28"), TimeFmt.formatRelativeDate("2026-11-28", today))
        assertEquals("", TimeFmt.formatRelativeDate("   ", today))
        assertEquals("not-a-date", TimeFmt.formatRelativeDate(" not-a-date ", today))
    }
}
