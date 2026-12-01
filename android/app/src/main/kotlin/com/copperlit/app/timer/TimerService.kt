package com.copperlit.app.timer

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.media.RingtoneManager
import android.os.Binder
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import com.copperlit.app.MainActivity
import com.copperlit.app.R
import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.*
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

class TimerService : Service() {

    inner class LocalBinder : Binder() {
        fun getService(): TimerService = this@TimerService
    }

    private val binder = LocalBinder()
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private lateinit var db: CopperlitDb
    private lateinit var notifMgr: NotificationManager

    private var timerState: TimerState = TimerState()
    private var tickJob: Job? = null
    private var overtimeAlerted = false

    private val _snapshot = MutableStateFlow(TimerSnapshot())
    val snapshot = _snapshot.asStateFlow()

    private val _events = MutableSharedFlow<String>(extraBufferCapacity = 8)
    val events = _events.asSharedFlow()

    companion object {
        private const val CH_TIMER = "copperlit_timer"
        private const val CH_ALARM = "copperlit_alarm"
        private const val NOTIF_ID_TIMER = 1001
        private const val NOTIF_ID_ALARM = 1002
        const val ACTION_TOGGLE = "com.copperlit.app.ACTION_TIMER_TOGGLE"
        const val ACTION_SAVE = "com.copperlit.app.ACTION_TIMER_SAVE"
    }

    override fun onCreate() {
        super.onCreate()
        db = CopperlitDb(applicationContext)
        notifMgr = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        ensureChannels()
        restoreFromDb()
    }

    override fun onBind(intent: Intent?): IBinder = binder

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_TOGGLE -> toggle()
            ACTION_SAVE -> saveCurrent(markSolved = false)
        }
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        tickJob?.cancel()
        scope.cancel()
        db.close()
        super.onDestroy()
    }

    fun reloadFromDb() {
        restoreFromDb()
    }

    private fun restoreFromDb() {
        val saved = db.getTimerState()
        timerState = if (saved != null && saved.key.isNotBlank()) {
            saved
        } else {
            val topics = db.listStudyTopics()
            val probs = db.listProblems()
            val defaultTopic = topics.firstOrNull()
            val defaultProb = probs.firstOrNull { it.status == STATUS_DOING || it.status == STATUS_TODO }
            when {
                defaultTopic != null -> TimerState(kind = KIND_TOPIC, key = defaultTopic.id)
                defaultProb != null -> TimerState(kind = KIND_PROBLEM, key = defaultProb.key)
                else -> TimerState()
            }
        }
        overtimeAlerted = computeSnapshot(timerState).overtime
        publish(updateForeground = timerState.startedAt != null)
    }

    fun selectTarget(kind: String, key: String) {
        if (timerState.kind == kind && timerState.key == key) return
        require(timerState.startedAt == null && timerState.elapsedMs == 0L) {
            "Pause and reset or save current timer first."
        }
        timerState = timerState.copy(
            kind = kind,
            key = key,
            elapsedMs = 0L,
            startedAt = null,
            rev = timerState.rev + 1L,
            updatedAt = TimeFmt.formatUtc(System.currentTimeMillis()),
            updatedBy = db.ensureDeviceId(),
        )
        overtimeAlerted = false
        db.saveTimerState(timerState)
        publish(updateForeground = false)
        _events.tryEmit("changed")
    }

    fun toggle() {
        if (timerState.key.isBlank()) return
        val now = System.currentTimeMillis()
        val running = timerState.startedAt != null
        timerState = if (running) {
            val total = currentTotalMs(timerState, now)
            timerState.copy(
                elapsedMs = total,
                startedAt = null,
                rev = timerState.rev + 1L,
                updatedAt = TimeFmt.formatUtc(now),
                updatedBy = db.ensureDeviceId(),
            )
        } else {
            timerState.copy(
                startedAt = now,
                rev = timerState.rev + 1L,
                updatedAt = TimeFmt.formatUtc(now),
                updatedBy = db.ensureDeviceId(),
            )
        }
        db.saveTimerState(timerState)
        overtimeAlerted = computeSnapshot(timerState, now).overtime
        if (timerState.startedAt != null) {
            ensureTicker()
            promoteForeground(computeSnapshot(timerState, now))
        } else {
            tickJob?.cancel()
            stopForeground(STOP_FOREGROUND_REMOVE)
        }
        publish(updateForeground = timerState.startedAt != null)
        _events.tryEmit("changed")
    }

    fun reset() {
        val now = System.currentTimeMillis()
        overtimeAlerted = false
        tickJob?.cancel()
        timerState = timerState.copy(
            elapsedMs = 0L,
            startedAt = null,
            rev = timerState.rev + 1L,
            updatedAt = TimeFmt.formatUtc(now),
            updatedBy = db.ensureDeviceId(),
        )
        db.saveTimerState(timerState)
        stopForeground(STOP_FOREGROUND_REMOVE)
        publish(updateForeground = false)
        _events.tryEmit("changed")
    }

    fun setMode(mode: String) {
        val clean = if (mode == "down") "down" else "up"
        if (timerState.mode == clean) return
        val now = System.currentTimeMillis()
        timerState = timerState.copy(
            mode = clean,
            rev = timerState.rev + 1L,
            updatedAt = TimeFmt.formatUtc(now),
            updatedBy = db.ensureDeviceId(),
        )
        overtimeAlerted = computeSnapshot(timerState, now).overtime
        db.saveTimerState(timerState)
        publish(updateForeground = timerState.startedAt != null)
        _events.tryEmit("changed")
    }

    fun setLimitMinutes(limitMin: Int) {
        val clean = limitMin.coerceIn(1, 300)
        if (timerState.limitMin == clean) return
        val now = System.currentTimeMillis()
        timerState = timerState.copy(
            limitMin = clean,
            rev = timerState.rev + 1L,
            updatedAt = TimeFmt.formatUtc(now),
            updatedBy = db.ensureDeviceId(),
        )
        overtimeAlerted = computeSnapshot(timerState, now).overtime
        db.saveTimerState(timerState)
        publish(updateForeground = timerState.startedAt != null)
        _events.tryEmit("changed")
    }

    fun saveCurrent(markSolved: Boolean): String {
        val snap = computeSnapshot(timerState)
        if (snap.key.isBlank()) throw IllegalStateException("Select a study topic or problem first.")
        val totalMs = snap.totalMs
        if (!markSolved && totalMs < 30_000L) {
            throw IllegalStateException("Timer must run for at least 30 seconds before saving.")
        }
        val mins = if (totalMs >= 30_000L) ((totalMs + 29_999L) / 60_000L).toInt().coerceAtLeast(1) else 0
        val now = System.currentTimeMillis()
        db.recordStudySession(
            kindRaw = snap.kind,
            refKey = snap.key,
            title = snap.title,
            category = snap.category.ifEmpty { if (snap.kind == KIND_PROBLEM) "Codeforces" else "General" },
            color = snap.color,
            studyDate = TimeFmt.todayLocalIso(now),
            minutes = mins,
            notes = "",
            markSolved = markSolved && snap.kind == KIND_PROBLEM,
            nowMs = now,
        )
        tickJob?.cancel()
        overtimeAlerted = false

        timerState = timerState.copy(
            elapsedMs = 0L,
            startedAt = null,
            rev = timerState.rev + 1L,
            updatedAt = TimeFmt.formatUtc(now),
            updatedBy = db.ensureDeviceId(),
        )
        if (markSolved && snap.kind == KIND_PROBLEM) {
            val nextProb = db.listProblems().firstOrNull { it.key != snap.key && (it.status == STATUS_DOING || it.status == STATUS_TODO) }
            if (nextProb != null) {
                timerState = timerState.copy(kind = KIND_PROBLEM, key = nextProb.key)
            }
        }
        db.saveTimerState(timerState)
        stopForeground(STOP_FOREGROUND_REMOVE)
        publish(updateForeground = false)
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
            while (isActive && timerState.startedAt != null) {
                val now = System.currentTimeMillis()
                val snap = computeSnapshot(timerState, now)
                _snapshot.value = snap
                if (snap.overtime && !overtimeAlerted) {
                    overtimeAlerted = true
                    triggerOvertimeAlarm(snap)
                    _events.tryEmit("overtime")
                }
                notifMgr.notify(NOTIF_ID_TIMER, buildOngoingNotification(snap))
                delay(1000L)
            }
        }
    }

    private fun publish(updateForeground: Boolean) {
        val snap = computeSnapshot(timerState)
        _snapshot.value = snap
        if (timerState.startedAt != null) {
            ensureTicker()
            if (updateForeground) {
                notifMgr.notify(NOTIF_ID_TIMER, buildOngoingNotification(snap))
            }
        }
    }

    private fun currentTotalMs(st: TimerState, nowMs: Long = System.currentTimeMillis()): Long {
        val runMs = st.startedAt?.let { (nowMs - it).coerceAtLeast(0L) } ?: 0L
        return st.elapsedMs.coerceAtLeast(0L) + runMs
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
        val clock = (if (overtime) "+" else "") + TimeFmt.formatClock(displayMs)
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
        )
    }

    private fun promoteForeground(snap: TimerSnapshot) {
        val startIntent = Intent(applicationContext, TimerService::class.java)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            applicationContext.startForegroundService(startIntent)
        } else {
            applicationContext.startService(startIntent)
        }
        startForeground(NOTIF_ID_TIMER, buildOngoingNotification(snap))
    }

    private fun ensureChannels() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            notifMgr.createNotificationChannel(
                NotificationChannel(CH_TIMER, "Active Focus Timer", NotificationManager.IMPORTANCE_LOW).apply {
                    description = "Shows the running stopwatch or countdown in your notification shade"
                    setShowBadge(false)
                },
            )
            notifMgr.createNotificationChannel(
                NotificationChannel(CH_ALARM, "Countdown Alerts", NotificationManager.IMPORTANCE_HIGH).apply {
                    description = "Alerts when a focus countdown reaches zero"
                    enableVibration(true)
                },
            )
        }
    }

    private fun buildOngoingNotification(snap: TimerSnapshot): Notification {
        val openPending = PendingIntent.getActivity(
            this,
            0,
            Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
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
        val statusText = when {
            snap.overtime -> "${snap.clockText} Overtime · ${snap.title}"
            snap.running -> "${snap.clockText} · ${snap.title}"
            else -> "Paused ${snap.clockText} · ${snap.title}"
        }
        return NotificationCompat.Builder(this, CH_TIMER)
            .setSmallIcon(R.drawable.ic_stat_timer)
            .setContentTitle("Copperlit Focus Timer")
            .setContentText(statusText)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setContentIntent(openPending)
            .addAction(0, if (snap.running) "Pause" else "Resume", togglePending)
            .addAction(0, "Save", savePending)
            .build()
    }

    private fun triggerOvertimeAlarm(snap: TimerSnapshot) {
        val openPending = PendingIntent.getActivity(
            this,
            10,
            Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val soundEnabled = db.getMeta("sound_enabled") != "0"
        val builder = NotificationCompat.Builder(this, CH_ALARM)
            .setSmallIcon(R.drawable.ic_stat_timer)
            .setContentTitle("Time's up!")
            .setContentText("${snap.title} — now counting overtime")
            .setAutoCancel(true)
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setContentIntent(openPending)
        if (soundEnabled) {
            builder.setSound(RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION))
        } else {
            builder.setSilent(true)
        }
        notifMgr.notify(NOTIF_ID_ALARM, builder.build())
    }
}
