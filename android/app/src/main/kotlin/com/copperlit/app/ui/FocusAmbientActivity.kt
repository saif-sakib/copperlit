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
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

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

    private lateinit var rootFrame: FrameLayout
    private lateinit var driftContainer: LinearLayout
    private lateinit var pillBadge: LinearLayout
    private lateinit var pillDot: View
    private lateinit var pillLabel: TextView
    private lateinit var dimToggleBtn: TextView
    private lateinit var timerRing: TimerRingView
    private lateinit var clockText: TextView
    private lateinit var titleText: TextView
    private lateinit var subText: TextView
    private lateinit var toggleBtn: TextView
    private lateinit var saveBtn: TextView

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
            val hp = UiHelpers.dp(this@FocusAmbientActivity, 10)
            val vp = UiHelpers.dp(this@FocusAmbientActivity, 6)
            setPadding(hp, vp, hp, vp)
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(this@FocusAmbientActivity, 99).toFloat()
                setColor(0xFF0E131D.toInt())
                setStroke(UiHelpers.dp(this@FocusAmbientActivity, 1), 0xFF232C3D.toInt())
            }
            setOnClickListener {
                dimMode = !dimMode
                text = if (dimMode) "Brightness: Dim" else "Brightness: Auto"
                applyBrightness()
            }
        }
        val spacer = View(this).apply { layoutParams = LinearLayout.LayoutParams(0, 1, 1f) }
        val exitBtn = TextView(this).apply {
            text = "Exit"
            textSize = 12f
            setTypeface(typeface, Typeface.BOLD)
            setTextColor(0xFFCBD5E1.toInt())
            val hp = UiHelpers.dp(this@FocusAmbientActivity, 14)
            val vp = UiHelpers.dp(this@FocusAmbientActivity, 6)
            setPadding(hp, vp, hp, vp)
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(this@FocusAmbientActivity, 99).toFloat()
                setColor(0xFF111827.toInt())
                setStroke(UiHelpers.dp(this@FocusAmbientActivity, 1), 0xFF2A3548.toInt())
            }
            setOnClickListener { finish() }
        }
        topBar.addView(dimToggleBtn)
        topBar.addView(spacer)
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
        pillBadge = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            val hp = UiHelpers.dp(this@FocusAmbientActivity, 12)
            val vp = UiHelpers.dp(this@FocusAmbientActivity, 6)
            setPadding(hp, vp, hp, vp)
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            )
        }
        pillDot = UiHelpers.makeDot(this, UiHelpers.c(this, R.color.accent), sizeDp = 8)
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
            ).apply { topMargin = UiHelpers.dp(this@FocusAmbientActivity, 24) }
        }
        toggleBtn = UiHelpers.makeButton(this, "Pause", R.drawable.bg_btn_secondary, compact = true) {
            timerService?.toggle()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginEnd = UiHelpers.dp(this@FocusAmbientActivity, 12) }
        }
        saveBtn = UiHelpers.makeButton(this, "Save Session", R.drawable.bg_btn_success, compact = true) {
            runCatching { timerService?.saveCurrent(markSolved = false) }
                .onSuccess { msg ->
                    if (msg != null) UiHelpers.toast(this, msg)
                    finish()
                }
                .onFailure { err ->
                    UiHelpers.toast(this, err.message ?: "Unable to save")
                }
        }
        ctrlRow.addView(toggleBtn)
        ctrlRow.addView(saveBtn)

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

    private fun startPixelDrift() {
        driftJob?.cancel()
        val offsetsDp = listOf(0 to 0, 5 to 4, -5 to 6, 6 to -4, -6 to -5)
        var step = 0
        driftJob = lifecycleScope.launch {
            while (isActive) {
                val (dx, dy) = offsetsDp[step % offsetsDp.size]
                driftContainer.translationX = UiHelpers.dp(this@FocusAmbientActivity, dx).toFloat()
                driftContainer.translationY = UiHelpers.dp(this@FocusAmbientActivity, dy).toFloat()
                step++
                delay(45_000L)
            }
        }
    }

    private fun render(snap: TimerSnapshot) {
        val overtime = snap.overtime && !snap.onBreak
        val accent = when {
            snap.onBreak -> UiHelpers.c(this, R.color.copper)
            overtime -> UiHelpers.c(this, R.color.red)
            snap.kind == KIND_PROBLEM && snap.problemRating > 0 -> ratingColorInt(snap.problemRating)
            else -> parseHexColorOrDefault(snap.color, UiHelpers.c(this, R.color.accent))
        }
        pillBadge.background = GradientDrawable().apply {
            cornerRadius = UiHelpers.dp(this@FocusAmbientActivity, 99).toFloat()
            setColor(Color.argb(230, 12, 16, 24))
            setStroke(
                UiHelpers.dp(this@FocusAmbientActivity, 1),
                Color.argb(175, Color.red(accent), Color.green(accent), Color.blue(accent)),
            )
        }
        pillDot.background = GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setColor(accent)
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
        timerRing.setState(frac, accent, overtime)
        clockText.text = snap.visibleClockText
        clockText.setTextColor(if (overtime) 0xFFFCA5A5.toInt() else 0xFFE2E8F0.toInt())
        titleText.text = snap.title
        subText.text = snap.category.ifEmpty { "Lock-Screen Focus View" }
        toggleBtn.text = when {
            snap.onBreak -> "End break"
            snap.running -> "Pause"
            snap.totalMs > 0L -> "Resume"
            else -> "Start"
        }
        saveBtn.alpha = if (snap.totalMs >= 30_000L) 1f else 0.5f
    }
}
