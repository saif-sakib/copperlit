package com.copperlit.app.ui

import android.app.AlertDialog
import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.text.InputType
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.AdapterView
import android.widget.ArrayAdapter
import android.widget.CheckBox
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.Spinner
import com.copperlit.app.R
import com.copperlit.app.model.*
import java.time.LocalDate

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
        val swatchViews = ArrayList<View>()
        fun refreshSwatches() {
            swatchViews.forEachIndexed { idx, v ->
                val hex = UiHelpers.TOPIC_COLORS[idx]
                v.background = GradientDrawable().apply {
                    shape = GradientDrawable.OVAL
                    setColor(parseHexColorOrDefault(hex))
                    if (hex == selectedColor) {
                        setStroke(UiHelpers.dp(context, 3), UiHelpers.c(context, R.color.ink))
                    }
                }
            }
        }
        UiHelpers.TOPIC_COLORS.forEach { hex ->
            val v = View(context).apply {
                val sz = UiHelpers.dp(context, 28)
                layoutParams = LinearLayout.LayoutParams(sz, sz).apply {
                    marginEnd = UiHelpers.dp(context, 8)
                }
                setOnClickListener {
                    selectedColor = hex
                    refreshSwatches()
                }
            }
            swatchViews.add(v)
            colorRow.addView(v)
        }
        refreshSwatches()

        box.addView(nameInput)
        box.addView(UiHelpers.space(context, heightDp = 10))
        box.addView(catInput)
        box.addView(UiHelpers.space(context, heightDp = 12))
        box.addView(UiHelpers.makeLabel(context, "Color", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 6))
        box.addView(colorRow)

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
        box.addView(input)

        AlertDialog.Builder(context)
            .setTitle("Custom Countdown Minutes")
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
        val spinner = Spinner(context)
        spinner.adapter = ArrayAdapter(context, android.R.layout.simple_spinner_dropdown_item, options.map { it.label })
        spinner.setBackgroundResource(R.drawable.bg_surface2)

        val minInput = UiHelpers.makeInput(context, "Minutes (e.g. 30)", "30", InputType.TYPE_CLASS_NUMBER)
        val notesInput = UiHelpers.makeInput(context, "Notes (optional)")
        val solvedCheck = CheckBox(context).apply {
            text = "Also mark problem as Solved"
            setTextColor(UiHelpers.c(context, R.color.ink))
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
        box.addView(UiHelpers.space(context, heightDp = 10))
        box.addView(UiHelpers.makeLabel(context, "Duration (minutes)", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(minInput)
        box.addView(UiHelpers.space(context, heightDp = 10))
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

        val quickDates = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(context, 6) }
        }
        listOf(
            "Today" to LocalDate.now().toString(),
            "Tomorrow" to LocalDate.now().plusDays(1).toString(),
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

        box.addView(UiHelpers.makeLabel(context, "Problem", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(input)
        box.addView(UiHelpers.space(context, heightDp = 10))
        box.addView(UiHelpers.makeLabel(context, "Deadline", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(deadlineInput)
        box.addView(quickDates)
        box.addView(UiHelpers.space(context, heightDp = 10))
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
        val statusSpinner = Spinner(context)
        statusSpinner.adapter = ArrayAdapter(context, android.R.layout.simple_spinner_dropdown_item, statusList)
        statusSpinner.setBackgroundResource(R.drawable.bg_surface2)
        val idx = statusList.indexOf(problem.status).coerceAtLeast(0)
        statusSpinner.setSelection(idx)

        val deadlineInput = UiHelpers.makeInput(context, "YYYY-MM-DD", problem.deadline)
        val quickDates = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(context, 6) }
        }
        listOf(
            "Today" to LocalDate.now().toString(),
            "+1d" to LocalDate.now().plusDays(1).toString(),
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

        val notesInput = UiHelpers.makeMultilineInput(context, "Approach notes, key observations...", problem.notes, minLines = 3)

        var dialog: AlertDialog? = null
        val actionRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(context, 12) }
        }
        val focusBtn = UiHelpers.makeButton(context, "▶ Timer", R.drawable.bg_btn_primary, compact = true) {
            dialog?.dismiss()
            onStartTimer()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(context, 6)
            }
        }
        val openBtn = UiHelpers.makeButton(context, "Open CF ↗", R.drawable.bg_btn_secondary, compact = true) {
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
            box.addView(UiHelpers.space(context, heightDp = 6))
            box.addView(
                UiHelpers.makeLabel(
                    context,
                    problem.tags.joinToString(" · "),
                    sizeSp = 11.5f,
                    colorRes = R.color.accent,
                ),
            )
        }
        box.addView(UiHelpers.space(context, heightDp = 10))
        box.addView(UiHelpers.makeLabel(context, "Status", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(statusSpinner)
        box.addView(UiHelpers.space(context, heightDp = 10))
        box.addView(UiHelpers.makeLabel(context, "Deadline", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(UiHelpers.space(context, heightDp = 4))
        box.addView(deadlineInput)
        box.addView(quickDates)
        box.addView(UiHelpers.space(context, heightDp = 10))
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
                val chosenStatus = statusList[statusSpinner.selectedItemPosition.coerceIn(0, statusList.lastIndex)]
                onSave(notesInput.text.toString(), deadlineInput.text.toString(), chosenStatus)
            }
            .create()
        dialog.show()
    }
}
