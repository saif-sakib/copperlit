package com.copperlit.app.data

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import androidx.core.database.sqlite.transaction
import com.copperlit.app.cf.ProblemPlanner
import com.copperlit.app.model.*
import com.copperlit.app.sync.SyncMerge
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import org.json.JSONArray
import org.json.JSONObject
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import java.util.UUID
import kotlin.math.max

internal data class AppliedSnapshot(val snapshot: SyncSnapshot, val stats: MergeStats, val changed: Boolean)

class CopperlitDb(context: Context) : SQLiteOpenHelper(context, "copperlit.db", null, 3) {

    companion object {
        private val remoteTimerUpdates = MutableSharedFlow<Unit>(
            extraBufferCapacity = 1,
            onBufferOverflow = BufferOverflow.DROP_OLDEST,
        )
        internal val timerUpdatedBySync = remoteTimerUpdates.asSharedFlow()
    }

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
                deadline_auto INTEGER NOT NULL DEFAULT 0,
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
        createBreaksTable(db)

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

    override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) {
        if (oldVersion < 2) {
            var hasDeadlineAuto = false
            db.rawQuery("PRAGMA table_info(problems)", null).use { c ->
                val nameCol = c.getColumnIndex("name")
                while (c.moveToNext()) {
                    if (nameCol >= 0 && c.getString(nameCol) == "deadline_auto") {
                        hasDeadlineAuto = true
                        break
                    }
                }
            }
            if (!hasDeadlineAuto) {
                db.execSQL("ALTER TABLE problems ADD COLUMN deadline_auto INTEGER NOT NULL DEFAULT 0;")
            }
        }
        if (oldVersion < 3) {
            createBreaksTable(db)
            db.delete("meta", "k IN ('lan_url', 'lan_token', 'lan_auto_sync', 'pill_position', 'pill_center_v2')", null)
        }
    }

    private fun createBreaksTable(db: SQLiteDatabase) {
        db.execSQL(
            """
            CREATE TABLE IF NOT EXISTS focus_breaks (
                id INTEGER PRIMARY KEY,
                started_at_ms INTEGER NOT NULL,
                ended_at_ms INTEGER,
                resume_revision INTEGER,
                resume_device TEXT NOT NULL DEFAULT ''
            )
            """.trimIndent(),
        )
        db.execSQL("CREATE INDEX IF NOT EXISTS focus_break_end ON focus_breaks(ended_at_ms)")
    }

    @Synchronized
    internal fun activeBreak(): ActiveBreak? {
        readableDatabase.rawQuery(
            "SELECT id, started_at_ms, resume_revision, resume_device FROM focus_breaks WHERE ended_at_ms IS NULL LIMIT 1",
            null,
        ).use { row ->
            if (!row.moveToFirst()) return null
            return ActiveBreak(row.getLong(0), row.getLong(1), if (row.isNull(2)) null else row.getLong(2), row.getString(3))
        }
    }

    @Synchronized
    internal fun startBreak(nowMs: Long, studyToResume: TimerState?): ActiveBreak {
        val values = ContentValues().apply {
            put("started_at_ms", nowMs)
            put("resume_revision", studyToResume?.rev)
            put("resume_device", studyToResume?.updatedBy.orEmpty())
        }
        val id = writableDatabase.insertOrThrow("focus_breaks", null, values)
        return ActiveBreak(id, nowMs, studyToResume?.rev, studyToResume?.updatedBy.orEmpty())
    }

    @Synchronized
    internal fun finishBreak(active: ActiveBreak, nowMs: Long) {
        val values = ContentValues().apply { put("ended_at_ms", maxOf(active.startedAtMs, nowMs)) }
        writableDatabase.update("focus_breaks", values, "id = ? AND ended_at_ms IS NULL", arrayOf(active.id.toString()))
    }

    @Synchronized
    internal fun completedBreaks(day: BreakDay): BreakTotals {
        readableDatabase.rawQuery(
            """
            SELECT COUNT(*), COALESCE(SUM(MIN(ended_at_ms, CAST(? AS INTEGER)) - MAX(started_at_ms, CAST(? AS INTEGER))), 0)
            FROM focus_breaks
            WHERE ended_at_ms > ? AND started_at_ms < ?
            """.trimIndent(),
            arrayOf(day.endMs.toString(), day.startMs.toString(), day.startMs.toString(), day.endMs.toString()),
        ).use { row ->
            row.moveToFirst()
            return BreakTotals(row.getInt(0), row.getLong(1))
        }
    }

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
    internal fun updateMeta(vararg entries: Pair<String, String?>) = inTransaction {
        for ((key, value) in entries) {
            if (value == null) deleteMeta(key) else setMeta(key, value)
        }
    }

    @Synchronized
    internal fun <T> inTransaction(block: () -> T): T =
        writableDatabase.transaction(exclusive = false) { block() }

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
    fun updateTopic(
        id: String,
        nameRaw: String,
        catRaw: String,
        colorRaw: String,
        nowMs: Long = System.currentTimeMillis(),
    ): StudyTopic? {
        val existing = getTopic(id) ?: return null
        val name = nameRaw.trim()
        require(name.isNotEmpty()) { "Topic name is required" }
        val cat = catRaw.trim().ifEmpty { "General" }
        val col = colorRaw.trim().let { if (it.matches(Regex("^#[0-9a-fA-F]{6}$"))) it else existing.color }
        val nowIso = TimeFmt.formatUtc(nowMs)
        val cv = ContentValues().apply {
            put("name", name)
            put("category", cat)
            put("color", col)
            put("updated_at", nowIso)
        }
        writableDatabase.update("study_topics", cv, "id = ?", arrayOf(id))
        return getTopic(id)
    }

    @Synchronized
    fun deleteTopic(id: String, nowMs: Long = System.currentTimeMillis()) {
        val nowIso = TimeFmt.formatUtc(nowMs)
        val db = writableDatabase
        db.beginTransaction()
        try {
            db.delete("study_topics", "id = ?", arrayOf(id))
            clearTimerTarget(KIND_TOPIC, id)
            val tomb = ContentValues().apply {
                put("entity_type", "topic")
                put("entity_key", id)
                put("deleted_at", nowIso)
            }
            db.insertWithOnConflict("sync_tombstones", null, tomb, SQLiteDatabase.CONFLICT_REPLACE)
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    @Synchronized
    fun listProblems(sortBy: String = SORT_PRIORITY): List<Problem> {
        val out = ArrayList<Problem>()
        readableDatabase.rawQuery(
            """
            SELECT key, contest_id, idx, name, rating, contest_name, contest_date, deadline,
                   status, solved_at, time_minutes, source, tags_json, notes, created_at, updated_at, deadline_auto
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
                        deadlineAuto = c.getInt(16) != 0,
                    ),
                )
            }
        }
        val cfg = getSettings()
        return ProblemPlanner.sortProblems(out, sortBy, cfg.planOrder, cfg.shuffleSeed)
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
    fun insertProblemsIgnore(rows: List<Problem>): Int {
        if (rows.isEmpty()) return 0
        val db = writableDatabase
        var inserted = 0
        db.beginTransaction()
        try {
            for (p in rows) {
                val cv = ContentValues().apply {
                    put("key", p.key)
                    put("contest_id", p.contestId)
                    put("idx", p.index)
                    put("name", p.name)
                    put("rating", p.rating)
                    put("contest_name", p.contestName)
                    put("contest_date", p.contestDate)
                    put("deadline", p.deadline)
                    put("deadline_auto", if (p.deadlineAuto) 1 else 0)
                    put("status", p.status)
                    put("solved_at", p.solvedAt)
                    put("time_minutes", p.timeMinutes)
                    put("source", p.source)
                    put("tags_json", JSONArray(p.tags).toString())
                    put("notes", p.notes)
                    put("created_at", p.createdAt)
                    put("updated_at", p.updatedAt)
                }
                if (db.insertWithOnConflict("problems", null, cv, SQLiteDatabase.CONFLICT_IGNORE) != -1L) {
                    inserted++
                }
            }
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
        return inserted
    }

    @Synchronized
    fun upsertManualProblem(
        contestId: Int,
        index: String,
        name: String,
        rating: Int = 0,
        contestName: String = "",
        contestDate: String = "",
        deadline: String = "",
        notes: String = "",
        source: String = "Manual",
        tags: List<String> = emptyList(),
        nowMs: Long = System.currentTimeMillis(),
    ): Problem {
        val cleanIdx = index.trim().uppercase(Locale.US)
        val key = "$contestId#$cleanIdx"
        val nowIso = TimeFmt.formatUtc(nowMs)
        val existing = getProblem(key)
        val cleanDeadline = deadline.trim()
        val finalDeadline = cleanDeadline.ifEmpty { existing?.deadline ?: "" }
        val finalDeadlineAuto = if (cleanDeadline.isNotEmpty()) false else (existing?.deadlineAuto ?: false)
        val finalNotes = notes.trim().ifEmpty { existing?.notes ?: "" }
        val finalName = name.trim().ifEmpty { existing?.name ?: "Problem $key" }
        val finalContest = contestName.trim().ifEmpty { existing?.contestName ?: "Contest $contestId" }
        val finalContestDate = contestDate.trim().ifEmpty { existing?.contestDate ?: "" }
        val finalTags = if (tags.isNotEmpty()) tags else (existing?.tags ?: emptyList())

        val cv = ContentValues().apply {
            put("key", key)
            put("contest_id", contestId)
            put("idx", cleanIdx)
            put("name", finalName)
            put("rating", if (rating > 0) rating else (existing?.rating ?: 0))
            put("contest_name", finalContest)
            put("contest_date", finalContestDate)
            put("deadline", finalDeadline)
            put("deadline_auto", if (finalDeadlineAuto) 1 else 0)
            put("status", existing?.status ?: STATUS_TODO)
            put("solved_at", existing?.solvedAt ?: "")
            put("time_minutes", existing?.timeMinutes ?: 0)
            put("source", existing?.source ?: source.ifBlank { "Manual" })
            put("tags_json", JSONArray(finalTags).toString())
            put("notes", finalNotes)
            put("created_at", existing?.createdAt?.ifEmpty { nowIso } ?: nowIso)
            put("updated_at", nowIso)
        }
        val db = writableDatabase
        db.beginTransaction()
        try {
            db.insertWithOnConflict("problems", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
            db.delete("sync_tombstones", "entity_type = 'problem' AND entity_key = ?", arrayOf(key))
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
        return getProblem(key)!!
    }

    @Synchronized
    fun updateProblemDetails(
        key: String,
        notes: String,
        deadline: String,
        status: String,
        nowMs: Long = System.currentTimeMillis(),
    ): Problem? {
        val cur = getProblem(key) ?: return null
        val cleanStatus = status.ifEmpty { cur.status }
        val cleanDeadline = deadline.trim()
        val deadlineAuto = cur.deadlineAuto && cleanDeadline == cur.deadline
        val nowIso = TimeFmt.formatUtc(nowMs)
        val solvedAt = when {
            cleanStatus == STATUS_SOLVED && cur.solvedAt.isEmpty() -> nowIso
            cleanStatus != STATUS_SOLVED -> ""
            else -> cur.solvedAt
        }
        val cv = ContentValues().apply {
            put("notes", notes.trim())
            put("deadline", cleanDeadline)
            put("deadline_auto", if (deadlineAuto) 1 else 0)
            put("status", cleanStatus)
            put("solved_at", solvedAt)
            put("updated_at", nowIso)
        }
        writableDatabase.update("problems", cv, "key = ?", arrayOf(key))
        return getProblem(key)
    }

    @Synchronized
    fun bulkUpdateProblemMetadata(
        patches: List<ProblemMetadataPatch>,
        nowMs: Long = System.currentTimeMillis(),
    ): Int {
        if (patches.isEmpty()) return 0
        val nowIso = TimeFmt.formatUtc(nowMs)
        val db = writableDatabase
        db.beginTransaction()
        try {
            val stmt = db.compileStatement(
                "UPDATE problems SET name = ?, rating = ?, contest_name = ?, contest_date = ?, tags_json = ?, updated_at = ? WHERE key = ?",
            )
            for (p in patches) {
                stmt.clearBindings()
                stmt.bindString(1, p.name)
                stmt.bindLong(2, p.rating.toLong())
                stmt.bindString(3, p.contestName)
                stmt.bindString(4, p.contestDate)
                stmt.bindString(5, JSONArray(p.tags).toString())
                stmt.bindString(6, nowIso)
                stmt.bindString(7, p.key)
                stmt.executeUpdateDelete()
            }
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
        return patches.size
    }

    @Synchronized
    fun deleteProblem(key: String, nowMs: Long = System.currentTimeMillis()) {
        val nowIso = TimeFmt.formatUtc(nowMs)
        val db = writableDatabase
        db.beginTransaction()
        try {
            db.delete("problems", "key = ?", arrayOf(key))
            clearTimerTarget(KIND_PROBLEM, key)
            val tomb = ContentValues().apply {
                put("entity_type", "problem")
                put("entity_key", key)
                put("deleted_at", nowIso)
            }
            db.insertWithOnConflict("sync_tombstones", null, tomb, SQLiteDatabase.CONFLICT_REPLACE)
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    private fun clearTimerTarget(kind: String, key: String) {
        val timer = getTimerState()
        if (timer?.kind == kind && timer.key == key) saveTimerState(null)
    }

    @Synchronized
    fun reconcileSyncedProblems(
        solvedMap: Map<String, String>,
        revertKeys: List<String>,
        settings: SyncSettings,
        seed: String,
        nowMs: Long = System.currentTimeMillis(),
    ): Int {
        val nowIso = TimeFmt.formatUtc(nowMs)
        val db = writableDatabase
        var scheduled = 0
        db.beginTransaction()
        try {
            if (solvedMap.isNotEmpty()) {
                val stmt = db.compileStatement("UPDATE problems SET status = ?, solved_at = ?, updated_at = ? WHERE key = ?")
                for ((key, solvedAt) in solvedMap) {
                    stmt.clearBindings()
                    stmt.bindString(1, STATUS_SOLVED)
                    stmt.bindString(2, solvedAt)
                    stmt.bindString(3, nowIso)
                    stmt.bindString(4, key)
                    stmt.executeUpdateDelete()
                }
            }
            if (revertKeys.isNotEmpty()) {
                val stmt = db.compileStatement("UPDATE problems SET status = ?, solved_at = '', updated_at = ? WHERE key = ?")
                for (key in revertKeys) {
                    stmt.clearBindings()
                    stmt.bindString(1, STATUS_TODO)
                    stmt.bindString(2, nowIso)
                    stmt.bindString(3, key)
                    stmt.executeUpdateDelete()
                }
            }

            val mode = when {
                settings.planMode == PLAN_MODE_REPLAN_ALL -> ProblemPlanner.ScheduleMode.ALL
                solvedMap.isNotEmpty() -> ProblemPlanner.ScheduleMode.REFILL
                else -> ProblemPlanner.ScheduleMode.NEW
            }
            scheduled = scheduleDeadlinesInTx(db, settings, seed, mode, nowMs)
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
        return scheduled
    }

    @Synchronized
    fun scheduleDeadlines(
        settings: SyncSettings,
        seed: String,
        mode: ProblemPlanner.ScheduleMode,
        nowMs: Long = System.currentTimeMillis(),
    ): Int {
        val db = writableDatabase
        var count = 0
        db.beginTransaction()
        try {
            count = scheduleDeadlinesInTx(db, settings, seed, mode, nowMs)
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
        return count
    }

    private fun scheduleDeadlinesInTx(
        db: SQLiteDatabase,
        settings: SyncSettings,
        seed: String,
        mode: ProblemPlanner.ScheduleMode,
        nowMs: Long,
    ): Int {
        val pending = ArrayList<Problem>()
        db.rawQuery(
            """
            SELECT key, contest_id, idx, name, rating, contest_name, contest_date, deadline,
                   status, solved_at, time_minutes, source, notes, created_at, updated_at, deadline_auto
            FROM problems
            WHERE status IN (?, ?)
            """.trimIndent(),
            arrayOf(STATUS_TODO, STATUS_DOING),
        ).use { c ->
            while (c.moveToNext()) {
                pending.add(
                    Problem(
                        key = c.getString(0),
                        contestId = c.getInt(1),
                        index = c.getString(2),
                        name = c.getString(3),
                        rating = c.getInt(4),
                        contestName = c.getString(5),
                        contestDate = c.getString(6),
                        deadline = c.getString(7),
                        status = c.getString(8),
                        solvedAt = c.getString(9),
                        timeMinutes = c.getInt(10),
                        source = c.getString(11),
                        notes = c.getString(12),
                        createdAt = c.getString(13),
                        updatedAt = c.getString(14),
                        deadlineAuto = c.getInt(15) != 0,
                    ),
                )
            }
        }
        val today = TimeFmt.localDateOf(nowMs)
        val deadlines = ProblemPlanner.planDeadlines(pending, settings, seed, mode, today)
        if (deadlines.isEmpty()) return 0

        val nowIso = TimeFmt.formatUtc(nowMs)
        val stmt = db.compileStatement("UPDATE problems SET deadline = ?, deadline_auto = 1, updated_at = ? WHERE key = ?")
        for ((key, dl) in deadlines) {
            stmt.clearBindings()
            stmt.bindString(1, dl)
            stmt.bindString(2, nowIso)
            stmt.bindString(3, key)
            stmt.executeUpdateDelete()
        }
        return deadlines.size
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

    internal fun mergeRemoteSnapshot(remote: SyncSnapshot, nowMs: Long = System.currentTimeMillis()): AppliedSnapshot {
        // The network request may finish after the user edits data on the phone.
        val result = inTransaction {
            val local = buildLocalSnapshot(nowMs)
            val (merged, stats) = SyncMerge.mergeSnapshots(local, remote, nowMs)
            val changed = !SyncMerge.snapshotsEquivalent(local, merged)
            if (changed) writeMergedSnapshot(merged)
            AppliedSnapshot(merged, stats, changed)
        }
        if (result.stats.adoptedTimer) remoteTimerUpdates.tryEmit(Unit)
        return result
    }

    private fun writeMergedSnapshot(merged: SyncSnapshot) {
        val db = writableDatabase
        val existingAutoMap = HashMap<String, Pair<String, Boolean>>()
        db.rawQuery("SELECT key, deadline, deadline_auto FROM problems", null).use { c ->
            while (c.moveToNext()) {
                existingAutoMap[c.getString(0)] = c.getString(1) to (c.getInt(2) != 0)
            }
        }
        db.delete("problems", null, null)
        for (p in merged.problems) {
            val prev = existingAutoMap[p.key]
            val preserveAuto = prev != null && prev.second && prev.first == p.deadline
            val cv = ContentValues().apply {
                put("key", p.key)
                put("contest_id", p.contestId)
                put("idx", p.index)
                put("name", p.name)
                put("rating", p.rating)
                put("contest_name", p.contestName)
                put("contest_date", p.contestDate)
                put("deadline", p.deadline)
                put("deadline_auto", if (preserveAuto || p.deadlineAuto) 1 else 0)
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

        var solvedToday = 0
        var solvedWeek = 0
        var totalSolved = 0
        var pendingCount = 0
        var dueTodayCount = 0
        var overdueCount = 0

        for (p in problems) {
            val isPending = p.status == STATUS_TODO || p.status == STATUS_DOING
            if (isPending) {
                pendingCount++
                val dl = p.deadline.trim()
                if (dl.isNotEmpty()) {
                    when {
                        dl < todayStr -> overdueCount++
                        dl == todayStr -> dueTodayCount++
                    }
                }
            } else if (p.status == STATUS_SOLVED) {
                totalSolved++
            }
            if (p.status == STATUS_SOLVED && p.solvedAt.isNotEmpty()) {
                val ms = TimeFmt.parseInstantMs(p.solvedAt)
                val dStr = if (ms != null) {
                    TimeFmt.localDateOf(ms).toString()
                } else {
                    p.solvedAt.take(10)
                }
                dateSolved[dStr] = (dateSolved[dStr] ?: 0) + 1
                if (dStr == todayStr) solvedToday++
                if (dStr in weekStart..todayStr) solvedWeek++
            }
        }

        val studiedTodayMin = dateMin[todayStr] ?: 0
        val studiedWeekMin = dateMin.entries.filter { it.key >= weekStart && it.key <= todayStr }.sumOf { it.value }

        val breakdown = if (studiedTodayMin > 0) {
            todayBuckets.values
                .sortedByDescending { it.minutes }
                .map { it.copy(percent = (it.minutes * 100.0 / studiedTodayMin)) }
        } else {
            emptyList()
        }

        fun computeDateStreak(active: Set<String>): Pair<Int, Int> {
            if (active.isEmpty()) return 0 to 0
            var cur = 0
            var cursor = if (active.contains(todayStr)) today else today.minusDays(1)
            while (active.contains(cursor.toString())) {
                cur++
                cursor = cursor.minusDays(1)
            }
            var best = 0
            var run = 0
            var prevDate: LocalDate? = null
            for (dStr in active.sorted()) {
                val d = try { LocalDate.parse(dStr) } catch (_: Exception) { continue }
                run = if (prevDate != null && prevDate.plusDays(1) == d) run + 1 else 1
                best = max(best, run)
                prevDate = d
            }
            return cur to best
        }

        val (studyStreak, bestStreak) = computeDateStreak(dateMin.filterValues { it > 0 }.keys)
        val (solveStreak, bestSolveStreak) = computeDateStreak(dateSolved.filterValues { it > 0 }.keys)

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
            goalWeek = settings.goalWeek.coerceAtLeast(1),
            studiedTodayMin = studiedTodayMin,
            studiedWeekMin = studiedWeekMin,
            studyStreak = studyStreak,
            bestStudyStreak = bestStreak,
            solvedToday = solvedToday,
            solvedWeek = solvedWeek,
            solveStreak = solveStreak,
            bestSolveStreak = bestSolveStreak,
            pendingCount = pendingCount,
            dueTodayCount = dueTodayCount,
            overdueCount = overdueCount,
            totalSolved = totalSolved,
            todayBreakdown = breakdown,
            last7Days = last7,
            recentSessions = sessions.take(15),
        )
    }

    @Synchronized
    fun exportProblemsCsv(): String {
        val sb = StringBuilder()
        fun esc(v: String): String {
            val needQuote = v.contains(',') || v.contains('"') || v.contains('\n') || v.contains('\r')
            return if (needQuote) "\"" + v.replace("\"", "\"\"") + "\"" else v
        }
        sb.append("Problem,Rating,Contest,Idx,Held On,Do By,Status,Solved On,Time,Source,Tags,Notes,Key\r\n")
        for (p in listProblems()) {
            val timeStr = if (p.timeMinutes > 0) "${p.timeMinutes} m" else ""
            val cols = listOf(
                p.name,
                p.rating.toString(),
                p.contestName,
                p.index,
                p.contestDate,
                p.deadline,
                p.status,
                p.solvedAt,
                timeStr,
                p.source,
                p.tags.joinToString(", "),
                p.notes,
                p.key,
            )
            sb.append(cols.joinToString(",") { esc(it) }).append("\r\n")
        }
        return sb.toString()
    }

    @Synchronized
    fun importProblemsCsv(raw: String, nowMs: Long = System.currentTimeMillis()): Int {
        val rows = parseCsvRows(raw.removePrefix("\uFEFF"))
        if (rows.isEmpty()) return 0
        val colIdx = HashMap<String, Int>()
        rows.first().forEachIndexed { idx, h ->
            colIdx[h.trim().lowercase(Locale.US)] = idx
        }
        fun col(row: List<String>, vararg names: String): String {
            for (n in names) {
                val i = colIdx[n] ?: continue
                if (i < row.size) return row[i].trim()
            }
            return ""
        }
        val keyRx = Regex("""^(\d+)#([A-Z0-9]+)$""")
        val digitsRx = Regex("""\d+""")
        val nowIso = TimeFmt.formatUtc(nowMs)
        var imported = 0
        val db = writableDatabase
        db.beginTransaction()
        try {
            for (r in rows.drop(1)) {
                var key = col(r, "key").uppercase(Locale.US)
                if (key.isEmpty()) {
                    val cidStr = col(r, "cid")
                    val idxStr = col(r, "idx", "index").uppercase(Locale.US)
                    if (cidStr.isNotEmpty() && idxStr.isNotEmpty()) key = "$cidStr#$idxStr"
                }
                val m = keyRx.matchEntire(key) ?: continue
                val cid = m.groupValues[1].toIntOrNull() ?: continue
                val idx = m.groupValues[2]
                val name = col(r, "problem", "problem name").ifEmpty { key }
                val rating = digitsRx.find(col(r, "rating"))?.value?.toIntOrNull() ?: 0
                val timeMin = digitsRx.find(col(r, "time"))?.value?.toIntOrNull() ?: 0
                val rawSt = col(r, "status")
                val status = when (rawSt) {
                    STATUS_TODO, STATUS_DOING, STATUS_SOLVED, STATUS_SKIPPED -> rawSt
                    else -> STATUS_TODO
                }
                val source = col(r, "source").ifEmpty { "Codeforces" }
                val tags = splitCsvList(col(r, "tags"))
                val cv = ContentValues().apply {
                    put("key", key)
                    put("contest_id", cid)
                    put("idx", idx)
                    put("name", name)
                    put("rating", rating)
                    put("contest_name", col(r, "contest"))
                    put("contest_date", col(r, "held on", "contest date").take(10))
                    put("deadline", col(r, "do by", "deadline").take(10))
                    put("deadline_auto", 0)
                    put("status", status)
                    put("solved_at", col(r, "solved on"))
                    put("time_minutes", timeMin)
                    put("source", source)
                    put("tags_json", JSONArray(tags).toString())
                    put("notes", col(r, "notes"))
                    put("created_at", nowIso)
                    put("updated_at", nowIso)
                }
                db.insertWithOnConflict("problems", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
                db.delete("sync_tombstones", "entity_type = 'problem' AND entity_key = ?", arrayOf(key))
                imported++
            }
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
        return imported
    }

    private fun parseCsvRows(raw: String): List<List<String>> {
        val rows = ArrayList<List<String>>()
        val curRow = ArrayList<String>()
        val cur = StringBuilder()
        var inQuotes = false
        var i = 0
        while (i < raw.length) {
            val ch = raw[i]
            if (inQuotes) {
                if (ch == '"') {
                    if (i + 1 < raw.length && raw[i + 1] == '"') {
                        cur.append('"')
                        i++
                    } else {
                        inQuotes = false
                    }
                } else {
                    cur.append(ch)
                }
            } else {
                when (ch) {
                    '"' -> inQuotes = true
                    ',' -> {
                        curRow.add(cur.toString())
                        cur.setLength(0)
                    }
                    '\n', '\r' -> {
                        if (ch == '\r' && i + 1 < raw.length && raw[i + 1] == '\n') i++
                        curRow.add(cur.toString())
                        cur.setLength(0)
                        if (curRow.any { it.isNotEmpty() }) rows.add(curRow.toList())
                        curRow.clear()
                    }
                    else -> cur.append(ch)
                }
            }
            i++
        }
        require(!inQuotes) { "The CSV contains an unfinished quoted field." }
        if (cur.isNotEmpty() || curRow.isNotEmpty()) {
            curRow.add(cur.toString())
            if (curRow.any { it.isNotEmpty() }) rows.add(curRow.toList())
        }
        return rows
    }
}
