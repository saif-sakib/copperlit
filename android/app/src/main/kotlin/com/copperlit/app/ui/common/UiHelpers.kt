package com.copperlit.app.ui.common

import android.content.Context
import android.content.Intent
import android.content.res.ColorStateList
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.graphics.drawable.Drawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.net.Uri
import android.os.Build
import android.text.InputType
import android.text.Spannable
import android.text.SpannableStringBuilder
import android.text.TextUtils
import android.text.style.ImageSpan
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewGroup
import android.widget.ArrayAdapter
import android.widget.EditText
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.Spinner
import android.widget.TextView
import android.widget.Toast
import androidx.appcompat.widget.SwitchCompat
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

    fun makeRippleBg(
        fillColor: Int,
        cornerRadiusPx: Float,
        strokeColor: Int? = null,
        strokeWidthPx: Int = 0,
        rippleColor: Int = Color.argb(48, 255, 255, 255),
    ): RippleDrawable {
        val content = GradientDrawable().apply {
            cornerRadius = cornerRadiusPx
            setColor(fillColor)
            if (strokeColor != null && strokeWidthPx > 0) {
                setStroke(strokeWidthPx, strokeColor)
            }
        }
        val mask = GradientDrawable().apply {
            cornerRadius = cornerRadiusPx
            setColor(Color.WHITE)
        }
        return RippleDrawable(ColorStateList.valueOf(rippleColor), content, mask)
    }

    fun unwrapGradient(bg: Drawable?): GradientDrawable? = when (val m = bg?.mutate()) {
        is GradientDrawable -> m
        is RippleDrawable -> if (m.numberOfLayers > 0) m.getDrawable(0)?.mutate() as? GradientDrawable else null
        else -> null
    }

    fun updatePillBg(
        view: View,
        fillColor: Int,
        strokeColor: Int? = null,
        strokeWidthDp: Int = 1,
    ) {
        val gd = unwrapGradient(view.background) ?: GradientDrawable().also {
            it.cornerRadius = dp(view.context, 999).toFloat()
            view.background = it
        }
        gd.setColor(fillColor)
        if (strokeColor != null) {
            gd.setStroke(dp(view.context, strokeWidthDp), strokeColor)
        }
    }

    fun makePill(
        context: Context,
        text: String,
        bgColor: Int,
        textColor: Int,
        borderColor: Int? = null,
        hPadDp: Int = 10,
        vPadDp: Int = 4,
        ripple: Boolean = false,
    ): TextView = TextView(context).apply {
        this.text = text
        textSize = 11.5f
        setTextColor(textColor)
        setTypeface(typeface, Typeface.BOLD)
        setPadding(dp(context, hPadDp), dp(context, vPadDp), dp(context, hPadDp), dp(context, vPadDp))
        val radius = dp(context, 999).toFloat()
        val strokePx = if (borderColor != null) dp(context, 1) else 0
        background = if (ripple) {
            makeRippleBg(bgColor, radius, borderColor, strokePx)
        } else {
            GradientDrawable().apply {
                cornerRadius = radius
                setColor(bgColor)
                if (borderColor != null) {
                    setStroke(strokePx, borderColor)
                }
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

    fun makeIcon(context: Context, resId: Int, sizeDp: Int, tintColor: Int): ImageView = ImageView(context).apply {
        val sz = dp(context, sizeDp)
        layoutParams = LinearLayout.LayoutParams(sz, sz)
        scaleType = ImageView.ScaleType.FIT_CENTER
        setImageResource(resId)
        setColorFilter(tintColor)
    }

    fun setLeadingIcon(
        tv: TextView,
        resId: Int?,
        sizeDp: Int = 16,
        tintColor: Int = tv.currentTextColor,
        padDp: Int = 6,
    ) {
        if (resId == null) {
            tv.setCompoundDrawablesRelative(null, null, null, null)
            return
        }
        val d = ContextCompat.getDrawable(tv.context, resId)?.mutate() ?: return
        val px = dp(tv.context, sizeDp)
        d.setBounds(0, 0, px, px)
        d.setTint(tintColor)
        tv.compoundDrawablePadding = dp(tv.context, padDp)
        tv.setCompoundDrawablesRelative(d, null, null, null)
    }

    fun setTrailingIcon(
        tv: TextView,
        resId: Int?,
        sizeDp: Int = 16,
        tintColor: Int = tv.currentTextColor,
        padDp: Int = 4,
    ) {
        if (resId == null) {
            tv.setCompoundDrawablesRelative(null, null, null, null)
            return
        }
        val d = ContextCompat.getDrawable(tv.context, resId)?.mutate() ?: return
        val px = dp(tv.context, sizeDp)
        d.setBounds(0, 0, px, px)
        d.setTint(tintColor)
        tv.compoundDrawablePadding = dp(tv.context, padDp)
        tv.setCompoundDrawablesRelative(null, null, d, null)
    }

    fun setButtonContent(
        tv: TextView,
        text: String,
        iconRes: Int? = null,
        iconSizeDp: Int = 16,
        tintColor: Int = tv.currentTextColor,
    ) {
        if (iconRes == null) {
            tv.text = text
            return
        }
        val d = ContextCompat.getDrawable(tv.context, iconRes)?.mutate()
        if (d == null) {
            tv.text = text
            return
        }
        val px = dp(tv.context, iconSizeDp)
        d.setBounds(0, 0, px, px)
        d.setTint(tintColor)
        val ssb = SpannableStringBuilder("  $text")
        ssb.setSpan(CenteredImageSpan(d), 0, 1, Spannable.SPAN_EXCLUSIVE_EXCLUSIVE)
        tv.text = ssb
    }

    fun makeButton(
        context: Context,
        text: String,
        bgRes: Int,
        textColorRes: Int = R.color.ink,
        compact: Boolean = false,
        iconRes: Int? = null,
        iconSizeDp: Int = 16,
        singleLine: Boolean = true,
        onClick: () -> Unit,
    ): TextView = TextView(context).apply {
        val textColor = c(context, textColorRes)
        setTextColor(textColor)
        textSize = if (compact) 12.5f else 14f
        setTypeface(typeface, Typeface.BOLD)
        gravity = Gravity.CENTER
        setBackgroundResource(bgRes)
        isClickable = true
        isFocusable = true
        if (singleLine) {
            isSingleLine = true
            ellipsize = TextUtils.TruncateAt.END
        }
        minimumHeight = dp(context, if (compact) 36 else 46)
        val h = dp(context, if (compact) 12 else 16)
        val v = dp(context, if (compact) 8 else 11)
        setPadding(h, v, h, v)
        setButtonContent(this, text, iconRes, iconSizeDp, textColor)
        setOnClickListener { onClick() }
    }

    fun makeIconButton(
        context: Context,
        iconRes: Int,
        contentDesc: String,
        bgRes: Int = R.drawable.bg_btn_secondary,
        iconSizeDp: Int = 17,
        tintColorRes: Int = R.color.ink_secondary,
        sizeDp: Int = 36,
        onClick: () -> Unit,
    ): ImageView = ImageView(context).apply {
        val sz = dp(context, sizeDp)
        layoutParams = LinearLayout.LayoutParams(sz, sz)
        scaleType = ImageView.ScaleType.CENTER_INSIDE
        val pad = dp(context, ((sizeDp - iconSizeDp) / 2).coerceAtLeast(4))
        setPadding(pad, pad, pad, pad)
        setBackgroundResource(bgRes)
        setImageResource(iconRes)
        setColorFilter(c(context, tintColorRes))
        contentDescription = contentDesc
        isClickable = true
        isFocusable = true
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
        isSingleLine = true
        textSize = 14f
        setTextColor(c(context, R.color.ink))
        setHintTextColor(c(context, R.color.ink_muted))
        setBackgroundResource(R.drawable.bg_input)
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
        isSingleLine = false
        this.minLines = minLines
        gravity = Gravity.TOP or Gravity.START
    }

    fun makeSwitch(context: Context, checked: Boolean = false): SwitchCompat = SwitchCompat(context).apply {
        isChecked = checked
        val states = arrayOf(
            intArrayOf(android.R.attr.state_checked),
            intArrayOf(-android.R.attr.state_checked),
        )
        thumbTintList = ColorStateList(
            states,
            intArrayOf(c(context, R.color.accent), c(context, R.color.ink_secondary)),
        )
        trackTintList = ColorStateList(
            states,
            intArrayOf(Color.argb(120, 56, 189, 248), c(context, R.color.border)),
        )
    }

    fun makeSpinner(context: Context, items: List<String>): Spinner = Spinner(context).apply {
        val padH = dp(context, 12)
        val padV = dp(context, 10)
        setBackgroundResource(R.drawable.bg_spinner)
        setPopupBackgroundResource(R.drawable.bg_card)
        setPadding(0, 0, dp(context, 30), 0)
        minimumHeight = dp(context, 44)
        adapter = object : ArrayAdapter<String>(context, android.R.layout.simple_spinner_item, items) {
            override fun getView(position: Int, convertView: View?, parent: ViewGroup): View {
                val tv = (convertView as? TextView) ?: TextView(context)
                tv.text = getItem(position).orEmpty()
                tv.textSize = 13.5f
                tv.setTextColor(c(context, R.color.ink))
                tv.maxLines = 1
                tv.ellipsize = TextUtils.TruncateAt.END
                tv.setPadding(padH, padV, dp(context, 4), padV)
                return tv
            }

            override fun getDropDownView(position: Int, convertView: View?, parent: ViewGroup): View {
                val tv = (convertView as? TextView) ?: TextView(context)
                tv.text = getItem(position).orEmpty()
                tv.textSize = 13.5f
                tv.setTextColor(c(context, R.color.ink))
                tv.setBackgroundColor(c(context, R.color.surface))
                tv.setPadding(dp(context, 14), dp(context, 12), dp(context, 14), dp(context, 12))
                return tv
            }
        }
    }

    fun makeEmptyState(
        context: Context,
        iconRes: Int,
        title: String,
        subtitle: String,
    ): LinearLayout = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER
        val padH = dp(context, 20)
        val padV = dp(context, 22)
        setPadding(padH, padV, padH, padV)

        val iconWrap = LinearLayout(context).apply {
            gravity = Gravity.CENTER
            val sz = dp(context, 44)
            layoutParams = LinearLayout.LayoutParams(sz, sz).apply {
                bottomMargin = dp(context, 10)
            }
            background = GradientDrawable().apply {
                shape = GradientDrawable.OVAL
                setColor(c(context, R.color.surface2))
                setStroke(dp(context, 1), c(context, R.color.border))
            }
            addView(makeIcon(context, iconRes, sizeDp = 20, tintColor = c(context, R.color.ink_muted)))
        }
        val titleView = makeLabel(context, title, sizeSp = 14f, colorRes = R.color.ink_secondary, bold = true).apply {
            gravity = Gravity.CENTER
        }
        val subView = makeLabel(context, subtitle, sizeSp = 12f, colorRes = R.color.ink_muted).apply {
            gravity = Gravity.CENTER
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = dp(context, 4) }
        }
        addView(iconWrap)
        addView(titleView)
        addView(subView)
    }

    fun hapticTick(view: View) {
        runCatching { view.performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK) }
    }

    fun hapticConfirm(view: View) {
        val code = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            HapticFeedbackConstants.CONFIRM
        } else {
            HapticFeedbackConstants.LONG_PRESS
        }
        runCatching { view.performHapticFeedback(code) }
    }

    fun styleChip(context: Context, v: TextView, selected: Boolean) {
        val isChipDrawable = v.getTag(R.id.tag_drawable_state) == "chip"
        if (isChipDrawable && v.getTag(R.id.tag_chip_selected) as? Boolean == selected) return
        v.setTag(R.id.tag_chip_selected, selected)
        v.setTextColor(c(context, if (selected) R.color.ink else R.color.ink_secondary))
        val fill = c(context, if (selected) R.color.primary else R.color.surface2)
        val stroke = c(context, if (selected) R.color.accent else R.color.border)
        val strokeW = dp(context, 1)
        val gd = if (isChipDrawable) unwrapGradient(v.background) else null
        if (gd != null) {
            gd.setColor(fill)
            gd.setStroke(strokeW, stroke)
        } else {
            v.setTag(R.id.tag_drawable_state, "chip")
            v.background = makeRippleBg(
                fillColor = fill,
                cornerRadiusPx = dp(context, 9).toFloat(),
                strokeColor = stroke,
                strokeWidthPx = strokeW,
                rippleColor = c(context, R.color.ripple_accent),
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

    private class CenteredImageSpan(drawable: Drawable) : ImageSpan(drawable) {
        override fun getSize(
            paint: Paint,
            text: CharSequence,
            start: Int,
            end: Int,
            fm: Paint.FontMetricsInt?,
        ): Int {
            val rect = drawable.bounds
            if (fm != null) {
                val pfm = paint.fontMetricsInt
                val fontHeight = pfm.descent - pfm.ascent
                val drHeight = rect.bottom - rect.top
                val centerY = pfm.ascent + fontHeight / 2
                fm.ascent = centerY - drHeight / 2
                fm.top = fm.ascent
                fm.descent = centerY + drHeight / 2
                fm.bottom = fm.descent
            }
            return rect.right
        }

        override fun draw(
            canvas: Canvas,
            text: CharSequence,
            start: Int,
            end: Int,
            x: Float,
            top: Int,
            y: Int,
            bottom: Int,
            paint: Paint,
        ) {
            val d = drawable
            val pfm = paint.fontMetricsInt
            val transY = y + (pfm.descent + pfm.ascent) / 2f - d.bounds.height() / 2f
            canvas.save()
            canvas.translate(x, transY)
            d.draw(canvas)
            canvas.restore()
        }
    }
}
