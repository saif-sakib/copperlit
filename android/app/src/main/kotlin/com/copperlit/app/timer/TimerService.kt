package com.copperlit.app.timer

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.content.res.Configuration
import android.media.RingtoneManager
import android.os.Binder
import android.os.Build
import android.os.IBinder
import android.util.Log
import android.widget.Toast
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import com.copperlit.app.MainActivity
import com.copperlit.app.R
import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.*
import com.copperlit.app.ui.FocusAmbientActivity
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.time.ZoneId

class TimerService : Service() {

    inner class LocalBinder : Binder() {
        fun getService(): TimerService = this@TimerService
    }

    private val binder = LocalBinder()
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private lateinit var db: CopperlitDb
    private lateinit var notifMgr: NotificationManager
    private lateinit var glassPill: GlassPillOverlay

    private var timerState: TimerState = TimerState()
    private var tickJob: Job? = null
    private var overtimeAlerted = false
    private var started = false
    private var foregroundActive = false
    private var activeBreak: ActiveBreak? = null
    private var breakDay: BreakDay? = null
    private var completedBreaks = BreakTotals()

    private val _snapshot = MutableStateFlow(TimerSnapshot())
    val snapshot = _snapshot.asStateFlow()

    private val _events = MutableSharedFlow<String>(extraBufferCapacity = 8)
    val events = _events.asSharedFlow()

    companion object {
        private const val CH_TIMER_LEGACY = "copperlit_timer"
        private const val CH_TIMER_LIVE_LEGACY = "copperlit_timer_live_v2"
        // Retain the channel ID so existing mute choices carry over.
        const val CH_TIMER_BACKGROUND = "copperlit_pill_background"
        private const val CH_TIMER_EVENTS_LEGACY = "copperlit_timer_events"
        private const val CH_ALARM = "copperlit_alarm"
        private const val NOTIF_ID_TIMER = 1001
        private const val NOTIF_ID_ALARM = 1002
        const val ACTION_TOGGLE = "com.copperlit.app.ACTION_TIMER_TOGGLE"
        const val ACTION_SAVE = "com.copperlit.app.ACTION_TIMER_SAVE"

        /**
         * Computes wall-clock Notification `when` base for native Lock Screen / AOD Chronometer.
         */
        fun computeChronometerBase(snap: TimerSnapshot, wallNowMs: Long): Long =
            when {
                snap.breakElapsedMs != null -> wallNowMs - snap.breakElapsedMs
                snap.mode == "down" && !snap.overtime -> wallNowMs + snap.displayMs.coerceAtLeast(0L)
                else -> wallNowMs - snap.displayMs.coerceAtLeast(0L)
            }
    }

    override fun onCreate() {
        super.onCreate()
        db = CopperlitDb(applicationContext)
        notifMgr = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        glassPill = GlassPillOverlay(applicationContext, db, ::toggle)
        ensureChannels()
        restoreFromDb()
        scope.launch {
            CopperlitDb.timerUpdatedBySync.collect { restoreFromDb() }
        }
    }

    override fun onBind(intent: Intent?): IBinder = binder

    fun keepPausedPillInBackground() {
        // While the app screen is open, the paused overlay can use the bound service.
        if (glassPill.isVisible && !foregroundActive) {
            syncForeground(
                _snapshot.value,
                keepPausedPill = true,
                now = System.currentTimeMillis(),
                refreshNotification = false,
            )
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        started = true
        when (intent?.action) {
            ACTION_TOGGLE -> toggle()
            ACTION_SAVE -> runCatching { saveCurrent(markSolved = false) }.onFailure { err ->
                Toast.makeText(applicationContext, err.message ?: "Unable to save session", Toast.LENGTH_SHORT).show()
            }
        }
        if (!foregroundActive) {
            started = false
            stopSelf(startId)
        }
        return START_NOT_STICKY
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        glassPill.repositionForConfigChange()
    }

    override fun onDestroy() {
        tickJob?.cancel()
        glassPill.close()
        scope.cancel()
        db.close()
        super.onDestroy()
    }

    fun reloadFromDb() {
        restoreFromDb()
    }

    fun refreshOverlaySettings() {
        val snap = _snapshot.value
        val keepPausedPill = glassPill.refreshSettings(snap) && foregroundActive
        syncForeground(snap, keepPausedPill, System.currentTimeMillis(), refreshNotification = false)
    }

    private fun restoreFromDb() {
        val now = System.currentTimeMillis()
        val (restoredTimer, restoredBreak) = db.inTransaction {
            val study = db.getTimerState()?.takeIf(::targetExists) ?: defaultTimer()
            val currentBreak = db.activeBreak()
            // A study timer started on another device takes over from a local break.
            if (currentBreak != null && study.startedAt != null) {
                db.finishBreak(currentBreak, now)
                study to null
            } else {
                study to currentBreak
            }
        }
        timerState = restoredTimer
        activeBreak = restoredBreak
        breakDay = null
        overtimeAlerted = computeSnapshot(timerState).overtime
        publish()
    }

    private fun targetExists(st: TimerState): Boolean = when {
        st.key.isBlank() -> false
        st.kind == KIND_TOPIC -> db.getTopic(st.key)?.archived == false
        else -> db.getProblem(st.key) != null
    }

    private fun defaultTimer(): TimerState {
        val topic = db.listStudyTopics().firstOrNull()
        if (topic != null) return TimerState(kind = KIND_TOPIC, key = topic.id)
        val problem = db.listProblems().firstOrNull { it.status == STATUS_DOING || it.status == STATUS_TODO }
        return if (problem != null) TimerState(kind = KIND_PROBLEM, key = problem.key) else TimerState()
    }

    private fun timerForEdit(): TimerState = db.getTimerState()?.takeIf(::targetExists)
        ?: if (timerState.key.isBlank() || (timerState.rev == 0L && targetExists(timerState))) timerState else defaultTimer()

    fun selectTarget(kind: String, key: String) = changeTimer { current, _ ->
        if (current.kind == kind && current.key == key) return@changeTimer current
        require(current.startedAt == null && current.elapsedMs == 0L) {
            "Pause and reset or save current timer first."
        }
        current.copy(kind = kind, key = key).also {
            require(targetExists(it)) { "This study target is no longer available." }
        }
    }

    fun toggle() {
        if (activeBreak != null) {
            endBreak()
            return
        }
        changeTimer { current, now ->
            if (current.key.isBlank()) return@changeTimer current
            if (current.startedAt == null) {
                current.copy(startedAt = now)
            } else {
                current.copy(elapsedMs = currentTotalMs(current, now), startedAt = null)
            }
        }
    }

    fun reset() {
        changeTimer(finishBreak = true) { current, _ ->
            current.copy(elapsedMs = 0L, startedAt = null)
        }
    }

    fun setMode(mode: String) = changeTimer { current, _ ->
        current.copy(mode = if (mode == "down") "down" else "up")
    }

    fun setLimitMinutes(limitMin: Int) = changeTimer { current, _ ->
        current.copy(limitMin = limitMin.coerceIn(1, 300))
    }

    fun startBreak() {
        if (activeBreak != null) return
        val now = System.currentTimeMillis()
        val (paused, currentBreak) = db.inTransaction {
            val current = timerForEdit()
            val pausedStudy = if (current.startedAt != null) {
                storeTimerChange(current, current.copy(elapsedMs = currentTotalMs(current, now), startedAt = null), now)
            } else {
                current
            }
            pausedStudy to db.startBreak(now, pausedStudy.takeIf { current.startedAt != null })
        }
        timerState = paused
        activeBreak = currentBreak
        publish()
        if (currentBreak.resumeRevision != null) _events.tryEmit("changed")
    }

    private fun endBreak() {
        val currentBreak = activeBreak ?: return
        val now = System.currentTimeMillis()
        val (next, resumed) = db.inTransaction {
            val current = timerForEdit()
            db.finishBreak(currentBreak, now)
            if (currentBreak.canResume(current)) {
                storeTimerChange(current, current.copy(startedAt = now), now) to true
            } else {
                current to false
            }
        }
        activeBreak = null
        breakDay = null
        timerState = next
        overtimeAlerted = computeSnapshot(next, now).overtime
        publish()
        if (resumed) _events.tryEmit("changed")
    }

    private fun changeTimer(finishBreak: Boolean = false, transform: (TimerState, Long) -> TimerState) {
        val now = System.currentTimeMillis()
        val endedBreak = activeBreak?.takeIf { finishBreak }
        val (next, changed) = db.inTransaction {
            endedBreak?.let { db.finishBreak(it, now) }
            val current = timerForEdit()
            val updated = transform(current, now)
            if (updated == current) {
                current to false
            } else {
                storeTimerChange(current, updated, now) to true
            }
        }
        if (!changed && next == timerState && endedBreak == null) return
        if (endedBreak != null) {
            activeBreak = null
            breakDay = null
        }
        timerState = next
        overtimeAlerted = computeSnapshot(next, now).overtime
        publish()
        if (changed) _events.tryEmit("changed")
    }

    private fun storeTimerChange(current: TimerState, updated: TimerState, now: Long): TimerState =
        updated.copy(
            rev = current.rev + 1,
            updatedAt = TimeFmt.formatUtc(now),
            updatedBy = db.ensureDeviceId(),
        ).also(db::saveTimerState)

    fun saveCurrent(markSolved: Boolean): String {
        val now = System.currentTimeMillis()
        val (nextState, mins) = db.inTransaction {
            val current = timerForEdit()
            val snap = computeSnapshot(current, now)
            check(snap.key.isNotBlank()) { "Select a study topic or problem first." }
            check(markSolved || snap.totalMs >= 30_000L) {
                "Timer must run for at least 30 seconds before saving."
            }
            val minutes = if (snap.totalMs >= 30_000L) {
                val boundedMs = snap.totalMs.coerceAtMost(Int.MAX_VALUE * 60_000L)
                ((boundedMs + 29_999L) / 60_000L).toInt().coerceAtLeast(1)
            } else {
                0
            }
            val solveProblem = markSolved && snap.kind == KIND_PROBLEM
            db.recordStudySession(
                kindRaw = snap.kind,
                refKey = snap.key,
                title = snap.title,
                category = snap.category.ifEmpty { if (snap.kind == KIND_PROBLEM) "Codeforces" else "General" },
                color = snap.color,
                studyDate = TimeFmt.todayLocalIso(now),
                minutes = minutes,
                markSolved = solveProblem,
                nowMs = now,
            )

            val nextKey = if (solveProblem) {
                db.listProblems().firstOrNull {
                    it.key != snap.key && (it.status == STATUS_DOING || it.status == STATUS_TODO)
                }?.key
            } else {
                null
            }
            val next = storeTimerChange(
                current,
                current.copy(key = nextKey ?: current.key, elapsedMs = 0L, startedAt = null),
                now,
            )
            activeBreak?.let { db.finishBreak(it, now) }
            next to minutes
        }
        timerState = nextState
        if (activeBreak != null) {
            activeBreak = null
            breakDay = null
        }
        overtimeAlerted = false
        publish()
        _events.tryEmit("saved:$mins:$markSolved")
        return if (markSolved) {
            if (mins > 0) "Marked Solved + ${TimeFmt.formatDuration(mins)} saved" else "Marked Solved"
        } else {
            "+${TimeFmt.formatDuration(mins)} saved"
        }
    }

    private fun ensureTicker() {
        if (tickJob?.isActive == true) return
        tickJob = scope.launch {
            while (isActive && (timerState.startedAt != null || activeBreak != null)) {
                delay(1000L)
                val now = System.currentTimeMillis()
                val snap = computeSnapshot(timerState, now)
                _snapshot.value = snap
                val keepPausedPill = glassPill.update(snap) && foregroundActive
                val reachedLimit = snap.running && !snap.onBreak && snap.overtime && !overtimeAlerted
                if (reachedLimit) {
                    overtimeAlerted = true
                    showCountdownAlert(snap)
                }
                syncForeground(snap, keepPausedPill, now, refreshNotification = reachedLimit)
            }
        }
    }

    private fun publish() {
        val now = System.currentTimeMillis()
        val snap = computeSnapshot(timerState, now)
        _snapshot.value = snap
        val keepPausedPill = glassPill.update(snap) && foregroundActive
        if (snap.running || snap.onBreak) {
            ensureTicker()
        } else {
            tickJob?.cancel()
            tickJob = null
        }
        syncForeground(snap, keepPausedPill, now, refreshNotification = true)
    }

    private fun syncForeground(snap: TimerSnapshot, keepPausedPill: Boolean, now: Long, refreshNotification: Boolean) {
        if (!snap.running && !snap.onBreak && !keepPausedPill) {
            if (foregroundActive || started) {
                stopForeground(STOP_FOREGROUND_REMOVE)
                foregroundActive = false
                started = false
                stopSelf()
            }
            return
        }

        if (foregroundActive && !refreshNotification) return
        val notification = buildTimerNotification(snap, now)
        if (foregroundActive) {
            notifMgr.notify(NOTIF_ID_TIMER, notification)
        } else {
            foregroundActive = promoteForeground(notification)
        }
    }

    private fun currentTotalMs(st: TimerState, nowMs: Long = System.currentTimeMillis()): Long {
        val runMs = st.startedAt?.let { (nowMs - it).coerceAtLeast(0L) } ?: 0L
        val elapsed = st.elapsedMs.coerceAtLeast(0L)
        return elapsed + runMs.coerceAtMost(Long.MAX_VALUE - elapsed)
    }

    private fun computeSnapshot(st: TimerState, nowMs: Long = System.currentTimeMillis()): TimerSnapshot {
        var title = "Select topic or problem"
        var cat = ""
        var color = "#38bdf8"
        var rating = 0
        var banked = 0
        if (st.key.isNotBlank()) {
            if (st.kind == KIND_TOPIC) {
                val t = db.getTopic(st.key)
                if (t != null) {
                    title = t.name
                    cat = t.category
                    color = t.color
                    banked = t.totalMinutes
                } else {
                    title = st.key
                }
            } else {
                val p = db.getProblem(st.key)
                if (p != null) {
                    title = p.name
                    cat = "Codeforces"
                    color = "#f59e0b"
                    rating = p.rating
                    banked = p.timeMinutes
                } else {
                    title = st.key
                }
            }
        }

        val totalMs = currentTotalMs(st, nowMs)
        val running = st.startedAt != null
        val limitMs = st.limitMin.coerceIn(1, 300) * 60_000L
        val overtime: Boolean
        val displayMs: Long
        val progress: Float
        if (st.mode == "down") {
            if (totalMs >= limitMs) {
                overtime = true
                displayMs = totalMs - limitMs
                progress = 1f
            } else {
                overtime = false
                displayMs = limitMs - totalMs
                progress = (totalMs.toDouble() / limitMs.toDouble()).toFloat().coerceIn(0f, 1f)
            }
        } else {
            overtime = false
            displayMs = totalMs
            progress = ((totalMs % 3_600_000L).toDouble() / 3_600_000.0).toFloat().coerceIn(0f, 1f)
        }
        val clockMs = if (st.mode == "down" && !overtime) displayMs + 999L else displayMs
        val clock = (if (overtime) "+" else "") + TimeFmt.formatClock(clockMs)
        return TimerSnapshot(
            kind = st.kind,
            key = st.key,
            title = title,
            category = cat,
            color = color,
            problemRating = rating,
            mode = st.mode,
            limitMin = st.limitMin,
            running = running,
            elapsedMs = st.elapsedMs,
            totalMs = totalMs,
            displayMs = displayMs,
            overtime = overtime,
            progress = progress,
            clockText = clock,
            bankedMinutes = banked,
            breakElapsedMs = activeBreak?.let { (nowMs - it.startedAtMs).coerceAtLeast(0L) },
            breaksToday = breakTotals(nowMs),
        )
    }

    private fun breakTotals(now: Long): BreakTotals {
        val zone = ZoneId.systemDefault()
        val previous = breakDay
        val day = if (previous != null && previous.zone == zone && now in previous.startMs until previous.endMs) {
            previous
        } else {
            BreakDay.at(now, zone).also {
                completedBreaks = db.completedBreaks(it)
                breakDay = it
            }
        }
        return day.includeActive(completedBreaks, activeBreak?.startedAtMs, now)
    }

    private fun promoteForeground(notification: Notification): Boolean {
        val fgsType = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
        } else {
            0
        }
        return try {
            // The service starts from an activity, a notification action, or a visible overlay.
            if (!started) {
                startService(Intent(this, TimerService::class.java))
                started = true
            }
            ServiceCompat.startForeground(
                this,
                NOTIF_ID_TIMER,
                notification,
                fgsType,
            )
            true
        } catch (e: RuntimeException) {
            Log.w("TimerService", "Unable to keep focus timer running in the background", e)
            false
        }
    }

    private fun ensureChannels() {
        runCatching { notifMgr.deleteNotificationChannel(CH_TIMER_LEGACY) }
        runCatching { notifMgr.deleteNotificationChannel(CH_TIMER_EVENTS_LEGACY) }
        runCatching { notifMgr.deleteNotificationChannel(CH_TIMER_LIVE_LEGACY) }
        notifMgr.createNotificationChannels(listOf(
            silentChannel(CH_TIMER_BACKGROUND, "Background timer", NotificationManager.IMPORTANCE_LOW).apply {
                description = "Timer controls while Copperlit runs in the background."
            },
            NotificationChannel(CH_ALARM, "Countdown Alerts", NotificationManager.IMPORTANCE_HIGH).apply {
                description = "Alerts when a focus countdown reaches zero"
                enableVibration(true)
                lockscreenVisibility = Notification.VISIBILITY_PUBLIC
            },
        ))
    }

    private fun silentChannel(id: String, name: String, importance: Int): NotificationChannel =
        NotificationChannel(id, name, importance).apply {
            setSound(null, null)
            enableVibration(false)
            lockscreenVisibility = Notification.VISIBILITY_PUBLIC
            setShowBadge(false)
        }

    private fun openAppPending(): PendingIntent = PendingIntent.getActivity(
        this,
        0,
        Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP),
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
    )

    private fun buildTimerNotification(snap: TimerSnapshot, wallNowMs: Long): Notification {
        val togglePending = PendingIntent.getService(
            this,
            1,
            Intent(this, TimerService::class.java).setAction(ACTION_TOGGLE),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val savePending = PendingIntent.getService(
            this,
            2,
            Intent(this, TimerService::class.java).setAction(ACTION_SAVE),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val aodPending = PendingIntent.getActivity(
            this,
            3,
            Intent(this, FocusAmbientActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val modeLabel = when {
            snap.onBreak -> "On break"
            !snap.running -> "Paused · ${snap.clockText}"
            snap.overtime -> "Overtime"
            snap.mode == "down" -> "Countdown · ${snap.limitMin}m"
            else -> "Focusing"
        }
        val subText = if (snap.category.isNotBlank()) "${snap.title} · ${snap.category}" else snap.title
        val contentText = when {
            snap.onBreak -> "Tap End break to return to your timer"
            !snap.running -> "Paused · Tap Resume or open Copperlit"
            snap.overtime -> "Elapsed past limit · Tap AOD for dim lock screen"
            else -> subText
        }
        val toggleLabel = when {
            snap.onBreak -> "End break"
            snap.running -> "Pause"
            else -> "Resume"
        }
        val ticking = snap.running || snap.onBreak

        return NotificationCompat.Builder(this, CH_TIMER_BACKGROUND)
            .setSmallIcon(R.drawable.ic_stat_timer)
            .setContentTitle("$modeLabel — ${snap.title}")
            .setContentText(contentText)
            .setSubText(snap.category.ifEmpty { "Copperlit Focus" })
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setSilent(true)
            .setLocalOnly(true)
            .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
            .setCategory(NotificationCompat.CATEGORY_STOPWATCH)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_DEFERRED)
            .setShowWhen(ticking)
            .setUsesChronometer(ticking)
            .setChronometerCountDown(snap.mode == "down" && !snap.overtime && !snap.onBreak)
            .setWhen(computeChronometerBase(snap, wallNowMs))
            .setContentIntent(openAppPending())
            .addAction(0, toggleLabel, togglePending)
            .addAction(0, "Save", savePending)
            .addAction(0, "AOD", aodPending)
            .build()
    }

    private fun showCountdownAlert(snap: TimerSnapshot) {
        val builder = NotificationCompat.Builder(this, CH_ALARM)
            .setSmallIcon(R.drawable.ic_stat_timer)
            .setContentTitle("Focus time is up")
            .setContentText("${snap.title} · Overtime started")
            .setAutoCancel(true)
            .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setContentIntent(openAppPending())
        if (db.getMeta("sound_enabled") != "0") {
            builder.setSound(RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION))
        } else {
            builder.setSilent(true)
        }
        notifMgr.notify(NOTIF_ID_ALARM, builder.build())
    }
}
