package com.copperlit.app.sync

import com.copperlit.app.model.*
import java.util.concurrent.TimeUnit
import kotlin.math.max

/**
 * Deterministic multi-device merge matching desktop/internal/cloudsync/merge.go so
 * Copperlit Desktop and Android converge to identical state across Google Drive or JSON backups.
 */
object SyncMerge {
    private val tombstoneRetentionMs = TimeUnit.DAYS.toMillis(180)

    fun compareIso(aRaw: String, bRaw: String): Int {
        val a = aRaw.trim()
        val b = bRaw.trim()
        if (a == b) return 0
        if (a.isEmpty()) return -1
        if (b.isEmpty()) return 1
        val ta = TimeFmt.parseInstantMs(a)
        val tb = TimeFmt.parseInstantMs(b)
        if (ta != null && tb != null) {
            return ta.compareTo(tb)
        }
        return a.compareTo(b)
    }

    fun earliestIso(aRaw: String, bRaw: String): String {
        val a = aRaw.trim()
        val b = bRaw.trim()
        if (a.isEmpty()) return b
        if (b.isEmpty()) return a
        val cmp = compareIso(b, a)
        return if (cmp < 0 || (cmp == 0 && b < a)) b else a
    }

    fun sessionMergeKey(s: StudySession): String {
        val cid = s.clientId.trim()
        if (cid.isNotEmpty()) return cid
        return "fb|${s.kind}|${s.refKey}|${s.studyDate}|${s.minutes}|${s.createdAt}"
    }

    private fun tombstoneKey(type: String, key: String) = "$type\u0000$key"

    fun mergeSnapshots(local: SyncSnapshot, remote: SyncSnapshot, nowMs: Long): Pair<SyncSnapshot, MergeStats> {
        var stats = MergeStats()
        val cutoffMs = nowMs - tombstoneRetentionMs

        // 1. Merge & prune tombstones
        val tombMap = LinkedHashMap<String, Tombstone>()
        fun addTomb(tb: Tombstone) {
            if (tb.entityType.isEmpty() || tb.entityKey.isEmpty()) return
            val ts = TimeFmt.parseInstantMs(tb.deletedAt)
            if (ts != null && ts < cutoffMs) return
            val mk = tombstoneKey(tb.entityType, tb.entityKey)
            val prev = tombMap[mk]
            if (prev == null || compareIso(tb.deletedAt, prev.deletedAt) > 0) {
                tombMap[mk] = tb
            }
        }
        local.tombstones.forEach(::addTomb)
        remote.tombstones.forEach(::addTomb)

        // Track per-entity sums BEFORE applying session tombstones
        val localProbSess = HashMap<String, Int>()
        val localTopicSess = HashMap<String, Int>()
        val localSessSeen = HashSet<String>()
        for (s in local.studySessions) {
            if (s.minutes <= 0) continue
            localSessSeen.add(sessionMergeKey(s))
            if (s.refKey.isNotEmpty()) {
                if (s.kind == KIND_TOPIC) {
                    localTopicSess[s.refKey] = (localTopicSess[s.refKey] ?: 0) + s.minutes
                } else {
                    localProbSess[s.refKey] = (localProbSess[s.refKey] ?: 0) + s.minutes
                }
            }
        }

        val remoteProbSess = HashMap<String, Int>()
        val remoteTopicSess = HashMap<String, Int>()
        for (s in remote.studySessions) {
            if (s.minutes <= 0 || s.refKey.isEmpty()) continue
            if (s.kind == KIND_TOPIC) {
                remoteTopicSess[s.refKey] = (remoteTopicSess[s.refKey] ?: 0) + s.minutes
            } else {
                remoteProbSess[s.refKey] = (remoteProbSess[s.refKey] ?: 0) + s.minutes
            }
        }

        // 2. Merge StudySessions
        val sessMap = LinkedHashMap<String, StudySession>()
        for (s in local.studySessions) {
            if (s.minutes <= 0) continue
            val mk = sessionMergeKey(s)
            if (tombMap.containsKey(tombstoneKey("session", mk))) {
                stats = stats.copy(deletedItems = stats.deletedItems + 1)
                continue
            }
            sessMap[mk] = s
        }
        for (s in remote.studySessions) {
            if (s.minutes <= 0) continue
            val mk = sessionMergeKey(s)
            if (tombMap.containsKey(tombstoneKey("session", mk))) continue
            if (!sessMap.containsKey(mk)) {
                sessMap[mk] = s
                if (!localSessSeen.contains(mk)) {
                    stats = stats.copy(pulledSessions = stats.pulledSessions + 1)
                }
            }
        }

        val mergedSessions = sessMap.values.toList()
        val mergedProbSess = HashMap<String, Int>()
        val mergedTopicSess = HashMap<String, Int>()
        for (s in mergedSessions) {
            if (s.refKey.isNotEmpty()) {
                if (s.kind == KIND_TOPIC) {
                    mergedTopicSess[s.refKey] = (mergedTopicSess[s.refKey] ?: 0) + s.minutes
                } else {
                    mergedProbSess[s.refKey] = (mergedProbSess[s.refKey] ?: 0) + s.minutes
                }
            }
        }

        // 3. Merge StudyTopics
        val localTopics = local.studyTopics.filter { it.id.isNotEmpty() }.associateBy { it.id }
        val remoteTopics = remote.studyTopics.filter { it.id.isNotEmpty() }.associateBy { it.id }
        val allTopicIds = (localTopics.keys + remoteTopics.keys)
        val mergedTopics = ArrayList<StudyTopic>(allTopicIds.size)

        for (id in allTopicIds) {
            val lt = localTopics[id]
            val rt = remoteTopics[id]
            val newestTs = when {
                lt != null && rt != null -> if (compareIso(rt.updatedAt, lt.updatedAt) > 0) rt.updatedAt else lt.updatedAt
                rt != null -> rt.updatedAt
                else -> lt!!.updatedAt
            }
            val tbKey = tombstoneKey("topic", id)
            val tb = tombMap[tbKey]
            if (tb != null) {
                if (compareIso(tb.deletedAt, newestTs) > 0) {
                    if (lt != null) stats = stats.copy(deletedItems = stats.deletedItems + 1)
                    continue
                }
                tombMap.remove(tbKey)
            }

            var winner: StudyTopic
            val winnerBase: Int
            when {
                lt != null && rt != null -> {
                    winner = if (compareIso(rt.updatedAt, lt.updatedAt) > 0) {
                        winnerBase = max(0, rt.totalMinutes - (remoteTopicSess[id] ?: 0))
                        rt
                    } else {
                        winnerBase = max(0, lt.totalMinutes - (localTopicSess[id] ?: 0))
                        lt
                    }
                    winner = winner.copy(createdAt = earliestIso(lt.createdAt, rt.createdAt))
                }
                lt != null -> {
                    winner = lt
                    winnerBase = max(0, lt.totalMinutes - (localTopicSess[id] ?: 0))
                }
                else -> {
                    winner = rt!!
                    winnerBase = max(0, rt.totalMinutes - (remoteTopicSess[id] ?: 0))
                }
            }
            winner = winner.copy(totalMinutes = winnerBase + (mergedTopicSess[id] ?: 0))
            if (lt == null || lt != winner) {
                stats = stats.copy(pulledTopics = stats.pulledTopics + 1)
            }
            mergedTopics.add(winner)
        }

        // 4. Merge Problems
        val localProbs = local.problems.filter { it.key.isNotEmpty() }.associateBy { it.key }
        val remoteProbs = remote.problems.filter { it.key.isNotEmpty() }.associateBy { it.key }
        val allProbKeys = (localProbs.keys + remoteProbs.keys)
        val mergedProbs = ArrayList<Problem>(allProbKeys.size)

        for (k in allProbKeys) {
            val lp = localProbs[k]
            val rp = remoteProbs[k]
            val newestTs = when {
                lp != null && rp != null -> if (compareIso(rp.updatedAt, lp.updatedAt) > 0) rp.updatedAt else lp.updatedAt
                rp != null -> rp.updatedAt
                else -> lp!!.updatedAt
            }
            val tbKey = tombstoneKey("problem", k)
            val tb = tombMap[tbKey]
            if (tb != null) {
                if (compareIso(tb.deletedAt, newestTs) > 0) {
                    if (lp != null) stats = stats.copy(deletedItems = stats.deletedItems + 1)
                    continue
                }
                tombMap.remove(tbKey)
            }

            var winner: Problem
            val winnerBase: Int
            when {
                lp != null && rp != null -> {
                    val loser: Problem
                    if (compareIso(rp.updatedAt, lp.updatedAt) > 0) {
                        winner = rp
                        loser = lp
                        winnerBase = max(0, rp.timeMinutes - (remoteProbSess[k] ?: 0))
                    } else {
                        winner = lp
                        loser = rp
                        winnerBase = max(0, lp.timeMinutes - (localProbSess[k] ?: 0))
                    }
                    winner = enrichProblem(winner, loser)
                }
                lp != null -> {
                    winner = lp
                    winnerBase = max(0, lp.timeMinutes - (localProbSess[k] ?: 0))
                }
                else -> {
                    winner = rp!!
                    winnerBase = max(0, rp.timeMinutes - (remoteProbSess[k] ?: 0))
                }
            }
            winner = winner.copy(
                timeMinutes = winnerBase + (mergedProbSess[k] ?: 0),
                problemUrl = cfProblemUrl(winner.contestId, winner.index),
                contestUrl = cfContestUrl(winner.contestId),
            )
            if (lp == null || !problemsEquivalent(lp, winner)) {
                stats = stats.copy(pulledProblems = stats.pulledProblems + 1)
            }
            mergedProbs.add(winner)
        }

        // 5. Merge portable Settings
        val ls = local.settings
        val rs = remote.settings
        val mergedSettings: SyncSettings? = when {
            ls != null && rs != null -> {
                val localEmptyHandle = ls.handle.trim().isEmpty()
                val remoteHasHandle = rs.handle.trim().isNotEmpty()
                if (compareIso(rs.updatedAt, ls.updatedAt) > 0 || (localEmptyHandle && remoteHasHandle)) {
                    val seed = rs.shuffleSeed.ifEmpty { ls.shuffleSeed }
                    val next = rs.copy(shuffleSeed = seed)
                    if (ls != next) stats = stats.copy(adoptedSettings = true)
                    next
                } else {
                    val seed = ls.shuffleSeed.ifEmpty { rs.shuffleSeed }
                    if (ls.shuffleSeed.isEmpty() && rs.shuffleSeed.isNotEmpty()) {
                        stats = stats.copy(adoptedShuffleSeed = true)
                    }
                    ls.copy(shuffleSeed = seed)
                }
            }
            rs != null -> {
                stats = stats.copy(adoptedSettings = true)
                rs
            }
            ls != null -> ls
            else -> null
        }

        // 6. Merge TimerState
        val topicExists = mergedTopics.filter { !it.archived }.map { it.id }.toSet()
        val probExists = mergedProbs.map { it.key }.toSet()
        val lt = normalizeTimer(local.timerState)
        val rt = normalizeTimer(remote.timerState)
        var mergedTimer = when {
            lt != null && rt != null -> if (timerIsNewer(rt, lt)) rt else lt
            rt != null -> rt
            lt != null -> lt
            else -> null
        }
        if (mergedTimer != null) {
            val valid = if (mergedTimer.kind == KIND_TOPIC) {
                topicExists.contains(mergedTimer.key)
            } else {
                probExists.contains(mergedTimer.key)
            }
            if (!valid) mergedTimer = null
        }
        stats = stats.copy(adoptedTimer = lt != mergedTimer)

        val out = normalizeSnapshot(
            SyncSnapshot(
                schemaVersion = SYNC_SCHEMA_VERSION,
                updatedAt = TimeFmt.formatUtc(nowMs),
                updatedBy = local.updatedBy,
                settings = mergedSettings,
                timerState = mergedTimer,
                problems = mergedProbs,
                studyTopics = mergedTopics,
                studySessions = mergedSessions,
                tombstones = tombMap.values.toList(),
            ),
        )
        return out to stats
    }

    private fun enrichProblem(winner: Problem, loser: Problem): Problem = winner.copy(
        name = if ((winner.name.isEmpty() || winner.name.startsWith("Problem ")) && loser.name.isNotEmpty()) loser.name else winner.name,
        rating = if (winner.rating == 0 && loser.rating > 0) loser.rating else winner.rating,
        contestName = if ((winner.contestName.isEmpty() || winner.contestName.startsWith("Contest ")) && loser.contestName.isNotEmpty()) loser.contestName else winner.contestName,
        contestDate = winner.contestDate.ifEmpty { loser.contestDate },
        tags = winner.tags.ifEmpty { loser.tags },
        notes = winner.notes.ifEmpty { loser.notes },
        deadline = winner.deadline.ifEmpty { loser.deadline },
        createdAt = earliestIso(winner.createdAt, loser.createdAt),
    )

    private fun problemsEquivalent(a: Problem, b: Problem): Boolean =
        a.name == b.name &&
            a.rating == b.rating &&
            a.contestName == b.contestName &&
            a.contestDate == b.contestDate &&
            a.deadline == b.deadline &&
            a.status == b.status &&
            a.solvedAt == b.solvedAt &&
            a.timeMinutes == b.timeMinutes &&
            a.notes == b.notes &&
            a.createdAt == b.createdAt &&
            a.updatedAt == b.updatedAt &&
            a.tags == b.tags

    fun normalizeTimer(ts: TimerState?): TimerState? {
        if (ts == null || ts.key.trim().isEmpty()) return null
        val started = ts.startedAt?.takeIf { it > 0L }
        val updatedAt = ts.updatedAt.trim().ifEmpty {
            if (started != null) TimeFmt.formatUtc(started) else ""
        }
        return ts.copy(
            kind = if (ts.kind == KIND_TOPIC) KIND_TOPIC else KIND_PROBLEM,
            key = ts.key.trim(),
            elapsedMs = ts.elapsedMs.coerceAtLeast(0L),
            startedAt = started,
            mode = if (ts.mode == "down") "down" else "up",
            limitMin = ts.limitMin.coerceIn(1, 300),
            rev = ts.rev.coerceAtLeast(0L),
            updatedAt = updatedAt,
        )
    }

    fun timerIsNewer(candidateRaw: TimerState?, baselineRaw: TimerState?): Boolean {
        val candidate = normalizeTimer(candidateRaw) ?: return false
        val baseline = normalizeTimer(baselineRaw) ?: return true
        if (candidate.rev != baseline.rev) return candidate.rev > baseline.rev
        val cmp = compareIso(candidate.updatedAt, baseline.updatedAt)
        if (cmp != 0) return cmp > 0
        return candidate.updatedBy > baseline.updatedBy
    }

    fun normalizeSnapshot(snap: SyncSnapshot): SyncSnapshot {
        val problems = snap.problems
            .map {
                it.copy(
                    problemUrl = cfProblemUrl(it.contestId, it.index),
                    contestUrl = cfContestUrl(it.contestId),
                )
            }
            .sortedBy { it.key }
        val topics = snap.studyTopics.sortedBy { it.id }
        val sessions = snap.studySessions.sortedWith(
            compareBy<StudySession> { it.studyDate }
                .thenBy { it.createdAt }
                .thenBy { sessionMergeKey(it) },
        )
        val tombs = snap.tombstones.sortedWith(
            compareBy<Tombstone> { it.entityType }.thenBy { it.entityKey },
        )
        return snap.copy(
            timerState = normalizeTimer(snap.timerState),
            problems = problems,
            studyTopics = topics,
            studySessions = sessions,
            tombstones = tombs,
        )
    }

    fun snapshotsEquivalent(a: SyncSnapshot, b: SyncSnapshot): Boolean {
        val na = normalizeSnapshot(a).copy(updatedAt = "", updatedBy = "")
        val nb = normalizeSnapshot(b).copy(updatedAt = "", updatedBy = "")
        return na == nb
    }
}
