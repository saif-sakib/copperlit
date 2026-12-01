package com.copperlit.app.ui

import android.content.Context
import android.graphics.Canvas
import android.graphics.DashPathEffect
import android.graphics.Paint
import android.graphics.RectF
import android.util.AttributeSet
import android.view.View
import androidx.core.content.ContextCompat
import com.copperlit.app.R
import kotlin.math.min

/**
 * Lightweight circular timer ring rendered directly on Canvas without heavy animation libs.
 */
class TimerRingView @JvmOverloads constructor(
    context: Context,
    attrs: AttributeSet? = null,
    defStyleAttr: Int = 0
) : View(context, attrs, defStyleAttr) {

    private var progressFraction: Float = 0f
    private var ringColor: Int = ContextCompat.getColor(context, R.color.accent)
    private var overtime: Boolean = false

    private val density = resources.displayMetrics.density
    private val rect = RectF()

    private val trackPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 10f * density
        color = ContextCompat.getColor(context, R.color.surface2)
    }

    private val innerGuidePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 1.5f * density
        color = ContextCompat.getColor(context, R.color.border)
        pathEffect = DashPathEffect(floatArrayOf(4f * density, 5f * density), 0f)
    }

    private val progressPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 10f * density
        strokeCap = Paint.Cap.ROUND
        color = ringColor
    }

    fun setState(fraction: Float, colorInt: Int, isOvertime: Boolean) {
        val clamped = fraction.coerceIn(0f, 1f)
        val resolvedColor = if (isOvertime) ContextCompat.getColor(context, R.color.red) else colorInt
        if (progressFraction == clamped && ringColor == resolvedColor && overtime == isOvertime) {
            return
        }
        progressFraction = clamped
        ringColor = resolvedColor
        overtime = isOvertime
        progressPaint.color = resolvedColor
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val w = width - paddingLeft - paddingRight
        val h = height - paddingTop - paddingBottom
        if (w <= 0 || h <= 0) return

        val diameter = min(w, h).toFloat()
        val stroke = trackPaint.strokeWidth
        val halfStroke = stroke / 2f
        val left = paddingLeft + (w - diameter) / 2f + halfStroke
        val top = paddingTop + (h - diameter) / 2f + halfStroke
        val size = diameter - stroke
        if (size <= 0f) return

        rect.set(left, top, left + size, top + size)
        canvas.drawOval(rect, trackPaint)

        val inset = 12f * density
        if (rect.width() > inset * 2f) {
            val cx = rect.centerX()
            val cy = rect.centerY()
            val guideRadius = (rect.width() / 2f) - inset
            canvas.drawCircle(cx, cy, guideRadius, innerGuidePaint)
        }

        if (overtime) {
            canvas.drawArc(rect, -90f, 360f, false, progressPaint)
        } else if (progressFraction > 0.002f) {
            canvas.drawArc(rect, -90f, 360f * progressFraction, false, progressPaint)
        }
    }
}
