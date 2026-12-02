package com.copperlit.app.ui.common

import android.app.DatePickerDialog
import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.text.InputType
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.AdapterView
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.HorizontalScrollView
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import androidx.appcompat.app.AlertDialog
import androidx.appcompat.widget.AppCompatCheckBox
import com.copperlit.app.R
import com.copperlit.app.model.*
import java.time.LocalDate
import java.util.Locale

internal object Dialogs {

    fun showNewTopicDialog(
        context: Context,
        onCreate: (name: String, category: String, color: String) -> Unit,
    ) {
        showTopicFormDialog(
            context = context,
            title = "New Study Topic",
            initialName = "",
            initialCategory = "Study",
            initialColor = UiHelpers.TOPIC_COLORS.first(),
            positiveLabel = "Create",
            onSave = onCreate,
            onDelete = null,
        )
    }

    fun showEditTopicDialog(
        context: Context,
        topic: StudyTopic,
        onSave: (name: String, category: String, color: String) -> Unit,
        onDelete: () -> Unit,
    ) {
        showTopicFormDialog(
            context = context,
            title = "Edit Study Topic",
            initialName = topic.name,
            initialCategory = topic.category,
            initialColor = topic.color,
            positiveLabel = "Save",
            onSave = onSave,
            onDelete = onDelete,
        )
    }

    private fun showTopicFormDialog(
        context: Context,
        title: String,
        initialName: String,
        initialCategory: String,
        initialColor: String,
        positiveLabel: String,
        onSave: (name: String, category: String, color: String) -> Unit,
        onDelete: (() -> Unit)?,
    ) {
        val box = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(context, 18)
            setPadding(p, p, p, UiHelpers.dp(context, 6))
        }
        val nameInput = UiHelpers.makeInput(context, "Topic name (e.g. Dynamic Programming)", initialName)
        val catInput = UiHelpers.makeInput(context, "Category (e.g. Algorithms, Systems)", initialCategory)
        var selectedColor = if (UiHelpers.TOPIC_COLORS.contains(initialColor.lowercase())) {
            initialColor.lowercase()
        } else {
            UiHelpers.TOPIC_COLORS.first()
        }

        val colorRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val swatchFrames = ArrayList<Pair<FrameLayout, ImageView>>()
        fun refreshSwatches() {
            swatchFrames.forEachIndexed { idx, (frame, check) ->
                val hex = UiHelpers.TOPIC_COLORS[idx]
                val isSelected = hex == selectedColor
                frame.background = GradientDrawable().apply {
                    shape = GradientDrawable.OVAL
                    setColor(parseHexColorOrDefault(hex))
                    if (isSelected) {
                        setStroke(UiHelpers.dp(context, 2), UiHelpers.c(context, R.color.ink))
                    }
                }
                check.visibility = if (isSelected) View.VISIBLE else View.GONE
            }
        }
        UiHelpers.TOPIC_COLORS.forEachIndexed { idx, hex ->
            val sz = UiHelpers.dp(context, 34)
            val check = UiHelpers.makeIcon(context, R.drawable.ic_check, sizeDp = 16, tintColor = Color.WHITE).apply {
                layoutParams = FrameLayout.LayoutParams(UiHelpers.dp(context, 16), UiHelpers.dp(context, 16), Gravity.CENTER)
                visibility = View.GONE
            }
            val frame = FrameLayout(context).apply {
                layoutParams = LinearLayout.LayoutParams(sz, sz).apply {
                    marginEnd = UiHelpers.dp(context, 10)
                }
                contentDescription = "Color ${idx + 1}"
                isClickable = true
                isFocusable = true
                addView(check)
                setOnClickListener {
                    UiHelpers.hapticTick(this)
                    selectedColor = hex
                    refreshSwatches()
                }
            }
            swatchFrames.add(frame to check)
            colorRow.addView(frame)
        }
        refreshSwatches()

        val colorScroll = HorizontalScrollView(context).apply {
            isHorizontalScrollBarEnabled = false
            addView(colorRow)
        }

        box.addView(UiHelpers.makeLabel(context, "Topic Name", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(nameInput)
        box.addView(UiHelpers.space(context, heightDp = 10))
        box.addView(UiHelpers.makeLabel(context, "Category", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(catInput)
        box.addView(UiHelpers.space(context, heightDp = 12))
        box.addView(UiHelpers.makeLabel(context, "Color", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 8))
        box.addView(colorScroll)

        var dialog: AlertDialog? = null
        if (onDelete != null) {
            box.addView(UiHelpers.space(context, heightDp = 16))
            var armed = false
            val delBtn = UiHelpers.makeButton(context, "Delete Topic", R.drawable.bg_btn_secondary, compact = true) {}
            delBtn.setOnClickListener {
                if (!armed) {
                    armed = true
                    delBtn.text = "Tap again to confirm delete"
                    delBtn.setBackgroundResource(R.drawable.bg_btn_danger)
                } else {
                    dialog?.dismiss()
                    onDelete()
                }
            }
            box.addView(delBtn)
        }

        dialog = AlertDialog.Builder(context)
            .setTitle(title)
            .setView(box)
            .setNegativeButton("Cancel", null)
            .setPositiveButton(positiveLabel) { _, _ ->
                val name = nameInput.text.toString().trim()
                if (name.isEmpty()) {
                    UiHelpers.toast(context, "Enter a topic name")
                } else {
                    onSave(name, catInput.text.toString().trim().ifEmpty { "General" }, selectedColor)
                }
            }
            .create()
        dialog.show()
    }

    fun showCustomMinutesDialog(
        context: Context,
        currentMinutes: Int,
        onApply: (Int) -> Unit,
    ) {
        val box = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(context, 18)
            setPadding(p, p, p, UiHelpers.dp(context, 6))
        }
        val input = UiHelpers.makeInput(
            context,
            "Minutes (1 - 300)",
            currentMinutes.toString(),
            InputType.TYPE_CLASS_NUMBER,
        )
        val presets = listOf(15, 25, 30, 45, 60, 90)
        val chipButtons = ArrayList<Pair<Int, TextView>>()
        val chipRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
        }
        fun refreshChips(selectedMin: Int?) {
            chipButtons.forEach { (mins, btn) -> UiHelpers.styleChip(context, btn, mins == selectedMin) }
        }
        presets.forEach { mins ->
            val btn = UiHelpers.makeButton(context, "${mins}m", R.drawable.bg_btn_secondary, compact = true) {
                UiHelpers.hapticTick(input)
                input.setText(mins.toString())
                input.setSelection(input.text.length)
                refreshChips(mins)
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { marginEnd = UiHelpers.dp(context, 6) }
            }
            chipButtons.add(mins to btn)
            chipRow.addView(btn)
        }
        refreshChips(currentMinutes)

        val chipScroll = HorizontalScrollView(context).apply {
            isHorizontalScrollBarEnabled = false
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { bottomMargin = UiHelpers.dp(context, 10) }
            addView(chipRow)
        }

        box.addView(UiHelpers.makeLabel(context, "Quick Select", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 6))
        box.addView(chipScroll)
        box.addView(UiHelpers.makeLabel(context, "Custom Minutes", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(input)

        AlertDialog.Builder(context)
            .setTitle("Countdown Duration")
            .setView(box)
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Apply") { _, _ ->
                val v = input.text.toString().trim().toIntOrNull()
                if (v == null || v !in 1..300) {
                    UiHelpers.toast(context, "Enter minutes between 1 and 300")
                } else {
                    onApply(v)
                }
            }
            .show()
    }

    fun showLogStudyDialog(
        context: Context,
        topics: List<StudyTopic>,
        problems: List<Problem>,
        onSave: (
            kind: String,
            refKey: String,
            title: String,
            category: String,
            color: String,
            minutes: Int,
            notes: String,
            markSolved: Boolean,
        ) -> Unit,
    ) {
        data class TargetOption(
            val kind: String,
            val refKey: String,
            val label: String,
            val title: String,
            val category: String,
            val color: String,
        )

        val options = ArrayList<TargetOption>()
        topics.forEach { t ->
            options.add(
                TargetOption(KIND_TOPIC, t.id, "Topic: ${t.name}", t.name, t.category, t.color),
            )
        }
        problems.take(40).forEach { p ->
            options.add(
                TargetOption(KIND_PROBLEM, p.key, "CF ${p.index} — ${p.name}", "${p.index}. ${p.name}", "Codeforces", "#f59e0b"),
            )
        }
        if (options.isEmpty()) {
            UiHelpers.toast(context, "Create a study topic first")
            return
        }

        val box = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            val pad = UiHelpers.dp(context, 18)
            setPadding(pad, pad, pad, UiHelpers.dp(context, 6))
        }
        val spinner = UiHelpers.makeSpinner(context, options.map { it.label })

        val minInput = UiHelpers.makeInput(context, "Minutes (e.g. 30)", "30", InputType.TYPE_CLASS_NUMBER)
        val durationChips = listOf(15, 30, 45, 60, 90)
        val chipButtons = ArrayList<Pair<Int, TextView>>()
        val chipRow = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL }
        fun refreshDurationChips(sel: Int?) {
            chipButtons.forEach { (m, btn) -> UiHelpers.styleChip(context, btn, m == sel) }
        }
        durationChips.forEach { mins ->
            val btn = UiHelpers.makeButton(context, "${mins}m", R.drawable.bg_btn_secondary, compact = true) {
                UiHelpers.hapticTick(minInput)
                minInput.setText(mins.toString())
                minInput.setSelection(minInput.text.length)
                refreshDurationChips(mins)
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { marginEnd = UiHelpers.dp(context, 6) }
            }
            chipButtons.add(mins to btn)
            chipRow.addView(btn)
        }
        refreshDurationChips(30)
        val durationScroll = HorizontalScrollView(context).apply {
            isHorizontalScrollBarEnabled = false
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(context, 8) }
            addView(chipRow)
        }

        val notesInput = UiHelpers.makeMultilineInput(context, "Notes (optional)", minLines = 2)
        val checkStates = arrayOf(
            intArrayOf(android.R.attr.state_checked),
            intArrayOf(-android.R.attr.state_checked),
        )
        val solvedCheck = AppCompatCheckBox(context).apply {
            text = "Also mark problem as Solved"
            textSize = 13.5f
            setTextColor(UiHelpers.c(context, R.color.ink))
            buttonTintList = ColorStateList(
                checkStates,
                intArrayOf(UiHelpers.c(context, R.color.accent), UiHelpers.c(context, R.color.ink_secondary)),
            )
            visibility = View.GONE
        }
        spinner.onItemSelectedListener = object : AdapterView.OnItemSelectedListener {
            override fun onItemSelected(parent: AdapterView<*>?, view: View?, position: Int, id: Long) {
                val chosen = options[position]
                solvedCheck.visibility = if (chosen.kind == KIND_PROBLEM) View.VISIBLE else View.GONE
                if (chosen.kind != KIND_PROBLEM) solvedCheck.isChecked = false
            }

            override fun onNothingSelected(parent: AdapterView<*>?) = Unit
        }

        box.addView(UiHelpers.makeLabel(context, "Target", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(spinner)
        box.addView(UiHelpers.space(context, heightDp = 12))
        box.addView(UiHelpers.makeLabel(context, "Duration (minutes)", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(minInput)
        box.addView(durationScroll)
        box.addView(UiHelpers.space(context, heightDp = 12))
        box.addView(UiHelpers.makeLabel(context, "Notes", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(notesInput)
        box.addView(UiHelpers.space(context, heightDp = 6))
        box.addView(solvedCheck)

        AlertDialog.Builder(context)
            .setTitle("Log Study Session")
            .setView(box)
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Save") { _, _ ->
                val chosen = options[spinner.selectedItemPosition.coerceIn(0, options.lastIndex)]
                val mins = minInput.text.toString().trim().toIntOrNull() ?: 0
                if (mins <= 0 && !solvedCheck.isChecked) {
                    UiHelpers.toast(context, "Enter minutes > 0")
                    return@setPositiveButton
                }
                onSave(
                    chosen.kind,
                    chosen.refKey,
                    chosen.title,
                    chosen.category,
                    chosen.color,
                    mins.coerceAtLeast(0),
                    notesInput.text.toString().trim(),
                    solvedCheck.isChecked,
                )
            }
            .show()
    }

    fun showAddProblemDialog(
        context: Context,
        onAdd: (rawInput: String, deadline: String, notes: String) -> Unit,
    ) {
        val box = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            val pad = UiHelpers.dp(context, 18)
            setPadding(pad, pad, pad, UiHelpers.dp(context, 6))
        }
        val input = UiHelpers.makeInput(context, "URL or Code (e.g. 2050C or CF URL)")
        val deadlineInput = UiHelpers.makeInput(context, "Deadline YYYY-MM-DD (optional)")
        val notesInput = UiHelpers.makeMultilineInput(context, "Notes (optional)", minLines = 2)
        val quickDates = buildQuickDateRow(context, deadlineInput, tomorrowLabel = "Tomorrow")

        box.addView(UiHelpers.makeLabel(context, "Problem", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(input)
        box.addView(UiHelpers.space(context, heightDp = 10))
        box.addView(UiHelpers.makeLabel(context, "Deadline", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(deadlineInput)
        box.addView(quickDates)
        box.addView(UiHelpers.space(context, heightDp = 10))
        box.addView(UiHelpers.makeLabel(context, "Notes", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(notesInput)

        AlertDialog.Builder(context)
            .setTitle("Add Problem")
            .setView(box)
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Add") { _, _ ->
                val raw = input.text.toString().trim()
                if (raw.isEmpty()) {
                    UiHelpers.toast(context, "Enter a problem URL or code")
                } else {
                    onAdd(raw, deadlineInput.text.toString().trim(), notesInput.text.toString().trim())
                }
            }
            .show()
    }

    fun showProblemDetailDialog(
        context: Context,
        problem: Problem,
        onSave: (notes: String, deadline: String, status: String) -> Unit,
        onStartTimer: () -> Unit,
        onOpenCf: () -> Unit,
        onDelete: () -> Unit,
    ) {
        val scroll = ScrollView(context)
        val box = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            val pad = UiHelpers.dp(context, 18)
            setPadding(pad, pad, pad, UiHelpers.dp(context, 8))
        }

        val rCol = ratingColorInt(problem.rating)
        val rBadge = UiHelpers.makePill(
            context,
            "${problem.key} · ${if (problem.rating > 0) problem.rating else "Unrated"}",
            Color.argb(40, Color.red(rCol), Color.green(rCol), Color.blue(rCol)),
            rCol,
        )
        val metaLine = UiHelpers.makeLabel(
            context,
            buildString {
                if (problem.contestName.isNotEmpty()) append(problem.contestName)
                if (problem.contestDate.isNotEmpty()) append(" (${problem.contestDate})")
                if (problem.timeMinutes > 0) append(" · Focus ${TimeFmt.formatDuration(problem.timeMinutes)}")
            }.ifEmpty { "Codeforces" },
            sizeSp = 12f,
            colorRes = R.color.ink_secondary,
        )

        val statusList = listOf(STATUS_TODO, STATUS_DOING, STATUS_SOLVED, STATUS_SKIPPED)
        var selectedStatus = if (statusList.contains(problem.status)) problem.status else STATUS_TODO
        val statusChips = ArrayList<Pair<String, TextView>>()
        fun refreshStatusChips() {
            statusChips.forEach { (st, btn) ->
                val active = st == selectedStatus
                val (stBg, stFg) = UiHelpers.statusBadgeColors(context, st)
                val fill = if (active) stBg else UiHelpers.c(context, R.color.surface2)
                val stroke = if (active) stFg else UiHelpers.c(context, R.color.border)
                btn.setTextColor(if (active) stFg else UiHelpers.c(context, R.color.ink_secondary))
                val gd = UiHelpers.unwrapGradient(btn.background)
                if (gd != null) {
                    gd.setColor(fill)
                    gd.setStroke(UiHelpers.dp(context, if (active) 2 else 1), stroke)
                } else {
                    btn.background = UiHelpers.makeRippleBg(
                        fillColor = fill,
                        cornerRadiusPx = UiHelpers.dp(context, 10).toFloat(),
                        strokeColor = stroke,
                        strokeWidthPx = UiHelpers.dp(context, if (active) 2 else 1),
                    )
                }
            }
        }
        val statusGrid = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
        statusList.chunked(2).forEachIndexed { rowIdx, pair ->
            val row = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { if (rowIdx > 0) topMargin = UiHelpers.dp(context, 6) }
            }
            pair.forEachIndexed { colIdx, st ->
                val chip = TextView(context).apply {
                    text = st
                    textSize = 12.5f
                    setTypeface(typeface, Typeface.BOLD)
                    gravity = Gravity.CENTER
                    isClickable = true
                    isFocusable = true
                    minimumHeight = UiHelpers.dp(context, 38)
                    setPadding(UiHelpers.dp(context, 10), UiHelpers.dp(context, 8), UiHelpers.dp(context, 10), UiHelpers.dp(context, 8))
                    layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                        if (colIdx == 0) marginEnd = UiHelpers.dp(context, 6)
                    }
                    setOnClickListener {
                        UiHelpers.hapticTick(this)
                        selectedStatus = st
                        refreshStatusChips()
                    }
                }
                statusChips.add(st to chip)
                row.addView(chip)
            }
            statusGrid.addView(row)
        }
        refreshStatusChips()

        val deadlineInput = UiHelpers.makeInput(context, "YYYY-MM-DD", problem.deadline)
        val quickDates = buildQuickDateRow(context, deadlineInput, tomorrowLabel = "+1d")
        val notesInput = UiHelpers.makeMultilineInput(context, "Approach notes, key observations...", problem.notes, minLines = 3)

        var dialog: AlertDialog? = null
        val actionRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(context, 12) }
        }
        val focusBtn = UiHelpers.makeButton(
            context,
            "Start Timer",
            R.drawable.bg_btn_primary,
            compact = true,
            iconRes = R.drawable.ic_play,
            iconSizeDp = 15,
        ) {
            dialog?.dismiss()
            onStartTimer()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(context, 6)
            }
        }
        val openBtn = UiHelpers.makeButton(
            context,
            "Open CF",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_open_external,
            iconSizeDp = 15,
        ) {
            onOpenCf()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        actionRow.addView(focusBtn)
        actionRow.addView(openBtn)

        var deleteArmed = false
        val deleteBtn = UiHelpers.makeButton(context, "Delete Problem", R.drawable.bg_btn_secondary, compact = true) {}
        deleteBtn.layoutParams = LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.WRAP_CONTENT,
        ).apply { topMargin = UiHelpers.dp(context, 8) }
        deleteBtn.setOnClickListener {
            if (!deleteArmed) {
                deleteArmed = true
                deleteBtn.text = "Tap again to confirm delete"
                deleteBtn.setBackgroundResource(R.drawable.bg_btn_danger)
            } else {
                dialog?.dismiss()
                onDelete()
            }
        }

        box.addView(rBadge)
        box.addView(UiHelpers.space(context, heightDp = 6))
        box.addView(metaLine)
        if (problem.tags.isNotEmpty()) {
            val tagsRow = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL }
            problem.tags.forEach { tag ->
                val tagPill = UiHelpers.makePill(
                    context,
                    tag,
                    Color.argb(30, 56, 189, 248),
                    UiHelpers.c(context, R.color.accent),
                    hPadDp = 8,
                    vPadDp = 3,
                ).apply {
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                    ).apply { marginEnd = UiHelpers.dp(context, 5) }
                }
                tagsRow.addView(tagPill)
            }
            val tagScroll = HorizontalScrollView(context).apply {
                isHorizontalScrollBarEnabled = false
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = UiHelpers.dp(context, 8) }
                addView(tagsRow)
            }
            box.addView(tagScroll)
        }
        box.addView(UiHelpers.space(context, heightDp = 12))
        box.addView(UiHelpers.makeLabel(context, "Status", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 6))
        box.addView(statusGrid)
        box.addView(UiHelpers.space(context, heightDp = 12))
        box.addView(UiHelpers.makeLabel(context, "Deadline", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(deadlineInput)
        box.addView(quickDates)
        box.addView(UiHelpers.space(context, heightDp = 12))
        box.addView(UiHelpers.makeLabel(context, "Notes", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(notesInput)
        box.addView(actionRow)
        box.addView(deleteBtn)

        scroll.addView(box)
        dialog = AlertDialog.Builder(context)
            .setTitle(problem.name.ifEmpty { problem.key })
            .setView(scroll)
            .setNegativeButton("Close", null)
            .setPositiveButton("Save") { _, _ ->
                onSave(notesInput.text.toString(), deadlineInput.text.toString(), selectedStatus)
            }
            .create()
        dialog.show()
    }

    private fun buildQuickDateRow(
        context: Context,
        deadlineInput: EditText,
        tomorrowLabel: String,
    ): LinearLayout {
        val quickDates = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(context, 6) }
        }
        listOf(
            "Today" to LocalDate.now().toString(),
            tomorrowLabel to LocalDate.now().plusDays(1).toString(),
            "Clear" to "",
        ).forEach { (lbl, dateVal) ->
            val btn = UiHelpers.makeButton(context, lbl, R.drawable.bg_btn_secondary, compact = true) {
                deadlineInput.setText(dateVal)
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginEnd = UiHelpers.dp(context, 6)
                }
            }
            quickDates.addView(btn)
        }
        val pickBtn = UiHelpers.makeButton(
            context,
            "Pick",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_calendar,
            iconSizeDp = 14,
        ) {
            val init = runCatching { LocalDate.parse(deadlineInput.text.toString().trim()) }
                .getOrElse { LocalDate.now() }
            DatePickerDialog(
                context,
                R.style.Theme_Copperlit_DatePicker,
                { _, year, month, dayOfMonth ->
                    deadlineInput.setText(
                        String.format(Locale.US, "%04d-%02d-%02d", year, month + 1, dayOfMonth),
                    )
                },
                init.year,
                init.monthValue - 1,
                init.dayOfMonth,
            ).show()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        quickDates.addView(pickBtn)
        return quickDates
    }
}
