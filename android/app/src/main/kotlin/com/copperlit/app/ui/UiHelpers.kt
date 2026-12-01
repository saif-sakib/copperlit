package com.copperlit.app.ui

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
import android.widget.EditText
import android.widget.LinearLayout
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

    fun space(context: Context, widthDp: Int = 0, heightDp: Int = 0): View = View(context).apply {
        layoutParams = LinearLayout.LayoutParams(dp(context, widthDp), dp(context, heightDp))
    }

    fun makeCard(context: Context, padDp: Int = 15): LinearLayout = LinearLayout(context).apply {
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

    fun makeMultilineInput(
        context: Context,
        hint: String,
        initial: String = "",
        minLines: Int = 3,
    ): EditText = makeInput(
        context,
        hint,
        initial,
        InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_MULTI_LINE,
    ).apply {
        this.minLines = minLines
        gravity = Gravity.TOP or Gravity.START
    }

    fun styleChip(context: Context, v: TextView, selected: Boolean) {
        v.setTextColor(c(context, if (selected) R.color.ink else R.color.ink_secondary))
        v.background = GradientDrawable().apply {
            cornerRadius = dp(context, 8).toFloat()
            setColor(c(context, if (selected) R.color.primary else R.color.surface2))
            setStroke(
                dp(context, 1),
                c(context, if (selected) R.color.accent else R.color.border),
            )
        }
    }

    fun statusBadgeColors(context: Context, status: String): Pair<Int, Int> = when (status) {
        STATUS_SOLVED -> Color.argb(42, 34, 197, 94) to c(context, R.color.green)
        STATUS_DOING -> Color.argb(42, 56, 189, 248) to c(context, R.color.accent)
        STATUS_SKIPPED -> Color.argb(42, 125, 139, 158) to c(context, R.color.ink_muted)
        else -> Color.argb(42, 245, 158, 11) to c(context, R.color.copper)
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
}
