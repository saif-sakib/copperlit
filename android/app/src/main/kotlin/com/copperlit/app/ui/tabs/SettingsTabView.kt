package com.copperlit.app.ui.tabs

import android.content.Context
import android.graphics.Color
import android.text.InputType
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.Spinner
import android.widget.TextView
import androidx.appcompat.widget.SwitchCompat
import com.copperlit.app.BuildConfig
import com.copperlit.app.R
import com.copperlit.app.cf.ProblemPlanner
import com.copperlit.app.model.*
import com.copperlit.app.sync.StoredDriveAuth
import com.copperlit.app.ui.common.UiHelpers
import com.copperlit.app.ui.widgets.DriveSyncView

/**
 * Full standalone phone settings & CF config tab so the Android app needs zero Desktop dependency.
 */
class SettingsTabView(
    context: Context,
    private val callbacks: Callbacks,
) : ScrollView(context) {

    interface Callbacks : DriveSyncView.Callbacks {
        fun onSaveSettings(settings: SyncSettings, autoSyncOnLaunch: Boolean)
        fun onSyncCodeforcesNow()
        fun onReplanDeadlines(mode: ProblemPlanner.ScheduleMode)
        fun onReshuffleSeed()
        fun onToggleSound(enabled: Boolean)
        fun onTogglePill(enabled: Boolean)
        fun onResetPillPosition()
        fun onOpenTimerNotificationSettings()
        fun onTogglePillClickThrough(enabled: Boolean)
        fun onTogglePillWhenPaused(enabled: Boolean)
        fun onOpenAmbientMode()
        fun onExportJson()
        fun onImportJson()
        fun onExportCsv()
        fun onImportCsv()
    }

    private val driveSync = DriveSyncView(context, callbacks)
    private val handleInput: EditText
    private val cfSyncBtn: TextView
    private val cfSyncStatusText: TextView
    private val cfFilterToggleBtn: TextView
    private val cfFilterSummaryText: TextView
    private val cfFilterBox: LinearLayout
    private var showCfFilters = false
    private val trackFromInput: EditText
    private val indicesInput: EditText
    private val includeInput: EditText
    private val excludeInput: EditText
    private val autoSolveSwitch: SwitchCompat
    private val importTriedSwitch: SwitchCompat
    private val triedMinRatingInput: EditText
    private val autoLaunchSwitch: SwitchCompat

    private val goalDayInput: EditText
    private val goalWeekInput: EditText
    private val goalStudyMinInput: EditText
    private val planModeSpinner: Spinner
    private val planOrderSpinner: Spinner

    private val soundSwitch: SwitchCompat
    private var suppressSoundEvent = false

    private val pillEnableSwitch: SwitchCompat
    private val pillPermHint: TextView
    private val pillClickSwitch: SwitchCompat
    private val pillPausedSwitch: SwitchCompat
    private var suppressPillEvents = false
    private val planModes = listOf(
        PLAN_MODE_NEW_ONLY to "Schedule new only (keep existing dates)",
        PLAN_MODE_REPLAN_ALL to "Replan all pending problems",
    )
    private val planOrders = listOf(
        PLAN_ORDER_NEWEST to "Newest contests first",
        PLAN_ORDER_EASY to "Easy to hard (rating ↑)",
        PLAN_ORDER_HARD to "Hard to easy (rating ↓)",
        PLAN_ORDER_RANDOM to "Random shuffle",
    )

    init {
        val ctx = context
        val col = LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(ctx, 14)
            setPadding(p, p, p, UiHelpers.dp(ctx, 24))
        }

        // Card 1: Codeforces Configuration & Sync
        val cfCard = UiHelpers.makeCard(ctx, padDp = 15)
        cfCard.addView(UiHelpers.makeLabel(ctx, "Codeforces Sync", sizeSp = 16f, bold = true))
        cfCard.addView(UiHelpers.space(ctx, heightDp = 4))
        cfCard.addView(
            UiHelpers.makeLabel(
                ctx,
                "Fetches contests, problemset & submissions directly from Codeforces.",
                sizeSp = 12f,
                colorRes = R.color.ink_secondary,
            ),
        )

        val handleRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 10) }
        }
        handleInput = UiHelpers.makeInput(ctx, "Codeforces Handle (e.g. tourist)").apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.4f).apply {
                marginEnd = UiHelpers.dp(ctx, 8)
            }
        }
        cfSyncBtn = UiHelpers.makeButton(
            ctx,
            "Sync CF",
            R.drawable.bg_btn_primary,
            compact = true,
            iconRes = R.drawable.ic_sync,
            iconSizeDp = 15,
        ) {
            saveCurrentSettingsToCallbacks()
            callbacks.onSyncCodeforcesNow()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f)
        }
        handleRow.addView(handleInput)
        handleRow.addView(cfSyncBtn)

        cfSyncStatusText = UiHelpers.makeLabel(ctx, "", sizeSp = 12f, colorRes = R.color.ink_muted)
        trackFromInput = UiHelpers.makeInput(ctx, "2025-01-01")
        indicesInput = UiHelpers.makeInput(ctx, "C, C1, C2, D, D1, D2")
        includeInput = UiHelpers.makeInput(ctx, "Div. 2, Div. 1 + Div. 2, Educational")
        excludeInput = UiHelpers.makeInput(ctx, "Div. 3, Div. 4")

        autoSolveSwitch = UiHelpers.makeSwitch(ctx, checked = true)
        importTriedSwitch = UiHelpers.makeSwitch(ctx, checked = false)
        autoLaunchSwitch = UiHelpers.makeSwitch(ctx, checked = true)
        triedMinRatingInput = UiHelpers.makeInput(ctx, "1400", "1400", InputType.TYPE_CLASS_NUMBER)

        cfFilterSummaryText = UiHelpers.makeLabel(
            ctx,
            "From 2025-01-01 · C, C1, C2, D, D1, D2",
            sizeSp = 11.5f,
            colorRes = R.color.ink_muted,
        ).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        cfFilterToggleBtn = UiHelpers.makeButton(ctx, "Contest & Filter Rules ▸", R.drawable.bg_btn_secondary, compact = true) {
            showCfFilters = !showCfFilters
            updateCfFiltersVisibility()
        }
        cfFilterBox = LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 10) }
        }
        cfFilterBox.addView(labeledField(ctx, "Track Contests From (YYYY-MM-DD)", trackFromInput))
        cfFilterBox.addView(labeledField(ctx, "Problem Indices (comma-separated)", indicesInput))
        cfFilterBox.addView(labeledField(ctx, "Include Contests", includeInput))
        cfFilterBox.addView(labeledField(ctx, "Exclude Contests", excludeInput))
        cfFilterBox.addView(switchRow(ctx, "Auto-mark Solved from AC submissions", autoSolveSwitch))
        cfFilterBox.addView(switchRow(ctx, "Import attempted unsolved problems", importTriedSwitch))
        cfFilterBox.addView(labeledField(ctx, "Attempted Min Rating", triedMinRatingInput))
        cfFilterBox.addView(switchRow(ctx, "Auto-sync Codeforces when opening app", autoLaunchSwitch))
        cfFilterBox.addView(UiHelpers.space(ctx, heightDp = 6))
        cfFilterBox.addView(
            UiHelpers.makeButton(ctx, "Save Filters", R.drawable.bg_btn_secondary, compact = true) {
                saveCurrentSettingsToCallbacks()
            },
        )

        cfCard.addView(handleRow)
        cfCard.addView(UiHelpers.space(ctx, heightDp = 6))
        cfCard.addView(cfSyncStatusText)
        cfCard.addView(UiHelpers.space(ctx, heightDp = 10))
        cfCard.addView(cfFilterToggleBtn)
        cfCard.addView(UiHelpers.space(ctx, heightDp = 4))
        cfCard.addView(cfFilterSummaryText)
        cfCard.addView(cfFilterBox)

        // Card 2: Goals & Deadline Planner
        val planCard = UiHelpers.makeCard(ctx, padDp = 15)
        planCard.addView(UiHelpers.makeLabel(ctx, "Goals & Planner", sizeSp = 16f, bold = true))
        planCard.addView(UiHelpers.space(ctx, heightDp = 10))

        val goalsGrid = LinearLayout(ctx).apply { orientation = LinearLayout.HORIZONTAL }
        goalDayInput = UiHelpers.makeInput(ctx, "2", "2", InputType.TYPE_CLASS_NUMBER)
        goalWeekInput = UiHelpers.makeInput(ctx, "10", "10", InputType.TYPE_CLASS_NUMBER)
        goalStudyMinInput = UiHelpers.makeInput(ctx, "120", "120", InputType.TYPE_CLASS_NUMBER)
        goalsGrid.addView(
            labeledField(ctx, "Daily Prob", goalDayInput).apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginEnd = UiHelpers.dp(ctx, 6)
                }
            },
        )
        goalsGrid.addView(
            labeledField(ctx, "Weekly Prob", goalWeekInput).apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginEnd = UiHelpers.dp(ctx, 6)
                }
            },
        )
        goalsGrid.addView(
            labeledField(ctx, "Study (min)", goalStudyMinInput).apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
            },
        )

        planModeSpinner = UiHelpers.makeSpinner(ctx, planModes.map { it.second })
        planOrderSpinner = UiHelpers.makeSpinner(ctx, planOrders.map { it.second })

        val saveBtn = UiHelpers.makeButton(ctx, "Save Settings", R.drawable.bg_btn_primary, iconRes = R.drawable.ic_check) {
            saveCurrentSettingsToCallbacks()
        }
        val replanRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 8) }
        }
        val replanBtn = UiHelpers.makeButton(
            ctx,
            "Replan Deadlines",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_calendar,
            iconSizeDp = 14,
        ) {
            saveCurrentSettingsToCallbacks()
            callbacks.onReplanDeadlines(ProblemPlanner.ScheduleMode.ALL)
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.3f).apply {
                marginEnd = UiHelpers.dp(ctx, 8)
            }
        }
        val shuffleBtn = UiHelpers.makeButton(ctx, "Reshuffle", R.drawable.bg_btn_secondary, compact = true) {
            saveCurrentSettingsToCallbacks()
            callbacks.onReshuffleSeed()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f)
        }
        replanRow.addView(replanBtn)
        replanRow.addView(shuffleBtn)

        planCard.addView(goalsGrid)
        planCard.addView(UiHelpers.makeLabel(ctx, "Deadline Scheduling Mode", sizeSp = 12f, colorRes = R.color.ink_secondary))
        planCard.addView(UiHelpers.space(ctx, heightDp = 4))
        planCard.addView(planModeSpinner)
        planCard.addView(UiHelpers.space(ctx, heightDp = 10))
        planCard.addView(UiHelpers.makeLabel(ctx, "Problem Queue Priority", sizeSp = 12f, colorRes = R.color.ink_secondary))
        planCard.addView(UiHelpers.space(ctx, heightDp = 4))
        planCard.addView(planOrderSpinner)
        planCard.addView(UiHelpers.space(ctx, heightDp = 12))
        planCard.addView(saveBtn)
        planCard.addView(replanRow)

        // Card 3: Floating Glass Pill & Lock Screen / AOD
        val pillCard = UiHelpers.makeCard(ctx, padDp = 15)
        pillCard.addView(UiHelpers.makeLabel(ctx, "Glass Pill & Lock Screen", sizeSp = 16f, bold = true))
        pillCard.addView(UiHelpers.space(ctx, heightDp = 4))
        pillCard.addView(
            UiHelpers.makeLabel(
                ctx,
                "Show your focus timer over other apps or open the dim lock-screen view.",
                sizeSp = 12f,
                colorRes = R.color.ink_secondary,
            ),
        )
        pillEnableSwitch = UiHelpers.makeSwitch(ctx).apply {
            setOnCheckedChangeListener { _, isChecked ->
                if (!suppressPillEvents) callbacks.onTogglePill(isChecked)
            }
        }
        pillPermHint = UiHelpers.makeLabel(ctx, "", sizeSp = 11.5f, colorRes = R.color.copper)
        pillClickSwitch = UiHelpers.makeSwitch(ctx).apply {
            setOnCheckedChangeListener { _, isChecked ->
                if (!suppressPillEvents) callbacks.onTogglePillClickThrough(isChecked)
            }
        }
        pillPausedSwitch = UiHelpers.makeSwitch(ctx).apply {
            setOnCheckedChangeListener { _, isChecked ->
                if (!suppressPillEvents) callbacks.onTogglePillWhenPaused(isChecked)
            }
        }
        val resetPillPosition = UiHelpers.makeButton(
            ctx,
            "Reset Position",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_reset,
            iconSizeDp = 14,
        ) {
            callbacks.onResetPillPosition()
        }
        val openAodBtn = UiHelpers.makeButton(
            ctx,
            "Open Lock-Screen / AOD View",
            R.drawable.bg_btn_primary,
            compact = true,
            iconRes = R.drawable.ic_aod,
            iconSizeDp = 15,
        ) {
            callbacks.onOpenAmbientMode()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 8) }
        }
        pillCard.addView(switchRow(ctx, "Floating Glass Pill", pillEnableSwitch))
        pillCard.addView(pillPermHint)
        pillCard.addView(UiHelpers.space(ctx, heightDp = 8))
        pillCard.addView(resetPillPosition)
        pillCard.addView(UiHelpers.space(ctx, heightDp = 4))
        pillCard.addView(switchRow(ctx, "Click-through lock (ignore touches)", pillClickSwitch))
        pillCard.addView(switchRow(ctx, "Keep pill visible when paused", pillPausedSwitch))
        pillCard.addView(openAodBtn)

        // Card 4: Alerts, Backups & About
        val backupCard = UiHelpers.makeCard(ctx, padDp = 15)
        backupCard.addView(UiHelpers.makeLabel(ctx, "Timer Alerts & Backups", sizeSp = 16f, bold = true))
        soundSwitch = UiHelpers.makeSwitch(ctx).apply {
            setOnCheckedChangeListener { _, isChecked ->
                if (!suppressSoundEvent) callbacks.onToggleSound(isChecked)
            }
        }
        backupCard.addView(switchRow(ctx, "Countdown alarm sound", soundSwitch))
        backupCard.addView(
            UiHelpers.makeButton(ctx, "Background notification settings", R.drawable.bg_btn_secondary, compact = true) {
                callbacks.onOpenTimerNotificationSettings()
            },
        )
        backupCard.addView(UiHelpers.space(ctx, heightDp = 12))
        backupCard.addView(
            View(ctx).apply {
                layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, UiHelpers.dp(ctx, 1))
                setBackgroundColor(UiHelpers.c(ctx, R.color.border_subtle))
            },
        )
        backupCard.addView(UiHelpers.space(ctx, heightDp = 10))
        backupCard.addView(UiHelpers.makeLabel(ctx, "Local Backups", sizeSp = 12f, colorRes = R.color.ink_secondary, bold = true))
        backupCard.addView(UiHelpers.space(ctx, heightDp = 8))

        val jsonRow = LinearLayout(ctx).apply { orientation = LinearLayout.HORIZONTAL }
        jsonRow.addView(
            UiHelpers.makeButton(ctx, "Export JSON", R.drawable.bg_btn_secondary, compact = true) {
                callbacks.onExportJson()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginEnd = UiHelpers.dp(ctx, 8)
                }
            },
        )
        jsonRow.addView(
            UiHelpers.makeButton(ctx, "Import JSON", R.drawable.bg_btn_secondary, compact = true) {
                callbacks.onImportJson()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
            },
        )

        val csvRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 8) }
        }
        csvRow.addView(
            UiHelpers.makeButton(ctx, "Export CSV", R.drawable.bg_btn_secondary, compact = true) {
                callbacks.onExportCsv()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginEnd = UiHelpers.dp(ctx, 8)
                }
            },
        )
        csvRow.addView(
            UiHelpers.makeButton(ctx, "Import CSV", R.drawable.bg_btn_secondary, compact = true) {
                callbacks.onImportCsv()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
            },
        )

        val privacyBtn = UiHelpers.makeButton(
            ctx,
            "Privacy Policy",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_open_external,
            iconSizeDp = 15,
        ) {
            UiHelpers.openExternalUrl(ctx, "https://saif-sakib.github.io/copperlit/privacy.html")
        }.apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 10) }
        }

        val verText = UiHelpers.makeLabel(
            ctx,
            "Copperlit Android v${BuildConfig.VERSION_NAME} · Offline-First",
            sizeSp = 11.5f,
            colorRes = R.color.ink_muted,
        ).apply {
            gravity = Gravity.CENTER
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 10) }
        }

        backupCard.addView(jsonRow)
        backupCard.addView(csvRow)
        backupCard.addView(privacyBtn)
        backupCard.addView(verText)

        col.addView(driveSync)
        col.addView(UiHelpers.space(ctx, heightDp = 12))
        col.addView(cfCard)
        col.addView(UiHelpers.space(ctx, heightDp = 12))
        col.addView(planCard)
        col.addView(UiHelpers.space(ctx, heightDp = 12))
        col.addView(pillCard)
        col.addView(UiHelpers.space(ctx, heightDp = 12))
        col.addView(backupCard)
        addView(col)
    }

    private var currentSeed = ""

    private fun updateCfFiltersVisibility() {
        cfFilterBox.visibility = if (showCfFilters) View.VISIBLE else View.GONE
        cfFilterSummaryText.visibility = if (showCfFilters) View.GONE else View.VISIBLE
        cfFilterToggleBtn.text = if (showCfFilters) "Contest & Filter Rules ▾" else "Contest & Filter Rules ▸"
    }

    fun bind(
        cfg: SyncSettings,
        lastCfAt: String,
        lastCfSummary: String,
        autoSyncOnLaunch: Boolean,
        soundEnabled: Boolean,
        cfBusy: Boolean,
        pillEnabled: Boolean,
        overlayGranted: Boolean,
        pillClickThrough: Boolean,
        pillWhenPaused: Boolean,
    ) {
        currentSeed = cfg.shuffleSeed
        if (!handleInput.hasFocus()) handleInput.setText(cfg.handle)
        if (!trackFromInput.hasFocus()) trackFromInput.setText(cfg.trackFrom)
        if (!indicesInput.hasFocus()) indicesInput.setText(cfg.indices)
        if (!includeInput.hasFocus()) includeInput.setText(cfg.includeContests)
        if (!excludeInput.hasFocus()) excludeInput.setText(cfg.excludeContests)
        autoSolveSwitch.isChecked = cfg.autoSolve
        importTriedSwitch.isChecked = cfg.importTried
        if (!triedMinRatingInput.hasFocus()) triedMinRatingInput.setText(cfg.triedMinRating.toString())
        autoLaunchSwitch.isChecked = autoSyncOnLaunch

        cfFilterSummaryText.text = "From ${cfg.trackFrom} · ${cfg.indices}"
        updateCfFiltersVisibility()

        if (!goalDayInput.hasFocus()) goalDayInput.setText(cfg.goalDay.toString())
        if (!goalWeekInput.hasFocus()) goalWeekInput.setText(cfg.goalWeek.toString())
        if (!goalStudyMinInput.hasFocus()) goalStudyMinInput.setText(cfg.goalStudyMin.toString())

        val modeIdx = planModes.indexOfFirst { it.first == cfg.planMode }.coerceAtLeast(0)
        planModeSpinner.setSelection(modeIdx)
        val orderIdx = planOrders.indexOfFirst { it.first == cfg.planOrder }.coerceAtLeast(0)
        planOrderSpinner.setSelection(orderIdx)

        suppressSoundEvent = true
        soundSwitch.isChecked = soundEnabled
        suppressSoundEvent = false

        suppressPillEvents = true
        pillEnableSwitch.isChecked = pillEnabled && overlayGranted
        pillPermHint.text = if (!overlayGranted) {
            "Overlay permission needed — toggle on to grant \"Display over other apps\"."
        } else if (pillEnabled && pillClickThrough) {
            "Turn off click-through to move or tap the pill."
        } else if (pillEnabled) {
            "Drag to move. Tap to open Copperlit or double-tap to control the timer."
        } else {
            "Turn on to show the timer over other apps."
        }
        pillClickSwitch.isChecked = pillClickThrough
        pillPausedSwitch.isChecked = pillWhenPaused
        suppressPillEvents = false

        cfSyncBtn.isEnabled = !cfBusy
        UiHelpers.setButtonContent(
            cfSyncBtn,
            if (cfBusy) "Syncing…" else "Sync CF",
            R.drawable.ic_sync,
            iconSizeDp = 15,
            tintColor = UiHelpers.c(context, R.color.ink),
        )
        cfSyncStatusText.text = when {
            cfBusy -> "Contacting Codeforces…"
            lastCfAt.isNotEmpty() -> "Last CF sync: $lastCfSummary"
            else -> "Enter handle and tap Sync CF to build your schedule."
        }
    }

    fun bindDrive(status: StoredDriveAuth) = driveSync.bind(status)

    fun setDriveStatusLine(message: String) = driveSync.setStatusLine(message)

    fun setCfProgress(message: String) {
        cfSyncStatusText.text = message
    }

    private fun saveCurrentSettingsToCallbacks() {
        val next = SyncSettings(
            handle = handleInput.text.toString().trim(),
            trackFrom = trackFromInput.text.toString().trim().ifEmpty { "2025-01-01" },
            indices = indicesInput.text.toString().trim().ifEmpty { "C, C1, C2, D, D1, D2" },
            includeContests = includeInput.text.toString().trim(),
            excludeContests = excludeInput.text.toString().trim(),
            goalDay = (goalDayInput.text.toString().trim().toIntOrNull() ?: 2).coerceIn(1, 30),
            goalWeek = (goalWeekInput.text.toString().trim().toIntOrNull() ?: 10).coerceIn(1, 200),
            goalStudyMin = (goalStudyMinInput.text.toString().trim().toIntOrNull() ?: 120).coerceIn(15, 960),
            planMode = planModes[planModeSpinner.selectedItemPosition.coerceIn(0, planModes.lastIndex)].first,
            planOrder = planOrders[planOrderSpinner.selectedItemPosition.coerceIn(0, planOrders.lastIndex)].first,
            shuffleSeed = currentSeed,
            autoSolve = autoSolveSwitch.isChecked,
            importTried = importTriedSwitch.isChecked,
            triedMinRating = (triedMinRatingInput.text.toString().trim().toIntOrNull() ?: 1400).coerceIn(0, 4000),
        )
        callbacks.onSaveSettings(next, autoLaunchSwitch.isChecked)
    }

    private fun labeledField(ctx: Context, title: String, input: EditText): LinearLayout =
        LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { bottomMargin = UiHelpers.dp(ctx, 10) }
            addView(UiHelpers.makeLabel(ctx, title, sizeSp = 12f, colorRes = R.color.ink_secondary))
            addView(UiHelpers.space(ctx, heightDp = 4))
            addView(input)
        }

    private fun switchRow(ctx: Context, label: String, sw: SwitchCompat): LinearLayout =
        LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            isClickable = true
            isFocusable = true
            setPadding(UiHelpers.dp(ctx, 4), UiHelpers.dp(ctx, 6), UiHelpers.dp(ctx, 2), UiHelpers.dp(ctx, 6))
            background = UiHelpers.makeRippleBg(Color.TRANSPARENT, UiHelpers.dp(ctx, 10).toFloat())
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = UiHelpers.dp(ctx, 2)
                bottomMargin = UiHelpers.dp(ctx, 2)
            }
            addView(
                UiHelpers.makeLabel(ctx, label, sizeSp = 13f).apply {
                    layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginEnd = UiHelpers.dp(ctx, 8)
                    }
                },
            )
            addView(sw.apply { contentDescription = label })
            setOnClickListener { sw.toggle() }
        }
}
