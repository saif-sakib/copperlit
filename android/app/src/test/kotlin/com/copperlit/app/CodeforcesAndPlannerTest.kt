package com.copperlit.app

import com.copperlit.app.cf.CodeforcesClient
import com.copperlit.app.cf.CfContest
import com.copperlit.app.cf.CodeforcesSyncService
import com.copperlit.app.cf.ProblemPlanner
import com.copperlit.app.model.*
import com.copperlit.app.sync.LanClient
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate

class CodeforcesAndPlannerTest {

    @Test
    fun shuffleValueMatchesGoFnv1aMurmur3() {
        assertEquals(0.4763692491687834, ProblemPlanner.shuffleValue("seed-1|2042#C"), 1e-12)
        assertEquals(0.4836476023774594, ProblemPlanner.shuffleValue("seed-1|2042#D"), 1e-12)
        assertEquals(0.19480683584697545, ProblemPlanner.shuffleValue("abc|100#A"), 1e-12)
    }

    @Test
    fun planDeadlinesRespectsModesCapacityAndPriority() {
        val today = LocalDate.of(2026, 11, 27)
        val cfg = SyncSettings(goalDay = 2, planOrder = PLAN_ORDER_NEWEST)
        val problems = listOf(
            Problem(key = "100#C", rating = 1500, contestDate = "2026-11-01", deadline = "2026-11-28", status = STATUS_TODO, deadlineAuto = true),
            Problem(key = "100#D", rating = 1800, contestDate = "2026-11-01", deadline = "2026-11-28", status = STATUS_TODO, deadlineAuto = true),
            Problem(key = "101#C", rating = 1600, contestDate = "2026-11-10", deadline = "", status = STATUS_DOING),
            Problem(key = "101#D", rating = 1900, contestDate = "2026-11-10", deadline = "", status = STATUS_TODO),
            Problem(key = "99#C", rating = 1400, contestDate = "2026-10-20", deadline = "2026-11-20", status = STATUS_SOLVED),
        )

        // NEW: 2026-11-28 already has 2 problems -> new items start on 2026-11-29
        val newOnly = ProblemPlanner.planDeadlines(problems, cfg, "", ProblemPlanner.ScheduleMode.NEW, today)
        assertEquals(2, newOnly.size)
        assertEquals("2026-11-29", newOnly["101#C"])
        assertEquals("2026-11-29", newOnly["101#D"])
        assertNull(newOnly["99#C"])

        // ALL: In Progress + newest contest move to tomorrow 2026-11-28; older move to 2026-11-29
        val replanAll = ProblemPlanner.planDeadlines(problems, cfg, "", ProblemPlanner.ScheduleMode.ALL, today)
        assertEquals(4, replanAll.size)
        assertEquals("2026-11-28", replanAll["101#C"])
        assertEquals("2026-11-28", replanAll["101#D"])
        assertEquals("2026-11-29", replanAll["100#C"])
        assertEquals("2026-11-29", replanAll["100#D"])

        // REFILL when tomorrow is empty pulls future deadlineAuto rows earlier, preserving manual dates
        val gapProblems = listOf(
            Problem(key = "200#C", rating = 1500, contestDate = "2026-11-05", deadline = "2026-11-30", status = STATUS_TODO, deadlineAuto = true),
            Problem(key = "201#C", rating = 1500, contestDate = "2026-11-06", deadline = "2026-11-29", status = STATUS_TODO, deadlineAuto = false),
        )
        val refill = ProblemPlanner.planDeadlines(gapProblems, cfg, "", ProblemPlanner.ScheduleMode.REFILL, today)
        assertEquals("2026-11-28", refill["200#C"])
        assertNull(refill["201#C"])
    }

    @Test
    fun parseProblemInputAndContestFilterAndSiblingsWork() {
        assertEquals(2050 to "C", CodeforcesClient.parseProblemInput("2050C"))
        assertEquals(2050 to "D1", CodeforcesClient.parseProblemInput("2050#d1"))
        assertEquals(1999 to "G2", CodeforcesClient.parseProblemInput("https://codeforces.com/contest/1999/problem/G2"))
        assertEquals(2042 to "B", CodeforcesClient.parseProblemInput("https://codeforces.com/problemset/problem/2042/B"))
        assertNull(CodeforcesClient.parseProblemInput("not-a-problem"))

        val inc = listOf("Div. 2", "Educational")
        val exc = listOf("Div. 3", "Div. 4")
        assertTrue(CodeforcesClient.contestMatches("Codeforces Round 990 (Div. 2)", inc, exc))
        assertFalse(CodeforcesClient.contestMatches("Codeforces Round 990 (Div. 2, Div. 3)", inc, exc))
        assertFalse(CodeforcesClient.contestMatches("Codeforces Round 991 (Div. 3)", inc, exc))

        val contests = listOf(
            CfContest(2040, "Codeforces Round 990 (Div. 1)", "CF", "FINISHED", 7200L, 1730000000L),
            CfContest(2041, "Codeforces Round 990 (Div. 2)", "CF", "FINISHED", 7200L, 1730000000L),
            CfContest(2050, "Unpaired Round (Div. 2)", "CF", "FINISHED", 7200L, 1730000000L),
        )
        val siblings = CodeforcesSyncService.findSiblingContests(contests)
        assertEquals(2041, siblings[2040])
        assertEquals(2040, siblings[2041])
        assertNull(siblings[2050])

        val acByName = mapOf("cool problem" to listOf(CodeforcesSyncService.Companion.AcEntry(2040, 1730001234L)))
        val rowDiv2 = Problem(key = "2041#C", contestId = 2041, index = "C", name = "Cool Problem")
        assertEquals(1730001234L, CodeforcesSyncService.lookupCfAc(rowDiv2, emptyMap(), acByName, siblings))
    }

    @Test
    fun parseLanPairUrlExtractsBaseAndToken() {
        val parsed = LanClient.parsePairInput("http://192.168.1.42:18421/?token=abc123xyz999")
        assertEquals("http://192.168.1.42:18421" to "ABC123XYZ999", parsed)
    }
}
