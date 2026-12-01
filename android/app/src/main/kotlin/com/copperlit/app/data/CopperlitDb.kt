package com.copperlit.app.data

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import com.copperlit.app.model.*
import com.copperlit.app.sync.SyncMerge
import org.json.JSONArray
import org.json.JSONObject
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import java.util.UUID
import kotlin.math.max
import kotlin.math.roundToInt

class CopperlitDb(context: Context) : SQLiteOpenHelper(context, "copperlit.db", null, 1) {

    override fun onConfigure(db: SQLiteDatabase) {
        super.onConfigure(db)
        db.enableWriteAheadLogging()
        db.setForeignKeyConstraintsEnabled(true)
    }

    override fun onCreate(db: SQLiteDatabase) {
        db.execSQL(
            """
            CREATE TABLE IF NOT EXISTS problems (
                key TEXT PRIMARY KEY,
                contest_id INTEGER NOT NULL DEFAULT 0,
                idx TEXT NOT NULL DEFAULT '',
                name TEXT NOT NULL DEFAULT '',
                rating INTEGER NOT NULL DEFAULT 0,
                contest_name TEXT NOT NULL DEFAULT '',
                contest_date TEXT NOT NULL DEFAULT '',
                deadline TEXT NOT NULL DEFAULT '',
                status TEXT NOT NULL DEFAULT 'Todo',
                solved_at TEXT NOT NULL DEFAULT '',
                time_minutes INTEGER NOT NULL DEFAULT 0,
                source TEXT NOT NULL DEFAULT 'Codeforces',
                tags_json TEXT NOT NULL DEFAULT '[]',
                notes TEXT NOT NULL DEFAULT '',
                created_at TEXT NOT NULL DEFAULT '',
                updated_at TEXT NOT NULL DEFAULT ''
            );
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE IF NOT EXISTS study_topics (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL,
                category TEXT NOT NULL DEFAULT 'General',
                color TEXT NOT NULL DEFAULT '#38bdf8',
                total_minutes INTEGER NOT NULL DEFAULT 0,
                archived INTEGER NOT NULL DEFAULT 0,
                created_at TEXT NOT NULL DEFAULT '',
                updated_at TEXT NOT NULL DEFAULT ''
            );
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE IF NOT EXISTS study_sessions (
                client_id TEXT PRIMARY KEY,
                kind TEXT NOT NULL,
                ref_key TEXT NOT NULL DEFAULT '',
                title TEXT NOT NULL DEFAULT '',
                category TEXT NOT NULL DEFAULT 'General',
                color TEXT NOT NULL DEFAULT '#38bdf8',
                study_date TEXT NOT NULL,
                minutes INTEGER NOT NULL,
                notes TEXT NOT NULL DEFAULT '',
                created_at TEXT NOT NULL DEFAULT ''
            );
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE IF NOT EXISTS sync_tombstones (
                entity_type TEXT NOT NULL,
                entity_key TEXT NOT NULL,
                deleted_at TEXT NOT NULL,
                PRIMARY KEY (entity_type, entity_key)
            );
            """.trimIndent(),
        )
        db.execSQL("CREATE TABLE IF NOT EXISTS meta (k TEXT PRIMARY KEY, v TEXT NOT NULL);")

        val now = TimeFmt.formatUtc(System.currentTimeMillis())
        val starters = listOf(
            Triple("topic:backend", "Backend Study", "Engineering" to "#38bdf8"),
            Triple("topic:sysdesign", "System Design", "Engineering" to "#a855f7"),
            Triple("topic:general", "General Study", "General" to "#22c55e"),
        )
        for ((id, name, metaPair) in starters) {
            val cv = ContentValues().apply {
                put("id", id)
                put("name", name)
                put("category", metaPair.first)
                put("color", metaPair.second)
                put("total_minutes", 0)
                put("archived", 0)
                put("created_at", now)
                put("updated_at", now)
            }
            db.insertWithOnConflict("study_topics", null, cv, SQLiteDatabase.CONFLICT_IGNORE)
        }
    }

    override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) = Unit

    @Synchronized
    fun getMeta(key: String): String {
        readableDatabase.rawQuery("SELECT v FROM meta WHERE k = ?", arrayOf(key)).use { c ->
            return if (c.moveToFirst()) c.getString(0) ?: "" else ""
        }
    }

    @Synchronized
    fun setMeta(key: String, value: String) {
        val cv = ContentValues().apply {
            put("k", key)
            put("v", value)
        }
        writableDatabase.insertWithOnConflict("meta", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    @Synchronized
    fun deleteMeta(key: String) {
        writableDatabase.delete("meta", "k = ?", arrayOf(key))
    }

    @Synchronized
    fun ensureDeviceId(): String {
        val cur = getMeta("device_id").trim()
        if (cur.isNotEmpty()) return cur
        val id = "and-" + UUID.randomUUID().toString().replace("-", "").take(10)
        setMeta("device_id", id)
        return id
    }

    @Synchronized
    fun getSettings(): SyncSettings {
        val raw = getMeta("settings_json")
        if (raw.isEmpty()) return SyncSettings()
        return try {
            SyncJson.decodeSettings(JSONObject(raw))
        } catch (_: Exception) {
            SyncSettings()
        }
    }

    @Synchronized
    fun saveSettings(settings: SyncSettings, preserveTimestamp: Boolean = false) {
        val next = if (preserveTimestamp) {
            settings
        } else {
            settings.copy(updatedAt = TimeFmt.formatUtc(System.currentTimeMillis()))
        }
        setMeta("settings_json", SyncJson.encodeSettings(next).toString())
    }

    @Synchronized
    fun getTimerState(): TimerState? {
        val raw = getMeta("timer_state")
        if (raw.isEmpty()) return null
        return try {
            SyncJson.decodeTimerState(JSONObject(raw))
        } catch (_: Exception) {
            null
        }
    }

    @Synchronized
    fun saveTimerState(st: TimerState?) {
        if (st == null || st.key.isBlank()) {
            deleteMeta("timer_state")
        } else {
            setMeta("timer_state", SyncJson.encodeTimerState(st).toString())
        }
    }

    @Synchronized
    fun listStudyTopics(includeArchived: Boolean = false): List<StudyTopic> {
        val out = ArrayList<StudyTopic>()
        val sql = buildString {
            append("SELECT id, name, category, color, total_minutes, archived, created_at, updated_at FROM study_topics ")
            if (!includeArchived) append("WHERE archived = 0 ")
            append("ORDER BY updated_at DESC, name ASC")
        }
        readableDatabase.rawQuery(sql, null).use { c ->
            while (c.moveToNext()) {
                out.add(
                    StudyTopic(
                        id = c.getString(0),
                        name = c.getString(1),
                        category = c.getString(2),
                        color = c.getString(3),
                        totalMinutes = c.getInt(4),
                        archived = c.getInt(5) != 0,
                        createdAt = c.getString(6),
                        updatedAt = c.getString(7),
                    ),
                )
            }
        }
        return out
    }

    @Synchronized
    fun getTopic(id: String): StudyTopic? = listStudyTopics(includeArchived = true).firstOrNull { it.id == id }

    @Synchronized
    fun createTopic(nameRaw: String, catRaw: String, colorRaw: String): StudyTopic {
        val name = nameRaw.trim()
        require(name.isNotEmpty()) { "Topic name is required" }
        val cat = catRaw.trim().ifEmpty { "General" }
        val col = colorRaw.trim().let { if (it.matches(Regex("^#[0-9a-fA-F]{6}$"))) it else "#38bdf8" }
        val now = TimeFmt.formatUtc(System.currentTimeMillis())
        val slug = name.lowercase(Locale.US).replace(Regex("[^a-z0-9]+"), "-").trim('-').take(20).ifEmpty { "study" }
        val id = "topic:$slug-${java.lang.Long.toString(System.currentTimeMillis(), 36)}"
        val topic = StudyTopic(id = id, name = name, category = cat, color = col, createdAt = now, updatedAt = now)
        upsertTopic(topic)
        return topic
    }

    @Synchronized
    fun upsertTopic(t: StudyTopic) {
        val cv = ContentValues().apply {
            put("id", t.id)
            put("name", t.name)
            put("category", t.category)
            put("color", t.color)
            put("total_minutes", t.totalMinutes.coerceAtLeast(0))
            put("archived", if (t.archived) 1 else 0)
            put("created_at", t.createdAt)
            put("updated_at", t.updatedAt)
        }
        val db = writableDatabase
        db.beginTransaction()
        try {
            db.insertWithOnConflict("study_topics", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
            db.delete("sync_tombstones", "entity_type = 'topic' AND entity_key = ?", arrayOf(t.id))
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    @Synchronized
    fun listProblems(): List<Problem> {
        val out = ArrayList<Problem>()
        readableDatabase.rawQuery(
            """
            SELECT key, contest_id, idx, name, rating, contest_name, contest_date, deadline,
                   status, solved_at, time_minutes, source, tags_json, notes, created_at, updated_at
            FROM problems
            """.trimIndent(),
            null,
        ).use { c ->
            while (c.moveToNext()) {
                val cid = c.getInt(1)
                val idx = c.getString(2)
                val tags = try {
                    val arr = JSONArray(c.getString(12))
                    List(arr.length()) { i -> arr.optString(i, "") }.filter { it.isNotEmpty() }
                } catch (_: Exception) {
                    emptyList()
                }
                out.add(
                    Problem(
                        key = c.getString(0),
                        contestId = cid,
                        index = idx,
                        name = c.getString(3),
                        rating = c.getInt(4),
                        contestName = c.getString(5),
                        contestDate = c.getString(6),
                        deadline = c.getString(7),
                        status = c.getString(8),
                        solvedAt = c.getString(9),
                        timeMinutes = c.getInt(10),
                        source = c.getString(11),
                        tags = tags,
                        notes = c.getString(13),
                        problemUrl = cfProblemUrl(cid, idx),
                        contestUrl = cfContestUrl(cid),
                        createdAt = c.getString(14),
                        updatedAt = c.getString(15),
                    ),
                )
            }
        }
        return sortProblemsPriority(out)
    }

    @Synchronized
    fun getProblem(key: String): Problem? = listProblems().firstOrNull { it.key == key }

    @Synchronized
    fun updateProblemStatus(key: String, status: String, nowMs: Long = System.currentTimeMillis()): Problem? {
        val existing = getProblem(key) ?: return null
        val nowIso = TimeFmt.formatUtc(nowMs)
        val solvedAt = when {
            status == STATUS_SOLVED && existing.solvedAt.isEmpty() -> nowIso
            status != STATUS_SOLVED -> ""
            else -> existing.solvedAt
        }
        val cv = ContentValues().apply {
            put("status", status)
            put("solved_at", solvedAt)
            put("updated_at", nowIso)
        }
        writableDatabase.update("problems", cv, "key = ?", arrayOf(key))
        return getProblem(key)
    }

    @Synchronized
    fun listSessions(): List<StudySession> {
        val out = ArrayList<StudySession>()
        readableDatabase.rawQuery(
            """
            SELECT client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at
            FROM study_sessions
            ORDER BY study_date DESC, created_at DESC
            """.trimIndent(),
            null,
        ).use { c ->
            while (c.moveToNext()) {
                out.add(
                    StudySession(
                        clientId = c.getString(0),
                        kind = c.getString(1),
                        refKey = c.getString(2),
                        title = c.getString(3),
                        category = c.getString(4),
                        color = c.getString(5),
                        studyDate = c.getString(6),
                        minutes = c.getInt(7),
                        notes = c.getString(8),
                        createdAt = c.getString(9),
                    ),
                )
            }
        }
        return out
    }

    @Synchronized
    fun recordStudySession(
        kindRaw: String,
        refKey: String,
        title: String,
        category: String,
        color: String,
        studyDate: String,
        minutes: Int,
        notes: String = "",
        markSolved: Boolean = false,
        nowMs: Long = System.currentTimeMillis(),
    ): StudySession? {
        val kind = if (kindRaw == KIND_PROBLEM && refKey.isNotBlank()) KIND_PROBLEM else KIND_TOPIC
        val nowIso = TimeFmt.formatUtc(nowMs)
        val dateStr = studyDate.ifBlank { TimeFmt.todayLocalIso(nowMs) }
        val clientId = "and-${UUID.randomUUID().toString().replace("-", "").take(12)}"

        val db = writableDatabase
        db.beginTransaction()
        try {
            if (minutes > 0) {
                val cv = ContentValues().apply {
                    put("client_id", clientId)
                    put("kind", kind)
                    put("ref_key", refKey)
                    put("title", title.trim().ifEmpty { "General Study" })
                    put("category", category.trim().ifEmpty { "General" })
                    put("color", color.trim().ifEmpty { "#38bdf8" })
                    put("study_date", dateStr)
                    put("minutes", minutes)
                    put("notes", notes.trim())
                    put("created_at", nowIso)
                }
                db.insertWithOnConflict("study_sessions", null, cv, SQLiteDatabase.CONFLICT_ABORT)
                if (kind == KIND_TOPIC && refKey.isNotBlank()) {
                    db.execSQL(
                        "UPDATE study_topics SET total_minutes = total_minutes + ?, updated_at = ? WHERE id = ?",
                        arrayOf<Any>(minutes, nowIso, refKey),
                    )
                } else if (kind == KIND_PROBLEM && refKey.isNotBlank()) {
                    db.execSQL(
                        "UPDATE problems SET time_minutes = time_minutes + ?, updated_at = ? WHERE key = ?",
                        arrayOf<Any>(minutes, nowIso, refKey),
                    )
                }
            }
            if (markSolved && kind == KIND_PROBLEM && refKey.isNotBlank()) {
                db.execSQL(
                    """
                    UPDATE problems
                    SET status = ?,
                        solved_at = CASE WHEN solved_at = '' THEN ? ELSE solved_at END,
                        updated_at = ?
                    WHERE key = ?
                    """.trimIndent(),
                    arrayOf<Any>(STATUS_SOLVED, nowIso, nowIso, refKey),
                )
            }
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
        return if (minutes > 0) {
            StudySession(
                clientId = clientId,
                kind = kind,
                refKey = refKey,
                title = title,
                category = category,
                color = color,
                studyDate = dateStr,
                minutes = minutes,
                notes = notes,
                createdAt = nowIso,
            )
        } else {
            null
        }
    }

    @Synchronized
    fun deleteStudySession(clientId: String, nowMs: Long = System.currentTimeMillis()) {
        val nowIso = TimeFmt.formatUtc(nowMs)
        val db = writableDatabase
        db.beginTransaction()
        try {
            var kind = ""
            var refKey = ""
            var mins = 0
            db.rawQuery(
                "SELECT kind, ref_key, minutes FROM study_sessions WHERE client_id = ?",
                arrayOf(clientId),
            ).use { c ->
                if (c.moveToFirst()) {
                    kind = c.getString(0)
                    refKey = c.getString(1)
                    mins = c.getInt(2)
                }
            }
            db.delete("study_sessions", "client_id = ?", arrayOf(clientId))
            if (mins > 0 && refKey.isNotEmpty()) {
                if (kind == KIND_TOPIC) {
                    db.execSQL(
                        "UPDATE study_topics SET total_minutes = MAX(0, total_minutes - ?), updated_at = ? WHERE id = ?",
                        arrayOf<Any>(mins, nowIso, refKey),
                    )
                } else {
                    db.execSQL(
                        "UPDATE problems SET time_minutes = MAX(0, time_minutes - ?), updated_at = ? WHERE key = ?",
                        arrayOf<Any>(mins, nowIso, refKey),
                    )
                }
            }
            val tomb = ContentValues().apply {
                put("entity_type", "session")
                put("entity_key", clientId)
                put("deleted_at", nowIso)
            }
            db.insertWithOnConflict("sync_tombstones", null, tomb, SQLiteDatabase.CONFLICT_REPLACE)
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    @Synchronized
    fun listTombstones(): List<Tombstone> {
        val out = ArrayList<Tombstone>()
        readableDatabase.rawQuery("SELECT entity_type, entity_key, deleted_at FROM sync_tombstones", null).use { c ->
            while (c.moveToNext()) {
                out.add(Tombstone(c.getString(0), c.getString(1), c.getString(2)))
            }
        }
        return out
    }

    @Synchronized
    fun buildLocalSnapshot(nowMs: Long = System.currentTimeMillis()): SyncSnapshot =
        SyncMerge.normalizeSnapshot(
            SyncSnapshot(
                schemaVersion = SYNC_SCHEMA_VERSION,
                updatedAt = TimeFmt.formatUtc(nowMs),
                updatedBy = ensureDeviceId(),
                settings = getSettings(),
                timerState = getTimerState(),
                problems = listProblems(),
                studyTopics = listStudyTopics(includeArchived = true),
                studySessions = listSessions(),
                tombstones = listTombstones(),
            ),
        )

    @Synchronized
    fun applyMergedSnapshot(merged: SyncSnapshot) {
        val db = writableDatabase
        db.beginTransaction()
        try {
            db.delete("problems", null, null)
            for (p in merged.problems) {
                val cv = ContentValues().apply {
                    put("key", p.key)
                    put("contest_id", p.contestId)
                    put("idx", p.index)
                    put("name", p.name)
                    put("rating", p.rating)
                    put("contest_name", p.contestName)
                    put("contest_date", p.contestDate)
                    put("deadline", p.deadline)
                    put("status", p.status)
                    put("solved_at", p.solvedAt)
                    put("time_minutes", p.timeMinutes)
                    put("source", p.source)
                    put("tags_json", JSONArray(p.tags).toString())
                    put("notes", p.notes)
                    put("created_at", p.createdAt)
                    put("updated_at", p.updatedAt)
                }
                db.insertWithOnConflict("problems", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
            }

            db.delete("study_topics", null, null)
            for (t in merged.studyTopics) {
                val cv = ContentValues().apply {
                    put("id", t.id)
                    put("name", t.name)
                    put("category", t.category)
                    put("color", t.color)
                    put("total_minutes", t.totalMinutes)
                    put("archived", if (t.archived) 1 else 0)
                    put("created_at", t.createdAt)
                    put("updated_at", t.updatedAt)
                }
                db.insertWithOnConflict("study_topics", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
            }

            db.delete("study_sessions", null, null)
            for (s in merged.studySessions) {
                val key = SyncMerge.sessionMergeKey(s)
                val cv = ContentValues().apply {
                    put("client_id", key)
                    put("kind", s.kind)
                    put("ref_key", s.refKey)
                    put("title", s.title)
                    put("category", s.category)
                    put("color", s.color)
                    put("study_date", s.studyDate)
                    put("minutes", s.minutes)
                    put("notes", s.notes)
                    put("created_at", s.createdAt)
                }
                db.insertWithOnConflict("study_sessions", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
            }

            db.delete("sync_tombstones", null, null)
            for (tb in merged.tombstones) {
                val cv = ContentValues().apply {
                    put("entity_type", tb.entityType)
                    put("entity_key", tb.entityKey)
                    put("deleted_at", tb.deletedAt)
                }
                db.insertWithOnConflict("sync_tombstones", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
            }

            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
        merged.settings?.let { saveSettings(it, preserveTimestamp = true) }
        saveTimerState(merged.timerState)
    }

    @Synchronized
    fun computeStats(nowMs: Long = System.currentTimeMillis()): DashboardStats {
        val settings = getSettings()
        val problems = listProblems()
        val sessions = listSessions()
        val today = TimeFmt.localDateOf(nowMs)
        val todayStr = today.toString()
        val weekStart = today.minusDays(((today.dayOfWeek.value - 1).toLong())).toString()
        val labelFmt = DateTimeFormatter.ofPattern("d MMM", Locale.US)

        val dateMin = HashMap<String, Int>()
        val dateCfMin = HashMap<String, Int>()
        val dateCustMin = HashMap<String, Int>()
        val dateSolved = HashMap<String, Int>()
        val todayBuckets = LinkedHashMap<String, CategoryStat>()

        for (s in sessions) {
            if (s.minutes <= 0 || s.studyDate.isEmpty()) continue
            dateMin[s.studyDate] = (dateMin[s.studyDate] ?: 0) + s.minutes
            if (s.kind == KIND_PROBLEM) {
                dateCfMin[s.studyDate] = (dateCfMin[s.studyDate] ?: 0) + s.minutes
            } else {
                dateCustMin[s.studyDate] = (dateCustMin[s.studyDate] ?: 0) + s.minutes
            }
            if (s.studyDate == todayStr) {
                val bKey = "${s.kind}|${s.refKey.ifEmpty { s.title }}"
                val cur = todayBuckets[bKey]
                if (cur == null) {
                    todayBuckets[bKey] = CategoryStat(
                        key = bKey,
                        label = s.title.ifEmpty { "Study" },
                        category = s.category,
                        kind = s.kind,
                        color = s.color.ifEmpty { if (s.kind == KIND_PROBLEM) "#f59e0b" else "#38bdf8" },
                        minutes = s.minutes,
                        percent = 0.0,
                    )
                } else {
                    todayBuckets[bKey] = cur.copy(minutes = cur.minutes + s.minutes)
                }
            }
        }

        for (p in problems) {
            if (p.status == STATUS_SOLVED && p.solvedAt.isNotEmpty()) {
                val ms = TimeFmt.parseInstantMs(p.solvedAt)
                val dStr = if (ms != null) {
                    TimeFmt.localDateOf(ms).toString()
                } else {
                    p.solvedAt.take(10)
                }
                dateSolved[dStr] = (dateSolved[dStr] ?: 0) + 1
            }
        }

        val studiedTodayMin = dateMin[todayStr] ?: 0
        val studiedWeekMin = dateMin.entries.filter { it.key >= weekStart && it.key <= todayStr }.sumOf { it.value }
        val solvedToday = dateSolved[todayStr] ?: 0

        val breakdown = if (studiedTodayMin > 0) {
            todayBuckets.values
                .sortedByDescending { it.minutes }
                .map { it.copy(percent = (it.minutes * 100.0 / studiedTodayMin)) }
        } else {
            emptyList()
        }

        // Compute study streak (consecutive active days with >0m studied up to today or yesterday)
        val activeDates = dateMin.filterValues { it > 0 }.keys
        var studyStreak = 0
        if (activeDates.isNotEmpty()) {
            var cursor = if (activeDates.contains(todayStr)) today else today.minusDays(1)
            while (activeDates.contains(cursor.toString())) {
                studyStreak++
                cursor = cursor.minusDays(1)
            }
        }
        var bestStreak = 0
        var run = 0
        var prevDate: LocalDate? = null
        for (dStr in activeDates.sorted()) {
            val d = try { LocalDate.parse(dStr) } catch (_: Exception) { continue }
            run = if (prevDate != null && prevDate.plusDays(1) == d) run + 1 else 1
            bestStreak = max(bestStreak, run)
            prevDate = d
        }

        val last7 = (6 downTo 0).map { offset ->
            val d = today.minusDays(offset.toLong())
            val dStr = d.toString()
            DayStat(
                date = dStr,
                label = if (offset == 0) "Today" else d.format(labelFmt),
                cfMinutes = dateCfMin[dStr] ?: 0,
                customMinutes = dateCustMin[dStr] ?: 0,
                solvedCount = dateSolved[dStr] ?: 0,
            )
        }

        return DashboardStats(
            goalStudyMin = settings.goalStudyMin.coerceIn(15, 960),
            goalDay = settings.goalDay.coerceAtLeast(1),
            studiedTodayMin = studiedTodayMin,
            studiedWeekMin = studiedWeekMin,
            studyStreak = studyStreak,
            bestStudyStreak = bestStreak,
            solvedToday = solvedToday,
            todayBreakdown = breakdown,
            last7Days = last7,
            recentSessions = sessions.take(15),
        )
    }

    private fun sortProblemsPriority(list: List<Problem>): List<Problem> {
        fun rank(status: String) = when (status) {
            STATUS_DOING -> 0
            STATUS_TODO -> 1
            STATUS_SKIPPED -> 2
            else -> 3
        }
        return list.sortedWith(
            compareBy<Problem> { rank(it.status) }
                .thenBy { it.deadline.ifEmpty { "9999-99-99" } }
                .thenByDescending { it.contestId }
                .thenBy { it.index },
        )
    }
}
