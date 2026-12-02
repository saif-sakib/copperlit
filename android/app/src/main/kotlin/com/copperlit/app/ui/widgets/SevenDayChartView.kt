package com.copperlit.app.ui.widgets

import android.content.Context
import android.graphics.Canvas
import android.graphics.DashPathEffect
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.Typeface
import android.util.AttributeSet
import android.util.TypedValue
import android.view.MotionEvent
import android.view.View
import androidx.core.content.ContextCompat
import com.copperlit.app.R
import com.copperlit.app.model.DayStat
import com.copperlit.app.model.TimeFmt
import kotlin.math.max

/**
 * Interactive 7-day stacked study chart (copper Codeforces + cyan study topics) with goal guide.
 */
class SevenDayChartView @JvmOverloads constructor(
    context: Context,
    attrs: AttributeSet? = null,
    defStyleAttr: Int = 0
) : View(context, attrs, defStyleAttr) {

    private var days: List<DayStat> = emptyList()
    private var goalStudyMin: Int = 0
    private var selectedIndex: Int = -1
    var onDaySelected: ((DayStat?) -> Unit)? = null

    private val density = resources.displayMetrics.density
    private val labelTextPx = TypedValue.applyDimension(
        TypedValue.COMPLEX_UNIT_SP,
        10f,
        resources.displayMetrics,
    )
    private val goalTextPx = TypedValue.applyDimension(
        TypedValue.COMPLEX_UNIT_SP,
        9.5f,
        resources.displayMetrics,
    )
    private val barRect = RectF()
    private val clipPath = Path()

    private val trackPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = ContextCompat.getColor(context, R.color.surface2)
    }

    private val selectedBorderPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 1.5f * density
        color = ContextCompat.getColor(context, R.color.accent)
    }

    private val cfPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = ContextCompat.getColor(context, R.color.copper)
    }

    private val customPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = ContextCompat.getColor(context, R.color.accent)
    }

    private val goalLinePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 1.2f * density
        color = 0x5522C55E
        pathEffect = DashPathEffect(floatArrayOf(5f * density, 4f * density), 0f)
    }

    private val goalTextPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = 0xAA4ADE80.toInt()
        textSize = goalTextPx
        textAlign = Paint.Align.RIGHT
        typeface = Typeface.DEFAULT_BOLD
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

    private val todayLabelPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = ContextCompat.getColor(context, R.color.ink)
        textSize = labelTextPx
        textAlign = Paint.Align.CENTER
        typeface = Typeface.DEFAULT_BOLD
    }

    fun setDays(items: List<DayStat>) {
        setData(items, 0)
    }

    fun setData(items: List<DayStat>, goalStudyMin: Int) {
        val sizeChanged = days.size != items.size
        days = items
        this.goalStudyMin = goalStudyMin
        if (sizeChanged || selectedIndex !in items.indices) {
            selectedIndex = -1
        }
        invalidate()
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        if (days.isEmpty()) return super.onTouchEvent(event)
        when (event.actionMasked) {
            MotionEvent.ACTION_DOWN -> return true
            MotionEvent.ACTION_UP -> {
                val availW = (width - paddingLeft - paddingRight).toFloat()
                if (availW > 0f && event.x >= paddingLeft && event.x <= paddingLeft + availW) {
                    val slotW = availW / days.size.toFloat()
                    val idx = ((event.x - paddingLeft) / slotW).toInt().coerceIn(0, days.lastIndex)
                    selectedIndex = if (selectedIndex == idx) -1 else idx
                    invalidate()
                    performClick()
                    onDaySelected?.invoke(days.getOrNull(selectedIndex))
                }
                return true
            }
        }
        return super.onTouchEvent(event)
    }

    override fun performClick(): Boolean {
        super.performClick()
        return true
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

        val dataMax = max(60, days.maxOfOrNull { it.totalMinutes } ?: 60)
        val maxMin = if (goalStudyMin in 1..(dataMax * 1.35f).toInt()) {
            max(dataMax, goalStudyMin)
        } else {
            dataMax
        }
        val slotW = availW / count.toFloat()
        val barW = (slotW * 0.44f).coerceIn(10f * density, 26f * density)
        val radius = 6f * density

        if (goalStudyMin in 1..maxMin) {
            val goalY = (chartBottom - (goalStudyMin.toFloat() / maxMin.toFloat()) * chartHeight)
                .coerceIn(chartTop, chartBottom)
            canvas.drawLine(paddingLeft.toFloat(), goalY, paddingLeft + availW, goalY, goalLinePaint)
            canvas.drawText(
                "Goal",
                paddingLeft + availW - 2f * density,
                (goalY - 3f * density).coerceAtLeast(chartTop + 9f * density),
                goalTextPaint,
            )
        }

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
                val clampedH = totalH.coerceAtLeast(5f * density)
                val barTop = (chartBottom - clampedH).coerceAtLeast(chartTop)

                val cfH = if (d.cfMinutes > 0) {
                    (d.cfMinutes.toFloat() / total.toFloat()) * (chartBottom - barTop)
                } else {
                    0f
                }
                val customH = ((chartBottom - barTop) - cfH).coerceAtLeast(0f)

                clipPath.reset()
                barRect.set(left, barTop, right, chartBottom)
                clipPath.addRoundRect(barRect, radius, radius, Path.Direction.CW)

                canvas.save()
                canvas.clipPath(clipPath)
                var curBottom = chartBottom
                if (cfH > 0f) {
                    val segTop = (curBottom - cfH).coerceAtLeast(barTop)
                    canvas.drawRect(left, segTop, right, curBottom, cfPaint)
                    curBottom = segTop
                }
                if (customH > 0f) {
                    canvas.drawRect(left, barTop, right, curBottom, customPaint)
                }
                canvas.restore()

                canvas.drawText(
                    TimeFmt.formatDuration(total),
                    cx,
                    (barTop - 5f * density).coerceAtLeast(paddingTop + 11f * density),
                    valuePaint,
                )
            }

            if (i == selectedIndex) {
                barRect.set(left, chartTop, right, chartBottom)
                canvas.drawRoundRect(barRect, radius, radius, selectedBorderPaint)
            }

            val shortLabel = d.label.split(",").firstOrNull()?.trim().orEmpty().ifEmpty { d.date.takeLast(2) }
            val lblPaint = if (i == count - 1 || i == selectedIndex) todayLabelPaint else labelPaint
            canvas.drawText(
                shortLabel,
                cx,
                paddingTop + availH - 4f * density,
                lblPaint,
            )
        }
    }
}
