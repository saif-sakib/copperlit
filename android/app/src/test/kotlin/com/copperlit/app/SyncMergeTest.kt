package com.copperlit.app

import com.copperlit.app.model.*
import com.copperlit.app.sync.SyncMerge
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SyncMergeTest {

    @Test
    fun syncJsonRoundTripMatchesDesktopSchemaKeys() {
        val snap = SyncSnapshot(
            schemaVersion = SYNC_SCHEMA_VERSION,
            updatedAt = "2026-12-01T10:00:00Z",
            updatedBy = "desktop-linux",
            settings = SyncSettings(
                handle = "tourist",
                trackFrom = "2025-01-01",
                indices = "C, D",
                includeContests = "Div. 2",
                excludeContests = "Div. 4",
                goalDay = 3,
                goalWeek = 12,
                goalStudyMin = 150,
                planMode = "all",
                planOrder = "oldest",
                shuffleSeed = "seed-42",
                autoSolve = true,
                importTried = true,
                triedMinRating = 1600,
                updatedAt = "2026-12-01T09:55:00Z",
            ),
            timerState = TimerState(
                kind = KIND_PROBLEM,
                key = "2050-C",
                elapsedMs = 125_000L,
                startedAt = null,
                mode = "down",
                limitMin = 45,
                rev = 7L,
                updatedAt = "2026-12-01T09:59:00Z",
                updatedBy = "desktop-linux",
            ),
            problems = listOf(
                Problem(
                    key = "2050-C",
                    contestId = 2050,
                    index = "C",
                    name = "Uninteresting Number",
                    rating = 1400,
                    contestName = "Codeforces Round 991",
                    contestDate = "2024-12-05",
                    deadline = "2026-12-03",
                    status = STATUS_DOING,
                    timeMinutes = 30,
                    source = "Codeforces",
                    tags = listOf("dp", "math"),
                    notes = "mod 9",
                    createdAt = "2026-12-01T08:00:00Z",
                    updatedAt = "2026-12-01T09:50:00Z",
                ),
            ),
            studyTopics = listOf(
                StudyTopic(
                    id = "topic:dp-1",
                    name = "Dynamic Programming",
                    category = "Algorithms",
                    color = "#38bdf8",
                    totalMinutes = 60,
                    createdAt = "2026-12-01T08:00:00Z",
                    updatedAt = "2026-12-01T09:00:00Z",
                ),
            ),
            studySessions = listOf(
                StudySession(
                    clientId = "pc-sess-1",
                    kind = KIND_PROBLEM,
                    refKey = "2050-C",
                    title = "C. Uninteresting Number",
                    category = "Codeforces",
                    color = "#f59e0b",
                    studyDate = "2026-12-01",
                    minutes = 20,
                    notes = "first pass",
                    createdAt = "2026-12-01T09:40:00Z",
                ),
            ),
            tombstones = listOf(
                Tombstone(
                    entityType = "session",
                    entityKey = "old-sess-0",
                    deletedAt = "2026-12-01T09:00:00Z",
                ),
            ),
        )

        val encoded = SyncJson.encodeSnapshot(snap)
        val root = JSONObject(encoded)
        assertTrue(root.has("schemaVersion"))
        assertTrue(root.has("studyTopics"))
        assertTrue(root.has("studySessions"))
        assertTrue(root.has("timerState"))
        assertTrue(root.has("tombstones"))

        val decoded = SyncJson.decodeSnapshot(encoded)
        assertTrue(SyncMerge.snapshotsEquivalent(snap, decoded))
        assertEquals("seed-42", decoded.settings?.shuffleSeed)
        assertEquals(7L, decoded.timerState?.rev)
        assertEquals(listOf("dp", "math"), decoded.problems.first().tags)
    }

    @Test
    fun mergeDeduplicatesSessionsAndReconcilesBaseTimeWithoutDoubleCounting() {
        val nowMs = 1_796_120_000_000L // ~2026-12-01 UTC
        val sharedSess = StudySession(
            clientId = "s-shared",
            kind = KIND_PROBLEM,
            refKey = "2050-C",
            title = "C. Test",
            category = "Codeforces",
            color = "#f59e0b",
            studyDate = "2026-12-01",
            minutes = 20,
            createdAt = "2026-12-01T08:00:00Z",
        )
        val phoneSess = StudySession(
            clientId = "and-phone-2",
            kind = KIND_PROBLEM,
            refKey = "2050-C",
            title = "C. Test",
            category = "Codeforces",
            color = "#f59e0b",
            studyDate = "2026-12-01",
            minutes = 15,
            createdAt = "2026-12-01T09:00:00Z",
        )
        val topicSess = StudySession(
            clientId = "and-topic-1",
            kind = KIND_TOPIC,
            refKey = "topic:dp",
            title = "DP",
            category = "Algorithms",
            color = "#38bdf8",
            studyDate = "2026-12-01",
            minutes = 25,
            createdAt = "2026-12-01T09:30:00Z",
        )

        // Legacy 10m base on problem + 20m shared session = 30m local; phone added 15m -> 45m total (not 30+20+15)
        val local = SyncSnapshot(
            updatedBy = "desktop-1",
            problems = listOf(
                Problem(
                    key = "2050-C",
                    contestId = 2050,
                    index = "C",
                    name = "Test",
                    rating = 1500,
                    timeMinutes = 30,
                    updatedAt = "2026-12-01T08:00:00Z",
                ),
            ),
            studyTopics = listOf(
                StudyTopic(
                    id = "topic:dp",
                    name = "DP",
                    totalMinutes = 40, // 40m legacy base on desktop
                    updatedAt = "2026-12-01T08:00:00Z",
                ),
            ),
            studySessions = listOf(sharedSess),
        )
        val remote = SyncSnapshot(
            updatedBy = "android-1",
            problems = listOf(
                Problem(
                    key = "2050-C",
                    contestId = 2050,
                    index = "C",
                    name = "Test",
                    rating = 1500,
                    timeMinutes = 35, // 20 + 15 on phone
                    updatedAt = "2026-12-01T09:05:00Z",
                ),
            ),
            studyTopics = listOf(
                StudyTopic(
                    id = "topic:dp",
                    name = "DP",
                    totalMinutes = 65, // 40 base + 25 session
                    updatedAt = "2026-12-01T09:35:00Z",
                ),
            ),
            studySessions = listOf(sharedSess, phoneSess, topicSess),
        )

        val (merged, stats) = SyncMerge.mergeSnapshots(local, remote, nowMs)
        assertEquals(3, merged.studySessions.size)
        assertEquals(2, stats.pulledSessions)
        assertEquals(35, merged.problems.first().timeMinutes) // remote winner had 0 base (35-35) + 35 merged sessions
        // Verify local winning with 10 base also doesn't double-count
        val localNewer = local.copy(
            problems = listOf(local.problems.first().copy(updatedAt = "2026-12-01T10:00:00Z")),
        )
        val (merged2, _) = SyncMerge.mergeSnapshots(localNewer, remote, nowMs)
        assertEquals(45, merged2.problems.first().timeMinutes) // 10 base + 20 + 15
        assertEquals(65, merged2.studyTopics.first().totalMinutes) // 40 base + 25
    }

    @Test
    fun mergeRespectsTombstonesAndRecreationAndTimerRev() {
        val nowMs = 1_796_120_000_000L
        val local = SyncSnapshot(
            updatedBy = "desktop-1",
            settings = SyncSettings(handle = "", goalStudyMin = 90, shuffleSeed = "local-seed", updatedAt = "2026-12-01T08:00:00Z"),
            timerState = TimerState(
                kind = KIND_TOPIC,
                key = "topic:deleted",
                rev = 3L,
                updatedAt = "2026-12-01T08:30:00Z",
                updatedBy = "desktop-1",
            ),
            studyTopics = listOf(
                StudyTopic(id = "topic:deleted", name = "Old", updatedAt = "2026-12-01T08:00:00Z"),
                StudyTopic(id = "topic:recreated", name = "Recreated Old", updatedAt = "2026-12-01T08:00:00Z"),
            ),
            problems = listOf(
                Problem(
                    key = "2051-D",
                    contestId = 2051,
                    index = "D",
                    name = "Counting Pairs",
                    rating = 1600,
                    notes = "two pointers",
                    deadline = "2026-12-04",
                    updatedAt = "2026-12-01T08:00:00Z",
                ),
            ),
            studySessions = listOf(
                StudySession(clientId = "s-del", kind = KIND_TOPIC, refKey = "topic:deleted", studyDate = "2026-12-01", minutes = 20),
            ),
        )

        val remote = SyncSnapshot(
            updatedBy = "android-1",
            settings = SyncSettings(handle = "coder", goalStudyMin = 150, shuffleSeed = "", updatedAt = "2026-12-01T09:00:00Z"),
            timerState = TimerState(
                kind = KIND_PROBLEM,
                key = "2051-D",
                elapsedMs = 60_000L,
                rev = 5L,
                updatedAt = "2026-12-01T09:10:00Z",
                updatedBy = "android-1",
            ),
            studyTopics = listOf(
                StudyTopic(id = "topic:recreated", name = "Recreated New", updatedAt = "2026-12-01T10:00:00Z"),
            ),
            problems = listOf(
                Problem(
                    key = "2051-D",
                    contestId = 2051,
                    index = "D",
                    name = "Problem D",
                    rating = 0,
                    status = STATUS_SOLVED,
                    solvedAt = "2026-12-01T09:15:00Z",
                    updatedAt = "2026-12-01T09:15:00Z",
                ),
            ),
            tombstones = listOf(
                Tombstone(entityType = "topic", entityKey = "topic:deleted", deletedAt = "2026-12-01T09:00:00Z"),
                Tombstone(entityType = "topic", entityKey = "topic:recreated", deletedAt = "2026-12-01T09:00:00Z"),
                Tombstone(entityType = "session", entityKey = "s-del", deletedAt = "2026-12-01T09:00:00Z"),
            ),
        )

        val (merged, stats) = SyncMerge.mergeSnapshots(local, remote, nowMs)
        assertEquals(listOf("topic:recreated"), merged.studyTopics.map { it.id })
        assertEquals("Recreated New", merged.studyTopics.first().name)
        assertTrue(merged.studySessions.isEmpty())
        assertTrue(stats.deletedItems >= 2)

        val mergedProb = merged.problems.first()
        assertEquals(STATUS_SOLVED, mergedProb.status)
        assertEquals("Counting Pairs", mergedProb.name)
        assertEquals(1600, mergedProb.rating)
        assertEquals("two pointers", mergedProb.notes)
        assertEquals("2026-12-04", mergedProb.deadline)

        assertEquals("coder", merged.settings?.handle)
        assertEquals(150, merged.settings?.goalStudyMin)
        assertEquals("local-seed", merged.settings?.shuffleSeed)

        assertNotNull(merged.timerState)
        assertEquals(KIND_PROBLEM, merged.timerState?.kind)
        assertEquals("2051-D", merged.timerState?.key)
        assertEquals(5L, merged.timerState?.rev)

        // If timer pointed to a deleted topic and no valid timer wins, timer resets to null
        val orphanTimerOnly = SyncMerge.mergeSnapshots(
            local.copy(timerState = local.timerState?.copy(rev = 99L)),
            remote.copy(timerState = null),
            nowMs,
        ).first
        assertNull(orphanTimerOnly.timerState)
        assertFalse(SyncMerge.snapshotsEquivalent(local, merged))
    }
}
