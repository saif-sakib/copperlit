package com.copperlit.app.ui.tabs

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.HorizontalScrollView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import com.copperlit.app.R
import com.copperlit.app.model.*
import com.copperlit.app.ui.common.Dialogs
import com.copperlit.app.ui.common.UiHelpers
import com.copperlit.app.ui.widgets.TimerRingView

/**
 * Focus timer screen: active target banner, circular ring, two-tier controls, overlay quick strip, and study topics.
 */
class TimerTabView(
    context: Context,
    private val callbacks: Callbacks,
) : ScrollView(context) {

    interface Callbacks {
        fun onToggleTimer()
        fun onResetTimer()
        fun onStartBreak()
        fun onSetTimerMode(mode: String)
        fun onSetLimitMinutes(minutes: Int)
        fun onSaveSession(markSolved: Boolean)
        fun onOpenActiveProblemOnCf()
        fun onToggleGlassPill()
        fun onOpenAmbientMode()
        fun onSelectTopic(topicId: String)
        fun onCreateTopic(name: String, category: String, color: String)
        fun onUpdateTopic(topicId: String, name: String, category: String, color: String)
        fun onDeleteTopic(topicId: String)
    }

    private var lastLimitMin = 30
    private var lastTargetVisualKey = ""
    private var lastToggleVisualKey = ""

    private val targetAccentBar: View
    private val timerKindBadge: TextView
    private val timerTargetTitle: TextView
    private val timerTargetMeta: TextView
    private val timerBankedPill: TextView
    private val timerOpenCfBtn: TextView
    private val modeUpBtn: TextView
    private val modeDownBtn: TextView
    private val countdownPresetRow: HorizontalScrollView
    private val presetBtns = HashMap<Int, TextView>()
    private val customPresetBtn: TextView
    private val timerRing: TimerRingView
    private val timerClockText: TextView
    private val timerStateHint: TextView
    private val timerRingSubHint: TextView
    private val timerToggleBtn: TextView
    private val timerResetBtn: TextView
    private val takeBreakBtn: TextView
    private val breakTotalsText: TextView
    private val timerSaveBtn: TextView
    private val timerSaveSolvedBtn: TextView
    private val timerPillBtn: TextView
    private val topicsListContainer: LinearLayout

    init {
        val ctx = context
        val col = LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(ctx, 14)
            setPadding(p, p, p, UiHelpers.dp(ctx, 24))
        }

        val targetCard = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            isBaselineAligned = false
            setBackgroundResource(R.drawable.bg_card)
            val p = UiHelpers.dp(ctx, 14)
            setPadding(p, p, p, p)
        }
        targetAccentBar = View(ctx).apply {
            layoutParams = LinearLayout.LayoutParams(
                UiHelpers.dp(ctx, 4),
                ViewGroup.LayoutParams.MATCH_PARENT,
            ).apply { marginEnd = UiHelpers.dp(ctx, 12) }
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(ctx, 99).toFloat()
                setColor(UiHelpers.c(ctx, R.color.accent))
            }
        }
        val targetBody = LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val targetTop = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        timerKindBadge = UiHelpers.makePill(
            ctx,
            "TOPIC",
            Color.argb(40, 56, 189, 248),
            UiHelpers.c(ctx, R.color.accent),
        )
        timerBankedPill = UiHelpers.makePill(
            ctx,
            "Total 0m",
            UiHelpers.c(ctx, R.color.surface2),
            UiHelpers.c(ctx, R.color.ink_secondary),
        ).apply { fontFeatureSettings = "tnum" }
        timerOpenCfBtn = UiHelpers.makeButton(
            ctx,
            "Open CF",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_open_external,
            iconSizeDp = 13,
        ) {
            callbacks.onOpenActiveProblemOnCf()
        }.apply {
            visibility = View.GONE
            minimumHeight = UiHelpers.dp(ctx, 28)
            setPadding(UiHelpers.dp(ctx, 9), UiHelpers.dp(ctx, 4), UiHelpers.dp(ctx, 9), UiHelpers.dp(ctx, 4))
            textSize = 11.5f
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginStart = UiHelpers.dp(ctx, 6) }
        }
        val spacer = View(ctx).apply { layoutParams = LinearLayout.LayoutParams(0, 1, 1f) }
        targetTop.addView(timerKindBadge)
        targetTop.addView(spacer)
        targetTop.addView(timerBankedPill)
        targetTop.addView(timerOpenCfBtn)

        timerTargetTitle = UiHelpers.makeLabel(ctx, "Select topic or problem", sizeSp = 17f, bold = true).apply {
            maxLines = 2
            ellipsize = TextUtils.TruncateAt.END
        }
        timerTargetMeta = UiHelpers.makeLabel(ctx, "", sizeSp = 12.5f, colorRes = R.color.ink_secondary)
        targetBody.addView(targetTop)
        targetBody.addView(UiHelpers.space(ctx, heightDp = 8))
        targetBody.addView(timerTargetTitle)
        targetBody.addView(UiHelpers.space(ctx, heightDp = 3))
        targetBody.addView(timerTargetMeta)
        targetCard.addView(targetAccentBar)
        targetCard.addView(targetBody)

        val timerCard = UiHelpers.makeCard(ctx, padDp = 16)
        val modeRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
            setBackgroundResource(R.drawable.bg_surface2)
            val pad = UiHelpers.dp(ctx, 4)
            setPadding(pad, pad, pad, pad)
        }
        modeUpBtn = UiHelpers.makeButton(ctx, "Stopwatch", R.drawable.bg_btn_secondary, compact = true) {
            UiHelpers.hapticTick(modeUpBtn)
            callbacks.onSetTimerMode("up")
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        modeDownBtn = UiHelpers.makeButton(ctx, "Countdown", R.drawable.bg_btn_secondary, compact = true) {
            UiHelpers.hapticTick(modeDownBtn)
            callbacks.onSetTimerMode("down")
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        modeRow.addView(modeUpBtn)
        modeRow.addView(modeDownBtn)

        val presets = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
        }
        countdownPresetRow = HorizontalScrollView(ctx).apply {
            isFillViewport = true
            isHorizontalScrollBarEnabled = false
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 10) }
            addView(presets, FrameLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT))
        }
        listOf(15, 25, 30, 45, 60).forEach { m ->
            val btn = UiHelpers.makeButton(ctx, "${m}m", R.drawable.bg_btn_secondary, compact = true) {
                UiHelpers.hapticTick(presets)
                callbacks.onSetLimitMinutes(m)
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    1f,
                ).apply {
                    marginEnd = UiHelpers.dp(ctx, 5)
                }
            }
            presetBtns[m] = btn
            presets.addView(btn)
        }
        customPresetBtn = UiHelpers.makeButton(ctx, "Custom", R.drawable.bg_btn_secondary, compact = true) {
            Dialogs.showCustomMinutesDialog(ctx, lastLimitMin) { mins ->
                callbacks.onSetLimitMinutes(mins)
            }
        }.apply {
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        presets.addView(customPresetBtn)

        val ringSize = UiHelpers.dp(ctx, 208)
        val ringFrame = FrameLayout(ctx).apply {
            isClickable = true
            isFocusable = true
            contentDescription = "Focus timer ring, tap to start or pause"
            layoutParams = LinearLayout.LayoutParams(ringSize, ringSize).apply {
                gravity = Gravity.CENTER_HORIZONTAL
                topMargin = UiHelpers.dp(ctx, 14)
                bottomMargin = UiHelpers.dp(ctx, 14)
            }
            setOnClickListener {
                UiHelpers.hapticTick(this)
                callbacks.onToggleTimer()
            }
        }
        timerRing = TimerRingView(ctx).apply {
            layoutParams = FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
        }
        val ringCenter = LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            layoutParams = FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
        }
        timerStateHint = UiHelpers.makeLabel(ctx, "READY", sizeSp = 11f, colorRes = R.color.ink_muted, bold = true).apply {
            gravity = Gravity.CENTER
            letterSpacing = 0.1f
        }
        timerClockText = UiHelpers.makeLabel(ctx, "00:00", sizeSp = 38f, bold = true, tabular = true).apply {
            gravity = Gravity.CENTER
        }
        timerRingSubHint = UiHelpers.makeLabel(ctx, "30s min to save", sizeSp = 11f, colorRes = R.color.ink_muted).apply {
            gravity = Gravity.CENTER
            isSingleLine = true
        }
        ringCenter.addView(timerStateHint)
        ringCenter.addView(UiHelpers.space(ctx, heightDp = 2))
        ringCenter.addView(timerClockText)
        ringCenter.addView(UiHelpers.space(ctx, heightDp = 2))
        ringCenter.addView(timerRingSubHint)
        ringFrame.addView(timerRing)
        ringFrame.addView(ringCenter)

        timerToggleBtn = UiHelpers.makeButton(
            ctx,
            "Start Focus",
            R.drawable.bg_btn_primary,
            iconRes = R.drawable.ic_play,
        ) {
            UiHelpers.hapticTick(timerToggleBtn)
            callbacks.onToggleTimer()
        }.apply {
            minimumHeight = UiHelpers.dp(ctx, 48)
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            )
        }

        val secondaryControls = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 8) }
        }
        takeBreakBtn = UiHelpers.makeButton(
            ctx,
            "Take Break",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_break,
            iconSizeDp = 15,
        ) {
            UiHelpers.hapticTick(takeBreakBtn)
            callbacks.onStartBreak()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(ctx, 8)
            }
        }
        timerResetBtn = UiHelpers.makeButton(
            ctx,
            "Reset",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_reset,
            iconSizeDp = 15,
        ) {
            UiHelpers.hapticTick(timerResetBtn)
            callbacks.onResetTimer()
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        secondaryControls.addView(takeBreakBtn)
        secondaryControls.addView(timerResetBtn)

        breakTotalsText = UiHelpers.makeLabel(ctx, "", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            gravity = Gravity.CENTER
            visibility = View.GONE
            setPadding(0, UiHelpers.dp(ctx, 8), 0, 0)
        }

        val saveControls = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 10) }
        }
        timerSaveBtn = UiHelpers.makeButton(
            ctx,
            "Save Session",
            R.drawable.bg_btn_success,
            iconRes = R.drawable.ic_check,
            iconSizeDp = 16,
        ) {
            callbacks.onSaveSession(false)
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        timerSaveSolvedBtn = UiHelpers.makeButton(
            ctx,
            "Save & Solved",
            R.drawable.bg_btn_primary,
            iconRes = R.drawable.ic_check,
            iconSizeDp = 16,
        ) {
            callbacks.onSaveSession(true)
        }.apply {
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginStart = UiHelpers.dp(ctx, 8)
            }
        }
        saveControls.addView(timerSaveBtn)
        saveControls.addView(timerSaveSolvedBtn)

        timerCard.addView(modeRow)
        timerCard.addView(countdownPresetRow)
        timerCard.addView(ringFrame)
        timerCard.addView(timerToggleBtn)
        timerCard.addView(secondaryControls)
        timerCard.addView(breakTotalsText)
        timerCard.addView(saveControls)

        val overlayBar = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            )
        }
        timerPillBtn = UiHelpers.makeButton(
            ctx,
            "Glass Pill: Off",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_pill,
            iconSizeDp = 15,
        ) {
            UiHelpers.hapticTick(timerPillBtn)
            callbacks.onToggleGlassPill()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(ctx, 8)
            }
        }
        val aodQuickBtn = UiHelpers.makeButton(
            ctx,
            "AOD Mode",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_aod,
            iconSizeDp = 15,
        ) {
            callbacks.onOpenAmbientMode()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        overlayBar.addView(timerPillBtn)
        overlayBar.addView(aodQuickBtn)

        val topicsCard = UiHelpers.makeCard(ctx, padDp = 14)
        val topicsHdr = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val topicsTitle = UiHelpers.makeLabel(ctx, "Study Topics", sizeSp = 15f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val addTopicBtn = UiHelpers.makeButton(
            ctx,
            "New Topic",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_add,
            iconSizeDp = 15,
        ) {
            Dialogs.showNewTopicDialog(ctx) { name, cat, colHex ->
                callbacks.onCreateTopic(name, cat, colHex)
            }
        }
        topicsHdr.addView(topicsTitle)
        topicsHdr.addView(addTopicBtn)
        topicsListContainer = LinearLayout(ctx).apply { orientation = LinearLayout.VERTICAL }
        topicsCard.addView(topicsHdr)
        topicsCard.addView(UiHelpers.space(ctx, heightDp = 10))
        topicsCard.addView(topicsListContainer)

        col.addView(targetCard)
        col.addView(UiHelpers.space(ctx, heightDp = 12))
        col.addView(timerCard)
        col.addView(UiHelpers.space(ctx, heightDp = 10))
        col.addView(overlayBar)
        col.addView(UiHelpers.space(ctx, heightDp = 12))
        col.addView(topicsCard)
        addView(col)
    }

    fun renderSnapshot(snap: TimerSnapshot) {
        lastLimitMin = snap.limitMin
        val rawAccent = parseHexColorOrDefault(snap.color, UiHelpers.c(context, R.color.accent))
        val targetColor = if (snap.kind == KIND_PROBLEM) ratingColorInt(snap.problemRating) else rawAccent
        val targetVisualKey = "${snap.kind}:${snap.problemRating}:$targetColor"
        if (targetVisualKey != lastTargetVisualKey) {
            lastTargetVisualKey = targetVisualKey
            UiHelpers.unwrapGradient(targetAccentBar.background)?.setColor(targetColor)
            if (snap.kind == KIND_PROBLEM) {
                timerKindBadge.text = if (snap.problemRating > 0) "CF ${snap.problemRating}" else "CF PROBLEM"
                timerKindBadge.setTextColor(targetColor)
                UiHelpers.updatePillBg(
                    timerKindBadge,
                    Color.argb(40, Color.red(targetColor), Color.green(targetColor), Color.blue(targetColor)),
                )
                timerOpenCfBtn.visibility = View.VISIBLE
                timerSaveSolvedBtn.visibility = View.VISIBLE
            } else {
                timerKindBadge.text = "STUDY TOPIC"
                timerKindBadge.setTextColor(targetColor)
                UiHelpers.updatePillBg(
                    timerKindBadge,
                    Color.argb(40, Color.red(targetColor), Color.green(targetColor), Color.blue(targetColor)),
                )
                timerOpenCfBtn.visibility = View.GONE
                timerSaveSolvedBtn.visibility = View.GONE
            }
        }

        timerTargetTitle.text = snap.title
        timerTargetMeta.text = snap.category.ifEmpty { "Ready to focus" }
        timerBankedPill.text = "Total ${TimeFmt.formatDuration(snap.bankedMinutes)}"

        val isDown = snap.mode == "down"
        val overtime = snap.overtime && !snap.onBreak
        modeUpBtn.isEnabled = !snap.onBreak
        modeDownBtn.isEnabled = !snap.onBreak
        styleModeChip(modeUpBtn, !isDown)
        styleModeChip(modeDownBtn, isDown)
        countdownPresetRow.visibility = if (isDown && !snap.onBreak) View.VISIBLE else View.GONE
        presetBtns.forEach { (mins, btn) -> UiHelpers.styleChip(context, btn, snap.limitMin == mins) }
        val isCustomLimit = !presetBtns.containsKey(snap.limitMin)
        val customLabel = if (isCustomLimit) "${snap.limitMin}m" else "Custom"
        if (customPresetBtn.text != customLabel) customPresetBtn.text = customLabel
        UiHelpers.styleChip(context, customPresetBtn, isCustomLimit)

        timerClockText.text = snap.visibleClockText
        timerStateHint.text = when {
            snap.onBreak -> "ON BREAK"
            !snap.running && snap.totalMs > 0L -> "PAUSED"
            overtime -> "OVERTIME"
            snap.running && isDown -> "COUNTDOWN · ${snap.limitMin}m"
            snap.running -> "FOCUSING"
            else -> if (isDown) "${snap.limitMin}m COUNTDOWN" else "STOPWATCH"
        }
        timerStateHint.setTextColor(
            UiHelpers.c(
                context,
                when {
                    snap.onBreak -> R.color.copper
                    overtime -> R.color.red
                    snap.running -> R.color.accent
                    else -> R.color.ink_muted
                },
            ),
        )
        timerRingSubHint.text = when {
            snap.onBreak -> "Break running"
            snap.totalMs >= 30_000L -> {
                val m = ((snap.totalMs + 29_999L) / 60_000L).toInt().coerceAtLeast(1)
                "+${m}m ready"
            }
            snap.running -> "Tap ring to pause"
            else -> "30s min to save"
        }

        val ringFrac = if (snap.onBreak) {
            0f
        } else if (isDown) {
            snap.progress
        } else if (snap.totalMs > 0L) {
            ((snap.totalMs % 3_600_000L).toFloat() / 3_600_000f).coerceAtLeast(0.03f)
        } else {
            0f
        }
        timerRing.setState(ringFrac, rawAccent, overtime, running = snap.running, onBreak = snap.onBreak)

        val toggleVisualKey = when {
            snap.onBreak -> "break"
            snap.running -> "running"
            snap.totalMs > 0L -> "paused"
            else -> "ready"
        }
        if (toggleVisualKey != lastToggleVisualKey) {
            lastToggleVisualKey = toggleVisualKey
            when (toggleVisualKey) {
                "break" -> {
                    timerToggleBtn.setBackgroundResource(R.drawable.bg_btn_primary)
                    timerToggleBtn.setTextColor(UiHelpers.c(context, R.color.ink))
                    UiHelpers.setButtonContent(
                        timerToggleBtn,
                        "End Break",
                        R.drawable.ic_check,
                        iconSizeDp = 16,
                        tintColor = UiHelpers.c(context, R.color.ink),
                    )
                }
                "running" -> {
                    timerToggleBtn.setBackgroundResource(R.drawable.bg_btn_amber)
                    val amberText = 0xFFFDE68A.toInt()
                    timerToggleBtn.setTextColor(amberText)
                    UiHelpers.setButtonContent(
                        timerToggleBtn,
                        "Pause",
                        R.drawable.ic_pause,
                        iconSizeDp = 16,
                        tintColor = amberText,
                    )
                }
                "paused" -> {
                    timerToggleBtn.setBackgroundResource(R.drawable.bg_btn_primary)
                    timerToggleBtn.setTextColor(UiHelpers.c(context, R.color.ink))
                    UiHelpers.setButtonContent(
                        timerToggleBtn,
                        "Resume",
                        R.drawable.ic_play,
                        iconSizeDp = 16,
                        tintColor = UiHelpers.c(context, R.color.ink),
                    )
                }
                else -> {
                    timerToggleBtn.setBackgroundResource(R.drawable.bg_btn_primary)
                    timerToggleBtn.setTextColor(UiHelpers.c(context, R.color.ink))
                    UiHelpers.setButtonContent(
                        timerToggleBtn,
                        "Start Focus",
                        R.drawable.ic_play,
                        iconSizeDp = 16,
                        tintColor = UiHelpers.c(context, R.color.ink),
                    )
                }
            }
        }
        takeBreakBtn.visibility = if (snap.onBreak) View.GONE else View.VISIBLE
        val count = snap.breaksToday.count
        if (count == 0 && !snap.onBreak) {
            breakTotalsText.visibility = View.GONE
        } else {
            breakTotalsText.visibility = View.VISIBLE
            val breaks = if (count == 1) "1 break" else "$count breaks"
            val breakSummary = "Today · $breaks · ${TimeFmt.formatClock(snap.breaksToday.durationMs)}"
            if (breakTotalsText.text != breakSummary) breakTotalsText.text = breakSummary
        }
        timerResetBtn.alpha = if (snap.totalMs > 0L || snap.running || snap.onBreak) 1f else 0.55f
        timerSaveBtn.alpha = if (snap.totalMs >= 30_000L) 1f else 0.55f
    }

    fun bindTopics(topics: List<StudyTopic>, activeKind: String, activeKey: String) {
        val ctx = context
        topicsListContainer.removeAllViews()
        if (topics.isEmpty()) {
            topicsListContainer.addView(
                UiHelpers.makeEmptyState(
                    ctx,
                    R.drawable.ic_nav_timer,
                    "No study topics yet",
                    "Tap New Topic to track algorithms, books, or systems study.",
                ),
            )
            return
        }
        topics.forEach { t ->
            val selected = activeKind == KIND_TOPIC && activeKey == t.id
            val row = LinearLayout(ctx).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                val p = UiHelpers.dp(ctx, 12)
                setPadding(p, p, p, p)
                isClickable = true
                isFocusable = true
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { bottomMargin = UiHelpers.dp(ctx, 8) }
                background = UiHelpers.makeRippleBg(
                    fillColor = UiHelpers.c(ctx, if (selected) R.color.surface_elevated else R.color.surface2),
                    cornerRadiusPx = UiHelpers.dp(ctx, 12).toFloat(),
                    strokeColor = UiHelpers.c(ctx, if (selected) R.color.accent else R.color.border),
                    strokeWidthPx = UiHelpers.dp(ctx, if (selected) 2 else 1),
                )
                setOnClickListener {
                    UiHelpers.hapticTick(this)
                    callbacks.onSelectTopic(t.id)
                }
            }
            val dot = UiHelpers.makeDot(ctx, parseHexColorOrDefault(t.color), sizeDp = 10)
            val textCol = LinearLayout(ctx).apply {
                orientation = LinearLayout.VERTICAL
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginStart = UiHelpers.dp(ctx, 10)
                    marginEnd = UiHelpers.dp(ctx, 8)
                }
            }
            textCol.addView(UiHelpers.makeLabel(ctx, t.name, sizeSp = 14f, bold = true))
            textCol.addView(UiHelpers.makeLabel(ctx, t.category, sizeSp = 11.5f, colorRes = R.color.ink_muted))
            row.addView(dot)
            row.addView(textCol)
            if (selected) {
                val activePill = UiHelpers.makePill(
                    ctx,
                    "Active",
                    Color.argb(40, 56, 189, 248),
                    UiHelpers.c(ctx, R.color.accent),
                    hPadDp = 7,
                    vPadDp = 2,
                ).apply {
                    textSize = 10f
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                    ).apply { marginEnd = UiHelpers.dp(ctx, 6) }
                }
                row.addView(activePill)
            }
            val timePill = UiHelpers.makeLabel(
                ctx,
                TimeFmt.formatDuration(t.totalMinutes),
                sizeSp = 12.5f,
                colorRes = if (selected) R.color.accent else R.color.ink_secondary,
                bold = true,
                tabular = true,
            ).apply {
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { marginEnd = UiHelpers.dp(ctx, 8) }
            }
            val editBtn = UiHelpers.makeIconButton(
                ctx,
                R.drawable.ic_edit,
                "Edit ${t.name}",
                bgRes = R.drawable.bg_btn_secondary,
                iconSizeDp = 16,
                tintColorRes = R.color.ink_secondary,
                sizeDp = 34,
            ) {
                Dialogs.showEditTopicDialog(
                    context = ctx,
                    topic = t,
                    onSave = { name, cat, colHex -> callbacks.onUpdateTopic(t.id, name, cat, colHex) },
                    onDelete = { callbacks.onDeleteTopic(t.id) },
                )
            }
            row.addView(timePill)
            row.addView(editBtn)
            topicsListContainer.addView(row)
        }
    }

    fun bindGlassPillState(active: Boolean) {
        UiHelpers.styleChip(context, timerPillBtn, active)
        UiHelpers.setButtonContent(
            timerPillBtn,
            if (active) "Glass Pill: On" else "Glass Pill: Off",
            R.drawable.ic_pill,
            iconSizeDp = 15,
            tintColor = UiHelpers.c(context, if (active) R.color.ink else R.color.ink_secondary),
        )
    }

    fun triggerSaveHaptic() {
        UiHelpers.hapticConfirm(timerSaveBtn)
    }

    private fun styleModeChip(v: TextView, selected: Boolean) {
        val isModeDrawable = v.getTag(R.id.tag_drawable_state) == "mode"
        if (isModeDrawable && v.getTag(R.id.tag_chip_selected) as? Boolean == selected) return
        v.setTag(R.id.tag_chip_selected, selected)
        v.setTextColor(UiHelpers.c(context, if (selected) R.color.ink else R.color.ink_muted))
        val fill = if (selected) UiHelpers.c(context, R.color.primary) else Color.TRANSPARENT
        val gd = if (isModeDrawable) UiHelpers.unwrapGradient(v.background) else null
        if (gd != null) {
            gd.setColor(fill)
        } else {
            v.setTag(R.id.tag_drawable_state, "mode")
            v.background = UiHelpers.makeRippleBg(fill, UiHelpers.dp(context, 9).toFloat())
        }
    }
}
