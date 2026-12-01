package com.copperlit.app.cf

import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.util.Locale
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.math.abs

/**
 * Full standalone Codeforces sync & manual problem enrichment matching desktop/internal/sync/sync.go.
 */
class CodeforcesSyncService(
    private val db: CopperlitDb,
    private val cf: CodeforcesClient = CodeforcesClient(),
) {
    private val syncingFlag = AtomicBoolean(false)

    suspend fun syncNow(onProgress: (stage: String, message: String) -> Unit = { _, _ -> }): CfSyncResult =
        withContext(Dispatchers.IO) { sync(onProgress) }

    private suspend fun sync(onProgress: (stage: String, message: String) -> Unit): CfSyncResult {
        if (!syncingFlag.compareAndSet(false, true)) {
            throw IllegalStateException("Codeforces sync is already running")
        }
        try {
            val cfg = db.getSettings()
            val handle = cfg.handle.trim()
            require(handle.isNotEmpty()) { "Set your Codeforces handle in Settings first." }

            val zone = ZoneId.systemDefault()
            val fromDate = try {
                LocalDate.parse(cfg.trackFrom.trim())
            } catch (_: Exception) {
                LocalDate.of(2025, 1, 1)
            }
            val fromSec = fromDate.atStartOfDay(zone).toEpochSecond()

            onProgress("contests", "Fetching Codeforces contests…")
            val contests = cf.getContests()

            onProgress("problemset", "Fetching Codeforces problemset…")
            val problemset = cf.getProblemset()

            val contestById = contests.associateBy { it.id }
            val problemByKey = HashMap<String, CfProblem>(problemset.size)
            for (p in problemset) {
                if (p.contestId > 0 && p.index.isNotEmpty()) {
                    problemByKey["${p.contestId}#${p.index.uppercase(Locale.US)}"] = p
                }
            }

            val siblings = findSiblingContests(contests)
            val acAt = HashMap<String, Long>()
            val acByName = HashMap<String, MutableList<AcEntry>>()
            val attempted = HashSet<String>()
            val pendingVerdict = HashSet<String>()

            onProgress("submissions", "Fetching submissions for $handle…")
            val complete = cf.visitUserSubmissions(handle) { sub ->
                if (sub.problem.contestId <= 0 || sub.problem.index.isEmpty()) return@visitUserSubmissions
                val key = "${sub.problem.contestId}#${sub.problem.index.uppercase(Locale.US)}"
                if (cfg.importTried) attempted.add(key)
                if (sub.verdict.isEmpty() || sub.verdict == "TESTING") pendingVerdict.add(key)
                if (sub.verdict != "OK") return@visitUserSubmissions

                val prev = acAt[key]
                if (prev == null || sub.creationTimeSeconds < prev) {
                    acAt[key] = sub.creationTimeSeconds
                }
                if (siblings.containsKey(sub.problem.contestId)) {
                    val lowerName = sub.problem.name.trim().lowercase(Locale.US)
                    if (lowerName.isNotEmpty()) {
                        acByName.getOrPut(lowerName) { ArrayList(2) }
                            .add(AcEntry(sub.problem.contestId, sub.creationTimeSeconds))
                    }
                }
            }

            val warnings = ArrayList<String>()
            if (!complete) {
                warnings.add("Codeforces history limit reached; existing solves preserved")
            }

            val existing = db.listProblems().associateByTo(HashMap()) { it.key }
            val indices = splitCsvList(cfg.indices).map { it.uppercase(Locale.US) }
            val include = splitCsvList(cfg.includeContests)
            val exclude = splitCsvList(cfg.excludeContests)
            val nowMs = System.currentTimeMillis()
            val nowIso = TimeFmt.formatUtc(nowMs)

            // 1. Add unsolved problems from matching finished contests
            val targets = contests
                .filter { it.phase == "FINISHED" && it.startTimeSeconds >= fromSec && CodeforcesClient.contestMatches(it.name, include, exclude) }
                .sortedBy { it.startTimeSeconds }

            val newRows = ArrayList<Problem>()
            for (c in targets) {
                val cDate = epochSecToLocalDate(c.startTimeSeconds, zone)
                for (idx in indices) {
                    val key = "${c.id}#$idx"
                    if (existing.containsKey(key)) continue
                    val cp = problemByKey[key] ?: continue
                    val row = buildProblemRow(c.id, idx, cp, c.name, cDate, "Codeforces", nowIso)
                    if (lookupCfAc(row, acAt, acByName, siblings) != null) continue
                    existing[key] = row
                    newRows.add(row)
                }
            }
            val addedCount = db.insertProblemsIgnore(newRows)

            // 2. Import unsolved attempts above min rating if enabled
            var triedCount = 0
            if (cfg.importTried) {
                val triedRows = ArrayList<Problem>()
                for (key in attempted) {
                    if (existing.containsKey(key)) continue
                    val cp = problemByKey[key] ?: continue
                    if (cp.rating <= 0 || cp.rating < cfg.triedMinRating) continue
                    val c = contestById[cp.contestId]
                    val cName = c?.name ?: "Contest ${cp.contestId}"
                    val cDate = c?.startTimeSeconds?.takeIf { it > 0L }?.let { epochSecToLocalDate(it, zone) } ?: ""
                    val row = buildProblemRow(cp.contestId, cp.index.uppercase(Locale.US), cp, cName, cDate, "Attempted", nowIso)
                    if (lookupCfAc(row, acAt, acByName, siblings) != null) continue
                    existing[key] = row
                    triedRows.add(row)
                }
                triedCount = db.insertProblemsIgnore(triedRows)
            }

            // 3. Refresh missing/placeholder metadata without touching user notes/deadlines/timeMinutes
            onProgress("updating", "Updating tracker & planning schedule…")
            val allProblems = db.listProblems()
            val patches = ArrayList<ProblemMetadataPatch>()
            for (row in allProblems) {
                val cp = problemByKey[row.key] ?: continue
                val c = contestById[row.contestId]
                var touched = false
                var name = row.name
                var rating = row.rating
                var cName = row.contestName
                var cDate = row.contestDate
                var tags = row.tags

                if (name != cp.name && (name.isEmpty() || name.startsWith("Problem ")) && cp.name.isNotEmpty()) {
                    name = cp.name
                    touched = true
                }
                if (cp.rating > 0 && rating != cp.rating) {
                    rating = cp.rating
                    touched = true
                }
                if (cp.tags.isNotEmpty() && tags != cp.tags) {
                    tags = cp.tags
                    touched = true
                }
                if (c != null && !cName.contains(c.name)) {
                    cName = c.name
                    touched = true
                }
                if (c != null && cDate.isEmpty() && c.startTimeSeconds > 0L) {
                    cDate = epochSecToLocalDate(c.startTimeSeconds, zone)
                    touched = true
                }
                if (touched) {
                    patches.add(ProblemMetadataPatch(row.key, name, rating, cName, cDate, tags))
                }
            }
            val refreshedCount = db.bulkUpdateProblemMetadata(patches, nowMs)

            // 4. Two-way status reconciliation respecting sibling Div. 1/2 AC & complete history
            val solvedMap = HashMap<String, String>()
            val revertKeys = ArrayList<String>()
            if (cfg.autoSolve) {
                for (row in allProblems) {
                    val acTs = lookupCfAc(row, acAt, acByName, siblings)
                    if (acTs != null) {
                        if (row.status != STATUS_SOLVED || row.solvedAt.isEmpty()) {
                            solvedMap[row.key] = TimeFmt.formatUtc(acTs * 1000L)
                        }
                    } else if (row.status == STATUS_SOLVED && complete && !pendingVerdict.contains(row.key)) {
                        revertKeys.add(row.key)
                    }
                }
            }

            // 5. Commit statuses & run deadline planner transactionally
            val scheduledCount = db.reconcileSyncedProblems(
                solvedMap = solvedMap,
                revertKeys = revertKeys,
                settings = cfg,
                seed = cfg.shuffleSeed,
                nowMs = nowMs,
            )

            val parts = ArrayList<String>()
            if (addedCount > 0) parts.add("$addedCount new")
            if (triedCount > 0) parts.add("$triedCount tried")
            if (refreshedCount > 0) parts.add("$refreshedCount refreshed")
            if (solvedMap.isNotEmpty()) parts.add("${solvedMap.size} auto-solved")
            if (revertKeys.isNotEmpty()) parts.add("${revertKeys.size} marked todo")
            if (scheduledCount > 0) parts.add("$scheduledCount scheduled")
            parts.addAll(warnings)

            val summary = if (parts.isEmpty()) "Everything already up to date" else parts.joinToString(" · ")
            db.setMeta("last_cf_sync_at", nowIso)
            db.setMeta("last_cf_sync_summary", summary)

            return CfSyncResult(
                added = addedCount,
                tried = triedCount,
                refreshed = refreshedCount,
                autoSolved = solvedMap.size,
                reverted = revertKeys.size,
                scheduled = scheduledCount,
                warnings = warnings,
                summary = summary,
                lastSyncAt = nowIso,
            )
        } finally {
            syncingFlag.set(false)
        }
    }

    suspend fun addProblemByInput(rawInput: String, notes: String = "", deadline: String = ""): Problem {
        val (cid, idx) = CodeforcesClient.parseProblemInput(rawInput)
            ?: throw IllegalArgumentException("Enter a Codeforces problem URL or code (e.g. 2050C)")

        var name = "Problem $cid#$idx"
        var rating = 0
        var contestName = "Contest $cid"
        var contestDate = ""
        var tags = emptyList<String>()

        runCatching {
            val contests = cf.getContests()
            val problems = cf.getProblemset()
            problems.firstOrNull { it.contestId == cid && it.index.equals(idx, ignoreCase = true) }?.let { p ->
                if (p.name.isNotEmpty()) name = p.name
                if (p.rating > 0) rating = p.rating
                tags = p.tags
            }
            contests.firstOrNull { it.id == cid }?.let { c ->
                if (c.name.isNotEmpty()) contestName = c.name
                if (c.startTimeSeconds > 0L) contestDate = epochSecToLocalDate(c.startTimeSeconds, ZoneId.systemDefault())
            }
        }

        return db.upsertManualProblem(
            contestId = cid,
            index = idx,
            name = name,
            rating = rating,
            contestName = contestName,
            contestDate = contestDate,
            deadline = deadline,
            notes = notes,
            source = "Manual",
            tags = tags,
        )
    }

    private fun buildProblemRow(
        cid: Int,
        idx: String,
        cp: CfProblem,
        contestName: String,
        contestDate: String,
        source: String,
        nowIso: String,
    ): Problem = Problem(
        key = "$cid#$idx",
        contestId = cid,
        index = idx,
        name = cp.name.ifEmpty { "Problem $cid#$idx" },
        rating = cp.rating,
        contestName = contestName.ifEmpty { "Contest $cid" },
        contestDate = contestDate,
        status = STATUS_TODO,
        source = source,
        tags = cp.tags,
        problemUrl = cfProblemUrl(cid, idx),
        contestUrl = cfContestUrl(cid),
        createdAt = nowIso,
        updatedAt = nowIso,
    )

    companion object {
        private val divisionPattern = Regex("""(?i)\(\s*div\.\s*([12])\s*\)""")

        data class AcEntry(val contestId: Int, val tsSec: Long)

        private fun epochSecToLocalDate(sec: Long, zone: ZoneId): String =
            Instant.ofEpochSecond(sec).atZone(zone).toLocalDate().toString()

        fun findSiblingContests(contests: List<CfContest>): Map<Int, Int> {
            data class Round(val name: String, val division: String)
            val rounds = HashMap<Int, Round>()
            for (c in contests) {
                val m = divisionPattern.find(c.name) ?: continue
                val div = m.groupValues[1]
                val base = (c.name.substring(0, m.range.first) + c.name.substring(m.range.last + 1))
                    .trim()
                    .lowercase(Locale.US)
                    .split(Regex("""\s+"""))
                    .joinToString(" ")
                rounds[c.id] = Round(base, div)
            }
            val pairs = HashMap<Int, Int>()
            for ((id, r) in rounds) {
                for (otherId in (id - 2)..(id + 2)) {
                    val other = rounds[otherId] ?: continue
                    if (r.name == other.name && r.division != other.division) {
                        pairs[id] = otherId
                        break
                    }
                }
            }
            return pairs
        }

        fun lookupCfAc(
            row: Problem,
            acAt: Map<String, Long>,
            acByName: Map<String, List<AcEntry>>,
            siblings: Map<Int, Int>,
        ): Long? {
            acAt[row.key]?.let { return it }
            val siblingId = siblings[row.contestId] ?: return null
            val entries = acByName[row.name.trim().lowercase(Locale.US)] ?: return null
            var best: Long? = null
            for (sub in entries) {
                if (sub.contestId == siblingId && (best == null || sub.tsSec < best)) {
                    best = sub.tsSec
                }
            }
            return best
        }
    }
}
