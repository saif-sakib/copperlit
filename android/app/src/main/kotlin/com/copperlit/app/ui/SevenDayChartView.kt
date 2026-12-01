package com.copperlit.app.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF
import android.util.AttributeSet
import android.util.TypedValue
import android.view.View
import androidx.core.content.ContextCompat
import com.copperlit.app.R
import com.copperlit.app.model.DayStat
import com.copperlit.app.model.TimeFmt
import kotlin.math.max

/**
 * Lightweight 7-day stacked study chart (copper Codeforces + cyan custom topics).
 */
class SevenDayChartView @JvmOverloads constructor(
    context: Context,
    attrs: AttributeSet? = null,
    defStyleAttr: Int = 0
) : View(context, attrs, defStyleAttr) {

    private var days: List<DayStat> = emptyList()
    private val density = resources.displayMetrics.density
    private val labelTextPx = TypedValue.applyDimension(
        TypedValue.COMPLEX_UNIT_SP,
        10f,
        resources.displayMetrics,
    )
    private val barRect = RectF()

    private val trackPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = ContextCompat.getColor(context, R.color.surface2)
    }

    private val cfPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = ContextCompat.getColor(context, R.color.copper)
    }

    private val customPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = ContextCompat.getColor(context, R.color.accent)
    }

    private val valuePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = ContextCompat.getColor(context, R.color.ink_secondary)
        textSize = labelTextPx
        textAlign = Paint.Align.CENTER
    }

    private val labelPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = ContextCompat.getColor(context, R.color.ink_muted)
        textSize = labelTextPx
        textAlign = Paint.Align.CENTER
    }

    fun setDays(items: List<DayStat>) {
        days = items
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val count = days.size
        if (count == 0) return

        val availW = (width - paddingLeft - paddingRight).toFloat()
        val availH = (height - paddingTop - paddingBottom).toFloat()
        if (availW <= 0f || availH <= 0f) return

        val topLabelSpace = 18f * density
        val bottomLabelSpace = 20f * density
        val chartTop = paddingTop + topLabelSpace
        val chartBottom = paddingTop + availH - bottomLabelSpace
        val chartHeight = (chartBottom - chartTop).coerceAtLeast(12f * density)

        val maxMin = max(60, days.maxOfOrNull { it.totalMinutes } ?: 60)
        val slotW = availW / count.toFloat()
        val barW = (slotW * 0.44f).coerceIn(10f * density, 26f * density)
        val radius = 5f * density

        for (i in 0 until count) {
            val d = days[i]
            val cx = paddingLeft + slotW * (i + 0.5f)
            val left = cx - barW / 2f
            val right = cx + barW / 2f

            barRect.set(left, chartTop, right, chartBottom)
            canvas.drawRoundRect(barRect, radius, radius, trackPaint)

            val total = d.totalMinutes
            if (total > 0) {
                val totalH = (total.toFloat() / maxMin.toFloat()) * chartHeight
                val clampedH = totalH.coerceAtLeast(4f * density)
                val cfH = if (d.cfMinutes > 0) {
                    (d.cfMinutes.toFloat() / total.toFloat()) * clampedH
                } else {
                    0f
                }
                val customH = (clampedH - cfH).coerceAtLeast(0f)

                var curBottom = chartBottom
                if (cfH > 0f) {
                    val top = (curBottom - cfH).coerceAtLeast(chartTop)
                    barRect.set(left, top, right, curBottom)
                    canvas.drawRoundRect(barRect, radius, radius, cfPaint)
                    curBottom = top
                }
                if (customH > 0f) {
                    val top = (curBottom - customH).coerceAtLeast(chartTop)
                    barRect.set(left, top, right, curBottom)
                    canvas.drawRoundRect(barRect, radius, radius, customPaint)
                }

                canvas.drawText(
                    TimeFmt.formatDuration(total),
                    cx,
                    (chartBottom - clampedH - 5f * density).coerceAtLeast(paddingTop + 11f * density),
                    valuePaint
                )
            }

            val shortLabel = d.label.split(",").firstOrNull()?.trim().orEmpty().ifEmpty { d.date.takeLast(2) }
            canvas.drawText(
                shortLabel,
                cx,
                paddingTop + availH - 4f * density,
                labelPaint
            )
        }
    }
}
