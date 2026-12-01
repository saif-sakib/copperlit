package com.copperlit.app.ui

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.text.InputType
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.AdapterView
import android.widget.ArrayAdapter
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.Spinner
import android.widget.Switch
import android.widget.TextView
import com.copperlit.app.BuildConfig
import com.copperlit.app.R
import com.copperlit.app.cf.ProblemPlanner
import com.copperlit.app.model.*
import com.copperlit.app.timer.GlassPillOverlay

/**
 * Full standalone phone settings & CF config tab so the Android app needs zero Desktop dependency.
 */
class SettingsTabView(
    context: Context,
    private val callbacks: Callbacks,
) : ScrollView(context) {

    interface Callbacks {
        fun onSaveSettings(settings: SyncSettings, autoSyncOnLaunch: Boolean)
        fun onSyncCodeforcesNow()
        fun onReplanDeadlines(mode: ProblemPlanner.ScheduleMode)
        fun onReshuffleSeed()
        fun onToggleSound(enabled: Boolean)
        fun onTogglePill(enabled: Boolean)
        fun onSetPillPosition(position: String)
        fun onResetPillPosition()
        fun onTogglePillClickThrough(enabled: Boolean)
        fun onTogglePillWhenPaused(enabled: Boolean)
        fun onOpenAmbientMode()
        fun onExportJson()
        fun onImportJson()
        fun onExportCsv()
        fun onImportCsv()
    }

    private val handleInput: EditText
    private val cfSyncBtn: TextView
    private val cfSyncStatusText: TextView
    private val trackFromInput: EditText
    private val indicesInput: EditText
    private val includeInput: EditText
    private val excludeInput: EditText
    private val autoSolveSwitch: Switch
    private val importTriedSwitch: Switch
    private val triedMinRatingInput: EditText
    private val autoLaunchSwitch: Switch

    private val goalDayInput: EditText
    private val goalWeekInput: EditText
    private val goalStudyMinInput: EditText
    private val planModeSpinner: Spinner
    private val planOrderSpinner: Spinner

    private val soundSwitch: Switch
    private var suppressSoundEvent = false

    private val pillEnableSwitch: Switch
    private val pillPermHint: TextView
    private val pillPosSpinner: Spinner
    private val pillClickSwitch: Switch
    private val pillPausedSwitch: Switch
    private var suppressPillEvents = false
    private var lastBoundPillPos = GlassPillOverlay.POS_RIGHT_CAMERA

    private val pillPositions = listOf(
        GlassPillOverlay.POS_RIGHT_CAMERA to "Beside Camera (Right)",
        GlassPillOverlay.POS_LEFT_CAMERA to "Beside Camera (Left)",
        GlassPillOverlay.POS_BELOW_CAMERA to "Below Camera Cutout",
        GlassPillOverlay.POS_CUSTOM to "Custom Dragged Position",
    )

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
        cfSyncBtn = UiHelpers.makeButton(ctx, "Sync CF", R.drawable.bg_btn_primary, compact = true) {
            saveCurrentSettingsToCallbacks()
            callbacks.onSyncCodeforcesNow()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.8f)
        }
        handleRow.addView(handleInput)
        handleRow.addView(cfSyncBtn)

        cfSyncStatusText = UiHelpers.makeLabel(ctx, "", sizeSp = 12f, colorRes = R.color.ink_muted)
        trackFromInput = UiHelpers.makeInput(ctx, "2025-01-01")
        indicesInput = UiHelpers.makeInput(ctx, "C, C1, C2, D, D1, D2")
        includeInput = UiHelpers.makeInput(ctx, "Div. 2, Div. 1 + Div. 2, Educational")
        excludeInput = UiHelpers.makeInput(ctx, "Div. 3, Div. 4")

        autoSolveSwitch = Switch(ctx).apply { isChecked = true }
        importTriedSwitch = Switch(ctx).apply { isChecked = false }
        autoLaunchSwitch = Switch(ctx).apply { isChecked = true }
        triedMinRatingInput = UiHelpers.makeInput(ctx, "1400", "1400", InputType.TYPE_CLASS_NUMBER)

        cfCard.addView(handleRow)
        cfCard.addView(UiHelpers.space(ctx, heightDp = 6))
        cfCard.addView(cfSyncStatusText)
        cfCard.addView(UiHelpers.space(ctx, heightDp = 10))
        cfCard.addView(labeledField(ctx, "Track Contests From (YYYY-MM-DD)", trackFromInput))
        cfCard.addView(labeledField(ctx, "Problem Indices (comma-separated)", indicesInput))
        cfCard.addView(labeledField(ctx, "Include Contests", includeInput))
        cfCard.addView(labeledField(ctx, "Exclude Contests", excludeInput))
        cfCard.addView(switchRow(ctx, "Auto-mark Solved from AC submissions", autoSolveSwitch))
        cfCard.addView(switchRow(ctx, "Import attempted unsolved problems", importTriedSwitch))
        cfCard.addView(labeledField(ctx, "Attempted Min Rating", triedMinRatingInput))
        cfCard.addView(switchRow(ctx, "Auto-sync Codeforces when opening app", autoLaunchSwitch))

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

        planModeSpinner = Spinner(ctx).apply {
            adapter = ArrayAdapter(ctx, android.R.layout.simple_spinner_dropdown_item, planModes.map { it.second })
            setBackgroundResource(R.drawable.bg_surface2)
        }
        planOrderSpinner = Spinner(ctx).apply {
            adapter = ArrayAdapter(ctx, android.R.layout.simple_spinner_dropdown_item, planOrders.map { it.second })
            setBackgroundResource(R.drawable.bg_surface2)
        }

        val saveBtn = UiHelpers.makeButton(ctx, "Save Settings", R.drawable.bg_btn_primary) {
            saveCurrentSettingsToCallbacks()
        }
        val replanRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 8) }
        }
        val replanBtn = UiHelpers.makeButton(ctx, "Replan All Deadlines", R.drawable.bg_btn_secondary, compact = true) {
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
                "Floating glass pill beside your front camera while running, plus live Lock Screen / AOD countdown.",
                sizeSp = 12f,
                colorRes = R.color.ink_secondary,
            ),
        )
        pillEnableSwitch = Switch(ctx).apply {
            setOnCheckedChangeListener { _, isChecked ->
                if (!suppressPillEvents) callbacks.onTogglePill(isChecked)
            }
        }
        pillPermHint = UiHelpers.makeLabel(ctx, "", sizeSp = 11.5f, colorRes = R.color.copper)
        pillPosSpinner = Spinner(ctx).apply {
            adapter = ArrayAdapter(ctx, android.R.layout.simple_spinner_dropdown_item, pillPositions.map { it.second })
            setBackgroundResource(R.drawable.bg_surface2)
            onItemSelectedListener = object : AdapterView.OnItemSelectedListener {
                override fun onItemSelected(parent: AdapterView<*>?, view: android.view.View?, pos: Int, id: Long) {
                    val chosen = pillPositions[pos.coerceIn(0, pillPositions.lastIndex)].first
                    if (!suppressPillEvents && chosen != lastBoundPillPos) {
                        lastBoundPillPos = chosen
                        callbacks.onSetPillPosition(chosen)
                    }
                }

                override fun onNothingSelected(parent: AdapterView<*>?) = Unit
            }
        }
        pillClickSwitch = Switch(ctx).apply {
            setOnCheckedChangeListener { _, isChecked ->
                if (!suppressPillEvents) callbacks.onTogglePillClickThrough(isChecked)
            }
        }
        pillPausedSwitch = Switch(ctx).apply {
            setOnCheckedChangeListener { _, isChecked ->
                if (!suppressPillEvents) callbacks.onTogglePillWhenPaused(isChecked)
            }
        }
        val pillPosRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 6); bottomMargin = UiHelpers.dp(ctx, 6) }
            addView(pillPosSpinner.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.5f).apply {
                    marginEnd = UiHelpers.dp(ctx, 8)
                }
            })
            addView(
                UiHelpers.makeButton(ctx, "Reset Pos", R.drawable.bg_btn_secondary, compact = true) {
                    callbacks.onResetPillPosition()
                }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f) },
            )
        }
        val openAodBtn = UiHelpers.makeButton(ctx, "Open Lock-Screen / AOD Focus View", R.drawable.bg_btn_primary, compact = true) {
            callbacks.onOpenAmbientMode()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 8) }
        }
        val lockTip = UiHelpers.makeLabel(
            ctx,
            "Tip: If Lock Screen / Samsung Now Bar hides details, allow \"Show content\" on Lock Screen notifications and enable \"Live notifications\" under Lock screen → Now bar.",
            sizeSp = 11.5f,
            colorRes = R.color.ink_muted,
        ).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 8) }
        }

        pillCard.addView(switchRow(ctx, "Floating Glass Pill beside camera", pillEnableSwitch))
        pillCard.addView(pillPermHint)
        pillCard.addView(UiHelpers.space(ctx, heightDp = 6))
        pillCard.addView(UiHelpers.makeLabel(ctx, "Glass Pill Position (or drag anytime)", sizeSp = 12f, colorRes = R.color.ink_secondary))
        pillCard.addView(pillPosRow)
        pillCard.addView(switchRow(ctx, "Click-through lock (ignore touches)", pillClickSwitch))
        pillCard.addView(switchRow(ctx, "Keep pill visible when paused", pillPausedSwitch))
        pillCard.addView(openAodBtn)
        pillCard.addView(lockTip)

        // Card 4: Alerts, Backups & About
        val backupCard = UiHelpers.makeCard(ctx, padDp = 15)
        backupCard.addView(UiHelpers.makeLabel(ctx, "Timer Alerts & Backups", sizeSp = 16f, bold = true))
        soundSwitch = Switch(ctx).apply {
            setOnCheckedChangeListener { _, isChecked ->
                if (!suppressSoundEvent) callbacks.onToggleSound(isChecked)
            }
        }
        backupCard.addView(switchRow(ctx, "Countdown alarm sound", soundSwitch))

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

        val privacyBtn = UiHelpers.makeButton(ctx, "Privacy Policy ↗", R.drawable.bg_btn_secondary, compact = true) {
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

    fun bind(
        cfg: SyncSettings,
        lastCfAt: String,
        lastCfSummary: String,
        autoSyncOnLaunch: Boolean,
        soundEnabled: Boolean,
        cfBusy: Boolean,
        pillEnabled: Boolean,
        overlayGranted: Boolean,
        pillPosition: String,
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
        } else if (pillEnabled) {
            "Drag pill beside camera or lock it with Click-through. Double-tap toggles timer."
        } else {
            "Permission granted — toggle on to float beside your front camera."
        }
        lastBoundPillPos = pillPosition.ifEmpty { GlassPillOverlay.POS_RIGHT_CAMERA }
        val pIdx = pillPositions.indexOfFirst { it.first == lastBoundPillPos }.coerceAtLeast(0)
        pillPosSpinner.setSelection(pIdx)
        pillClickSwitch.isChecked = pillClickThrough
        pillPausedSwitch.isChecked = pillWhenPaused
        suppressPillEvents = false

        cfSyncBtn.isEnabled = !cfBusy
        cfSyncBtn.text = if (cfBusy) "Syncing…" else "Sync CF"
        cfSyncStatusText.text = when {
            cfBusy -> "Contacting Codeforces…"
            lastCfAt.isNotEmpty() -> "Last CF sync: $lastCfSummary"
            else -> "Enter handle and tap Sync CF to build your schedule."
        }
    }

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

    private fun switchRow(ctx: Context, label: String, sw: Switch): LinearLayout =
        LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = UiHelpers.dp(ctx, 6)
                bottomMargin = UiHelpers.dp(ctx, 6)
            }
            addView(
                UiHelpers.makeLabel(ctx, label, sizeSp = 13f).apply {
                    layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginEnd = UiHelpers.dp(ctx, 8)
                    }
                },
            )
            addView(sw)
        }
}
