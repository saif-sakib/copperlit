package com.copperlit.app.ui

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Build
import android.os.Bundle
import android.os.IBinder
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import androidx.appcompat.app.AppCompatActivity
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.lifecycle.lifecycleScope
import com.copperlit.app.R
import com.copperlit.app.model.KIND_PROBLEM
import com.copperlit.app.model.TimerSnapshot
import com.copperlit.app.model.parseHexColorOrDefault
import com.copperlit.app.model.ratingColorInt
import com.copperlit.app.timer.TimerService
import com.copperlit.app.ui.common.UiHelpers
import com.copperlit.app.ui.widgets.TimerRingView
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.time.LocalTime
import java.time.format.DateTimeFormatter
import java.util.Locale

/**
 * Pure-black OLED Always-On / Lock-Screen Focus Mode showing the live timer & pill status
 * over lock screen with dim brightness and periodic anti-burn-in pixel shift.
 */
class FocusAmbientActivity : AppCompatActivity() {

    private var timerService: TimerService? = null
    private var serviceBound = false
    private var observerJob: Job? = null
    private var driftJob: Job? = null
    private var dimMode = true
    private var lastAccentColor: Int? = null
    private var lastToggleKey = ""

    private val wallTimeFmt = DateTimeFormatter.ofPattern("HH:mm", Locale.getDefault())

    private lateinit var rootFrame: FrameLayout
    private lateinit var driftContainer: LinearLayout
    private lateinit var pillBadge: LinearLayout
    private lateinit var pillBgDrawable: GradientDrawable
    private lateinit var pillDot: View
    private lateinit var pillDotDrawable: GradientDrawable
    private lateinit var pillLabel: TextView
    private lateinit var dimToggleBtn: TextView
    private lateinit var wallClockText: TextView
    private lateinit var timerRing: TimerRingView
    private lateinit var clockText: TextView
    private lateinit var titleText: TextView
    private lateinit var subText: TextView
    private lateinit var toggleBtn: TextView
    private lateinit var breakBtn: TextView
    private lateinit var saveBtn: TextView
    private lateinit var saveSolvedBtn: TextView

    private val conn = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, service: IBinder?) {
            val svc = (service as? TimerService.LocalBinder)?.getService() ?: return
            timerService = svc
            observerJob?.cancel()
            observerJob = lifecycleScope.launch {
                svc.snapshot.collectLatest { snap -> render(snap) }
            }
        }

        override fun onServiceDisconnected(name: ComponentName?) {
            timerService = null
            observerJob?.cancel()
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O_MR1) {
            setShowWhenLocked(true)
        } else {
            @Suppress("DEPRECATION")
            window.addFlags(WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED)
        }
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        WindowInsetsControllerCompat(window, window.decorView).apply {
            systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
            hide(WindowInsetsCompat.Type.systemBars())
        }
        applyBrightness()

        setContentView(buildContent())
    }

    override fun onStart() {
        super.onStart()
        serviceBound = bindService(Intent(this, TimerService::class.java), conn, Context.BIND_AUTO_CREATE)
        startPixelDrift()
    }

    override fun onStop() {
        super.onStop()
        driftJob?.cancel()
        driftContainer.animate().cancel()
        observerJob?.cancel()
        if (serviceBound) {
            timerService?.keepPausedPillInBackground()
            unbindService(conn)
            serviceBound = false
        }
        timerService = null
    }

    private fun applyBrightness() {
        val lp = window.attributes
        lp.screenBrightness = if (dimMode) 0.16f else WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE
        window.attributes = lp
    }

    private fun makeOledPillButton(
        text: String,
        iconRes: Int,
        fillColor: Int = 0xFF0E1420.toInt(),
        strokeColor: Int = 0xFF232E42.toInt(),
        textColor: Int = 0xFFE2E8F0.toInt(),
        onClick: () -> Unit,
    ): TextView = TextView(this).apply {
        setTextColor(textColor)
        textSize = 12.5f
        setTypeface(typeface, Typeface.BOLD)
        gravity = Gravity.CENTER
        isSingleLine = true
        isClickable = true
        isFocusable = true
        minimumHeight = UiHelpers.dp(this@FocusAmbientActivity, 44)
        setPadding(UiHelpers.dp(this@FocusAmbientActivity, 14), UiHelpers.dp(this@FocusAmbientActivity, 9), UiHelpers.dp(this@FocusAmbientActivity, 14), UiHelpers.dp(this@FocusAmbientActivity, 9))
        background = UiHelpers.makeRippleBg(
            fillColor = fillColor,
            cornerRadiusPx = UiHelpers.dp(this@FocusAmbientActivity, 999).toFloat(),
            strokeColor = strokeColor,
            strokeWidthPx = UiHelpers.dp(this@FocusAmbientActivity, 1),
        )
        UiHelpers.setButtonContent(this, text, iconRes, iconSizeDp = 15, tintColor = textColor)
        setOnClickListener {
            UiHelpers.hapticTick(this)
            onClick()
        }
    }

    private fun buildContent(): View {
        rootFrame = FrameLayout(this).apply {
            setBackgroundColor(Color.BLACK)
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
        }

        val topBar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            val pad = UiHelpers.dp(this@FocusAmbientActivity, 16)
            setPadding(pad, UiHelpers.dp(this@FocusAmbientActivity, 18), pad, UiHelpers.dp(this@FocusAmbientActivity, 8))
        }
        dimToggleBtn = TextView(this).apply {
            text = "Brightness: Dim"
            textSize = 11.5f
            setTextColor(0xFF9AA7B8.toInt())
            val hp = UiHelpers.dp(this@FocusAmbientActivity, 11)
            val vp = UiHelpers.dp(this@FocusAmbientActivity, 6)
            setPadding(hp, vp, hp, vp)
            background = UiHelpers.makeRippleBg(
                fillColor = 0xFF0E131D.toInt(),
                cornerRadiusPx = UiHelpers.dp(this@FocusAmbientActivity, 99).toFloat(),
                strokeColor = 0xFF232C3D.toInt(),
                strokeWidthPx = UiHelpers.dp(this@FocusAmbientActivity, 1),
            )
            setOnClickListener {
                UiHelpers.hapticTick(this)
                dimMode = !dimMode
                text = if (dimMode) "Brightness: Dim" else "Brightness: Auto"
                applyBrightness()
            }
        }
        wallClockText = UiHelpers.makeLabel(this, LocalTime.now().format(wallTimeFmt), sizeSp = 12f, bold = true, tabular = true).apply {
            gravity = Gravity.CENTER
            setTextColor(0xFF64748B.toInt())
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val exitBtn = TextView(this).apply {
            text = "Exit"
            textSize = 12f
            setTypeface(typeface, Typeface.BOLD)
            setTextColor(0xFFCBD5E1.toInt())
            val hp = UiHelpers.dp(this@FocusAmbientActivity, 14)
            val vp = UiHelpers.dp(this@FocusAmbientActivity, 6)
            setPadding(hp, vp, hp, vp)
            background = UiHelpers.makeRippleBg(
                fillColor = 0xFF111827.toInt(),
                cornerRadiusPx = UiHelpers.dp(this@FocusAmbientActivity, 99).toFloat(),
                strokeColor = 0xFF2A3548.toInt(),
                strokeWidthPx = UiHelpers.dp(this@FocusAmbientActivity, 1),
            )
            setOnClickListener { finish() }
        }
        topBar.addView(dimToggleBtn)
        topBar.addView(wallClockText)
        topBar.addView(exitBtn)

        driftContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            val hp = UiHelpers.dp(this@FocusAmbientActivity, 24)
            setPadding(hp, 0, hp, 0)
            layoutParams = FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
                Gravity.CENTER,
            )
        }

        // Top floating glass status pill inside AOD view
        pillBgDrawable = GradientDrawable().apply {
            cornerRadius = UiHelpers.dp(this@FocusAmbientActivity, 99).toFloat()
            setColor(Color.argb(230, 12, 16, 24))
            setStroke(UiHelpers.dp(this@FocusAmbientActivity, 1), UiHelpers.c(this@FocusAmbientActivity, R.color.accent))
        }
        pillBadge = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            val hp = UiHelpers.dp(this@FocusAmbientActivity, 12)
            val vp = UiHelpers.dp(this@FocusAmbientActivity, 6)
            setPadding(hp, vp, hp, vp)
            background = pillBgDrawable
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            )
        }
        pillDotDrawable = GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setColor(UiHelpers.c(this@FocusAmbientActivity, R.color.accent))
        }
        pillDot = View(this).apply {
            val sz = UiHelpers.dp(this@FocusAmbientActivity, 8)
            layoutParams = LinearLayout.LayoutParams(sz, sz)
            background = pillDotDrawable
        }
        pillLabel = UiHelpers.makeLabel(this, "READY", sizeSp = 12f, colorRes = R.color.ink, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginStart = UiHelpers.dp(this@FocusAmbientActivity, 8) }
        }
        pillBadge.addView(pillDot)
        pillBadge.addView(pillLabel)

        // Concentric ring + big AOD clock
        val ringSz = UiHelpers.dp(this, 210)
        val ringFrame = FrameLayout(this).apply {
            layoutParams = LinearLayout.LayoutParams(ringSz, ringSz).apply {
                topMargin = UiHelpers.dp(this@FocusAmbientActivity, 22)
                bottomMargin = UiHelpers.dp(this@FocusAmbientActivity, 18)
            }
        }
        timerRing = TimerRingView(this).apply {
            alpha = 0.85f
            layoutParams = FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
        }
        clockText = UiHelpers.makeLabel(this, "00:00", sizeSp = 44f, bold = true, tabular = true).apply {
            gravity = Gravity.CENTER
            setTextColor(0xFFE2E8F0.toInt())
            layoutParams = FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
        }
        ringFrame.addView(timerRing)
        ringFrame.addView(clockText)

        titleText = UiHelpers.makeLabel(this, "Focus Session", sizeSp = 17f, bold = true).apply {
            gravity = Gravity.CENTER
            maxLines = 2
            ellipsize = TextUtils.TruncateAt.END
            setTextColor(0xFFE2E8F0.toInt())
        }
        subText = UiHelpers.makeLabel(this, "", sizeSp = 12.5f, colorRes = R.color.ink_secondary).apply {
            gravity = Gravity.CENTER
        }

        val ctrlRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@FocusAmbientActivity, 22) }
        }
        toggleBtn = makeOledPillButton("Pause", R.drawable.ic_pause) {
            timerService?.toggle()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginEnd = UiHelpers.dp(this@FocusAmbientActivity, 8) }
        }
        breakBtn = makeOledPillButton(
            "Break",
            R.drawable.ic_break,
            fillColor = 0x1AF59E0B,
            strokeColor = 0x55F59E0B,
            textColor = 0xFFFDE68A.toInt(),
        ) {
            timerService?.startBreak()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginEnd = UiHelpers.dp(this@FocusAmbientActivity, 8) }
        }
        saveBtn = makeOledPillButton(
            "Save",
            R.drawable.ic_check,
            fillColor = 0x2415803D,
            strokeColor = 0x6622C55E,
            textColor = 0xFFBBF7D0.toInt(),
        ) {
            saveAndClose(markSolved = false)
        }
        saveSolvedBtn = makeOledPillButton(
            "Solved",
            R.drawable.ic_check,
            fillColor = 0x262563EB,
            strokeColor = 0x6638BDF8,
            textColor = 0xFFBAE6FD.toInt(),
        ) {
            saveAndClose(markSolved = true)
        }.apply {
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginStart = UiHelpers.dp(this@FocusAmbientActivity, 8) }
        }
        ctrlRow.addView(toggleBtn)
        ctrlRow.addView(breakBtn)
        ctrlRow.addView(saveBtn)
        ctrlRow.addView(saveSolvedBtn)

        driftContainer.addView(pillBadge)
        driftContainer.addView(ringFrame)
        driftContainer.addView(titleText)
        driftContainer.addView(UiHelpers.space(this, heightDp = 4))
        driftContainer.addView(subText)
        driftContainer.addView(ctrlRow)

        ViewCompat.setOnApplyWindowInsetsListener(rootFrame) { _, insets ->
            val cut = insets.getInsets(WindowInsetsCompat.Type.displayCutout() or WindowInsetsCompat.Type.statusBars())
            topBar.setPadding(
                UiHelpers.dp(this@FocusAmbientActivity, 16) + cut.left,
                UiHelpers.dp(this@FocusAmbientActivity, 14) + cut.top,
                UiHelpers.dp(this@FocusAmbientActivity, 16) + cut.right,
                UiHelpers.dp(this@FocusAmbientActivity, 8),
            )
            insets
        }

        rootFrame.addView(driftContainer)
        rootFrame.addView(topBar, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.TOP))
        return rootFrame
    }

    private fun saveAndClose(markSolved: Boolean) {
        runCatching { timerService?.saveCurrent(markSolved = markSolved) }
            .onSuccess { msg ->
                UiHelpers.hapticConfirm(saveBtn)
                if (msg != null) UiHelpers.toast(this, msg)
                finish()
            }
            .onFailure { err ->
                UiHelpers.toast(this, err.message ?: "Unable to save")
            }
    }

    private fun startPixelDrift() {
        driftJob?.cancel()
        val offsetsDp = listOf(0 to 0, 5 to 4, -5 to 6, 6 to -4, -6 to -5)
        var step = 0
        driftJob = lifecycleScope.launch {
            while (isActive) {
                val (dx, dy) = offsetsDp[step % offsetsDp.size]
                driftContainer.animate()
                    .translationX(UiHelpers.dp(this@FocusAmbientActivity, dx).toFloat())
                    .translationY(UiHelpers.dp(this@FocusAmbientActivity, dy).toFloat())
                    .setDuration(900L)
                    .start()
                step++
                delay(45_000L)
            }
        }
    }

    private fun render(snap: TimerSnapshot) {
        val nowClock = LocalTime.now().format(wallTimeFmt)
        if (wallClockText.text != nowClock) wallClockText.text = nowClock

        val overtime = snap.overtime && !snap.onBreak
        val accent = when {
            snap.onBreak -> UiHelpers.c(this, R.color.copper)
            overtime -> UiHelpers.c(this, R.color.red)
            snap.kind == KIND_PROBLEM && snap.problemRating > 0 -> ratingColorInt(snap.problemRating)
            else -> parseHexColorOrDefault(snap.color, UiHelpers.c(this, R.color.accent))
        }
        if (accent != lastAccentColor) {
            lastAccentColor = accent
            pillBgDrawable.setStroke(
                UiHelpers.dp(this, 1),
                Color.argb(175, Color.red(accent), Color.green(accent), Color.blue(accent)),
            )
            pillDotDrawable.setColor(accent)
        }
        pillLabel.text = when {
            snap.onBreak -> "ON BREAK"
            !snap.running && snap.totalMs > 0L -> "PAUSED"
            overtime -> "OVERTIME"
            snap.running && snap.mode == "down" -> "COUNTDOWN · ${snap.limitMin}m"
            snap.running -> "FOCUSING"
            else -> "READY"
        }

        val frac = if (snap.onBreak) {
            0f
        } else if (snap.mode == "down") {
            snap.progress
        } else if (snap.totalMs > 0L) {
            ((snap.totalMs % 3_600_000L).toFloat() / 3_600_000f).coerceAtLeast(0.03f)
        } else {
            0f
        }
        timerRing.setState(frac, accent, overtime, running = snap.running, onBreak = snap.onBreak)
        clockText.text = snap.visibleClockText
        clockText.setTextColor(if (overtime) 0xFFFCA5A5.toInt() else 0xFFE2E8F0.toInt())
        titleText.text = snap.title
        subText.text = snap.category.ifEmpty { "Lock-Screen Focus View" }

        val toggleKey = when {
            snap.onBreak -> "break"
            snap.running -> "running"
            snap.totalMs > 0L -> "paused"
            else -> "ready"
        }
        if (toggleKey != lastToggleKey) {
            lastToggleKey = toggleKey
            val (lbl, ico) = when (toggleKey) {
                "break" -> "End Break" to R.drawable.ic_check
                "running" -> "Pause" to R.drawable.ic_pause
                "paused" -> "Resume" to R.drawable.ic_play
                else -> "Start" to R.drawable.ic_play
            }
            UiHelpers.setButtonContent(toggleBtn, lbl, ico, iconSizeDp = 15, tintColor = 0xFFE2E8F0.toInt())
        }
        breakBtn.visibility = if (snap.onBreak) View.GONE else View.VISIBLE
        saveSolvedBtn.visibility = if (snap.kind == KIND_PROBLEM) View.VISIBLE else View.GONE
        saveBtn.alpha = if (snap.totalMs >= 30_000L) 1f else 0.5f
    }
}
