package com.copperlit.app.model

import org.json.JSONArray
import org.json.JSONObject
import java.text.SimpleDateFormat
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

const val STATUS_TODO = "Todo"
const val STATUS_DOING = "In Progress"
const val STATUS_SOLVED = "Solved"
const val STATUS_SKIPPED = "Skipped"

const val KIND_PROBLEM = "problem"
const val KIND_TOPIC = "topic"

const val DRIVE_SYNC_FILENAME = "copperlit-sync.json"
const val SYNC_SCHEMA_VERSION = 1

const val PLAN_MODE_NEW_ONLY = "new_only"
const val PLAN_MODE_REPLAN_ALL = "replan_all"

const val PLAN_ORDER_NEWEST = "newest"
const val PLAN_ORDER_HARD = "hard"
const val PLAN_ORDER_EASY = "easy"
const val PLAN_ORDER_RANDOM = "random"

const val SORT_PRIORITY = "priority"
const val SORT_DEADLINE = "deadline"
const val SORT_RATING_ASC = "rating_asc"
const val SORT_RATING_DESC = "rating_desc"
const val SORT_NEWEST = "newest"

fun splitCsvList(raw: String): List<String> =
    raw.split(",").map { it.trim() }.filter { it.isNotEmpty() }

data class CfSyncResult(
    val added: Int = 0,
    val tried: Int = 0,
    val refreshed: Int = 0,
    val autoSolved: Int = 0,
    val reverted: Int = 0,
    val scheduled: Int = 0,
    val warnings: List<String> = emptyList(),
    val summary: String = "Up to date",
    val lastSyncAt: String = "",
)

data class ProblemMetadataPatch(
    val key: String,
    val name: String,
    val rating: Int,
    val contestName: String,
    val contestDate: String,
    val tags: List<String>,
)

data class Problem(
    val key: String,
    val contestId: Int = 0,
    val index: String = "",
    val name: String = "",
    val rating: Int = 0,
    val contestName: String = "",
    val contestDate: String = "",
    val deadline: String = "",
    val status: String = STATUS_TODO,
    val solvedAt: String = "",
    val timeMinutes: Int = 0,
    val source: String = "Codeforces",
    val tags: List<String> = emptyList(),
    val notes: String = "",
    val problemUrl: String = "",
    val contestUrl: String = "",
    val createdAt: String = "",
    val updatedAt: String = "",
    val deadlineAuto: Boolean = false,
)

data class StudyTopic(
    val id: String,
    val name: String,
    val category: String = "General",
    val color: String = "#38bdf8",
    val totalMinutes: Int = 0,
    val archived: Boolean = false,
    val createdAt: String = "",
    val updatedAt: String = "",
)

data class StudySession(
    val clientId: String,
    val kind: String = KIND_TOPIC,
    val refKey: String = "",
    val title: String = "",
    val category: String = "General",
    val color: String = "#38bdf8",
    val studyDate: String = "",
    val minutes: Int = 0,
    val notes: String = "",
    val createdAt: String = "",
)

data class Tombstone(
    val entityType: String,
    val entityKey: String,
    val deletedAt: String = "",
)

data class TimerState(
    val kind: String = KIND_TOPIC,
    val key: String = "",
    val elapsedMs: Long = 0L,
    val startedAt: Long? = null,
    val mode: String = "up",
    val limitMin: Int = 30,
    val rev: Long = 0L,
    val updatedAt: String = "",
    val updatedBy: String = "",
)

data class SyncSettings(
    val handle: String = "",
    val trackFrom: String = "2025-01-01",
    val indices: String = "C, C1, C2, D, D1, D2",
    val includeContests: String = "Div. 2, Div. 1 + Div. 2, Educational",
    val excludeContests: String = "Div. 3, Div. 4",
    val goalDay: Int = 2,
    val goalWeek: Int = 10,
    val goalStudyMin: Int = 120,
    val planMode: String = "new_only",
    val planOrder: String = "newest",
    val shuffleSeed: String = "",
    val autoSolve: Boolean = true,
    val importTried: Boolean = false,
    val triedMinRating: Int = 1400,
    val updatedAt: String = "",
)

data class SyncSnapshot(
    val schemaVersion: Int = SYNC_SCHEMA_VERSION,
    val updatedAt: String = "",
    val updatedBy: String = "",
    val settings: SyncSettings? = null,
    val timerState: TimerState? = null,
    val problems: List<Problem> = emptyList(),
    val studyTopics: List<StudyTopic> = emptyList(),
    val studySessions: List<StudySession> = emptyList(),
    val tombstones: List<Tombstone> = emptyList(),
)

data class MergeStats(
    val pulledProblems: Int = 0,
    val pulledTopics: Int = 0,
    val pulledSessions: Int = 0,
    val deletedItems: Int = 0,
    val adoptedSettings: Boolean = false,
    val adoptedShuffleSeed: Boolean = false,
    val adoptedTimer: Boolean = false,
)

data class TimerSnapshot(
    val kind: String = KIND_TOPIC,
    val key: String = "",
    val title: String = "Select topic or problem",
    val category: String = "",
    val color: String = "#38bdf8",
    val problemRating: Int = 0,
    val mode: String = "up",
    val limitMin: Int = 30,
    val running: Boolean = false,
    val elapsedMs: Long = 0L,
    val totalMs: Long = 0L,
    val displayMs: Long = 0L,
    val overtime: Boolean = false,
    val progress: Float = 0f,
    val clockText: String = "00:00",
    val bankedMinutes: Int = 0,
    val breakElapsedMs: Long? = null,
    val breaksToday: BreakTotals = BreakTotals(),
) {
    val onBreak: Boolean get() = breakElapsedMs != null
    val visibleClockText: String get() = breakElapsedMs?.let(TimeFmt::formatClock) ?: clockText
}

data class CategoryStat(
    val key: String,
    val label: String,
    val category: String,
    val kind: String,
    val color: String,
    val minutes: Int,
    val percent: Double,
)

data class DayStat(
    val date: String,
    val label: String,
    val cfMinutes: Int,
    val customMinutes: Int,
    val solvedCount: Int,
) {
    val totalMinutes: Int get() = cfMinutes + customMinutes
}

data class DashboardStats(
    val goalStudyMin: Int,
    val goalDay: Int,
    val goalWeek: Int = 10,
    val studiedTodayMin: Int,
    val studiedWeekMin: Int,
    val studyStreak: Int,
    val bestStudyStreak: Int,
    val solvedToday: Int,
    val solvedWeek: Int = 0,
    val solveStreak: Int = 0,
    val bestSolveStreak: Int = 0,
    val pendingCount: Int = 0,
    val dueTodayCount: Int = 0,
    val overdueCount: Int = 0,
    val totalSolved: Int = 0,
    val todayBreakdown: List<CategoryStat>,
    val last7Days: List<DayStat>,
    val recentSessions: List<StudySession>,
)

object TimeFmt {
    private val utcFormatter = DateTimeFormatter.ISO_INSTANT

    fun formatUtc(epochMs: Long): String = utcFormatter.format(Instant.ofEpochMilli(epochMs))

    fun todayLocalIso(epochMs: Long = System.currentTimeMillis()): String =
        Instant.ofEpochMilli(epochMs).atZone(ZoneId.systemDefault()).toLocalDate().toString()

    fun localDateOf(epochMs: Long): LocalDate =
        Instant.ofEpochMilli(epochMs).atZone(ZoneId.systemDefault()).toLocalDate()

    fun parseInstantMs(iso: String): Long? {
        val s = iso.trim()
        if (s.isEmpty()) return null
        return try {
            Instant.parse(s).toEpochMilli()
        } catch (_: Exception) {
            try {
                java.time.OffsetDateTime.parse(s).toInstant().toEpochMilli()
            } catch (_: Exception) {
                null
            }
        }
    }

    fun formatDuration(mins: Int): String {
        val m = mins.coerceAtLeast(0)
        if (m == 0) return "0m"
        val h = m / 60
        val r = m % 60
        return when {
            h == 0 -> "${r}m"
            r == 0 -> "${h}h"
            else -> "${h}h ${r}m"
        }
    }

    fun formatClock(ms: Long): String {
        val s = (ms.coerceAtLeast(0L) / 1000L)
        val h = s / 3600L
        val m = (s % 3600L) / 60L
        val sec = s % 60L
        return if (h > 0L) {
            String.format(Locale.US, "%d:%02d:%02d", h, m, sec)
        } else {
            String.format(Locale.US, "%02d:%02d", m, sec)
        }
    }

    fun formatDueShort(iso: String): String {
        val s = iso.trim()
        if (s.isEmpty()) return ""
        return try {
            val d = LocalDate.parse(s)
            d.format(DateTimeFormatter.ofPattern("MMM d", Locale.getDefault()))
        } catch (_: Exception) {
            s
        }
    }

    fun formatRelativeDate(iso: String, today: LocalDate = LocalDate.now()): String {
        val s = iso.trim()
        if (s.isEmpty()) return ""
        return try {
            when (val d = LocalDate.parse(s)) {
                today -> "Today"
                today.minusDays(1) -> "Yesterday"
                today.plusDays(1) -> "Tomorrow"
                else -> d.format(DateTimeFormatter.ofPattern("MMM d", Locale.getDefault()))
            }
        } catch (_: Exception) {
            s
        }
    }
}

fun cfProblemUrl(contestId: Int, index: String): String {
    if (contestId <= 0 || index.isBlank()) return "https://codeforces.com"
    return "https://codeforces.com/contest/$contestId/problem/${index.uppercase(Locale.US)}"
}

fun cfContestUrl(contestId: Int): String {
    if (contestId <= 0) return "https://codeforces.com"
    return "https://codeforces.com/contest/$contestId"
}

fun ratingColorInt(rating: Int): Int = when {
    rating <= 0 -> 0xFF8B949E.toInt()
    rating < 1200 -> 0xFF9CA3AF.toInt()
    rating < 1400 -> 0xFF4ADE80.toInt()
    rating < 1600 -> 0xFF22D3EE.toInt()
    rating < 1900 -> 0xFF60A5FA.toInt()
    rating < 2100 -> 0xFFE879F9.toInt()
    rating < 2400 -> 0xFFFB923C.toInt()
    else -> 0xFFF87171.toInt()
}

fun parseHexColorOrDefault(hex: String, fallback: Int = 0xFF38BDF8.toInt()): Int {
    val clean = hex.trim()
    if (!clean.matches(Regex("^#[0-9a-fA-F]{6}$"))) return fallback
    return try {
        (0xFF000000L or clean.substring(1).toLong(16)).toInt()
    } catch (_: Exception) {
        fallback
    }
}

object SyncJson {
    fun encodeSnapshot(s: SyncSnapshot): String {
        val o = JSONObject()
        o.put("schemaVersion", s.schemaVersion)
        o.put("updatedAt", s.updatedAt)
        o.put("updatedBy", s.updatedBy)
        s.settings?.let { o.put("settings", encodeSettings(it)) }
        s.timerState?.let { if (it.key.isNotBlank()) o.put("timerState", encodeTimerState(it)) }
        o.put("problems", JSONArray().apply { s.problems.forEach { put(encodeProblem(it)) } })
        o.put("studyTopics", JSONArray().apply { s.studyTopics.forEach { put(encodeTopic(it)) } })
        o.put("studySessions", JSONArray().apply { s.studySessions.forEach { put(encodeSession(it)) } })
        o.put("tombstones", JSONArray().apply { s.tombstones.forEach { put(encodeTombstone(it)) } })
        return o.toString()
    }

    fun decodeSnapshot(raw: String): SyncSnapshot {
        if (raw.isBlank()) return SyncSnapshot()
        val o = JSONObject(raw)
        val settings = o.optJSONObject("settings")?.let(::decodeSettings)
        val timer = o.optJSONObject("timerState")?.let(::decodeTimerState)
        val problems = o.optJSONArray("problems")?.let { arr ->
            List(arr.length()) { idx -> decodeProblem(arr.getJSONObject(idx)) }
        } ?: emptyList()
        val topics = o.optJSONArray("studyTopics")?.let { arr ->
            List(arr.length()) { idx -> decodeTopic(arr.getJSONObject(idx)) }
        } ?: emptyList()
        val sessions = o.optJSONArray("studySessions")?.let { arr ->
            List(arr.length()) { idx -> decodeSession(arr.getJSONObject(idx)) }
        } ?: emptyList()
        val tombs = o.optJSONArray("tombstones")?.let { arr ->
            List(arr.length()) { idx -> decodeTombstone(arr.getJSONObject(idx)) }
        } ?: emptyList()

        return SyncSnapshot(
            schemaVersion = o.optInt("schemaVersion", SYNC_SCHEMA_VERSION),
            updatedAt = o.optString("updatedAt", ""),
            updatedBy = o.optString("updatedBy", ""),
            settings = settings,
            timerState = timer,
            problems = problems,
            studyTopics = topics,
            studySessions = sessions,
            tombstones = tombs,
        )
    }

    fun encodeSettings(s: SyncSettings): JSONObject = JSONObject().apply {
        put("handle", s.handle)
        put("trackFrom", s.trackFrom)
        put("indices", s.indices)
        put("includeContests", s.includeContests)
        put("excludeContests", s.excludeContests)
        put("goalDay", s.goalDay)
        put("goalWeek", s.goalWeek)
        put("goalStudyMin", s.goalStudyMin)
        put("planMode", s.planMode)
        put("planOrder", s.planOrder)
        if (s.shuffleSeed.isNotEmpty()) put("shuffleSeed", s.shuffleSeed)
        put("autoSolve", s.autoSolve)
        put("importTried", s.importTried)
        put("triedMinRating", s.triedMinRating)
        put("updatedAt", s.updatedAt)
    }

    fun decodeSettings(o: JSONObject): SyncSettings = SyncSettings(
        handle = o.optString("handle", ""),
        trackFrom = o.optString("trackFrom", "2025-01-01"),
        indices = o.optString("indices", "C, C1, C2, D, D1, D2"),
        includeContests = o.optString("includeContests", "Div. 2, Div. 1 + Div. 2, Educational"),
        excludeContests = o.optString("excludeContests", "Div. 3, Div. 4"),
        goalDay = o.optInt("goalDay", 2).coerceAtLeast(1),
        goalWeek = o.optInt("goalWeek", 10).coerceAtLeast(1),
        goalStudyMin = o.optInt("goalStudyMin", 120).coerceIn(15, 960),
        planMode = o.optString("planMode", "new_only"),
        planOrder = o.optString("planOrder", "newest"),
        shuffleSeed = o.optString("shuffleSeed", ""),
        autoSolve = o.optBoolean("autoSolve", true),
        importTried = o.optBoolean("importTried", false),
        triedMinRating = o.optInt("triedMinRating", 1400),
        updatedAt = o.optString("updatedAt", ""),
    )

    fun encodeTimerState(t: TimerState): JSONObject = JSONObject().apply {
        put("kind", t.kind)
        put("key", t.key)
        put("elapsedMs", t.elapsedMs)
        put("startedAt", t.startedAt ?: JSONObject.NULL)
        put("mode", t.mode)
        put("limitMin", t.limitMin)
        if (t.rev != 0L) put("rev", t.rev)
        if (t.updatedAt.isNotEmpty()) put("updatedAt", t.updatedAt)
        if (t.updatedBy.isNotEmpty()) put("updatedBy", t.updatedBy)
    }

    fun decodeTimerState(o: JSONObject): TimerState? {
        val key = o.optString("key", "").trim()
        if (key.isEmpty()) return null
        val started = if (o.isNull("startedAt")) null else o.optLong("startedAt")
        return TimerState(
            kind = o.optString("kind", KIND_TOPIC),
            key = key,
            elapsedMs = o.optLong("elapsedMs", 0L).coerceAtLeast(0L),
            startedAt = started?.takeIf { it > 0L },
            mode = if (o.optString("mode", "up") == "down") "down" else "up",
            limitMin = o.optInt("limitMin", 30).coerceIn(1, 300),
            rev = o.optLong("rev", 0L).coerceAtLeast(0L),
            updatedAt = o.optString("updatedAt", ""),
            updatedBy = o.optString("updatedBy", ""),
        )
    }

    fun encodeProblem(p: Problem): JSONObject = JSONObject().apply {
        put("key", p.key)
        put("contestId", p.contestId)
        put("index", p.index)
        put("name", p.name)
        put("rating", p.rating)
        put("contestName", p.contestName)
        put("contestDate", p.contestDate)
        put("deadline", p.deadline)
        put("status", p.status)
        put("solvedAt", p.solvedAt)
        put("timeMinutes", p.timeMinutes)
        put("source", p.source)
        put("tags", JSONArray().apply { p.tags.forEach { put(it) } })
        put("notes", p.notes)
        put("problemUrl", p.problemUrl.ifEmpty { cfProblemUrl(p.contestId, p.index) })
        put("contestUrl", p.contestUrl.ifEmpty { cfContestUrl(p.contestId) })
        put("createdAt", p.createdAt)
        put("updatedAt", p.updatedAt)
    }

    fun decodeProblem(o: JSONObject): Problem {
        val tagsArr = o.optJSONArray("tags")
        val tags = if (tagsArr != null) {
            List(tagsArr.length()) { idx -> tagsArr.optString(idx, "") }.filter { it.isNotEmpty() }
        } else {
            emptyList()
        }
        val cid = o.optInt("contestId", 0)
        val index = o.optString("index", "")
        return Problem(
            key = o.optString("key", ""),
            contestId = cid,
            index = index,
            name = o.optString("name", ""),
            rating = o.optInt("rating", 0),
            contestName = o.optString("contestName", ""),
            contestDate = o.optString("contestDate", ""),
            deadline = o.optString("deadline", ""),
            status = o.optString("status", STATUS_TODO),
            solvedAt = o.optString("solvedAt", ""),
            timeMinutes = o.optInt("timeMinutes", 0).coerceAtLeast(0),
            source = o.optString("source", "Codeforces"),
            tags = tags,
            notes = o.optString("notes", ""),
            problemUrl = o.optString("problemUrl", cfProblemUrl(cid, index)),
            contestUrl = o.optString("contestUrl", cfContestUrl(cid)),
            createdAt = o.optString("createdAt", ""),
            updatedAt = o.optString("updatedAt", ""),
        )
    }

    fun encodeTopic(t: StudyTopic): JSONObject = JSONObject().apply {
        put("id", t.id)
        put("name", t.name)
        put("category", t.category)
        put("color", t.color)
        put("totalMinutes", t.totalMinutes)
        put("archived", t.archived)
        put("createdAt", t.createdAt)
        put("updatedAt", t.updatedAt)
    }

    fun decodeTopic(o: JSONObject): StudyTopic = StudyTopic(
        id = o.optString("id", ""),
        name = o.optString("name", ""),
        category = o.optString("category", "General"),
        color = o.optString("color", "#38bdf8"),
        totalMinutes = o.optInt("totalMinutes", 0).coerceAtLeast(0),
        archived = o.optBoolean("archived", false),
        createdAt = o.optString("createdAt", ""),
        updatedAt = o.optString("updatedAt", ""),
    )

    fun encodeSession(s: StudySession): JSONObject = JSONObject().apply {
        if (s.clientId.isNotEmpty()) put("clientId", s.clientId)
        put("kind", s.kind)
        put("refKey", s.refKey)
        put("title", s.title)
        put("category", s.category)
        put("color", s.color)
        put("studyDate", s.studyDate)
        put("minutes", s.minutes)
        put("notes", s.notes)
        put("createdAt", s.createdAt)
    }

    fun decodeSession(o: JSONObject): StudySession = StudySession(
        clientId = o.optString("clientId", ""),
        kind = o.optString("kind", KIND_TOPIC),
        refKey = o.optString("refKey", ""),
        title = o.optString("title", ""),
        category = o.optString("category", "General"),
        color = o.optString("color", "#38bdf8"),
        studyDate = o.optString("studyDate", ""),
        minutes = o.optInt("minutes", 0),
        notes = o.optString("notes", ""),
        createdAt = o.optString("createdAt", ""),
    )

    fun encodeTombstone(t: Tombstone): JSONObject = JSONObject().apply {
        put("entityType", t.entityType)
        put("entityKey", t.entityKey)
        put("deletedAt", t.deletedAt)
    }

    fun decodeTombstone(o: JSONObject): Tombstone = Tombstone(
        entityType = o.optString("entityType", ""),
        entityKey = o.optString("entityKey", ""),
        deletedAt = o.optString("deletedAt", ""),
    )
}
