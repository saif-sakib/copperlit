package com.copperlit.app.ui

import android.app.AlertDialog
import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.net.Uri
import android.text.InputType
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.ArrayAdapter
import android.widget.CheckBox
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.Spinner
import android.widget.TextView
import android.widget.Toast
import androidx.browser.customtabs.CustomTabsIntent
import androidx.core.content.ContextCompat
import com.copperlit.app.R
import com.copperlit.app.model.*

internal object UiHelpers {

    val TOPIC_COLORS = listOf(
        "#38bdf8",
        "#f59e0b",
        "#22c55e",
        "#a855f7",
        "#ec4899",
        "#ef4444",
        "#14b8a6",
    )

    fun dp(context: Context, value: Int): Int =
        (value * context.resources.displayMetrics.density).toInt()

    fun c(context: Context, resId: Int): Int = ContextCompat.getColor(context, resId)

    fun linearLayoutParams(
        width: Int = ViewGroup.LayoutParams.MATCH_PARENT,
        height: Int = ViewGroup.LayoutParams.WRAP_CONTENT,
        weight: Float = 0f,
    ): LinearLayout.LayoutParams = LinearLayout.LayoutParams(width, height, weight)

    fun space(context: Context, widthDp: Int = 0, heightDp: Int = 0): View = View(context).apply {
        layoutParams = LinearLayout.LayoutParams(dp(context, widthDp), dp(context, heightDp))
    }

    fun makeCard(context: Context, padDp: Int = 16): LinearLayout = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        setBackgroundResource(R.drawable.bg_card)
        val p = dp(context, padDp)
        setPadding(p, p, p, p)
    }

    fun makeLabel(
        context: Context,
        text: String,
        sizeSp: Float = 13f,
        colorRes: Int = R.color.ink,
        bold: Boolean = false,
        tabular: Boolean = false,
    ): TextView = TextView(context).apply {
        this.text = text
        textSize = sizeSp
        setTextColor(c(context, colorRes))
        if (bold) setTypeface(typeface, Typeface.BOLD)
        if (tabular) fontFeatureSettings = "tnum"
    }

    fun makePill(
        context: Context,
        text: String,
        bgColor: Int,
        textColor: Int,
        borderColor: Int? = null,
        hPadDp: Int = 10,
        vPadDp: Int = 4,
    ): TextView = TextView(context).apply {
        this.text = text
        textSize = 11.5f
        setTextColor(textColor)
        setTypeface(typeface, Typeface.BOLD)
        setPadding(dp(context, hPadDp), dp(context, vPadDp), dp(context, hPadDp), dp(context, vPadDp))
        background = GradientDrawable().apply {
            cornerRadius = dp(context, 999).toFloat()
            setColor(bgColor)
            if (borderColor != null) {
                setStroke(dp(context, 1), borderColor)
            }
        }
    }

    fun makeDot(context: Context, colorInt: Int, sizeDp: Int = 10): View = View(context).apply {
        val sz = dp(context, sizeDp)
        layoutParams = LinearLayout.LayoutParams(sz, sz)
        background = GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setColor(colorInt)
        }
    }

    fun makeButton(
        context: Context,
        text: String,
        bgRes: Int,
        textColorRes: Int = R.color.ink,
        compact: Boolean = false,
        onClick: () -> Unit,
    ): TextView = TextView(context).apply {
        this.text = text
        setTextColor(c(context, textColorRes))
        textSize = if (compact) 12.5f else 14f
        setTypeface(typeface, Typeface.BOLD)
        gravity = Gravity.CENTER
        setBackgroundResource(bgRes)
        isClickable = true
        isFocusable = true
        val h = dp(context, if (compact) 12 else 16)
        val v = dp(context, if (compact) 8 else 11)
        setPadding(h, v, h, v)
        setOnClickListener { onClick() }
    }

    fun makeInput(
        context: Context,
        hint: String,
        initial: String = "",
        inputType: Int = InputType.TYPE_CLASS_TEXT,
    ): EditText = EditText(context).apply {
        this.hint = hint
        setText(initial)
        this.inputType = inputType
        textSize = 14f
        setTextColor(c(context, R.color.ink))
        setHintTextColor(c(context, R.color.ink_muted))
        setBackgroundResource(R.drawable.bg_surface2)
        val p = dp(context, 12)
        setPadding(p, p, p, p)
    }

    fun statusBadgeColors(context: Context, status: String): Pair<Int, Int> = when (status) {
        STATUS_SOLVED -> Color.argb(42, 34, 197, 94) to c(context, R.color.green)
        STATUS_DOING -> Color.argb(42, 56, 189, 248) to c(context, R.color.accent)
        STATUS_SKIPPED -> Color.argb(42, 125, 139, 158) to c(context, R.color.ink_muted)
        else -> Color.argb(42, 245, 158, 11) to c(context, R.color.copper)
    }

    fun nextStatus(current: String): String = when (current) {
        STATUS_TODO -> STATUS_DOING
        STATUS_DOING -> STATUS_SOLVED
        STATUS_SOLVED -> STATUS_SKIPPED
        else -> STATUS_TODO
    }

    fun toast(context: Context, msg: String) {
        Toast.makeText(context, msg, Toast.LENGTH_SHORT).show()
    }

    fun openExternalUrl(context: Context, url: String) {
        val clean = url.trim()
        if (clean.isEmpty()) return
        val uri = Uri.parse(clean)
        try {
            CustomTabsIntent.Builder()
                .setShowTitle(true)
                .build()
                .launchUrl(context, uri)
        } catch (_: Exception) {
            try {
                context.startActivity(Intent(Intent.ACTION_VIEW, uri))
            } catch (_: Exception) {
                toast(context, "Unable to open URL")
            }
        }
    }

    fun showNewTopicDialog(
        context: Context,
        onCreate: (name: String, category: String, color: String) -> Unit,
    ) {
        val box = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            val p = dp(context, 18)
            setPadding(p, p, p, dp(context, 6))
        }
        val nameInput = makeInput(context, "Topic name (e.g. Dynamic Programming)")
        val catInput = makeInput(context, "Category (e.g. Algorithms, Systems, Reading)", "Study")
        var selectedColor = TOPIC_COLORS.first()

        val colorRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val swatchViews = ArrayList<View>()
        fun refreshSwatches() {
            swatchViews.forEachIndexed { idx, v ->
                val hex = TOPIC_COLORS[idx]
                val active = hex == selectedColor
                v.background = GradientDrawable().apply {
                    shape = GradientDrawable.OVAL
                    setColor(parseHexColorOrDefault(hex))
                    if (active) setStroke(dp(context, 3), c(context, R.color.ink))
                }
            }
        }
        TOPIC_COLORS.forEach { hex ->
            val v = View(context).apply {
                val sz = dp(context, 28)
                layoutParams = LinearLayout.LayoutParams(sz, sz).apply {
                    marginEnd = dp(context, 8)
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
        box.addView(space(context, heightDp = 10))
        box.addView(catInput)
        box.addView(space(context, heightDp = 12))
        box.addView(makeLabel(context, "Color", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(space(context, heightDp = 6))
        box.addView(colorRow)

        AlertDialog.Builder(context)
            .setTitle("New Study Topic")
            .setView(box)
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Create") { _, _ ->
                val name = nameInput.text.toString().trim()
                if (name.isEmpty()) {
                    toast(context, "Enter a topic name")
                } else {
                    onCreate(name, catInput.text.toString().trim().ifEmpty { "General" }, selectedColor)
                }
            }
            .show()
    }

    fun showCustomMinutesDialog(
        context: Context,
        currentMinutes: Int,
        onApply: (Int) -> Unit,
    ) {
        val box = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            val p = dp(context, 18)
            setPadding(p, p, p, dp(context, 6))
        }
        val input = makeInput(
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
                    toast(context, "Enter minutes between 1 and 300")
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
                TargetOption(
                    kind = KIND_TOPIC,
                    refKey = t.id,
                    label = "Topic: ${t.name}",
                    title = t.name,
                    category = t.category,
                    color = t.color,
                ),
            )
        }
        problems.take(40).forEach { p ->
            options.add(
                TargetOption(
                    kind = KIND_PROBLEM,
                    refKey = p.key,
                    label = "CF ${p.index} — ${p.name}",
                    title = "${p.index}. ${p.name}",
                    category = "Codeforces",
                    color = "#f59e0b",
                ),
            )
        }
        if (options.isEmpty()) {
            toast(context, "Create a study topic first")
            return
        }

        val box = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            val pad = dp(context, 18)
            setPadding(pad, pad, pad, dp(context, 6))
        }
        val spinner = Spinner(context)
        val adapter = ArrayAdapter(
            context,
            android.R.layout.simple_spinner_dropdown_item,
            options.map { it.label },
        )
        spinner.adapter = adapter
        spinner.setBackgroundResource(R.drawable.bg_surface2)

        val minInput = makeInput(context, "Minutes (e.g. 30)", "30", InputType.TYPE_CLASS_NUMBER)
        val notesInput = makeInput(context, "Notes (optional)")
        val solvedCheck = CheckBox(context).apply {
            text = "Also mark problem as Solved"
            setTextColor(c(context, R.color.ink))
            visibility = View.GONE
        }
        spinner.onItemSelectedListener = object : android.widget.AdapterView.OnItemSelectedListener {
            override fun onItemSelected(
                parent: android.widget.AdapterView<*>?,
                view: View?,
                position: Int,
                id: Long,
            ) {
                val chosen = options[position]
                solvedCheck.visibility = if (chosen.kind == KIND_PROBLEM) View.VISIBLE else View.GONE
                if (chosen.kind != KIND_PROBLEM) solvedCheck.isChecked = false
            }

            override fun onNothingSelected(parent: android.widget.AdapterView<*>?) = Unit
        }

        box.addView(makeLabel(context, "Target", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(space(context, heightDp = 4))
        box.addView(spinner)
        box.addView(space(context, heightDp = 10))
        box.addView(makeLabel(context, "Duration (minutes)", sizeSp = 12f, colorRes = R.color.ink_secondary))
        box.addView(space(context, heightDp = 4))
        box.addView(minInput)
        box.addView(space(context, heightDp = 10))
        box.addView(notesInput)
        box.addView(space(context, heightDp = 6))
        box.addView(solvedCheck)

        AlertDialog.Builder(context)
            .setTitle("Log Study Session")
            .setView(box)
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Save") { _, _ ->
                val chosen = options[spinner.selectedItemPosition.coerceIn(0, options.lastIndex)]
                val mins = minInput.text.toString().trim().toIntOrNull() ?: 0
                if (mins <= 0 && !solvedCheck.isChecked) {
                    toast(context, "Enter minutes > 0")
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
}
